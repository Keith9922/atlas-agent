#!/bin/bash
#
# Atlas Agent 一键安装脚本
# 在 Atlas 盒子上执行
#

set -e

AGENT_VERSION="1.0.0"
AGENT_DIR="/opt/atlas-agent"
DEVICE_NAME=${1:-"atlas-1"}

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

echo_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

echo_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

echo_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# 检查 root 权限
if [[ $EUID -ne 0 ]]; then
    echo_error "请使用 root 权限运行此脚本"
    exit 1
fi

echo_info "开始安装 Atlas Agent..."

# 1. 检查系统
echo_info "检查系统环境..."
if ! command -v go &> /dev/null; then
    echo_info "安装 Go..."
    apt-get update
    apt-get install -y golang-go
fi

if ! command -v nmcli &> /dev/null; then
    echo_info "安装 NetworkManager..."
    apt-get update
    apt-get install -y network-manager
fi

# 2. 创建目录
echo_info "创建目录..."
mkdir -p $AGENT_DIR
mkdir -p /opt/display/projects
mkdir -p /etc/atlas-agent

# 3. 编译或下载 Agent
echo_info "准备 Agent 程序..."

# 如果有预编译的二进制文件，下载它
# 否则从源码编译
if [[ -f "/tmp/agent" ]]; then
    cp /tmp/agent $AGENT_DIR/agent
else
    # 尝试查找本地源码
    if [[ -d "/tmp/atlas-agent" ]]; then
        echo_info "编译 Agent..."
        cd /tmp/atlas-agent
        go build -o $AGENT_DIR/agent main.go
    else
        echo_warn "未找到 Agent 程序源码，请先上传"
        echo_info "将等待上传..."
        while [ ! -f "$AGENT_DIR/agent" ]; do
            sleep 2
        done
    fi
fi

chmod +x $AGENT_DIR/agent

# 4. 配置 systemd
echo_info "配置 systemd 服务..."
sed -i "s/atlas-1/$DEVICE_NAME/g" /tmp/atlas-agent/systemd/atlas-agent.service 2>/dev/null || true
cp /tmp/atlas-agent/systemd/atlas-agent.service /etc/systemd/system/
systemctl daemon-reload

# 5. 创建默认配置
echo_info "创建配置文件..."
cat > /etc/atlas-agent/config.json << EOF
{
  "device_name": "$DEVICE_NAME",
  "http_port": 8080,
  "vnc_port": 5900,
  "wifi": {
    "ssid": "Robot501-5G",
    "password": "jldxjqrmgc501"
  },
  "projects_dir": "/opt/display/projects"
}
EOF

# 6. 配置 WiFi
echo_info "配置 WiFi..."
WIFI_SSID="Robot501-5G"
WIFI_PASS="jldxjqrmgc501"

nmcli dev wifi connect "$WIFI_SSID" password "$WIFI_PASS" || echo_warn "WiFi 连接失败，请手动配置"

# 7. 安装 VNC 服务器
echo_info "安装 TigerVNC..."
apt-get update
apt-get install -y tigervnc-standalone-server tigervnc-common

# 8. 安装 PM2 (Node.js 进程管理)
echo_info "安装 PM2..."
if ! command -v pm2 &> /dev/null; then
    curl -fsSL https://rpm.nodesource.com/setup_18.x | bash -
    apt-get install -y nodejs
    npm install -g pm2
fi

# 9. 启动服务
echo_info "启动 Agent..."
systemctl enable atlas-agent
systemctl start atlas-agent

# 10. 验证
sleep 2
if systemctl is-active --quiet atlas-agent; then
    echo_info "Agent 安装成功!"
    echo_info "设备名称: $DEVICE_NAME"
    echo_info "HTTP 端口: 8080"
    echo_info "访问地址: http://$DEVICE_NAME.local:8080"
    echo_info ""
    echo_info "常用命令:"
    echo_info "  systemctl status atlas-agent  # 查看状态"
    echo_info "  journalctl -u atlas-agent -f   # 查看日志"
    echo_info "  systemctl restart atlas-agent  # 重启"
else
    echo_error "Agent 启动失败，请检查日志"
    journalctl -u atlas-agent -n 20
    exit 1
fi
