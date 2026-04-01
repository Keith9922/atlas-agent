package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/mux"
)

// HTTPAgent HTTP 服务，处理控制指令
type HTTPAgent struct {
	agent *AtlasAgent
	mux   *mux.Router
}

// NewHTTPAgent 创建 HTTP 服务
func NewHTTPAgent(agent *AtlasAgent) *HTTPAgent {
	ha := &HTTPAgent{
		agent: agent,
		mux:   mux.NewRouter(),
	}
	ha.setupRoutes()
	return ha
}

// setupRoutes 注册路由
func (h *HTTPAgent) setupRoutes() {
	// 状态和项目
	h.mux.HandleFunc("/api/status", h.handleStatus).Methods("GET")
	h.mux.HandleFunc("/api/projects", h.handleProjects).Methods("GET")
	h.mux.HandleFunc("/api/projects/deploy", h.handleDeploy).Methods("POST")
	h.mux.HandleFunc("/api/switch", h.handleSwitch).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/start", h.handleProjectStart).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/stop", h.handleProjectStop).Methods("POST")

	// VNC WebSocket 升级
	h.mux.HandleFunc("/vnc", h.handleVNC)

	// 文件操作
	h.mux.HandleFunc("/api/files/upload", h.handleFileUpload).Methods("POST")

	// WiFi 配置
	h.mux.HandleFunc("/api/wifi", h.handleWiFi).Methods("GET", "POST")

	// 健康检查
	h.mux.HandleFunc("/health", h.handleHealth).Methods("GET")

	// 静态文件（noVNC）
	h.mux.PathPrefix("/vnc/").Handler(http.StripPrefix("/vnc/", http.FileServer(http.Dir("/usr/share/novnc"))))
}

// handleStatus 获取设备状态
func (h *HTTPAgent) handleStatus(w http.ResponseWriter, r *http.Request) {
	status := h.agent.GetStatus()
	h.jsonResponse(w, true, "", status)
}

// handleProjects 获取项目列表
func (h *HTTPAgent) handleProjects(w http.ResponseWriter, r *http.Request) {
	projects := h.agent.ListProjects()
	h.jsonResponse(w, true, "", projects)
}

// handleSwitch 切换项目
func (h *HTTPAgent) handleSwitch(w http.ResponseWriter, r *http.Request) {
	var req SwitchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}

	if req.Project == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}

	err := h.agent.SwitchProject(req.Project)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	h.jsonResponse(w, true, fmt.Sprintf("已切换到项目: %s", req.Project), nil)
}

// handleDeploy 部署项目
func (h *HTTPAgent) handleDeploy(w http.ResponseWriter, r *http.Request) {
	var req DeployRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}

	if req.Name == "" || req.TarURL == "" {
		h.jsonResponse(w, false, "项目名称和 tar_url 不能为空", nil)
		return
	}

	err := h.agent.DeployProject(req.Name, req.Description, req.TarURL)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 部署成功", req.Name), nil)
}

// handleProjectStart 启动项目
func (h *HTTPAgent) handleProjectStart(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	if name == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}

	err := h.agent.StartProject(name)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 已启动", name), nil)
}

// handleProjectStop 停止项目
func (h *HTTPAgent) handleProjectStop(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	if name == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}

	err := h.agent.StopProject(name)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 已停止", name), nil)
}

// handleVNC VNC WebSocket 代理
func (h *HTTPAgent) handleVNC(w http.ResponseWriter, r *http.Request) {
	h.agent.HandleVNC(w, r)
}

// handleFileUpload 文件上传
func (h *HTTPAgent) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(100 << 20); err != nil { // 100MB limit
		h.jsonResponse(w, false, "文件过大", nil)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		h.jsonResponse(w, false, "未找到上传文件", nil)
		return
	}
	defer file.Close()

	destPath := r.FormValue("path")
	if destPath == "" {
		destPath = "/opt/display/projects/"
	}

	err = h.agent.UploadFile(file, destPath, header.Filename)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	h.jsonResponse(w, true, fmt.Sprintf("文件 %s 上传成功", header.Filename), nil)
}

// handleWiFi WiFi 配置
func (h *HTTPAgent) handleWiFi(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		wifi := h.agent.GetWiFiConfig()
		h.jsonResponse(w, true, "", wifi)
		return
	}

	var req struct {
		SSID      string `json:"ssid"`
		Password  string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}

	err := h.agent.SetWiFiConfig(req.SSID, req.Password)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	h.jsonResponse(w, true, "WiFi 配置已更新", nil)
}

// handleHealth 健康检查
func (h *HTTPAgent) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("OK"))
}

// jsonResponse 返回 JSON 响应
func (h *HTTPAgent) jsonResponse(w http.ResponseWriter, success bool, message string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	resp := APIResponse{
		Success: success,
		Message: message,
		Data:    data,
	}
	json.NewEncoder(w).Encode(resp)
}

// Start 启动 HTTP 服务
func (h *HTTPAgent) Start(addr string) error {
	log.Printf("HTTP 服务监听: %s", addr)
	return http.ListenAndServe(addr, h.mux)
}

// GetRouter 获取路由实例（用于测试）
func (h *HTTPAgent) GetRouter() *mux.Router {
	return h.mux
}

// normalizePath 标准化路径，防止路径遍历攻击
func normalizePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.ReplaceAll(path, "..", "")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}
