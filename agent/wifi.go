package agent

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func saveWiFiConfig(deviceName string, httpPort int, ssid, password string) error {
	configPath := "/etc/atlas-agent/config.json"
	os.MkdirAll("/etc/atlas-agent", 0755)

	config := fmt.Sprintf(`{
  "device_name": "%s",
  "http_port": %d,
  "wifi": {
    "ssid": "%s",
    "password": "%s"
  }
}`,
		deviceName,
		httpPort,
		ssid,
		password,
	)

	return os.WriteFile(configPath, []byte(config), 0644)
}

func isWiFiConnected() bool {
	cmd := exec.Command("nmcli", "-t", "-f", "ACTIVE,SSID", "dev", "wifi")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		parts := strings.Split(line, ":")
		if len(parts) >= 2 && parts[0] == "yes" {
			return true
		}
	}
	return false
}
