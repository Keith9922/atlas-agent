package agent

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
)

var projectNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// isSafeProjectName checks if project name is safe to use as a path component
// and as a systemd unit instance.
func isSafeProjectName(name string) bool {
	return name != "" && len(name) <= 64 && projectNameRe.MatchString(name)
}

const (
	currentFile  = "/etc/atlas-agent/current"
	unitTemplate = "atlas-display@"
)

type ProjectManager struct {
	projectsDir string
	mu          sync.Mutex
}

func NewProjectManager(projectsDir string) *ProjectManager {
	return &ProjectManager{projectsDir: projectsDir}
}

func (pm *ProjectManager) ListProjects() []ProjectInfo {
	var projects []ProjectInfo
	entries, err := os.ReadDir(pm.projectsDir)
	if err != nil && !os.IsNotExist(err) {
		log.Printf("读取项目目录失败: %v", err)
		return projects
	}
	current := pm.GetCurrentProject()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		info := ProjectInfo{
			Name:        name,
			Path:        filepath.Join(pm.projectsDir, name),
			Description: pm.getProjectDescription(name),
			Status:      pm.unitStatus(name),
		}
		if info.Status == "running" || name == current {
			// nothing extra; status reflects systemd
		}
		projects = append(projects, info)
	}
	return projects
}

func (pm *ProjectManager) getProjectDescription(name string) string {
	descFile := filepath.Join(pm.projectsDir, name, ".description")
	data, err := os.ReadFile(descFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// SwitchProject stops the current project (if any) and starts a new one.
// The current project name is persisted to /etc/atlas-agent/current so the
// agent can resume it after a reboot.
func (pm *ProjectManager) SwitchProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if err := pm.ensureProjectExists(name); err != nil {
		return err
	}

	current := pm.readCurrent()
	if current != "" && current != name {
		if err := pm.systemctl("stop", current); err != nil {
			log.Printf("停止旧项目 %s 失败 (忽略): %v", current, err)
		}
	}
	if err := pm.systemctl("restart", name); err != nil {
		return fmt.Errorf("启动失败: %w", err)
	}
	if err := pm.writeCurrent(name); err != nil {
		log.Printf("写入 current 标记失败: %v", err)
	}
	return nil
}

func (pm *ProjectManager) StartProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if err := pm.ensureProjectExists(name); err != nil {
		return err
	}
	if err := pm.systemctl("start", name); err != nil {
		return fmt.Errorf("启动失败: %w", err)
	}
	if err := pm.writeCurrent(name); err != nil {
		log.Printf("写入 current 标记失败: %v", err)
	}
	return nil
}

func (pm *ProjectManager) StopProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if err := pm.systemctl("stop", name); err != nil {
		return fmt.Errorf("停止失败: %w", err)
	}
	current := pm.readCurrent()
	if current == name {
		_ = os.Remove(currentFile)
	}
	return nil
}

func (pm *ProjectManager) RestartProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if err := pm.ensureProjectExists(name); err != nil {
		return err
	}
	return pm.systemctl("restart", name)
}

// DeleteProject stops the project's unit (if running) and removes its directory.
// If it was the current project, the marker is cleared too.
func (pm *ProjectManager) DeleteProject(name string) error {
	if !isSafeProjectName(name) {
		return fmt.Errorf("项目名非法")
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()

	projectPath := filepath.Join(pm.projectsDir, name)
	if _, err := os.Stat(projectPath); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}
	_ = pm.systemctl("stop", name) // 忽略错误，可能本来就没跑
	if err := os.RemoveAll(projectPath); err != nil {
		return fmt.Errorf("删除目录失败: %v", err)
	}
	if pm.readCurrent() == name {
		_ = os.Remove(currentFile)
	}
	log.Printf("项目 %s 已删除", name)
	return nil
}

func (pm *ProjectManager) SetProjectDescription(name, desc string) error {
	if !isSafeProjectName(name) {
		return fmt.Errorf("项目名非法")
	}
	descFile := filepath.Join(pm.projectsDir, name, ".description")
	if _, err := os.Stat(filepath.Join(pm.projectsDir, name)); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}
	return os.WriteFile(descFile, []byte(desc), 0644)
}

// ProjectLogs returns the last N journalctl lines of atlas-display@<name>.service
func (pm *ProjectManager) ProjectLogs(name string, lines int) (string, error) {
	if !isSafeProjectName(name) {
		return "", fmt.Errorf("项目名非法")
	}
	unit := unitTemplate + name + ".service"
	cmd := exec.Command("journalctl", "-u", unit, "-n", fmt.Sprintf("%d", lines), "--no-pager", "--output=short-iso")
	out, err := cmd.CombinedOutput()
	if err != nil {
		// 即使报错（如 journal 没数据），仍把输出返回，便于诊断
		return string(out), nil
	}
	return string(out), nil
}

