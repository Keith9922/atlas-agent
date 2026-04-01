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
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
)

type ProjectManager struct {
	projectsDir string
	current     string
	processes   map[string]*ProjectProcess
	mu          sync.RWMutex
}

type ProjectProcess struct {
	Name   string
	PID    int
	Status string
}

func NewProjectManager(projectsDir string) *ProjectManager {
	return &ProjectManager{
		projectsDir: projectsDir,
		current:     "",
		processes:   make(map[string]*ProjectProcess),
	}
}

func (pm *ProjectManager) ListProjects() []ProjectInfo {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var projects []ProjectInfo
	entries, err := os.ReadDir(pm.projectsDir)
	if err != nil && !os.IsNotExist(err) {
		log.Printf("读取项目目录失败: %v", err)
		return projects
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		info := ProjectInfo{
			Name:        name,
			Path:        filepath.Join(pm.projectsDir, name),
			Description: pm.getProjectDescription(name),
		}
		if proc, ok := pm.processes[name]; ok {
			info.Status = proc.Status
			info.PID = proc.PID
		} else if pm.current == name {
			info.Status = "running"
		} else {
			info.Status = "stopped"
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

func (pm *ProjectManager) SwitchProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	projectPath := filepath.Join(pm.projectsDir, name)
	if _, err := os.Stat(projectPath); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}

	if pm.current != "" {
		if err := pm.stopProjectLocked(pm.current); err != nil {
			log.Printf("停止项目 %s 失败: %v", pm.current, err)
		}
	}

	if err := pm.startProjectLocked(name); err != nil {
		return err
	}

	pm.current = name
	return nil
}

func (pm *ProjectManager) StartProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	projectPath := filepath.Join(pm.projectsDir, name)
	if _, err := os.Stat(projectPath); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}
	return pm.startProjectLocked(name)
}

func (pm *ProjectManager) StopProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.stopProjectLocked(name)
}

func (pm *ProjectManager) startProjectLocked(name string) error {
	projectPath := filepath.Join(pm.projectsDir, name)
	startScript := filepath.Join(projectPath, "start.sh")
	if _, err := os.Stat(startScript); os.IsNotExist(err) {
		startScript = filepath.Join(projectPath, "index.js")
		if _, err := os.Stat(startScript); os.IsNotExist(err) {
			return fmt.Errorf("项目中没有找到启动脚本")
		}
	}

	cmd := exec.Command("pm2", "start", startScript, "--name", name)
	cmd.Dir = projectPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("启动失败: %v, 输出: %s", err, string(output))
	}

	pm.processes[name] = &ProjectProcess{Name: name, Status: "running"}
	log.Printf("项目 %s 已启动", name)
	return nil
}

func (pm *ProjectManager) stopProjectLocked(name string) error {
	cmd := exec.Command("pm2", "stop", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("停止失败: %v, 输出: %s", err, string(output))
	}
	delete(pm.processes, name)
	log.Printf("项目 %s 已停止", name)
	return nil
}

func (pm *ProjectManager) DeployProject(name, description, tarURL string) error {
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

		tarPath := filepath.Join(projectPath, "deploy.tar.gz")
		f, err := os.Create(tarPath)
		if err != nil {
			return fmt.Errorf("创建文件失败: %v", err)
		}
		defer f.Close()

		if _, err := io.Copy(f, resp.Body); err != nil {
			return fmt.Errorf("保存文件失败: %v", err)
		}

		cmd := exec.Command("tar", "-xzf", tarPath, "-C", projectPath)
		cmd.Dir = projectPath
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("解压失败: %v, 输出: %s", err, string(output))
		}
		os.Remove(tarPath)
	}

	if description != "" {
		descFile := filepath.Join(projectPath, ".description")
		os.WriteFile(descFile, []byte(description), 0644)
	}

	log.Printf("项目 %s 部署完成", name)
	return nil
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
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return pm.current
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
		Temperature:    0,
		CurrentProject: pm.GetCurrentProject(),
		Status:         "running",
		Uptime:         int64(uptime),
	}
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
				return ipNet.IP.String()
			}
		}
	}
	return ""
}

func InitConfig(c *Config) {
	cfg = c
	hostname, _ = os.Hostname()
	startTime = time.Now()
}
