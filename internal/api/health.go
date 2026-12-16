package api

import (
	"regexp"
	"strconv"

	"zero-devops-shell/internal/model"
)

var healthEndpoint = regexp.MustCompile(`^http://127\.0\.0\.1:([1-9][0-9]{0,4})(/[A-Za-z0-9._~/-]*)?$`)

func validHealth(endpoint string, seconds int) bool {
	if endpoint == "" {
		return seconds == 0
	}
	if seconds < 5 || seconds > 120 || len(endpoint) > 512 {
		return false
	}
	m := healthEndpoint.FindStringSubmatch(endpoint)
	if m == nil {
		return false
	}
	port, err := strconv.Atoi(m[1])
	return err == nil && port <= 65535
}

// Keep probes and recovery in the same remote shell as the file swap.
// A changed InvocationID catches systemd restarting a crashed process between probes.
func healthScript(r model.Release) string {
	return "unit=" + shellQuote(r.Unit) + "\nurl=" + shellQuote(r.HealthURL) + "\nwindow=" + strconv.Itoa(r.HealthSeconds) + "\n" + `
invocation() { systemctl show -p InvocationID --value "$unit"; }
# Linux uptime is monotonic and reports hundredths of a second.
ticks() {
 read -r uptime idle < /proc/uptime || return 1
 echo "${uptime%.*}${uptime#*.}"
}
command -v curl >/dev/null && invocation >/dev/null && ticks >/dev/null || exit 80
healthy() {
 instance=$(invocation) && test -n "$instance" || return 1
 now=$(ticks) || return 1
 deadline=$((now + 1000))
 until_time=0
 while :; do
  systemctl is-active --quiet "$unit" || return 1
  code=$(curl -q --noproxy '*' --max-time 2 -s -o /dev/null -w '%{http_code}' -- "$url") || code=000
  current=$(invocation) && test "$current" = "$instance" || return 1
  now=$(ticks) || return 1
  case "$code" in
   2??)
    if [ "$until_time" -eq 0 ]; then
     until_time=$((now + window * 100))
    elif [ "$now" -ge "$until_time" ]; then
     systemctl is-active --quiet "$unit" || return 1
     return 0
    fi ;;
   *)
    if [ "$until_time" -ne 0 ] || [ "$now" -ge "$deadline" ]; then return 1; fi ;;
  esac
  sleep 1 || return 1
 done
}
`
}
