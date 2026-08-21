package config

import "testing"

func TestDefaultAddressUsesEphemeralLoopbackPort(t *testing.T) {
	t.Setenv("ZDS_ADDRESS", "")
	if got := Load().Address; got != "127.0.0.1:0" {
		t.Fatalf("expected ephemeral loopback address, got %q", got)
	}
}
