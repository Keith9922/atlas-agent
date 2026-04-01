package agent

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"strings"
)

func noVNCProxy(vncAddr string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			handleNoVNCPage(w, r)
			return
		}
		proxy := httputil.ReverseProxy{
			Director: func(req *http.Request) {
				req.URL.Scheme = "ws"
				req.URL.Host = vncAddr
			},
		}
		proxy.ServeHTTP(w, r)
	})
}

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

func getVNCURL(host string, port int) string {
	return fmt.Sprintf("ws://%s:%d/vnc", host, port)
}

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
