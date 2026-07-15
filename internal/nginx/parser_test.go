package nginx

import (
	"strings"
	"testing"
)

func TestParseNestedServerBlock(t *testing.T) {
	source := `server {
  listen 8080;
  root /srv/app;
  location /api { proxy_pass http://127.0.0.1:3000; }
}`
	blocks := Parse("/etc/nginx/a.conf", source)
	if len(blocks) != 1 || blocks[0].ListenPort != 8080 || blocks[0].RootPath != "/srv/app" || !blocks[0].HasProxy {
		t.Fatalf("unexpected parse: %#v", blocks)
	}
	if blocks[0].ProxyLocation != "/api" || blocks[0].ProxyPass != "http://127.0.0.1:3000" {
		t.Fatalf("proxy details were not parsed: %#v", blocks[0])
	}
}

func TestUpsertProxyLocationAddsAndUpdates(t *testing.T) {
	source := "server {\n  listen 8080;\n  root /srv/app;\n}"
	added, err := UpsertProxyLocation(source, "", "/api/", "http://127.0.0.1:3000")
	if err != nil || !strings.Contains(added, "location /api/") || !strings.Contains(added, "proxy_pass http://127.0.0.1:3000;") {
		t.Fatalf("could not add proxy location: %v\n%s", err, added)
	}
	updated, err := UpsertProxyLocation(added, "/api/", "/backend/", "http://127.0.0.1:4000")
	if err != nil || strings.Contains(updated, "location /api/") || !strings.Contains(updated, "location /backend/") || !strings.Contains(updated, "proxy_pass http://127.0.0.1:4000;") {
		t.Fatalf("could not update proxy location: %v\n%s", err, updated)
	}
}

func TestParseAndEditMultipleProxyLocations(t *testing.T) {
	source := `server {
  listen 8080;
  location /api/ {
    proxy_set_header Host $host;
    proxy_pass http://127.0.0.1:3000;
  }
  location /socket/ {
    proxy_http_version 1.1;
    proxy_pass http://127.0.0.1:4000;
  }
}`
	blocks := Parse("multi.conf", source)
	if len(blocks) != 1 || len(blocks[0].ProxyLocations) != 2 {
		t.Fatalf("multiple proxies were not parsed: %#v", blocks)
	}
	content := `location /ignored/ {
  proxy_set_header Host $host;
  proxy_read_timeout 60s;
  proxy_pass http://old;
}`
	updated, err := UpsertProxyLocationContent(source, "/api/", "/backend/", "http://127.0.0.1:5000", content)
	if err != nil || !strings.Contains(updated, "location /backend/") || !strings.Contains(updated, "proxy_read_timeout 60s;") || !strings.Contains(updated, "proxy_pass http://127.0.0.1:5000;") {
		t.Fatalf("complete proxy configuration was not saved: %v\n%s", err, updated)
	}
	parsed := Parse("multi.conf", updated)
	if len(parsed[0].ProxyLocations) != 2 {
		t.Fatalf("proxy update changed location count: %#v", parsed[0].ProxyLocations)
	}
}

func TestReplaceServerBlock(t *testing.T) {
	source := "server { listen 80; }\nserver { listen 81; }"
	updated, err := ReplaceServerBlock(source, 1, "server { listen 8081; }")
	if err != nil || updated != "server { listen 80; }\nserver { listen 8081; }" {
		t.Fatalf("unexpected replacement: %v %q", err, updated)
	}
}

func TestParseListenVariants(t *testing.T) {
	tests := []struct {
		name   string
		listen string
		port   int
	}{
		{"plain", "listen 8080;", 8080},
		{"flags", "listen 443 ssl http2;", 443},
		{"ipv4", "listen 127.0.0.1:3000;", 3000},
		{"ipv6", "listen [::]:8443 ssl;", 8443},
		{"default", "server_name example.test;", 80},
		{"unix", "listen unix:/tmp/nginx.sock;", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			blocks := Parse("test.conf", "server {\n  "+test.listen+"\n}")
			if len(blocks) != 1 || blocks[0].ListenPort != test.port {
				t.Fatalf("got %#v, want port %d", blocks, test.port)
			}
		})
	}
}

func TestParseDumpWithIncludedFiles(t *testing.T) {
	dump := `nginx: configuration file /etc/nginx/nginx.conf test is successful
# configuration file /etc/nginx/nginx.conf:
events {}
http { include /opt/apps/*.conf; }
# configuration file /opt/apps/first.conf:
server {
  listen 127.0.0.1:9001;
  root /srv/first;
}
# configuration file /opt/apps/nested/second.conf:
server {
  listen [::]:9002 ssl;
  root /srv/second;
}`
	files := ParseDump(dump)
	if len(files) != 3 {
		t.Fatalf("got %d files: %#v", len(files), files)
	}
	var blocks []ServerBlock
	for _, file := range files {
		blocks = append(blocks, Parse(file.Path, file.Content)...)
	}
	if len(blocks) != 2 || blocks[0].ListenPort != 9001 || blocks[1].ListenPort != 9002 {
		t.Fatalf("unexpected included blocks: %#v", blocks)
	}
	if blocks[1].File != "/opt/apps/nested/second.conf" {
		t.Fatalf("lost included source path: %#v", blocks[1])
	}
}

func TestHTMLCandidatesIncludesRootAndTryFilesFallbacks(t *testing.T) {
	block := ServerBlock{
		RootPath: "/srv/site",
		Raw: `location / {
  try_files $uri $uri/ /spa/index.html =404;
  try_files $uri @backend;
}`,
	}
	got := HTMLCandidates(block)
	want := []string{"/srv/site/index.html", "/srv/site/spa/index.html"}
	if len(got) != len(want) {
		t.Fatalf("HTMLCandidates() = %#v; want %#v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("HTMLCandidates()[%d] = %q; want %q", index, got[index], want[index])
		}
	}
}
