package api

import (
	"strings"
	"testing"

	"zero-devops-shell/internal/nginx"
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

func TestDeploymentConfigCandidatesPrefersTemplateInclude(t *testing.T) {
	files := []nginx.ConfigFile{
		{Path: "/etc/nginx/nginx.conf", Content: "http { include conf.d/*.conf; include /www/server/panel/vhost/nginx/*.conf; }"},
		{Path: "/etc/nginx/conf.d/default.conf", Content: "server {}"},
		{Path: "/www/server/panel/vhost/nginx/example.conf", Content: "server {}"},
	}
	candidates := deploymentConfigCandidates("/www/server/panel/vhost/nginx/example.conf", files, 7051)
	want := "/www/server/panel/vhost/nginx/zero-devops-7051.conf"
	if len(candidates) < 2 || candidates[0] != want {
		t.Fatalf("deploymentConfigCandidates() = %#v; first candidate should be %q", candidates, want)
	}
	if candidates[1] != "/etc/nginx/conf.d/zero-devops-7051.conf" {
		t.Fatalf("relative fallback include was not resolved: %#v", candidates)
	}
}

func TestDeploymentConfigCandidatesSupportsSitesEnabledWildcard(t *testing.T) {
	files := []nginx.ConfigFile{
		{Path: "/etc/nginx/nginx.conf", Content: "include /etc/nginx/sites-enabled/*;"},
		{Path: "/etc/nginx/sites-enabled/example", Content: "server {}"},
	}
	candidates := deploymentConfigCandidates("/etc/nginx/sites-enabled/example", files, 8081)
	if len(candidates) != 1 || candidates[0] != "/etc/nginx/sites-enabled/zero-devops-8081.conf" {
		t.Fatalf("unexpected sites-enabled candidate: %#v", candidates)
	}
}
