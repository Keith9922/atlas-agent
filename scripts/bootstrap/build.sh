#!/usr/bin/env bash
#
# 在开发机（已装 Go 1.21+）上跑：
#   bash scripts/bootstrap/build.sh
# 输出: /tmp/atlas-bootstrap.tar.gz
#
# 然后把 tar.gz scp 到任意新 Atlas 盒子，sudo 解压跑 bootstrap-atlas-box.sh 即可。
#

set -e
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

echo "==> Cross-compiling atlas-agent for linux/arm64..."
cd "$REPO_ROOT"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$SCRIPT_DIR/atlas-agent" .

echo "==> Packaging atlas-bootstrap.tar.gz..."
WORK=$(mktemp -d)
mkdir -p "$WORK/atlas-bootstrap"
cp "$SCRIPT_DIR"/bootstrap-atlas-box.sh \
   "$SCRIPT_DIR"/atlas-agent \
   "$SCRIPT_DIR"/atlas-agent.service.tmpl \
   "$SCRIPT_DIR"/atlas-vnc.service \
   "$SCRIPT_DIR"/atlas-novnc.service \
   "$SCRIPT_DIR"/atlas-display@.service \
   "$SCRIPT_DIR"/atlas-noidle.service \
   "$SCRIPT_DIR"/atlas-noidle.timer \
   "$SCRIPT_DIR"/10-atlas-autologin.conf \
   "$WORK/atlas-bootstrap/"
chmod +x "$WORK/atlas-bootstrap/bootstrap-atlas-box.sh" "$WORK/atlas-bootstrap/atlas-agent"

tar -C "$WORK" -czf /tmp/atlas-bootstrap.tar.gz atlas-bootstrap/
rm -rf "$WORK"
# 也清掉中间产物
rm -f "$SCRIPT_DIR/atlas-agent"

echo "==> Done: /tmp/atlas-bootstrap.tar.gz ($(du -h /tmp/atlas-bootstrap.tar.gz | awk '{print $1}'))"
echo
echo "用法 (新盒子)："
echo "  scp /tmp/atlas-bootstrap.tar.gz root@<box-ip>:/tmp/"
echo "  ssh root@<box-ip>"
echo "  cd /tmp && tar xzf atlas-bootstrap.tar.gz && cd atlas-bootstrap"
echo "  sudo bash bootstrap-atlas-box.sh davinci-mini-N"
