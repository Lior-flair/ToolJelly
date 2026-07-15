package api

import "testing"

func TestNormalizeServerAddress(t *testing.T) {
	tests := map[string]string{
		"192.168.1.10":                     "192.168.1.10",
		"2001:db8::1":                      "2001:db8::1",
		"[2001:db8::1]:22":                 "2001:db8::1",
		"Example.COM.":                     "example.com",
		"https://Server.Example.com/admin": "server.example.com",
		"ssh://server.example.com:2222":    "server.example.com",
	}
	for input, expected := range tests {
		actual, err := normalizeServerAddress(input)
		if err != nil || actual != expected {
			t.Fatalf("normalizeServerAddress(%q) = %q, %v; want %q", input, actual, err, expected)
		}
	}

	for _, input := range []string{"", "https://", "ftp://example.com", "bad_domain.example", "-bad.example.com", "https://user@example.com"} {
		if actual, err := normalizeServerAddress(input); err == nil {
			t.Fatalf("normalizeServerAddress(%q) unexpectedly returned %q", input, actual)
		}
	}
}
