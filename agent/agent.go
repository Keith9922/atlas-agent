package agent

import (
	"log"
	"net/http"
	"sync"
)

// AtlasAgent Atlas 守护进程主类
type AtlasAgent struct {
	cfg         *Config
	httpAgent   *HTTPAgent
	projectMgr  *ProjectManager
	vncConfig   *VNCConfig
	wifiSSID    string
	wifiPassword string
	mu          sync.RWMutex
}

// New 创建 AtlasAgent 实例
func New(cfg *Config) *AtlasAgent {
	InitConfig(cfg)

	// 创建项目目录
	projectDir := "/opt/display/projects"
	if err := mkdirAll(projectDir, 0755); err != nil {
		log.Printf("创建项目目录失败: %v", err)
	}

	agent := &AtlasAgent{
		cfg:        cfg,
		projectMgr: NewProjectManager(projectDir),
		vncConfig:  NewVNCConfig(5900),
	}

	// 初始化 WiFi 配置（从环境变量或默认）
	agent.wifiSSID = "Robot501-5G"
	agent.wifiPassword = "jldxjqrmgc501"

	// 创建 HTTP 服务
	agent.httpAgent = NewHTTPAgent(agent)

	return agent
}

// Start 启动 Agent
func (a *AtlasAgent) Start() error {
	log.Printf("初始化 Atlas Agent...")

	// 启动 VNC 服务
	if err := a.StartVNC(); err != nil {
		log.Printf("VNC 启动失败: %v", err)
	}

	// 启动 HTTP 服务（在新 goroutine 中）
	go func() {
		addr := a.getListenAddr()
		log.Printf("启动 HTTP 服务: %s", addr)
		if err := a.httpAgent.Start(addr); err != nil {
			log.Fatalf("HTTP 服务错误: %v", err)
		}
	}()

	// 等待服务就绪
	log.Println("Agent 已就绪")

	return nil
}

// Stop 停止 Agent
func (a *AtlasAgent) Stop() {
	log.Println("停止 Agent...")
	// TODO: 清理资源
}

// GetStatus 获取设备状态
func (a *AtlasAgent) GetStatus() DeviceStatus {
	return a.projectMgr.GetStatus()
}

// ListProjects 列出所有项目
func (a *AtlasAgent) ListProjects() []ProjectInfo {
	return a.projectMgr.ListProjects()
}

// SwitchProject 切换项目
func (a *AtlasAgent) SwitchProject(name string) error {
	return a.projectMgr.SwitchProject(name)
}

// StartProject 启动项目
func (a *AtlasAgent) StartProject(name string) error {
	return a.projectMgr.StartProject(name)
}

// StopProject 停止项目
func (a *AtlasAgent) StopProject(name string) error {
	return a.projectMgr.StopProject(name)
}

// DeployProject 部署项目
func (a *AtlasAgent) DeployProject(name, description, tarURL string) error {
	return a.projectMgr.DeployProject(name, description, tarURL)
}

// UploadFile 上传文件
func (a *AtlasAgent) UploadFile(reader interface{}, destPath, filename string) error {
	// 类型断言
	if r, ok := reader.(interface{ Read([]byte) (int, error) }); ok {
		return a.projectMgr.UploadFile(r, destPath, filename)
	}
	return nil
}

// HandleVNC 处理 VNC 连接
func (a *AtlasAgent) HandleVNC(w http.ResponseWriter, r *http.Request) {
	a.httpAgent.handleVNC(w, r)
}

// GetWiFiConfig 获取 WiFi 配置
func (a *AtlasAgent) GetWiFiConfig() *WiFiConfig {
	return &WiFiConfig{
		SSID:      a.wifiSSID,
		Password:  a.wifiPassword,
		Connected: false,
	}
}

// SetWiFiConfig 设置 WiFi 配置
func (a *AtlasAgent) SetWiFiConfig(ssid, password string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wifiSSID = ssid
	a.wifiPassword = password
	return a.saveConfigLocked()
}

// saveConfigLocked 保存配置（需持有锁）
func (a *AtlasAgent) saveConfigLocked() error {
	configPath := "/etc/atlas-agent/config.json"
	os.MkdirAll("/etc/atlas-agent", 0755)

	config := struct {
		DeviceName string `json:"device_name"`
		HTTPPort   int    `json:"http_port"`
		WiFi       struct {
			SSID      string `json:"ssid"`
			Password  string `json:"password"`
		} `json:"wifi"`
	}{
		DeviceName: a.cfg.DeviceName,
		HTTPPort:   a.cfg.HTTPPort,
	}
	config.WiFi.SSID = a.wifiSSID
	config.WiFi.Password = a.wifiPassword

	// 简化保存
	data := []byte(fmt.Sprintf(`{"device_name":"%s","http_port":%d,"wifi":{"ssid":"%s","password":"%s"}}`,
		a.cfg.DeviceName, a.cfg.HTTPPort, a.wifiSSID, a.wifiPassword))

	return os.WriteFile(configPath, data, 0644)
}

// getListenAddr 获取监听地址
func (a *AtlasAgent) getListenAddr() string {
	return fmt.Sprintf(":%d", a.cfg.HTTPPort)
}

// mkdirAll 递归创建目录
func mkdirAll(path string, perm uint32) error {
	return os.MkdirAll(path, os.FileMode(perm))
}
