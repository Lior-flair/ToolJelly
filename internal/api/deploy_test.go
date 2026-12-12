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

func TestSelectDeploymentPort(t *testing.T) {
	custom := func(port int) *int { return &port }
	cases := []struct {
		name      string
		reference int
		custom    *int
		used      map[int]bool
		blocked   map[int]bool
		want      int
		wantError string
	}{
		{name: "automatic", reference: 8080, want: 8081},
		{name: "skip occupied and blocked", reference: 8080, used: map[int]bool{8081: true}, blocked: map[int]bool{8079: true}, want: 8082},
		{name: "custom beyond nearby range", reference: 8080, custom: custom(9000), want: 9000},
		{name: "occupied custom", reference: 8080, custom: custom(9000), used: map[int]bool{9000: true}, wantError: "占用"},
		{name: "blocked custom", reference: 8080, custom: custom(9000), blocked: map[int]bool{9000: true}, wantError: "防火墙"},
		{name: "zero custom", reference: 8080, custom: custom(0), wantError: "1–65535"},
		{name: "negative custom", reference: 8080, custom: custom(-1), wantError: "1–65535"},
		{name: "overflow custom", reference: 8080, custom: custom(65536), wantError: "1–65535"},
		{name: "minimum custom", reference: 8080, custom: custom(1), want: 1},
		{name: "maximum custom", reference: 8080, custom: custom(65535), want: 65535},
		{name: "automatic lower boundary", reference: 1, want: 2},
		{name: "automatic upper boundary", reference: 65535, want: 65534},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := selectDeploymentPort(tc.reference, tc.custom, tc.used, func(port int) bool { return !tc.blocked[port] })
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got %d, %v; want error containing %q", got, err, tc.wantError)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("got %d, %v; want %d", got, err, tc.want)
			}
		})
	}
	_, err := selectDeploymentPort(8080, nil, nil, func(int) bool { return false })
	if err == nil {
		t.Fatal("expected an error when no ports are allowed")
	}
}

func TestStandaloneDeployment(t *testing.T) {
	parent, reference, err := (deploymentSuggestionInput{}).base()
	if err != nil || parent != "/var/www" {
		t.Fatal(parent, err)
	}
	port, err := selectDeploymentPort(reference, nil, map[int]bool{}, func(int) bool { return true })
	if err != nil || port != 8080 {
		t.Fatal(port, err)
	}
	files := []nginx.ConfigFile{{Path: "/etc/nginx/nginx.conf", Content: "events {}\nstream { include stream/*.conf; }\nhttp {\n include conf.d/*.conf;\n server { include snippets/*; }\n}"}}
	candidates := deploymentConfigCandidates("", files, port)
	if len(candidates) != 1 || !strings.HasPrefix(candidates[0], "/etc/nginx/conf.d/") {
		t.Fatal(candidates)
	}
	raw, err := cloneServerBlock(defaultSiteTemplate, 8100, parent+"/my-site")
	blocks := nginx.Parse("site.conf", raw)
	if err != nil || len(blocks) != 1 || blocks[0].ListenPort != 8100 || blocks[0].RootPath != "/var/www/my-site" {
		t.Fatal(raw, err)
	}
	if !defaultSiteRootRE.MatchString("/var/www/my-site") || defaultSiteRootRE.MatchString("/var/www/../other") {
		t.Fatal("invalid root policy")
	}
}
func TestDeploymentReferenceRequiredTogether(t *testing.T) {
	for _, input := range []deploymentSuggestionInput{{ReferencePort: 8080}, {ReferenceRoot: "/srv/sites/app"}} {
		if _, _, err := input.base(); err == nil {
			t.Fatal("partial reference accepted")
		}
	}
	input := deploymentSuggestionInput{ReferencePort: 8081, ReferenceRoot: "/srv/sites/app"}
	if parent, port, err := input.base(); parent != "/srv/sites" || port != 8081 || err != nil {
		t.Fatal(parent, port, err)
	}
}
