package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/gorilla/mux"
)

type HTTPAgent struct {
	agent *AtlasAgent
	mux   *mux.Router
}

func NewHTTPAgent(agent *AtlasAgent) *HTTPAgent {
	ha := &HTTPAgent{agent: agent, mux: mux.NewRouter()}
	ha.setupRoutes()
	return ha
}

func (h *HTTPAgent) setupRoutes() {
	h.mux.HandleFunc("/health", h.handleHealth).Methods("GET")
	h.mux.HandleFunc("/api/status", h.handleStatus).Methods("GET")
	h.mux.HandleFunc("/api/projects", h.handleProjects).Methods("GET")
	h.mux.HandleFunc("/api/projects/deploy", h.handleDeploy).Methods("POST")
	h.mux.HandleFunc("/api/projects/upload", h.handleProjectUpload).Methods("POST")
	h.mux.HandleFunc("/api/switch", h.handleSwitch).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/start", h.handleProjectStart).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/stop", h.handleProjectStop).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/restart", h.handleProjectRestart).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}", h.handleProjectDelete).Methods("DELETE")
	h.mux.HandleFunc("/api/projects/{name}", h.handleProjectPatch).Methods("PATCH")
	h.mux.HandleFunc("/api/projects/{name}/logs", h.handleProjectLogs).Methods("GET")
	h.mux.HandleFunc("/api/files/upload", h.handleFileUpload).Methods("POST")
	h.mux.HandleFunc("/api/wifi", h.handleWiFi).Methods("GET", "POST")
	h.mux.HandleFunc("/api/system/reboot", h.handleSystemReboot).Methods("POST")
	h.mux.HandleFunc("/api/system/shutdown", h.handleSystemShutdown).Methods("POST")
	h.mux.HandleFunc("/api/system/logs", h.handleSystemLogs).Methods("GET")
	h.mux.HandleFunc("/api/clipboard", h.handleClipboardGet).Methods("GET")
	h.mux.HandleFunc("/api/clipboard", h.handleClipboardSet).Methods("POST")
}

func (h *HTTPAgent) handleStatus(w http.ResponseWriter, r *http.Request) {
	h.jsonResponse(w, true, "", h.agent.GetStatus())
}

func (h *HTTPAgent) handleProjects(w http.ResponseWriter, r *http.Request) {
	h.jsonResponse(w, true, "", h.agent.ListProjects())
}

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
	if err := h.agent.SwitchProject(req.Project); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("已切换到项目: %s", req.Project), nil)
}

func (h *HTTPAgent) handleDeploy(w http.ResponseWriter, r *http.Request) {
	var req DeployRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}
	if req.Name == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}
	if err := h.agent.DeployProject(req.Name, req.Description, req.TarURL); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 部署成功", req.Name), nil)
}

func (h *HTTPAgent) handleProjectStart(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	if name == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}
	if err := h.agent.StartProject(name); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 已启动", name), nil)
}

func (h *HTTPAgent) handleProjectStop(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	if name == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}
	if err := h.agent.StopProject(name); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 已停止", name), nil)
}

func (h *HTTPAgent) handleProjectRestart(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	if name == "" {
		h.jsonResponse(w, false, "项目名称不能为空", nil)
		return
	}
	if err := h.agent.RestartProject(name); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 已重启", name), nil)
}

func (h *HTTPAgent) handleProjectDelete(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	if err := h.agent.DeleteProject(name); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 已删除", name), nil)
}

