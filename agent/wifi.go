package agent

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// WiFiConfig WiFi 配置
type WiFiConfig struct {
	SSID      string `json:"ssid"`
	Password  string `json:"password"`
	Connected bool   `json:"connected"`
}

// GetWiFiConfig 获取当前 WiFi 配置
func (a *AtlasAgent) GetWiFiConfig() *WiFiConfig {
	config := &WiFiConfig{
		SSID: a.wifiSSID,
		Password: a.wifiPassword,
		Connected: false,
	}

	// 检查是否已连接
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

// SetWiFiConfig 设置 WiFi 配置
func (a *AtlasAgent) SetWiFiConfig(ssid, password string) error {
	if ssid == "" {
		return fmt.Errorf("SSID 不能为空")
	}

	a.wifiSSID = ssid
	a.wifiPassword = password

	// 保存到配置文件
	if err := a.saveConfig(); err != nil {
		return fmt.Errorf("保存配置失败: %v", err)
	}

	// 尝试连接 WiFi
	return a.connectWiFi(ssid, password)
}

// connectWiFi 连接到 WiFi
func (a *AtlasAgent) connectWiFi(ssid, password string) error {
	log.Printf("正在连接 WiFi: %s", ssid)

	// 先断开所有 WiFi 连接
	exec.Command("nmcli", "dev", "wifi", "disconnect").Run()

	// 连接到指定 WiFi
	cmd := exec.Command("nmcli", "dev", "wifi", "connect", ssid, "password", password)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("连接 WiFi 失败: %v, 输出: %s", err, string(output))
	}

	log.Printf("WiFi 连接成功: %s", ssid)
	return nil
}

// scanWiFi 扫描可用 WiFi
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

// saveConfig 保存配置到文件
func (a *AtlasAgent) saveConfig() error {
	configPath := "/etc/atlas-agent/config.json"
	if a.cfg.ConfigFile != "" {
		configPath = a.cfg.ConfigFile
	}

	// 确保目录存在
	os.MkdirAll("/etc/atlas-agent", 0755)

	config := fmt.Sprintf(`{
  "device_name": "%s",
  "http_port": %d,
  "wifi": {
    "ssid": "%s",
    "password": "%s"
  }
}`,
		a.cfg.DeviceName,
		a.cfg.HTTPPort,
		a.wifiSSID,
		a.wifiPassword,
	)

	return os.WriteFile(configPath, []byte(config), 0644)
}
