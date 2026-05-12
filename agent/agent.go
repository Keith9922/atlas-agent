package agent

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	avahiServiceFile = "/etc/avahi/services/atlas-agent.service"
	novncPort        = 6080
)

type AtlasAgent struct {
	cfg          *Config
	httpAgent    *HTTPAgent
	projectMgr   *ProjectManager
	wifiSSID     string
	wifiPassword string
	mu           sync.RWMutex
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
	}
	agent.wifiSSID = "Robot501-5G"
	agent.wifiPassword = "jldxjqrmgc501"
	agent.httpAgent = NewHTTPAgent(agent)

	return agent
}

func (a *AtlasAgent) Start() error {
	log.Printf("初始化 Atlas Agent...")

	if err := a.publishMDNS(); err != nil {
		log.Printf("mDNS 广播失败 (忽略): %v", err)
	}

	// 启动时恢复上次运行的项目（"开机即用"）
	a.projectMgr.StartCurrentProject()

	go func() {
		addr := fmt.Sprintf(":%d", a.cfg.HTTPPort)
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
	s := a.projectMgr.GetStatus()
	s.VNCPort = novncPort
	return s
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

func (a *AtlasAgent) UploadAndExtractProject(name, description, filename string, reader io.Reader) error {
	return a.projectMgr.UploadAndExtract(name, description, filename, reader)
}

func (a *AtlasAgent) RestartProject(name string) error {
	return a.projectMgr.RestartProject(name)
}

func (a *AtlasAgent) DeleteProject(name string) error {
	return a.projectMgr.DeleteProject(name)
}

func (a *AtlasAgent) SetProjectDescription(name, desc string) error {
	return a.projectMgr.SetProjectDescription(name, desc)
}

func (a *AtlasAgent) ProjectLogs(name string, lines int) (string, error) {
	return a.projectMgr.ProjectLogs(name, lines)
}

// SystemReboot triggers a graceful reboot of the box.
// We sleep 2 seconds first so the HTTP response can flush.
func (a *AtlasAgent) SystemReboot() error {
	time.Sleep(2 * time.Second)
	log.Println("System reboot requested via API")
	return exec.Command("systemctl", "reboot").Run()
}

func (a *AtlasAgent) SystemShutdown() error {
	time.Sleep(2 * time.Second)
	log.Println("System shutdown requested via API")
	return exec.Command("systemctl", "poweroff").Run()
}

// SystemUnitLogs returns the last N journalctl lines of an atlas-* unit.
// Only atlas-* units are allowed to prevent arbitrary log reads.
func (a *AtlasAgent) SystemUnitLogs(unit string, lines int) (string, error) {
	if !strings.HasPrefix(unit, "atlas-") {
		return "", fmt.Errorf("只允许查看 atlas-* 单元")
	}
	cmd := exec.Command("journalctl", "-u", unit, "-n", fmt.Sprintf("%d", lines), "--no-pager", "--output=short-iso")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), nil
	}
	return string(out), nil
}

// ClipboardGet reads the X clipboard (CLIPBOARD selection) on DISPLAY :0.
// Requires xclip installed on the box.
func (a *AtlasAgent) ClipboardGet() (string, error) {
	auth := pickSddmCookie()
	if auth == "" {
		return "", fmt.Errorf("没有 SDDM cookie，X 未启动")
	}
	cmd := exec.Command("xclip", "-selection", "clipboard", "-o")
	cmd.Env = append(os.Environ(), "DISPLAY=:0", "XAUTHORITY="+auth)
	out, err := cmd.Output()
	if err != nil {
		// xclip 返回非零通常意味着剪贴板为空，不是错误
		return "", nil
	}
	return string(out), nil
}

// ClipboardSet writes text to the X clipboard on DISPLAY :0.
func (a *AtlasAgent) ClipboardSet(text string) error {
	auth := pickSddmCookie()
	if auth == "" {
		return fmt.Errorf("没有 SDDM cookie，X 未启动")
	}
	cmd := exec.Command("xclip", "-selection", "clipboard", "-i")
	cmd.Env = append(os.Environ(), "DISPLAY=:0", "XAUTHORITY="+auth)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	io.WriteString(stdin, text)
	stdin.Close()
	return cmd.Wait()
}

// pickSddmCookie returns the path of the first /var/run/sddm/{uuid} file.
func pickSddmCookie() string {
	entries, err := os.ReadDir("/var/run/sddm")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			return "/var/run/sddm/" + e.Name()
		}
	}
	return ""
}

func (a *AtlasAgent) UploadFile(reader interface{}, destPath, filename string) error {
	if r, ok := reader.(interface{ Read([]byte) (int, error) }); ok {
		return a.projectMgr.UploadFile(r, destPath, filename)
	}
	return fmt.Errorf("invalid reader")
}

// publishMDNS 写一个 avahi service 文件，由系统的 avahi-daemon 广播
// 服务类型: _atlas._tcp，端口 8080，附带设备名 TXT 记录
func (a *AtlasAgent) publishMDNS() error {
	if _, err := os.Stat("/etc/avahi"); os.IsNotExist(err) {
		return fmt.Errorf("avahi 未安装")
	}
	if err := os.MkdirAll("/etc/avahi/services", 0755); err != nil {
		return err
	}
	xml := fmt.Sprintf(`<?xml version="1.0" standalone='no'?>
<!DOCTYPE service-group SYSTEM "avahi-service.dtd">
<service-group>
  <name replace-wildcards="yes">Atlas Agent on %s</name>
  <service>
    <type>_atlas._tcp</type>
    <port>%d</port>
    <txt-record>device=%s</txt-record>
    <txt-record>vnc=%d</txt-record>
  </service>
</service-group>
`, a.cfg.DeviceName, a.cfg.HTTPPort, a.cfg.DeviceName, novncPort)
	if err := os.WriteFile(avahiServiceFile, []byte(xml), 0644); err != nil {
		return err
	}
	log.Printf("mDNS 服务文件已写入: %s", avahiServiceFile)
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
		for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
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
	a.mu.Unlock()

	configPath := "/etc/atlas-agent/config.json"
	os.MkdirAll("/etc/atlas-agent", 0755)
	data := []byte(fmt.Sprintf(`{"device_name":"%s","http_port":%d,"wifi":{"ssid":"%s","password":"%s"}}`,
		a.cfg.DeviceName, a.cfg.HTTPPort, ssid, password))
	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("保存配置失败: %v", err)
	}
	return a.connectWiFi(ssid, password)
}

func (a *AtlasAgent) connectWiFi(ssid, password string) error {
	log.Printf("正在连接 WiFi: %s", ssid)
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
	var networks []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		ssid := strings.TrimSpace(line)
		if ssid != "" && !seen[ssid] {
			networks = append(networks, ssid)
			seen[ssid] = true
		}
	}
	return networks, nil
}
