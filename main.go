package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"atlas-agent/agent"
)

var (
	deviceName = flag.String("name", "atlas-1", "设备名称，用于 mDNS 广播")
	httpPort   = flag.Int("port", 8080, "HTTP 服务端口")
	configFile = flag.String("config", "/etc/atlas-agent/config.json", "配置文件路径")
)

func main() {
	flag.Parse()

	log.Printf("Atlas Agent 启动中...")
	log.Printf("设备名称: %s", *deviceName)
	log.Printf("HTTP 端口: %d", *httpPort)

	// 创建 Agent 实例
	atlasAgent := agent.New(&agent.Config{
		DeviceName: *deviceName,
		HTTPPort:   *httpPort,
		ConfigFile: *configFile,
	})

	// 启动 Agent
	if err := atlasAgent.Start(); err != nil {
		log.Fatalf("Agent 启动失败: %v", err)
	}

	log.Printf("Atlas Agent 已启动: http://%s.local:%d", *deviceName, *httpPort)

	// 等待退出信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Atlas Agent 关闭中...")
	atlasAgent.Stop()
	fmt.Println("已退出")
}
