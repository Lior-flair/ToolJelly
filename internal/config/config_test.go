package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultAddressUsesEphemeralLoopbackPort(t *testing.T) {
	t.Setenv("ZDS_ADDRESS", "")
	if got := Load().Address; got != "127.0.0.1:0" {
		t.Fatalf("expected ephemeral loopback address, got %q", got)
	}
}

func TestDefaultDataDirectoryIsStableUserConfigPath(t *testing.T) {
	t.Setenv("ZDS_DATA_DIR", "")
	configured := Load().DataDir
	if !filepath.IsAbs(configured) || filepath.Base(configured) != "Zero-DevOps-Shell" {
		t.Fatalf("expected stable absolute user config directory, got %q", configured)
	}
}
