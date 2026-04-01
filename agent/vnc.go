package agent

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// VNCConfig VNC 配置
type VNCConfig struct {
	ServerAddr string // VNC 服务器地址，如 localhost:5900
}

// NewVNCConfig 创建 VNC 配置
func NewVNCConfig(port int) *VNCConfig {
	return &VNCConfig{
		ServerAddr: fmt.Sprintf("localhost:%d", port),
	}
}

// HandleVNC 处理 VNC WebSocket 连接
// 将连接代理到本地 VNC 服务器
func (a *AtlasAgent) HandleVNC(w http.ResponseWriter, r *http.Request) {
	log.Printf("VNC 连接请求 from %s", r.RemoteAddr)

	// 检查 VNC 服务器是否运行
	if !a.isVNCRunning() {
		http.Error(w, "VNC 服务未运行", http.StatusServiceUnavailable)
		return
	}

	// 创建反向代理
	proxy := httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = "ws"
			req.URL.Host = a.vncConfig.ServerAddr
			req.URL.Path = "/"
		},
	}

	proxy.ServeHTTP(w, r)
}

// isVNCRunning 检查 VNC 是否运行
func (a *AtlasAgent) isVNCRunning() bool {
	// TODO: 检查 VNC 进程是否运行
	return true
}

// StartVNC 启动 VNC 服务
func (a *AtlasAgent) StartVNC() error {
	// 启动 TigerVNC 服务器
	// vncserver :0 -geometry 1920x1080 -localhost no

	log.Printf("启动 VNC 服务...")
	// 这里由 systemd 或脚本启动，Agent 只负责管理
	return nil
}

// SetupVNCWeb 配置 noVNC Web 界面
func (a *AtlasAgent) SetupVNCWeb() error {
	// noVNC 静态文件通常位于 /usr/share/novnc
	// 通过 HTTP 服务直接提供访问
	log.Printf("VNC Web 界面可用: /vnc/")
	return nil
}

// ConnectToVNC 连接到 VNC 服务器进行调试
func (a *AtlasAgent) ConnectToVNC() error {
	addr := a.vncConfig.ServerAddr
	log.Printf("VNC 服务器地址: %s", addr)
	return nil
}

// noVNCProxy returns a handler that proxies WebSocket connections to noVNC
func noVNCProxy(vncAddr string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			// 普通 HTTP 请求，返回 noVNC 页面
			handleNoVNCPage(w, r)
			return
		}

		// WebSocket 升级，代理到 VNC
		proxy := httputil.ReverseProxy{
			Director: func(req *http.Request) {
				req.URL.Scheme = "ws"
				req.URL.Host = vncAddr
			},
		}
		proxy.ServeHTTP(w, r)
	})
}

// handleNoVNCPage 返回 noVNC 页面
func handleNoVNCPage(w http.ResponseWriter, r *http.Request) {
	html := `<!DOCTYPE html>
<html>
<head>
    <title>Atlas VNC</title>
    <script src="/vnc/core/rfb.js"></script>
</head>
<body>
    <div id="screen"></div>
    <script>
        const rfb = new RFB(document.getElementById('screen'), 'ws://' + window.location.host + '/vnc');
    </script>
</body>
</html>`
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// getVNCURL 获取 VNC 连接 URL
func getVNCURL(host string, port int) string {
	return fmt.Sprintf("ws://%s:%d/vnc", host, port)
}

// parseVNCDestination 解析 VNC 连接目标
// 格式: [host]:[port] 或 host:port
func parseVNCDestination(dest string) (host string, port int, err error) {
	parts := strings.Split(dest, ":")
	if len(parts) == 2 {
		host = parts[0]
		fmt.Sscanf(parts[1], "%d", &port)
	} else {
		host = dest
		port = 5900
	}
	return
}
