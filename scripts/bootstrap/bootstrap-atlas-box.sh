#!/usr/bin/env bash
#
# bootstrap-atlas-box.sh
#
# 一键把一台干净的 Atlas 200I DK 盒子配成"开机即用 + 远程可控"。
# 用法（root 跑）：
#   bash bootstrap-atlas-box.sh <device-name>
#   例: bash bootstrap-atlas-box.sh davinci-mini-3
#
# 期望同目录下有这些文件：
#   - atlas-agent              （Linux/arm64 二进制）
#   - atlas-agent.service.tmpl （含 __DEVICE_NAME__ 占位符）
#   - atlas-vnc.service
#   - atlas-novnc.service
#   - atlas-display@.service
#   - atlas-noidle.service
#   - 10-atlas-autologin.conf
#
# 改造内容：
#   1. apt-get install x11vnc novnc websockify unzip
#   2. SDDM autologin = root + xfce  → 开机不用输密码
#   3. atlas-noidle.service → 永不熄屏、杀屏保
#   4. 5 个 systemd 服务 enable + start
#

set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "ERROR: 必须用 root 运行（sudo bash $0 ...）" >&2
  exit 1
fi

DEVICE_NAME="${1:-}"
if [[ -z "$DEVICE_NAME" ]]; then
  echo "用法: $0 <device-name>" >&2
  echo "例:   $0 davinci-mini-2" >&2
  exit 1
fi

if ! [[ "$DEVICE_NAME" =~ ^[a-zA-Z0-9_-]+$ ]]; then
  echo "ERROR: device-name 仅允许 a-zA-Z0-9_-" >&2
  exit 1
fi

SRC_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SRC_DIR"

REQUIRED=(atlas-agent atlas-agent.service.tmpl atlas-vnc.service atlas-novnc.service 'atlas-display@.service' atlas-noidle.service atlas-noidle.timer 10-atlas-autologin.conf)
for f in "${REQUIRED[@]}"; do
  if [[ ! -f "$f" ]]; then
    echo "ERROR: 缺少文件 $SRC_DIR/$f" >&2
    exit 1
  fi
done

echo "==> 1/6 安装系统依赖（x11vnc / novnc / websockify / unzip）..."
export DEBIAN_FRONTEND=noninteractive
apt-get update >/dev/null
apt-get install -y --no-install-recommends x11vnc novnc websockify unzip >/dev/null

echo "==> 2/6 安装 atlas-agent 二进制 + 配置目录..."
mkdir -p /opt/atlas-agent /opt/display/projects /etc/atlas-agent
install -m 0755 atlas-agent /opt/atlas-agent/agent

cat > /etc/atlas-agent/config.json <<CFG
{
  "device_name": "$DEVICE_NAME",
  "http_port": 8080,
  "vnc_port": 6080,
  "projects_dir": "/opt/display/projects"
}
CFG

echo "==> 3/6 安装 systemd unit 文件..."
# atlas-agent.service 需要替换占位符
sed "s/__DEVICE_NAME__/$DEVICE_NAME/g" atlas-agent.service.tmpl > /etc/systemd/system/atlas-agent.service
chmod 0644 /etc/systemd/system/atlas-agent.service

install -m 0644 atlas-vnc.service               /etc/systemd/system/atlas-vnc.service
install -m 0644 atlas-novnc.service             /etc/systemd/system/atlas-novnc.service
install -m 0644 'atlas-display@.service'        '/etc/systemd/system/atlas-display@.service'
install -m 0644 atlas-noidle.service            /etc/systemd/system/atlas-noidle.service
install -m 0644 atlas-noidle.timer              /etc/systemd/system/atlas-noidle.timer

echo "==> 4/6 配置 SDDM autologin..."
install -d -m 0755 /etc/sddm.conf.d
install -m 0644 10-atlas-autologin.conf /etc/sddm.conf.d/10-atlas-autologin.conf

echo "==> 5/6 启用并启动所有服务..."
systemctl daemon-reload
systemctl enable atlas-agent atlas-vnc atlas-novnc atlas-noidle atlas-noidle.timer
systemctl restart atlas-vnc
sleep 2
systemctl restart atlas-novnc
sleep 1
systemctl restart atlas-noidle
sleep 1
systemctl restart atlas-agent
sleep 2

echo "==> 6/6 立即对当前桌面应用 noidle（不必等下次开机）..."
AUTH=$(ls -1 /var/run/sddm/* 2>/dev/null | head -1 || true)
if [[ -n "$AUTH" ]]; then
  DISPLAY=:0 XAUTHORITY="$AUTH" xset s off || true
  DISPLAY=:0 XAUTHORITY="$AUTH" xset -dpms || true
  DISPLAY=:0 XAUTHORITY="$AUTH" xset s noblank || true
  pkill -x xfce4-screensaver 2>/dev/null || true
  pkill -x xfce4-power-manager 2>/dev/null || true
fi

echo
echo "================================================================"
echo "  部署完成: $DEVICE_NAME"
echo "----------------------------------------------------------------"
for s in atlas-agent atlas-vnc atlas-novnc atlas-noidle; do
  printf '  %-15s %s\n' "$s" "$(systemctl is-active "$s")"
done
echo "  HTTP API     http://$(hostname -I | awk '{print $NF}'):8080/api/status"
echo "  noVNC       http://$(hostname -I | awk '{print $NF}'):6080/vnc.html"
echo "================================================================"
echo "  下次开机会自动: SDDM autologin → xfce → atlas-* 服务 → 恢复当前项目"
