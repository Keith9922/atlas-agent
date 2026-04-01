package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

// ProjectManager 项目管理器
type ProjectManager struct {
	projectsDir string // 项目存放目录
	current     string // 当前运行项目
	processes   map[string]*ProjectProcess
	mu          sync.RWMutex
}

// ProjectProcess 项目进程信息
type ProjectProcess struct {
	Name   string
	PID    int
	Status string
}

// NewProjectManager 创建项目管理器
func NewProjectManager(projectsDir string) *ProjectManager {
	return &ProjectManager{
		projectsDir: projectsDir,
		current:     "",
		processes:   make(map[string]*ProjectProcess),
	}
}

// ListProjects 列出所有项目
func (pm *ProjectManager) ListProjects() []ProjectInfo {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var projects []ProjectInfo

	// 读取项目目录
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

		// 检查进程状态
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

// getProjectDescription 读取项目描述
func (pm *ProjectManager) getProjectDescription(name string) string {
	descFile := filepath.Join(pm.projectsDir, name, ".description")
	data, err := os.ReadFile(descFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// SwitchProject 切换到指定项目
func (pm *ProjectManager) SwitchProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	// 检查项目是否存在
	projectPath := filepath.Join(pm.projectsDir, name)
	if _, err := os.Stat(projectPath); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}

	// 停止当前项目
	if pm.current != "" {
		if err := pm.stopProjectLocked(pm.current); err != nil {
			log.Printf("停止项目 %s 失败: %v", pm.current, err)
		}
	}

	// 启动新项目
	if err := pm.startProjectLocked(name); err != nil {
		return err
	}

	pm.current = name
	return nil
}

// StartProject 启动指定项目
func (pm *ProjectManager) StartProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	projectPath := filepath.Join(pm.projectsDir, name)
	if _, err := os.Stat(projectPath); os.IsNotExist(err) {
		return fmt.Errorf("项目不存在: %s", name)
	}

	return pm.startProjectLocked(name)
}

// StopProject 停止指定项目
func (pm *ProjectManager) StopProject(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	return pm.stopProjectLocked(name)
}

// startProjectLocked 启动项目（需持有锁）
func (pm *ProjectManager) startProjectLocked(name string) error {
	projectPath := filepath.Join(pm.projectsDir, name)

	// 检查启动脚本
	startScript := filepath.Join(projectPath, "start.sh")
	if _, err := os.Stat(startScript); os.IsNotExist(err) {
		// 尝试直接运行 index.js
		startScript = filepath.Join(projectPath, "index.js")
		if _, err := os.Stat(startScript); os.IsNotExist(err) {
			return fmt.Errorf("项目中没有找到启动脚本")
		}
	}

	// 使用 PM2 启动
	cmd := exec.Command("pm2", "start", startScript, "--name", name)
	cmd.Dir = projectPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("启动失败: %v, 输出: %s", err, string(output))
	}

	pm.processes[name] = &ProjectProcess{
		Name:   name,
		Status: "running",
	}

	log.Printf("项目 %s 已启动", name)
	return nil
}

// stopProjectLocked 停止项目（需持有锁）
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

// DeployProject 下载并部署项目
func (pm *ProjectManager) DeployProject(name, description, tarURL string) error {
	projectPath := filepath.Join(pm.projectsDir, name)

	// 创建项目目录
	if err := os.MkdirAll(projectPath, 0755); err != nil {
		return fmt.Errorf("创建项目目录失败: %v", err)
	}

	// 下载压缩包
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

		// 解压
		cmd := exec.Command("tar", "-xzf", tarPath, "-C", projectPath)
		cmd.Dir = projectPath
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("解压失败: %v, 输出: %s", err, string(output))
		}

		os.Remove(tarPath)
	}

	// 写入描述文件
	if description != "" {
		descFile := filepath.Join(projectPath, ".description")
		os.WriteFile(descFile, []byte(description), 0644)
	}

	log.Printf("项目 %s 部署完成", name)
	return nil
}

// UploadFile 上传文件到项目目录
func (pm *ProjectManager) UploadFile(reader io.Reader, destPath, filename string) error {
	// 确保目标目录存在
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

// GetCurrentProject 获取当前项目
func (pm *ProjectManager) GetCurrentProject() string {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return pm.current
}

// GetStatus 获取系统状态
func (pm *ProjectManager) GetStatus() DeviceStatus {
	// CPU 使用率
	cpuPercent, _ := cpu.Percent(time.Second, false)
	cpuUsage := 0.0
	if len(cpuPercent) > 0 {
		cpuUsage = cpuPercent[0]
	}

	// 内存使用率
	memInfo, _ := mem.VirtualMemory()
	memUsage := 0.0
	if memInfo != nil {
		memUsage = memInfo.UsedPercent
	}

	// 获取 IP 地址
	ip := getLocalIP()

	// 启动时间
	uptime := time.Since(startTime).Seconds()

	return DeviceStatus{
		DeviceName:     cfg.DeviceName,
		Hostname:       hostname,
		IP:             ip,
		CPU:            cpuUsage,
		Memory:         memUsage,
		Temperature:    0, // Atlas 温度需要用华为 SDK 获取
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

// Init 初始化项目管理器
func InitConfig(c *Config) {
	cfg = c
	hostname, _ = os.Hostname()
	startTime = time.Now()
}
