package main

import (
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"zero-devops-shell/internal/api"
	"zero-devops-shell/internal/config"
	"zero-devops-shell/internal/crypto"
	"zero-devops-shell/internal/db"
	"zero-devops-shell/internal/desktop"
	"zero-devops-shell/internal/frontend"
	"zero-devops-shell/internal/sshmanager"
)

var version = "dev"

func main() {
	if len(os.Args) == 5 && os.Args[1] == "--menu-window" {
		if desktop.MenuWindow(os.Args[2], os.Args[3], os.Args[4]) != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "--setup-migrate" {
		os.Exit(migrate(os.Args[2], os.Args[3]))
	}
	if err := run(); err != nil {
		desktop.ShowError(config.SystemText("工具冻（ToolJelly）启动失败", "ToolJelly failed to start"), err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadInstalled()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return fmt.Errorf(config.SystemText("无法创建数据目录 %s：%w", "Cannot create data directory %s: %w"), cfg.DataDir, err)
	}
	logPath := filepath.Join(cfg.DataDir, "startup.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf(config.SystemText("无法创建启动日志 %s：%w", "Cannot create startup log %s: %w"), logPath, err)
	}
	defer logFile.Close()
	// Write the file first: a windowsgui executable may not have a valid stderr
	// handle, and io.MultiWriter stops at the first failed writer.
	log.SetOutput(io.MultiWriter(logFile, os.Stderr))
	log.Printf("version %s", version)
	if checkUpdate() {
		return nil
	}
	log.Printf("starting ToolJelly; data directory: %s", absolutePath(cfg.DataDir))
	cipher, err := crypto.New(filepath.Join(cfg.DataDir, "master.key"), os.Getenv("ZDS_MASTER_KEY"))
	if err != nil {
		return fmt.Errorf(config.SystemText("无法初始化本地加密密钥：%w（详情见 %s）", "Cannot initialize encryption key: %w (see %s)"), err, absolutePath(logPath))
	}
	store, err := db.Open(filepath.Join(cfg.DataDir, "zero-devops.db"))
	if err != nil {
		return fmt.Errorf(config.SystemText("无法打开本地数据库：%w（详情见 %s）", "Cannot open local database: %w (see %s)"), err, absolutePath(logPath))
	}
	manager := sshmanager.New()
	defer manager.Close()

	app := api.New(store, cipher, manager)
	app.DataDir = cfg.DataDir
	dist, err := fs.Sub(frontend.Files, "dist")
	if err != nil {
		return fmt.Errorf(config.SystemText("无法读取内嵌界面资源：%w", "Cannot load embedded interface: %w"), err)
	}
	app.Static = http.FS(dist)
	router := app.Router()
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return fmt.Errorf(config.SystemText("无法监听本地地址 %s：%w。若设置了 ZDS_ADDRESS，请检查端口是否被占用", "Cannot listen on %s: %w. Check whether the ZDS_ADDRESS port is in use."), cfg.Address, err)
	}
	defer listener.Close()
	log.Printf("ToolJelly listening on %s", listener.Addr().String())
	url := browserURL(listener.Addr().String())
	if developmentURL := os.Getenv("ZDS_UI_URL"); developmentURL != "" {
		url = developmentURL
	}
	server := &http.Server{Handler: router}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("server stopped: %v", err)
		}
	}()
	if err := desktop.Show("ToolJelly", url); err != nil {
		return fmt.Errorf(config.SystemText("无法打开桌面界面：%w。请确认 Microsoft Edge WebView2 Runtime 可用；本地地址：%s；日志：%s", "Cannot open the desktop window: %w. Check Microsoft Edge WebView2 Runtime. Address: %s. Log: %s"), err, url, absolutePath(logPath))
	}
	return server.Close()
}

func absolutePath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return absolute
}

func browserURL(address string) string {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "http://" + address
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}
