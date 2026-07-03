package config

import "os"

type Config struct {
	Address string
	DataDir string
}

func Load() Config {
	return Config{
		Address: env("ZDS_ADDRESS", "127.0.0.1:8080"),
		DataDir: env("ZDS_DATA_DIR", "./data"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
