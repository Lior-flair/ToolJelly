package config

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// LoadInstalled also reads the UTF-16LE path written beside the Windows executable.
func LoadInstalled() (Config, error) {
	cfg := Load()
	if os.Getenv("ZDS_DATA_DIR") != "" {
		return cfg, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return cfg, err
	}
	return withDataFile(cfg, filepath.Join(filepath.Dir(exe), "zds-data.path"))
}

func withDataFile(cfg Config, file string) (Config, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if len(b) < 4 || len(b)%2 != 0 || binary.LittleEndian.Uint16(b) != 0xfeff {
		return cfg, fmt.Errorf(SystemText("无效的数据目录配置 %s", "Invalid data directory configuration: %s"), file)
	}
	units := make([]uint16, len(b)/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i+2:])
	}
	path := string(utf16.Decode(units))
	if !filepath.IsAbs(path) {
		return cfg, fmt.Errorf(SystemText("数据目录必须是绝对路径：%s", "The data directory must be an absolute path: %s"), file)
	}
	cfg.DataDir = filepath.Clean(path)
	return cfg, nil
}
