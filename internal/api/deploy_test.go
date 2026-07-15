package api

import (
	"strings"
	"testing"
)

func TestSafeRelativeArtifactPath(t *testing.T) {
	valid := map[string]string{
		"dist/index.html":        "dist/index.html",
		`assets\css\app.css`:     "assets/css/app.css",
		"site/../site/app.js":    "site/app.js",
		"folder/nested/icon.svg": "folder/nested/icon.svg",
	}
	for input, expected := range valid {
		actual, err := safeRelativeArtifactPath(input)
		if err != nil || actual != expected {
			t.Fatalf("safeRelativeArtifactPath(%q) = %q, %v; want %q", input, actual, err, expected)
		}
	}
	for _, input := range []string{"../secret", "/etc/passwd", `..\secret`, ".", ""} {
		if _, err := safeRelativeArtifactPath(input); err == nil {
			t.Fatalf("safeRelativeArtifactPath(%q) accepted an unsafe path", input)
		}
	}
}

func TestCloneServerBlock(t *testing.T) {
	source := "server {\n  listen 8080 default_server;\n  listen [::]:8080;\n  root /var/www/old;\n  location /api { proxy_pass http://127.0.0.1:3000; }\n}\n"
	cloned, err := cloneServerBlock(source, 8081, "/var/www/new-site")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"listen 8081 default_server;", "listen [::]:8081;", "root /var/www/new-site;", "proxy_pass http://127.0.0.1:3000;"} {
		if !strings.Contains(cloned, expected) {
			t.Fatalf("cloned block is missing %q: %s", expected, cloned)
		}
	}
}
