package agent

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"strings"
	"sync"
)

type AtlasAgent struct {
	cfg          *Config
	httpAgent    *HTTPAgent
	projectMgr   *ProjectManager
	vncConfig    *VNCConfig
	wifiSSID     string
	wifiPassword string
	mu           sync.RWMutex
}

type VNCConfig struct {
	ServerAddr string
}

type WiFiConfig struct {
	SSID      string `json:"ssid"`
	Password  string `json:"password"`
	Connected bool   `json:"connected"`
}

func New(cfg *Config) *AtlasAgent {
	InitConfig(cfg)

	projectDir := "/opt/display/projects"
	os.MkdirAll(projectDir, 0755)

	agent := &AtlasAgent{
		cfg:        cfg,
		projectMgr: NewProjectManager(projectDir),
		vncConfig:  NewVNCConfig(5900),
	}

	agent.wifiSSID = "Robot501-5G"
	agent.wifiPassword = "jldxjqrmgc501"
	agent.httpAgent = NewHTTPAgent(agent)

	return agent
}

func (a *AtlasAgent) Start() error {
	log.Printf("初始化 Atlas Agent...")

	if err := a.StartVNC(); err != nil {
		log.Printf("VNC 启动失败: %v", err)
	}

	go func() {
		addr := a.getListenAddr()
		log.Printf("启动 HTTP 服务: %s", addr)
		if err := a.httpAgent.Start(addr); err != nil {
			log.Fatalf("HTTP 服务错误: %v", err)
		}
	}()

	log.Println("Agent 已就绪")
	return nil
}

func (a *AtlasAgent) Stop() {
	log.Println("停止 Agent...")
}

func (a *AtlasAgent) GetStatus() DeviceStatus {
	return a.projectMgr.GetStatus()
}

func (a *AtlasAgent) ListProjects() []ProjectInfo {
	return a.projectMgr.ListProjects()
}

func (a *AtlasAgent) SwitchProject(name string) error {
	return a.projectMgr.SwitchProject(name)
}

func (a *AtlasAgent) StartProject(name string) error {
	return a.projectMgr.StartProject(name)
}

func (a *AtlasAgent) StopProject(name string) error {
	return a.projectMgr.StopProject(name)
}

func (a *AtlasAgent) DeployProject(name, description, tarURL string) error {
	return a.projectMgr.DeployProject(name, description, tarURL)
}

func (a *AtlasAgent) UploadFile(reader interface{}, destPath, filename string) error {
	if r, ok := reader.(interface{ Read([]byte) (int, error) }); ok {
		return a.projectMgr.UploadFile(r, destPath, filename)
	}
	return nil
}

func (a *AtlasAgent) HandleVNC(w http.ResponseWriter, r *http.Request) {
	log.Printf("VNC 连接请求 from %s", r.RemoteAddr)

	if !a.isVNCRunning() {
		http.Error(w, "VNC 服务未运行", http.StatusServiceUnavailable)
		return
	}

	proxy := httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = "ws"
			req.URL.Host = a.vncConfig.ServerAddr
			req.URL.Path = "/"
		},
	}

	proxy.ServeHTTP(w, r)
}

func (a *AtlasAgent) isVNCRunning() bool {
	return true
}

func (a *AtlasAgent) StartVNC() error {
	log.Printf("VNC 服务管理已初始化")
	return nil
}

func (a *AtlasAgent) GetWiFiConfig() *WiFiConfig {
	config := &WiFiConfig{
		SSID:      a.wifiSSID,
		Password:  a.wifiPassword,
		Connected: false,
	}

	cmd := exec.Command("nmcli", "-t", "-f", "ACTIVE,SSID", "dev", "wifi")
	output, err := cmd.Output()
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(output)), "\n")
		for _, line := range lines {
			parts := strings.Split(line, ":")
			if len(parts) >= 2 && parts[0] == "yes" {
				config.Connected = true
				break
			}
		}
	}

	return config
}

func (a *AtlasAgent) SetWiFiConfig(ssid, password string) error {
	if ssid == "" {
		return fmt.Errorf("SSID 不能为空")
	}

	a.mu.Lock()
	a.wifiSSID = ssid
	a.wifiPassword = password

	configPath := "/etc/atlas-agent/config.json"
	os.MkdirAll("/etc/atlas-agent", 0755)

	data := []byte(fmt.Sprintf(`{"device_name":"%s","http_port":%d,"wifi":{"ssid":"%s","password":"%s"}}`,
		a.cfg.DeviceName, a.cfg.HTTPPort, a.wifiSSID, a.wifiPassword))

	err := os.WriteFile(configPath, data, 0644)
	a.mu.Unlock()

	if err != nil {
		return fmt.Errorf("保存配置失败: %v", err)
	}

	return a.connectWiFi(ssid, password)
}

func (a *AtlasAgent) connectWiFi(ssid, password string) error {
	log.Printf("正在连接 WiFi: %s", ssid)

	exec.Command("nmcli", "dev", "wifi", "disconnect").Run()

	cmd := exec.Command("nmcli", "dev", "wifi", "connect", ssid, "password", password)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("连接 WiFi 失败: %v, 输出: %s", err, string(output))
	}

	log.Printf("WiFi 连接成功: %s", ssid)
	return nil
}

func (a *AtlasAgent) ScanWiFi() ([]string, error) {
	cmd := exec.Command("nmcli", "-t", "-f", "SSID", "dev", "wifi", "list")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("扫描 WiFi 失败: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var networks []string
	seen := make(map[string]bool)

	for _, line := range lines {
		ssid := strings.TrimSpace(line)
		if ssid != "" && !seen[ssid] {
			networks = append(networks, ssid)
			seen[ssid] = true
		}
	}

	return networks, nil
}

func (a *AtlasAgent) getListenAddr() string {
	return fmt.Sprintf(":%d", a.cfg.HTTPPort)
}

func NewVNCConfig(port int) *VNCConfig {
	return &VNCConfig{
		ServerAddr: fmt.Sprintf("localhost:%d", port),
	}
}
