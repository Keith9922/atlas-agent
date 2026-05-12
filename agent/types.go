package agent

// Config Agent 配置
type Config struct {
	DeviceName string
	HTTPPort   int
	ConfigFile string
}

// DeviceStatus 设备状态
type DeviceStatus struct {
	DeviceName     string  `json:"device_name"`
	Hostname       string  `json:"hostname"`
	IP             string  `json:"ip"`
	CPU            float64 `json:"cpu"`
	Memory         float64 `json:"memory"`
	Temperature    float64 `json:"temperature"`
	CurrentProject string  `json:"current_project"`
	Status         string  `json:"status"`
	Uptime         int64   `json:"uptime"`
	VNCPort        int     `json:"vnc_port"`
}

// ProjectInfo 项目信息
type ProjectInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Status      string `json:"status"`
}

// SwitchRequest 切换项目请求
type SwitchRequest struct {
	Project string `json:"project"`
}

// DeployRequest 部署项目请求
type DeployRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	TarURL      string `json:"tar_url"`
}

// APIResponse API 通用响应
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}
