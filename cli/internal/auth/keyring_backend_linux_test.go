//go:build linux

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// TestSecretServiceAvailable covers the owner-or-activatable probe logic.
func TestSecretServiceAvailable(t *testing.T) {
	tests := []struct {
		name        string
		hasOwner    bool
		activatable []string
		want        bool
	}{
		{name: "service currently owned", hasOwner: true, want: true},
		{name: "service activatable", activatable: []string{"org.freedesktop.DBus", secretServiceName}, want: true},
		{name: "service absent", activatable: []string{"org.freedesktop.DBus"}, want: false},
		{name: "no names at all", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := secretServiceAvailable(tt.hasOwner, tt.activatable); got != tt.want {
				t.Fatalf("secretServiceAvailable(%v, %v) = %v, want %v", tt.hasOwner, tt.activatable, got, tt.want)
			}
		})
	}
}

// TestIsKeyringBackendUnavailable verifies only missing-service D-Bus errors
// are treated as an absent backend, not arbitrary keyring failures.
func TestIsKeyringBackendUnavailable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "ServiceUnknown value", err: dbus.Error{Name: dbusErrorServiceUnknown}, want: true},
		{name: "ServiceUnknown pointer", err: &dbus.Error{Name: dbusErrorServiceUnknown}, want: true},
		{name: "NameHasNoOwner wrapped", err: fmt.Errorf("wrapped: %w", dbus.Error{Name: dbusErrorNameHasNoOwner}), want: true},
		{name: "other D-Bus error", err: dbus.Error{Name: "org.freedesktop.DBus.Error.Failed"}, want: false},
		{name: "non-D-Bus error", err: errors.New("keyring locked"), want: false},
		{name: "nil", err: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isKeyringBackendUnavailable(tt.err); got != tt.want {
				t.Fatalf("isKeyringBackendUnavailable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

// TestDeleteCredentialIgnoresUnavailableKeyring ensures a missing Secret
// Service does not turn logout into a failed command.
func TestDeleteCredentialIgnoresUnavailableKeyring(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	seedLocalCredential(t, "local-key")

	oldDelete := keyringDelete
	keyringDelete = func(string, string) error {
		return dbus.Error{Name: dbusErrorServiceUnknown}
	}
	t.Cleanup(func() { keyringDelete = oldDelete })

	if err := DeleteCredential(CredentialName); err != nil {
		t.Fatalf("DeleteCredential() = %v, want nil when keyring service is absent", err)
	}
	localCredentialMissing(t)
}

// keyringHelperEnv marks the re-exec'd child process that runs the headless checks.
const keyringHelperEnv = "AUTH_KEYRING_HELPER_PROCESS"

const realBusHelperEnv = "AUTH_KEYRING_REAL_BUS_HELPER"

// TestKeyringProbeWithRealSessionBus guards against using the unauthenticated
// private session-bus connection for method calls. dbus-run-session provides a
// real bus; the default session-bus setup in containers often has no secrets
// service, while desktops may have it activatable.
func TestKeyringProbeWithRealSessionBus(t *testing.T) {
	if os.Getenv(realBusHelperEnv) == "1" {
		runRealSessionBusAssertions(t)
		return
	}
	if _, err := exec.LookPath("dbus-run-session"); err != nil {
		t.Skip("dbus-run-session not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx,
		"dbus-run-session", "--",
		os.Args[0], "-test.run=^TestKeyringProbeWithRealSessionBus$", "-test.v",
	)
	cmd.Env = append(os.Environ(), realBusHelperEnv+"=1")
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("real session-bus probe did not finish before timeout:\n%s", out)
	}
	if err != nil {
		t.Fatalf("real session-bus probe failed with %v:\n%s", err, out)
	}
}

func runRealSessionBusAssertions(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Fatal("dbus-run-session did not set DBUS_SESSION_BUS_ADDRESS")
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("connect session bus: %v", err)
	}
	defer func() { _ = conn.Close() }()
	obj := conn.Object(dbusServiceName, dbus.ObjectPath(dbusServicePath))
	var hasOwner bool
	if err := obj.Call("org.freedesktop.DBus.NameHasOwner", 0, secretServiceName).Store(&hasOwner); err != nil {
		t.Fatalf("NameHasOwner: %v", err)
	}
	var activatable []string
	if err := obj.Call("org.freedesktop.DBus.ListActivatableNames", 0).Store(&activatable); err != nil {
		t.Fatalf("ListActivatableNames: %v", err)
	}
	want := secretServiceAvailable(hasOwner, activatable)
	got := keyringBackendUsable()
	fmt.Printf("REAL_BUS_USABLE=%v\n", got)
	if got != want {
		t.Fatalf("keyringBackendUsable() = %v, want %v from live bus state", got, want)
	}
	if got {
		return
	}

	// Without a Secret Service, logout must clean local credentials and succeed.
	isolateStoreHome(t)
	seedLocalCredential(t, "local-key")
	if err := DeleteCredential(CredentialName); err != nil {
		t.Fatalf("DeleteCredential() = %v, want nil without a Secret Service", err)
	}
	localCredentialMissing(t)
}

// TestKeyringBackendHeadless checks local fallback without touching D-Bus.
func TestKeyringBackendHeadless(t *testing.T) {
	if os.Getenv(keyringHelperEnv) == "1" {
		runHeadlessAssertions(t)
		return
	}

	home := t.TempDir()
	// A socket that cannot exist: the trailing directory is a file-free temp
	// path, so Dial fails fast and no autolaunch is possible.
	nonexistentBus := "unix:path=" + filepath.Join(home, "no-such-dir", "bus")

	cmd := exec.Command(os.Args[0], "-test.run=^TestKeyringBackendHeadless$")
	cmd.Env = []string{
		keyringHelperEnv + "=1",
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
		"DBUS_SESSION_BUS_ADDRESS=" + nonexistentBus,
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper 子进程退出异常 %v:\n%s", err, out)
	}
	s := string(out)
	if strings.Contains(s, "panic") || strings.Contains(s, "--- FAIL") {
		t.Fatalf("helper 断言失败:\n%s", s)
	}
	if !strings.Contains(s, "USABLE=false") {
		t.Logf("helper 未报告 USABLE=false，完整输出:\n%s", s)
	}
}

func runHeadlessAssertions(t *testing.T) {
	before := countDbusDaemons()

	usable := keyringBackendUsable()

	const apiKey = "ci-test-api-key"
	storeErr := StoreCredential(CredentialName, &Credential{APIKey: apiKey}, nil)

	localCred, _ := loadLocalCredential()
	fileStored := localCred != nil

	got, _, loadErr := LoadCredential(CredentialName)

	after := countDbusDaemons()

	// Structural observations for the parent process.
	fmt.Printf("USABLE=%v\n", usable)
	fmt.Printf("DBUS_BEFORE=%d\n", before)
	fmt.Printf("DBUS_AFTER=%d\n", after)
	fmt.Printf("STORE_ERR=%v\n", storeErr)
	fmt.Printf("LOAD_ERR=%v\n", loadErr)
	fmt.Printf("FILE_STORED=%v\n", fileStored)
	fmt.Printf("LOAD_OK=%v\n", got != nil && got.APIKey == apiKey)

	// Invariant 1: the nonexistent-address probe must report "no bus".
	if usable {
		t.Errorf("无头环境 keyringBackendUsable 应为 false，得到 true（探活可能 autolaunch）")
	}

	// Invariant 2: the credential goes through the local fallback file, untouched by D-Bus.
	if storeErr != nil {
		t.Errorf("无头 StoreCredential 应成功写文件，got %v", storeErr)
	}
	if !fileStored || localCred == nil || localCred.APIKey != apiKey {
		t.Errorf("无头 StoreCredential 应将 API Key 写入本地凭据文件，实际未写")
	}
	if loadErr != nil || got == nil || got.APIKey != apiKey {
		t.Errorf("无头 LoadCredential 应从文件读回 apiKey=%q，got %+v err=%v", apiKey, got, loadErr)
	}

	// Invariant 3 — the regression guard. Counted *before* the probe, so an
	// autolaunching probe (a regression) shows up as an increase.
	if after != before {
		t.Errorf("dbus-daemon 泄漏：%d -> %d（探活或凭据操作触发了 autolaunch）", before, after)
	}
}

// countDbusDaemons counts dbus-daemon processes, returning -1 if /proc is unreadable.
func countDbusDaemons() int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return -1
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "" || name[0] < '0' || name[0] > '9' {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", name, "comm"))
		if err == nil && string(bytes.TrimSpace(b)) == "dbus-daemon" {
			n++
		}
	}
	return n
}
