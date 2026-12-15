package config

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestInstalledPath(t *testing.T) {
	file := filepath.Join(t.TempDir(), "zds-data.path")
	cfg := Config{DataDir: "default"}
	if got, err := withDataFile(cfg, file); err != nil || got != cfg {
		t.Fatal(got, err)
	}
	for _, path := range []string{filepath.Join(t.TempDir(), "数据 目录"), "relative"} {
		data, err := binary.Append(nil, binary.LittleEndian, utf16.Encode([]rune("\ufeff"+path)))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := withDataFile(cfg, file)
		if filepath.IsAbs(path) {
			if err != nil || got.DataDir != path {
				t.Fatal(got, err)
			}
		} else if err == nil {
			t.Fatal("accepted relative path")
		}
	}
}
