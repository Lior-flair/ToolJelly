package api

import (
	"strings"
	"testing"
)

func TestDockerMountResolution(t *testing.T) {
	r := nginxRuntime{name: "web", container: strings.Repeat("a", 64), mounts: []dockerMount{
		{Type: "volume", Destination: "/var/www/private", Source: "/vol", RW: true},
		{Type: "bind", Destination: "/var/www/static", Source: "/srv/static"},
		{Type: "bind", Destination: "/var/www", Source: "/srv/web", RW: true},
		{Type: "bind", Destination: "/etc/nginx/conf.d", Source: "/srv/conf", RW: true},
	}}
	for _, p := range []string{"/var/www2/index", "/var/www/../secret", "/var/www/private/index", "/etc/nginx/nginx.conf", "/var/www/static/index"} {
		if _, err := r.mapped(p, true); err == nil {
			t.Errorf("unsafe mapping %q", p)
		}
	}
	if p, e := r.mapped("/var/www/static/index", false); e != nil || p != "/srv/static/index" {
		t.Fatal(p, e)
	}
	if _, _, e := r.siteRoot("/var/www"); e == nil {
		t.Fatal("nested mount hidden")
	}
	if p, exact, e := r.siteRoot("/var/www/app"); e != nil || p != "/srv/web/app" || exact {
		t.Fatal(p, exact, e)
	}
	r.mounts = r.mounts[2:]
	if p, exact, e := r.siteRoot("/var/www"); e != nil || !exact || p != "/srv/web" {
		t.Fatal(p, exact, e)
	}
	if r.bindingPrefix() != "docker://web" {
		t.Fatal("unscoped binding")
	}
	if _, err := r.mapped("/var/www/app/./bad", true); err == nil {
		t.Fatal("unclean path")
	}
}
func TestNginxPortMapping(t *testing.T) {
	r := nginxRuntime{container: "fixture", ports: map[int]int{80: 8080, 443: 8443, 8081: 9000}}
	if r.port(80) != 8080 || r.port(81) != 0 {
		t.Fatal("wrong URL port")
	}
	used := map[int]bool{80: true, 8081: true}
	if p, e := r.suggestPort(8079, nil, used); e != nil || p != 443 {
		t.Fatal(p, e)
	}
	for _, p := range []int{80, 81} {
		if _, e := r.suggestPort(80, &p, used); e == nil {
			t.Fatal("unavailable port", p)
		}
	}
	r.hostNetwork = true
	if r.port(8081) != 8081 {
		t.Fatal("host network")
	}
	if validRuntime("docker", "-a") || validRuntime("docker", "web; echo") || validRuntime("unknown", "web") || !validRuntime("docker", "stack-nginx-1") {
		t.Fatal("runtime validation")
	}
}
