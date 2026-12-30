package auth

import (
	"fmt"
	"strings"
	"testing"

	"huawei.com/devbridge/internal/i18n"
)

func TestBrowserSessionAvailable(t *testing.T) {
	tests := []struct {
		name   string
		goos   string
		env    map[string]string
		wantOK bool
	}{
		{name: "linux no display", goos: "linux", env: map[string]string{}, wantOK: false},
		{name: "linux empty display", goos: "linux", env: map[string]string{"DISPLAY": "", "WAYLAND_DISPLAY": ""}, wantOK: false},
		{name: "linux x11", goos: "linux", env: map[string]string{"DISPLAY": ":0"}, wantOK: true},
		{name: "linux wayland", goos: "linux", env: map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, wantOK: true},
		{name: "linux both", goos: "linux", env: map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, wantOK: true},
		{name: "darwin default", goos: "darwin", env: map[string]string{}, wantOK: true},
		{name: "windows default", goos: "windows", env: map[string]string{}, wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string {
				return tt.env[key]
			}
			if got := browserSessionAvailable(getenv, tt.goos); got != tt.wantOK {
				t.Fatalf("browserSessionAvailable(%q, %q) = %v, want %v", tt.goos, tt.name, got, tt.wantOK)
			}
		})
	}
}

func TestLoginPageURLsUseDeveloperPortal(t *testing.T) {
	old := LoginURL
	LoginURL = "https://developer.huaweicloud.com"
	t.Cleanup(func() { LoginURL = old })

	if got := LoginURL + apiKeyPagePath; got != "https://developer.huaweicloud.com/devbridge?tab=apikey" {
		t.Fatalf("API key page URL = %q", got)
	}
	redirect := buildLoginRedirectURL(43210)
	if !strings.HasPrefix(redirect, "https://developer.huaweicloud.com/devbridge/redirect?") {
		t.Fatalf("login redirect URL = %q", redirect)
	}
	if !strings.Contains(redirect, "origin=devbridge") || !strings.Contains(redirect, "callback=43210") {
		t.Fatalf("login redirect URL missing expected parameters: %q", redirect)
	}
}

func TestAuthHintPlaceholders(t *testing.T) {
	pageURL := LoginURL + apiKeyPagePath
	messages := []struct {
		name string
		msg  i18n.Message
	}{
		{name: "NoBrowserHint", msg: i18n.Msg.Auth.NoBrowserHint},
		{name: "LoginWaitHint", msg: i18n.Msg.Auth.LoginWaitHint},
		{name: "LoginTimeoutHint", msg: i18n.Msg.Auth.LoginTimeoutHint},
	}
	for _, tt := range messages {
		for _, text := range []string{tt.msg.ZH, tt.msg.EN} {
			if !strings.Contains(text, "%s") {
				t.Errorf("%s missing %%s placeholder: %q", tt.name, text)
			}
			formatted := fmt.Sprintf(text, pageURL)
			if strings.Contains(formatted, "%!") || !strings.Contains(formatted, pageURL) {
				t.Errorf("%s formatting failed: %q", tt.name, formatted)
			}
		}
	}
}
