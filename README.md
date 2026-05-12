# Atlas Agent

部署在 **Atlas 200I DK** 盒子上的 Go 守护进程。和 [atlas-control](https://github.com/Keith9922/atlas-control) 配合，让一整组盒子可以从主控浏览器集中调度。

## 功能

- HTTP API：状态查询、项目部署/启停/切换、系统重启/关机、日志查询、剪贴板读写
- mDNS 广播 `_atlas._tcp` 服务：主控端零配置发现
- 项目用 systemd template unit (`atlas-display@<name>.service`) 管理
- 开机自动恢复上次运行的项目（`/etc/atlas-agent/current` 标记）
- 永不熄屏 / 永不锁屏（atlas-noidle.timer + 屏保 autostart 禁用）
- SDDM 自动登录 → xfce / lxqt 桌面
- VNC 桌面共享（x11vnc 共享 `:0` HDMI 输出）

## 一键部署到一台新盒子

最快速度：用预制的 bootstrap 包：

```bash
# 在开发机上（已装 Go 1.21+）
cd atlas-agent
bash scripts/bootstrap/build.sh
# → 生成 /tmp/atlas-bootstrap.tar.gz (~2.6MB)

# 推到目标盒子（默认有 root，密码自定 Mind@123 / JLU501 等）
scp /tmp/atlas-bootstrap.tar.gz root@<box-ip>:/tmp/
ssh root@<box-ip>
cd /tmp && tar xzf atlas-bootstrap.tar.gz && cd atlas-bootstrap
sudo bash bootstrap-atlas-box.sh davinci-mini-N   # N 是你给这台的编号
```

脚本会自动：
1. 装系统依赖：`x11vnc / novnc / websockify / unzip / xclip`
2. 装二进制到 `/opt/atlas-agent/agent` + 配置到 `/etc/atlas-agent/`
3. 装 5 个 systemd unit（atlas-agent / atlas-vnc / atlas-novnc / atlas-noidle / atlas-display@）
4. 配置 SDDM 自动登录（默认 HwHiAiUser + LXQt）
5. 立即启动所有服务 + 当前 X session 立即应用 noidle

部署完成后从局域网内的 [atlas-control](https://github.com/Keith9922/atlas-control) **mDNS 自动发现**这台盒子，无需在主控上手动添加。

## API

| Method | Path | 说明 |
|---|---|---|
| GET  | /health | 健康检查 |
| GET  | /api/status | 设备状态（CPU/内存/温度/当前项目/uptime/VNC 端口）|
| GET  | /api/projects | 项目列表 |
| POST | /api/switch | 切换当前项目（body: `{project}`）|
| POST | /api/projects/upload | multipart 上传 .tar.gz / .tgz / .zip 项目包 |
| POST | /api/projects/deploy | 通过 URL 部署项目（body: `{name, description, tar_url}`）|
| POST | /api/projects/{name}/start \| stop \| restart | 项目控制 |
| DELETE | /api/projects/{name} | 删除项目 |
| PATCH  | /api/projects/{name} | 修改描述（body: `{description}`）|
| GET  | /api/projects/{name}/logs?lines=N | 项目 journalctl 日志 |
| POST | /api/system/reboot \| shutdown | 系统操作 |
| GET  | /api/system/logs?unit=&lines= | atlas-* unit 日志 |
| GET / POST | /api/clipboard | 读 / 写设备 X 剪贴板 |
| POST | /api/files/upload | 上传任意文件 |
| GET / POST | /api/wifi | WiFi 配置 |

## 项目包约定

部署到 `/opt/display/projects/<name>/`，每个项目目录里需要：

- `start.sh` (chmod +x) — 项目启动脚本
- `.description` (可选) — 项目描述

`start.sh` 示例：

```bash
#!/bin/bash
exec /usr/bin/my-binary --fullscreen
```

agent 通过 `atlas-display@<name>.service` 模板把它跑起来，环境变量已自动注入 `DISPLAY=:0` + `XAUTHORITY=<SDDM cookie>`。

## 目录结构

```
atlas-agent/
├── main.go                       # 入口
├── agent/
│   ├── agent.go                  # 主对象 + 系统/剪贴板操作
│   ├── http.go                   # HTTP 路由
│   ├── project.go                # 项目生命周期（systemd 模板封装）
│   └── types.go                  # API DTO
├── configs/projects.json         # 项目元信息示例
├── scripts/
│   └── bootstrap/                # ★ 一键部署 kit
│       ├── build.sh              # 打包脚本（在开发机跑）
│       ├── bootstrap-atlas-box.sh # 目标盒子上跑
│       ├── atlas-agent.service.tmpl
│       ├── atlas-vnc.service
│       ├── atlas-novnc.service
│       ├── atlas-display@.service
│       ├── atlas-noidle.service
│       ├── atlas-noidle.timer
│       └── 10-atlas-autologin.conf
└── systemd/                      # 旧版本（保留参考）
    └── atlas-agent.service
```

## systemd 拓扑

```
multi-user.target
├── atlas-agent.service      → HTTP API + mDNS 广播 + 项目恢复
├── atlas-vnc.service        → x11vnc 共享 :0 桌面 (localhost:5900)
├── atlas-novnc.service      → websockify (0.0.0.0:6080) 把 5900 转 WebSocket
├── atlas-noidle.timer       → 每 60s 杀屏保 / 关熄屏 / 禁用 XDG autostart
└── atlas-display@<name>     → 项目实例化 unit，DISPLAY=:0 跑 start.sh
```

## 开发

```bash
# 本地编译
go build ./...

# 交叉编译给 Atlas 盒子（aarch64）
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o atlas-agent .

# 完整重新部署到所有 4 台盒子（重建二进制 + 推送 + 重启 service）
# 见 atlas-control 仓库的 scripts/deploy-agent.sh（如有）
```

## 系统要求

- Ubuntu 22.04 ARM64 (aarch64) — Atlas 200I DK 出厂镜像
- systemd
- avahi-daemon
- SDDM（启动管理器）
- xfce 或 lxqt 桌面任一
- 必装包：`x11vnc novnc websockify unzip xclip`

如果是 fresh box，bootstrap 脚本会自动装这些。

## License

MIT
