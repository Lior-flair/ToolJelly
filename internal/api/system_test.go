package api

import "testing"

func TestValidateExternalURL(t *testing.T) {
	valid := []string{
		"http://example.com/",
		"https://example.com:8443/path?q=1",
		"http://[2001:db8::1]:8080/",
	}
	for _, value := range valid {
		if _, err := validateExternalURL(value); err != nil {
			t.Fatalf("validateExternalURL(%q) returned %v", value, err)
		}
	}

	invalid := []string{
		"",
		"example.com",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"https://user:password@example.com/",
	}
	for _, value := range invalid {
		if _, err := validateExternalURL(value); err == nil {
			t.Fatalf("validateExternalURL(%q) accepted an unsafe URL", value)
		}
	}
}
