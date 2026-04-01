package agent

// Config Agent 配置
type Config struct {
	DeviceName string // 设备名称，如 atlas-1
	HTTPPort   int    // HTTP 服务端口
	ConfigFile string // 配置文件路径
}

// DeviceStatus 设备状态
type DeviceStatus struct {
	DeviceName     string  `json:"device_name"`
	Hostname       string  `json:"hostname"`
	IP             string  `json:"ip"`
	CPU            float64 `json:"cpu"`
	Memory         float64 `json:"memory"`
	Temperature    float64 `json:"temperature"`    // 芯片温度
	CurrentProject string  `json:"current_project"` // 当前运行项目
	Status         string  `json:"status"`         // running/stopped/error
	Uptime         int64   `json:"uptime"`         // 运行时间（秒）
}

// ProjectInfo 项目信息
type ProjectInfo struct {
	Name        string `json:"name"`         // 项目名称
	Description string `json:"description"` // 项目描述
	Path        string `json:"path"`         // 部署路径
	Status      string `json:"status"`       // running/stopped/none
	PID         int    `json:"pid"`          // 进程 ID
}

// SwitchRequest 切换项目请求
type SwitchRequest struct {
	Project string `json:"project"` // 项目名称
}

// DeployRequest 部署项目请求
type DeployRequest struct {
	Name        string `json:"name"`        // 项目名称
	Description string `json:"description"` // 项目描述
	TarURL      string `json:"tar_url"`     // 压缩包下载地址
}

// APIResponse API 通用响应
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}
