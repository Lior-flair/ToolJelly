package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	Address string
	DataDir string
}

func Load() Config {
	return Config{
		Address: env("ZDS_ADDRESS", "127.0.0.1:0"),
		DataDir: env("ZDS_DATA_DIR", defaultDataDir()),
	}
}

func defaultDataDir() string {
	directory, err := os.UserConfigDir()
	if err != nil || directory == "" {
		return filepath.Clean("./data")
	}
	return filepath.Join(directory, "Zero-DevOps-Shell")
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
