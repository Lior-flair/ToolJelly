package api

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"zero-devops-shell/internal/model"
)

func TestHealthLimits(t *testing.T) {
	const good = "http://127.0.0.1:8080/actuator/health"
	if !validHealth("", 0) || !validHealth(good, 5) || !validHealth(good, 120) {
		t.Fatal("valid settings rejected")
	}
	for _, v := range []string{"", "http://localhost:80", "http://127.0.0.1:0", "http://127.0.0.1:65536", "http://127.0.0.1:80@host/", good + "?token=x", good + "\n", good + ";id"} {
		if validHealth(v, 15) {
			t.Errorf("accepted %q", v)
		}
	}
	for _, n := range []int{-1, 0, 4, 121} {
		if validHealth(good, n) {
			t.Errorf("accepted %ds", n)
		}
	}
}

func TestHealthObservation(t *testing.T) {
	if runtime.GOOS != "linux" && (runtime.GOOS != "windows" || os.Getenv("JELLY_WSL_SWAP_TEST") != "1") {
		t.Skip("requires Linux /proc/uptime")
	}
	for _, tc := range []struct {
		name, sequence string
		ok             bool
	}{
		{"warmup", "503 200 204", true},
		{"degraded", "200 503", false},
		{"redirect", "200 302", false},
		{"restarted", "200 restart", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-s")
			if runtime.GOOS == "windows" {
				cmd = exec.Command("wsl.exe", "-d", "Ubuntu-26.04", "--exec", "sh", "-s")
			}
			cmd.Stdin = strings.NewReader(`
set -eu
tmp=$(mktemp -d)
cd "$tmp"
trap 'rm -rf -- "$tmp"' EXIT
systemctl(){ if [ "$1" = show ]; then cat instance; fi; }
echo first > instance
curl(){ if [ "$status" = restart ];then echo second > instance; echo 200; else echo "$status";fi; }
` + healthScript(model.Release{Unit: "test.service", HealthURL: "http://127.0.0.1:80", HealthSeconds: 5}) + `
ticks(){ cat clock; }
echo 1000 > clock
exec 3<<END
` + strings.Join(strings.Fields(tc.sequence), "\n") + `
END
read -r status <&3
sleep(){
 read -r status <&3 || return 1
 echo $(($(cat clock)+500)) > clock
}
if healthy; then echo pass; else echo fail; fi
`)
			out, err := cmd.CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != map[bool]string{true: "pass", false: "fail"}[tc.ok] {
				t.Fatal(err, string(out))
			}
		})
	}
}
