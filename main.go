package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"vitoolbox/internal/config"
	"vitoolbox/internal/mcp"
	"vitoolbox/internal/p2p"
	"vitoolbox/internal/server"
	"vitoolbox/internal/store"
)

func formatDisplayBaseURL(addr string) string {
	target := strings.TrimSpace(addr)
	if strings.HasPrefix(target, ":") {
		return "http://localhost" + target
	}
	if host, port, err := net.SplitHostPort(target); err == nil {
		if host == "" || host == "0.0.0.0" || host == "::" {
			return "http://localhost:" + port
		}
		return "http://" + net.JoinHostPort(host, port)
	}
	return "http://" + target
}

func runHealthcheck(addr string) int {
	target := strings.TrimSpace(addr)
	if strings.HasPrefix(target, ":") {
		target = "127.0.0.1" + target
	} else if host, port, err := net.SplitHostPort(target); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
		target = net.JoinHostPort("127.0.0.1", port)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + target + "/api/stats")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return 0
	}
	return 1
}

func main() {
	cfg := config.FromFlagsAndEnv()
	if cfg.Healthcheck {
		os.Exit(runHealthcheck(cfg.Addr))
	}
	if cfg.MCPStdio {
		// Strictly isolate stdout for JSON-RPC 2.0 frames; route all logs to stderr.
		log.SetOutput(os.Stderr)
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := mcp.RunStdioProxy(ctx, mcp.StdioOptions{
			ServerURL: cfg.MCPURL,
			Token:     cfg.MCPToken,
		}, os.Stdin, os.Stdout, os.Stderr); err != nil {
			os.Exit(1)
		}
		return
	}

	st, err := store.New(cfg)
	if err != nil {
		log.Fatalf("初始化存储引擎失败: %v", err)
	}
	defer st.Close()

	hub := p2p.NewHub()
	srv, err := server.New(cfg, st, hub)
	if err != nil {
		log.Fatalf("初始化 HTTP 服务失败: %v", err)
	}

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		baseURL := formatDisplayBaseURL(cfg.Addr)
		adm := st.Admin()
		log.Printf("🚀 DropRelay 临时中转站已启动: %s (数据目录: %s)", baseURL, cfg.DataDir)
		log.Printf("🛡️ 管理控制台安全入口 (已禁用 /admin 防扫描): %s%s", baseURL, adm.AdminPath())
		if genPwd := adm.GeneratedInitialPassword(); genPwd != "" {
			log.Printf("🔑 首次启动已自动生成随机管理员密码: %s (仅本次启动显示，已加密持久化，请妥善保存或登录后修改)", genPwd)
		} else if adm.DefaultPasswordInUse() {
			log.Printf("⚠️ 安全警告: 当前检测到弱管理员密码，请立即登录后台修改！")
		}
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("⏳ 正在优雅关闭 DropRelay 中转站服务...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