// StartCurrentProject is called once when the agent boots; if a `current`
// marker exists, the corresponding systemd unit is (re)started.
func (pm *ProjectManager) StartCurrentProject() {
	name := pm.readCurrent()
	if name == "" {
		log.Println("无当前项目，跳过自动启动")
		return
	}
	if err := pm.ensureProjectExists(name); err != nil {
		log.Printf("自动恢复项目 %s 失败: %v", name, err)
		return
	}
	if err := pm.systemctl("start", name); err != nil {
		log.Printf("自动启动 %s 失败: %v", name, err)
		return
	}
	log.Printf("已自动启动项目: %s", name)
}

func (pm *ProjectManager) DeployProject(name, description, tarURL string) error {
	if name == "" {
		return fmt.Errorf("项目名不能为空")
	}
	projectPath := filepath.Join(pm.projectsDir, name)
	if err := os.MkdirAll(projectPath, 0755); err != nil {
		return fmt.Errorf("创建项目目录失败: %v", err)
	}
	if tarURL != "" {
		resp, err := http.Get(tarURL)
		if err != nil {
			return fmt.Errorf("下载失败: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
		}
		tarPath := filepath.Join(projectPath, "deploy.tar.gz")
		f, err := os.Create(tarPath)
		if err != nil {
			return fmt.Errorf("创建文件失败: %v", err)
		}
		if _, err := io.Copy(f, resp.Body); err != nil {
			f.Close()
			return fmt.Errorf("保存文件失败: %v", err)
		}
		f.Close()
		cmd := exec.Command("tar", "-xzf", tarPath, "-C", projectPath)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("解压失败: %v, 输出: %s", err, string(output))
		}
		os.Remove(tarPath)
	}
	if description != "" {
		descFile := filepath.Join(projectPath, ".description")
		os.WriteFile(descFile, []byte(description), 0644)
	}
	startScript := filepath.Join(projectPath, "start.sh")
	if _, err := os.Stat(startScript); os.IsNotExist(err) {
		log.Printf("提示: 项目 %s 没有 start.sh", name)
	} else {
		os.Chmod(startScript, 0755)
	}
	log.Printf("项目 %s 部署完成", name)
	return nil
}

