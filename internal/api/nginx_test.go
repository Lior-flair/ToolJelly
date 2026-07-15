package api

import (
	"errors"
	"testing"
)

func TestNginxTestSucceededRequiresOKAndSuccessful(t *testing.T) {
	valid := "nginx: the configuration file /etc/nginx/nginx.conf syntax is ok\nnginx: configuration file /etc/nginx/nginx.conf test is successful"
	if !nginxTestSucceeded(valid, nil) {
		t.Fatal("standard successful nginx -t output was rejected")
	}
	for _, output := range []string{"syntax is ok", "test is successful", ""} {
		if nginxTestSucceeded(output, nil) {
			t.Fatalf("partial output %q was accepted", output)
		}
	}
	if nginxTestSucceeded(valid, errors.New("exit status 1")) {
		t.Fatal("failed command was accepted")
	}
}

func TestValidProxyTarget(t *testing.T) {
	for _, value := range []string{"http://127.0.0.1:3000", "https://api.example.com/v1"} {
		if !validProxyTarget(value) {
			t.Fatalf("validProxyTarget(%q) = false", value)
		}
	}
	for _, value := range []string{"127.0.0.1:3000", "file:///tmp/socket", "http://backend$request_uri", "http://backend;return 200"} {
		if validProxyTarget(value) {
			t.Fatalf("validProxyTarget(%q) accepted unsafe input", value)
		}
	}
}
