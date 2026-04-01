package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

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
	h.mux.HandleFunc("/api/status", h.handleStatus).Methods("GET")
	h.mux.HandleFunc("/api/projects", h.handleProjects).Methods("GET")
	h.mux.HandleFunc("/api/projects/deploy", h.handleDeploy).Methods("POST")
	h.mux.HandleFunc("/api/switch", h.handleSwitch).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/start", h.handleProjectStart).Methods("POST")
	h.mux.HandleFunc("/api/projects/{name}/stop", h.handleProjectStop).Methods("POST")
	h.mux.HandleFunc("/vnc", h.handleVNC)
	h.mux.HandleFunc("/api/files/upload", h.handleFileUpload).Methods("POST")
	h.mux.HandleFunc("/api/wifi", h.handleWiFi).Methods("GET", "POST")
	h.mux.HandleFunc("/health", h.handleHealth).Methods("GET")
	h.mux.PathPrefix("/vnc/").Handler(http.StripPrefix("/vnc/", http.FileServer(http.Dir("/usr/share/novnc"))))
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
	if req.Name == "" || req.TarURL == "" {
		h.jsonResponse(w, false, "项目名称和 tar_url 不能为空", nil)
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

func (h *HTTPAgent) handleVNC(w http.ResponseWriter, r *http.Request) {
	h.agent.HandleVNC(w, r)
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
		SSID      string `json:"ssid"`
		Password  string `json:"password"`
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

func (h *HTTPAgent) GetRouter() *mux.Router {
	return h.mux
}

func normalizePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.ReplaceAll(path, "..", "")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}