// UploadAndExtract receives a tar.gz/.tgz/.zip stream, extracts it to
// /opt/display/projects/<name>/, handling the common case where the
// archive contains a single top-level directory (strips that level).
// If a project with the same name exists, it is stopped and replaced.
func (pm *ProjectManager) UploadAndExtract(name, description, origFilename string, src io.Reader) error {
	if !isSafeProjectName(name) {
		return fmt.Errorf("项目名非法")
	}

	tmpDir, err := os.MkdirTemp("", "atlas-upload-*")
	if err != nil {
		return fmt.Errorf("创建临时目录失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	lname := strings.ToLower(origFilename)
	var ext string
	switch {
	case strings.HasSuffix(lname, ".tar.gz"), strings.HasSuffix(lname, ".tgz"):
		ext = "tar"
	case strings.HasSuffix(lname, ".zip"):
		ext = "zip"
	default:
		return fmt.Errorf("仅支持 .tar.gz / .tgz / .zip")
	}

	archivePath := filepath.Join(tmpDir, "bundle."+ext)
	out, err := os.Create(archivePath)
	if err != nil {
		return fmt.Errorf("写入临时文件失败: %v", err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return fmt.Errorf("接收文件失败: %v", err)
	}
	out.Close()

	extractDir := filepath.Join(tmpDir, "extract")
	if err := os.Mkdir(extractDir, 0755); err != nil {
		return err
	}
	var cmd *exec.Cmd
	if ext == "tar" {
		cmd = exec.Command("tar", "-xzf", archivePath, "-C", extractDir)
	} else {
		cmd = exec.Command("unzip", "-q", archivePath, "-d", extractDir)
	}
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("解压失败: %v, 输出: %s", err, strings.TrimSpace(string(output)))
	}

	// 清理 macOS 打包元数据 (AppleDouble files: ._foo, __MACOSX/)
	cleanMacMetadata(extractDir)

	// 如果归档只有一个顶层目录（忽略隐藏项），把那个目录作为项目根
	contentRoot := extractDir
	visible := visibleEntries(extractDir)
	if len(visible) == 1 && visible[0].IsDir() {
		contentRoot = filepath.Join(extractDir, visible[0].Name())
		cleanMacMetadata(contentRoot)
	}

	target := filepath.Join(pm.projectsDir, name)

	// 同名项目：先停止再删除
	if _, err := os.Stat(target); err == nil {
		log.Printf("覆盖已有项目: %s", name)
		_ = pm.systemctl("stop", name) // 忽略错误（可能本来就没在跑）
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("删除旧目录失败: %v", err)
		}
	}

	// 把内容 move 到目标位置。先 rename 试试（同分区），失败回退到逐文件 copy。
	if err := os.Rename(contentRoot, target); err != nil {
		// 跨分区或其他原因：用 cp -a 兜底
		if err2 := exec.Command("cp", "-a", contentRoot, target).Run(); err2 != nil {
			return fmt.Errorf("移动文件失败: %v / %v", err, err2)
		}
	}

	if description != "" {
		os.WriteFile(filepath.Join(target, ".description"), []byte(description), 0644)
	}

	if startSh := filepath.Join(target, "start.sh"); fileExists(startSh) {
		os.Chmod(startSh, 0755)
	} else {
		log.Printf("提示: 项目 %s 没有 start.sh", name)
	}

	log.Printf("项目 %s 部署完成（来源: %s）", name, origFilename)
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// cleanMacMetadata removes AppleDouble files (._*) and __MACOSX/ directories
// that macOS adds when tarring/zipping from Finder or BSD tar.
func cleanMacMetadata(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if name == "__MACOSX" || strings.HasPrefix(name, "._") || name == ".DS_Store" {
			_ = os.RemoveAll(filepath.Join(dir, name))
		}
	}
}

// visibleEntries returns directory entries excluding hidden and metadata files
// so we can correctly detect "single top-level directory" archives.
func visibleEntries(dir string) []os.DirEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []os.DirEntry
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "__MACOSX" {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (pm *ProjectManager) UploadFile(reader io.Reader, destPath, filename string) error {
	if err := os.MkdirAll(destPath, 0755); err != nil {
		return fmt.Errorf("创建目录失败: %v", err)
	}
	destFile := filepath.Join(destPath, filename)
	f, err := os.Create(destFile)
	if err != nil {
		return fmt.Errorf("创建文件失败: %v", err)
	}
	defer f.Close()
	if _, err := io.Copy(f, reader); err != nil {
		return fmt.Errorf("写入文件失败: %v", err)
	}
	return nil
}

func (pm *ProjectManager) GetCurrentProject() string {
	return pm.readCurrent()
}

func (pm *ProjectManager) GetStatus() DeviceStatus {
	cpuPercent, _ := cpu.Percent(time.Second, false)
	cpuUsage := 0.0
	if len(cpuPercent) > 0 {
		cpuUsage = cpuPercent[0]
	}
	memInfo, _ := mem.VirtualMemory()
	memUsage := 0.0
	if memInfo != nil {
		memUsage = memInfo.UsedPercent
	}
	ip := getLocalIP()
	uptime := time.Since(startTime).Seconds()
	return DeviceStatus{
		DeviceName:     cfg.DeviceName,
		Hostname:       hostname,
		IP:             ip,
		CPU:            cpuUsage,
		Memory:         memUsage,
		Temperature:    readSocTempC(),
		CurrentProject: pm.GetCurrentProject(),
		Status:         "running",
		Uptime:         int64(uptime),
	}
}

// --- helpers ---

func (pm *ProjectManager) ensureProjectExists(name string) error {
	if strings.ContainsAny(name, "/\\\x00 \t\n") {
		return fmt.Errorf("项目名非法: %s", name)
	}
	if _, err := os.Stat(filepath.Join(pm.projectsDir, name)); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}
	return nil
}

func (pm *ProjectManager) systemctl(action, name string) error {
	unit := unitTemplate + name + ".service"
	cmd := exec.Command("systemctl", action, unit)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %v, 输出: %s", action, unit, err, strings.TrimSpace(string(output)))
	}
	log.Printf("systemctl %s %s ok", action, unit)
	return nil
}

func (pm *ProjectManager) unitStatus(name string) string {
	unit := unitTemplate + name + ".service"
	out, _ := exec.Command("systemctl", "is-active", unit).Output()
	if strings.TrimSpace(string(out)) == "active" {
		return "running"
	}
	return "stopped"
}

func (pm *ProjectManager) readCurrent() string {
	data, err := os.ReadFile(currentFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (pm *ProjectManager) writeCurrent(name string) error {
	if err := os.MkdirAll(filepath.Dir(currentFile), 0755); err != nil {
		return err
	}
	return os.WriteFile(currentFile, []byte(name+"\n"), 0644)
}

var (
	cfg       *Config
	hostname  string
	startTime time.Time
)

func getLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
			if ipNet.IP.To4() != nil {
				// 偏好非内部接口
				if !strings.HasPrefix(ipNet.IP.String(), "127.") {
					return ipNet.IP.String()
				}
			}
		}
	}
	return ""
}

// readSocTempC 尝试从 sysfs 读 thermal_zone0 温度，失败返回 0
func readSocTempC() float64 {
	for _, path := range []string{
		"/sys/class/thermal/thermal_zone0/temp",
		"/sys/class/thermal/thermal_zone1/temp",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var milli int
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &milli)
		if milli > 0 {
			return float64(milli) / 1000.0
		}
	}
	return 0
}

func InitConfig(c *Config) {
	cfg = c
	hostname, _ = os.Hostname()
	startTime = time.Now()
}
