# Atlas Agent

部署在 Atlas 200I DK 盒子上的守护程序，实现远程可控。

## 功能特性

- HTTP API 服务，接收控制指令
- 项目上传、部署、启停管理
- VNC 远程桌面服务（noVNC 兼容）
- mDNS 自动发现（atlas-X.local）
- Systemd 开机自启

## 系统要求

- Ubuntu 22.04 ARM64 (aarch64)
- Node.js 18+ (用于运行 PM2 和 noVNC)
- Go 1.21+ (编译 Agent)

## 快速部署

### 方式一：远程部署（推荐）

```bash
ssh atlas@atlas-1.local
curl -fsSL https://your-server/atlas-agent/install.sh | bash
```

### 方式二：手动部署

```bash
# 克隆项目
git clone https://github.com/your-org/atlas-agent.git
cd atlas-agent

# 编译
go build -o agent main.go

# 配置 WiFi（按提示输入）
./scripts/config-wifi.sh

# 安装 systemd 服务
sudo cp systemd/atlas-agent.service /etc/systemd/system/
sudo systemctl enable atlas-agent
sudo systemctl start atlas-agent

# 查看状态
sudo systemctl status atlas-agent
```

## API 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/status | 获取设备状态 |
| GET | /api/projects | 获取项目列表 |
| POST | /api/projects/deploy | 上传并部署项目 |
| POST | /api/switch | 切换项目 |
| POST | /api/projects/:name/start | 启动项目 |
| POST | /api/projects/:name/stop | 停止项目 |
| GET | /vnc | VNC WebSocket 代理 |

## 配置

配置文件位于 `/etc/atlas-agent/config.json`:

```json
{
  "device_name": "atlas-1",
  "http_port": 8080,
  "vnc_port": 5900,
  "wifi": {
    "ssid": "Robot501-5G",
    "password": "jldxjqrmgc501"
  },
  "projects_dir": "/opt/display/projects"
}
```

## 开发

```bash
# 编译
go build -o agent main.go

# 运行
./agent --name atlas-1 --port 8080

# 运行测试
go test ./...
```

## 项目结构

```
atlas-agent/
├── main.go                 # 程序入口
├── agent/
│   ├── http.go            # HTTP API 服务
│   ├── project.go         # 项目管理
│   ├── vnc.go             # VNC 集成
│   ├── wifi.go            # WiFi 配置
│   └── types.go           # 数据结构
├── configs/
│   └── projects.json      # 项目配置示例
├── scripts/
│   ├── install.sh         # 安装脚本
│   └── config-wifi.sh    # WiFi 配置脚本
└── systemd/
    └── atlas-agent.service  # systemd 服务
```

## License

MIT