func (h *HTTPAgent) handleProjectPatch(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	var req struct {
		Description *string `json:"description,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}
	if req.Description != nil {
		if err := h.agent.SetProjectDescription(name, *req.Description); err != nil {
			h.jsonResponse(w, false, err.Error(), nil)
			return
		}
	}
	h.jsonResponse(w, true, "已更新", nil)
}

func (h *HTTPAgent) handleProjectLogs(w http.ResponseWriter, r *http.Request) {
	name := mux.Vars(r)["name"]
	lines := 200
	if v := r.URL.Query().Get("lines"); v != "" {
		fmt.Sscanf(v, "%d", &lines)
		if lines < 1 || lines > 5000 {
			lines = 200
		}
	}
	out, err := h.agent.ProjectLogs(name, lines)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, "", out)
}

func (h *HTTPAgent) handleSystemReboot(w http.ResponseWriter, r *http.Request) {
	h.jsonResponse(w, true, "盒子将在 2 秒后重启", nil)
	go h.agent.SystemReboot()
}

func (h *HTTPAgent) handleSystemShutdown(w http.ResponseWriter, r *http.Request) {
	h.jsonResponse(w, true, "盒子将在 2 秒后关机", nil)
	go h.agent.SystemShutdown()
}

func (h *HTTPAgent) handleSystemLogs(w http.ResponseWriter, r *http.Request) {
	unit := r.URL.Query().Get("unit")
	if unit == "" {
		unit = "atlas-agent"
	}
	lines := 200
	if v := r.URL.Query().Get("lines"); v != "" {
		fmt.Sscanf(v, "%d", &lines)
		if lines < 1 || lines > 5000 {
			lines = 200
		}
	}
	out, err := h.agent.SystemUnitLogs(unit, lines)
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, "", out)
}

func (h *HTTPAgent) handleClipboardGet(w http.ResponseWriter, r *http.Request) {
	text, err := h.agent.ClipboardGet()
	if err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, "", map[string]string{"text": text})
}

func (h *HTTPAgent) handleClipboardSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}
	if err := h.agent.ClipboardSet(req.Text); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, "已写入剪贴板", nil)
}

// handleProjectUpload 接收 multipart 文件 (.tar.gz / .tgz / .zip)，
// 解压到 /opt/display/projects/<name>/，可选 autostart=true 立即启动。
func (h *HTTPAgent) handleProjectUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(100 << 20); err != nil {
		h.jsonResponse(w, false, "文件过大 (上限 100MB)", nil)
		return
	}
	name := r.FormValue("name")
	description := r.FormValue("description")
	autostart := r.FormValue("autostart") == "true" || r.FormValue("autostart") == "1"

	if name == "" {
		h.jsonResponse(w, false, "缺少 name", nil)
		return
	}
	if !isSafeProjectName(name) {
		h.jsonResponse(w, false, "项目名非法（仅允许 a-z A-Z 0-9 _ - ）", nil)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		h.jsonResponse(w, false, "未找到上传文件 (字段名: file)", nil)
		return
	}
	defer file.Close()

	if err := h.agent.UploadAndExtractProject(name, description, header.Filename, file); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}

	if autostart {
		if err := h.agent.SwitchProject(name); err != nil {
			h.jsonResponse(w, true, fmt.Sprintf("项目 %s 部署成功，但启动失败: %v", name, err), nil)
			return
		}
		h.jsonResponse(w, true, fmt.Sprintf("项目 %s 部署并已启动", name), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("项目 %s 部署成功", name), nil)
}

func (h *HTTPAgent) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(100 << 20); err != nil {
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
	if err := h.agent.UploadFile(file, destPath, header.Filename); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, fmt.Sprintf("文件 %s 上传成功", header.Filename), nil)
}

func (h *HTTPAgent) handleWiFi(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		h.jsonResponse(w, true, "", h.agent.GetWiFiConfig())
		return
	}
	var req struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.jsonResponse(w, false, "无效的请求体", nil)
		return
	}
	if err := h.agent.SetWiFiConfig(req.SSID, req.Password); err != nil {
		h.jsonResponse(w, false, err.Error(), nil)
		return
	}
	h.jsonResponse(w, true, "WiFi 配置已更新", nil)
}

func (h *HTTPAgent) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("OK"))
}

func (h *HTTPAgent) jsonResponse(w http.ResponseWriter, success bool, message string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(APIResponse{Success: success, Message: message, Data: data})
}

func (h *HTTPAgent) Start(addr string) error {
	log.Printf("HTTP 服务监听: %s", addr)
	return http.ListenAndServe(addr, h.mux)
}
