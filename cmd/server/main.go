package main

import (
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

func main() {
	cfg := config.Load()
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		log.Fatal(err)
	}
	cipher, err := crypto.New(filepath.Join(cfg.DataDir, "master.key"), os.Getenv("ZDS_MASTER_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	store, err := db.Open(filepath.Join(cfg.DataDir, "zero-devops.db"))
	if err != nil {
		log.Fatal(err)
	}
	manager := sshmanager.New()
	defer manager.Close()

	app := api.New(store, cipher, manager)
	dist, err := fs.Sub(frontend.Files, "dist")
	if err != nil {
		log.Fatal(err)
	}
	app.Static = http.FS(dist)
	router := app.Router()
	log.Printf("Zero DevOps Shell listening on %s", cfg.Address)
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		log.Fatal(err)
	}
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
	if err := desktop.Show("Zero DevOps Shell", url); err != nil {
		log.Printf("could not open visual interface: %v; open %s manually", err, url)
	}
	_ = server.Close()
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
