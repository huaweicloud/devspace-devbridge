/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"huawei.com/devbridge/internal/config"
)

func isolateStoreHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func setKeyringAvailable(t *testing.T, available bool) {
	t.Helper()
	old := keyringAvailable
	keyringAvailable = func() bool { return available }
	t.Cleanup(func() { keyringAvailable = old })
}

func disableKeyringRetryDelay(t *testing.T) {
	t.Helper()
	old := keyringSetRetryDelay
	keyringSetRetryDelay = 0
	t.Cleanup(func() { keyringSetRetryDelay = old })
}

func resetFallbackWarning(t *testing.T) {
	t.Helper()
	old := fallbackWarned.Load()
	fallbackWarned.Store(false)
	t.Cleanup(func() { fallbackWarned.Store(old) })
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stderr pipe: %v", err)
	}
	os.Stderr = w
	defer func() {
		os.Stderr = old
		_ = r.Close()
		_ = w.Close()
	}()

	fn()
	if err := w.Close(); err != nil {
		t.Fatalf("close stderr pipe: %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read stderr pipe: %v", err)
	}
	return string(out)
}

func saveTestConfig(t *testing.T, apiKey string) {
	t.Helper()
	cfg := map[string]any{
		credentialsKey: map[string]any{"api_key": apiKey},
		userInfoKey:    map[string]any{"user_name": "file-user", "user_id": "file-id"},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save test config: %v", err)
	}
}

func seedLocalCredential(t *testing.T, apiKey string) string {
	t.Helper()
	path, err := writeLocalCredential(&Credential{APIKey: apiKey})
	if err != nil {
		t.Fatalf("seed local credential: %v", err)
	}
	return path
}

func localCredentialMissing(t *testing.T) {
	t.Helper()
	path, err := credentialFilePath()
	if err != nil {
		t.Fatalf("credential file path: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("local credential file still exists or cannot be checked: %v", err)
	}
}

func assertNoCredentialTempFiles(t *testing.T) {
	t.Helper()
	path, err := credentialFilePath()
	if err != nil {
		t.Fatalf("credential file path: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("read fallback dir: %v", err)
	}
	prefix := "." + credentialFileName + "-"
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			t.Fatalf("temporary credential file was not cleaned up: %s", entry.Name())
		}
	}
}

func TestKeyringTakesPriorityOverLocalFileAndLegacyConfig(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	seedLocalCredential(t, "from-local")
	saveTestConfig(t, "from-legacy")
	if err := keyring.Set(CredentialName, "Credentials", encodeCredential(&Credential{APIKey: "from-keyring"})); err != nil {
		t.Fatalf("seed keyring: %v", err)
	}

	cred, userInfo, err := LoadCredential(CredentialName)
	if err != nil {
		t.Fatalf("LoadCredential: %v", err)
	}
	if cred.APIKey != "from-keyring" {
		t.Fatalf("API key = %q, want keyring value", cred.APIKey)
	}
	if userInfo == nil || userInfo.UserName != "file-user" {
		t.Fatalf("user info = %+v, want config value", userInfo)
	}
}

func TestLoadCredentialFallsBackToLocalFileWhenKeyringNotFound(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	seedLocalCredential(t, "from-local")
	saveTestConfig(t, "from-legacy")

	cred, userInfo, err := LoadCredential(CredentialName)
	if err != nil {
		t.Fatalf("LoadCredential: %v", err)
	}
	if cred.APIKey != "from-local" {
		t.Fatalf("API key = %q, want local fallback value", cred.APIKey)
	}
	if userInfo == nil || userInfo.UserName != "file-user" {
		t.Fatalf("user info = %+v, want config value", userInfo)
	}
}

func TestLoadCredentialReadsLegacyConfigFallback(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	saveTestConfig(t, "legacy-file-key")

	cred, userInfo, err := LoadCredential(CredentialName)
	if err != nil {
		t.Fatalf("LoadCredential: %v", err)
	}
	if cred.APIKey != "legacy-file-key" {
		t.Fatalf("API key = %q, want legacy config value", cred.APIKey)
	}
	if userInfo == nil || userInfo.UserID != "file-id" {
		t.Fatalf("user info = %+v, want legacy config value", userInfo)
	}
}

func TestLoadCredentialFallsBackOnKeyringError(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInitWithError(errors.New("keyring locked"))
	seedLocalCredential(t, "from-local")
	saveTestConfig(t, "from-legacy")

	cred, _, err := LoadCredential(CredentialName)
	if err != nil {
		t.Fatalf("LoadCredential: %v", err)
	}
	if cred.APIKey != "from-local" {
		t.Fatalf("API key = %q, want local fallback value", cred.APIKey)
	}
}

func TestLoadCredentialLogsDebugOnKeyringError(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInitWithError(errors.New("keyring locked"))
	seedLocalCredential(t, "from-local")

	var logs bytes.Buffer
	oldLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(oldLogger) })

	// Default logging must stay quiet; the fallback diagnostic is debug-only.
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if _, _, err := LoadCredential(CredentialName); err != nil {
		t.Fatalf("LoadCredential: %v", err)
	}
	if got := logs.String(); got != "" {
		t.Fatalf("warning log = %q, want no output at default level", got)
	}

	logs.Reset()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if _, _, err := LoadCredential(CredentialName); err != nil {
		t.Fatalf("LoadCredential: %v", err)
	}
	if got := logs.String(); !strings.Contains(got, "falling back to local file") {
		t.Fatalf("debug log = %q, want keyring fallback diagnostic", got)
	}
}

func TestStoreCredentialFallsBackToLocalFileOnKeyringFailure(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	disableKeyringRetryDelay(t)
	resetFallbackWarning(t)
	keyringErr := errors.New("keyring locked")
	keyring.MockInitWithError(keyringErr)
	saveTestConfig(t, "stale-legacy-key")

	var storeErr error
	out := captureStderr(t, func() {
		storeErr = StoreCredential(CredentialName, &Credential{APIKey: "new-local-key"}, &UserInfo{UserName: "local-user"})
	})
	if storeErr != nil {
		t.Fatalf("StoreCredential: %v", storeErr)
	}
	cred, err := loadLocalCredential()
	if err != nil || cred == nil || cred.APIKey != "new-local-key" {
		t.Fatalf("local credential = (%+v, %v), want new-local-key", cred, err)
	}
	if !strings.Contains(out, "Warning:") {
		t.Fatalf("stderr warning = %q, want a fallback warning", out)
	}
	path, err := credentialFilePath()
	if err != nil {
		t.Fatalf("credential file path: %v", err)
	}
	if !strings.Contains(out, path) {
		t.Fatalf("stderr warning = %q, want it to mention %q", out, path)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, ok := cfg[credentialsKey]; ok {
		t.Fatalf("legacy config still contains credentials after fallback write: %#v", cfg[credentialsKey])
	}
	if _, ok := cfg[userInfoKey]; !ok {
		t.Fatal("fallback write did not persist user info")
	}
	if got, loaded, loadErr := LoadCredential(CredentialName); loadErr != nil || loaded == nil || got.APIKey != "new-local-key" {
		t.Fatalf("LoadCredential = (%+v, %+v, %v), want fallback credential", got, loaded, loadErr)
	}

	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatalf("stat local credential: %v", statErr)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("local credential mode = %#o, want 0600", got)
		}
		dirInfo, statErr := os.Stat(filepath.Dir(path))
		if statErr != nil {
			t.Fatalf("stat fallback dir: %v", statErr)
		}
		if got := dirInfo.Mode().Perm(); got != 0o700 {
			t.Fatalf("fallback dir mode = %#o, want 0700", got)
		}
	}
	assertNoCredentialTempFiles(t)
}

func TestStoreCredentialWarnsOnlyOnceForFallback(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	disableKeyringRetryDelay(t)
	resetFallbackWarning(t)
	keyring.MockInitWithError(errors.New("keyring locked"))

	first := captureStderr(t, func() {
		if err := StoreCredential(CredentialName, &Credential{APIKey: "first-key"}, nil); err != nil {
			t.Fatalf("first StoreCredential: %v", err)
		}
	})
	if !strings.Contains(first, "Warning:") {
		t.Fatalf("first fallback stderr = %q, want a warning", first)
	}
	second := captureStderr(t, func() {
		if err := StoreCredential(CredentialName, &Credential{APIKey: "second-key"}, nil); err != nil {
			t.Fatalf("second StoreCredential: %v", err)
		}
	})
	if second != "" {
		t.Fatalf("second fallback stderr = %q, want no second warning", second)
	}
}

func TestStoreCredentialRetriesKeyringBeforeSucceeding(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	disableKeyringRetryDelay(t)
	resetFallbackWarning(t)
	keyring.MockInit()
	seedLocalCredential(t, "old-local-key")
	saveTestConfig(t, "old-legacy-key")

	oldSet := keyringSet
	attempts := 0
	keyringSet = func(service, user, password string) error {
		attempts++
		if attempts < keyringSetAttempts {
			return errors.New("transient keyring failure")
		}
		return oldSet(service, user, password)
	}
	t.Cleanup(func() { keyringSet = oldSet })

	var storeErr error
	out := captureStderr(t, func() {
		storeErr = StoreCredential(CredentialName, &Credential{APIKey: "keyring-key"}, nil)
	})
	if storeErr != nil {
		t.Fatalf("StoreCredential: %v", storeErr)
	}
	if attempts != keyringSetAttempts {
		t.Fatalf("keyring.Set attempts = %d, want %d", attempts, keyringSetAttempts)
	}
	if out != "" {
		t.Fatalf("stderr = %q, want no fallback warning after transient retry succeeded", out)
	}
	if cred, err := loadLocalCredential(); err != nil || cred != nil {
		t.Fatalf("local credential = (%+v, %v); want removed after keyring success", cred, err)
	}
	localCredentialMissing(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, ok := cfg[credentialsKey]; ok {
		t.Fatalf("legacy config still contains credentials after keyring write: %#v", cfg[credentialsKey])
	}
	assertNoCredentialTempFiles(t)
	blob, err := keyring.Get(CredentialName, "Credentials")
	if err != nil {
		t.Fatalf("read keyring: %v", err)
	}
	cred, ok := decodeCredential(blob)
	if !ok || cred.APIKey != "keyring-key" {
		t.Fatalf("keyring credential = %+v, want keyring-key", cred)
	}
}

func TestStoreCredentialFallsBackWhenKeyringProbeUnavailable(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, false)
	disableKeyringRetryDelay(t)
	resetFallbackWarning(t)
	keyring.MockInitWithError(errors.New("keyring must not be called"))

	var storeErr error
	captureStderr(t, func() {
		storeErr = StoreCredential(CredentialName, &Credential{APIKey: "file-key"}, nil)
	})
	if storeErr != nil {
		t.Fatalf("StoreCredential: %v", storeErr)
	}
	cred, err := loadLocalCredential()
	if err != nil || cred == nil || cred.APIKey != "file-key" {
		t.Fatalf("local credential = (%+v, %v), want file-key", cred, err)
	}
	got, _, loadErr := LoadCredential(CredentialName)
	if loadErr != nil || got == nil || got.APIKey != "file-key" {
		t.Fatalf("LoadCredential = (%+v, %v), want file-key", got, loadErr)
	}
}

func TestStoreCredentialTightensExistingFallbackFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix 0600 permission bits through FileMode")
	}
	isolateStoreHome(t)
	setKeyringAvailable(t, false)
	disableKeyringRetryDelay(t)
	resetFallbackWarning(t)
	path, err := credentialFilePath()
	if err != nil {
		t.Fatalf("credential file path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fallback dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"api_key":"old"}`), 0o644); err != nil {
		t.Fatalf("seed legacy fallback file: %v", err)
	}

	captureStderr(t, func() {
		if err := StoreCredential(CredentialName, &Credential{APIKey: "new"}, nil); err != nil {
			t.Fatalf("StoreCredential: %v", err)
		}
	})
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat fallback file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("local credential mode = %#o, want tightened 0600", got)
	}
	assertNoCredentialTempFiles(t)
}

func TestDeleteCredentialClearsKeyringLocalFileAndConfig(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	seedLocalCredential(t, "local-key")
	saveTestConfig(t, "legacy-key")
	if err := keyring.Set(CredentialName, "Credentials", encodeCredential(&Credential{APIKey: "keyring-key"})); err != nil {
		t.Fatalf("seed keyring: %v", err)
	}

	if err := DeleteCredential(CredentialName); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}
	if _, err := keyring.Get(CredentialName, "Credentials"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("keyring Get error = %v, want ErrNotFound", err)
	}
	localCredentialMissing(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, ok := cfg[credentialsKey]; ok {
		t.Fatal("config still contains credentials after logout")
	}
	if _, ok := cfg[userInfoKey]; ok {
		t.Fatal("config still contains user info after logout")
	}
}

func TestDeleteCredentialReportsKeyringFailureButStillClearsLocal(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyringErr := errors.New("keyring locked")
	keyring.MockInitWithError(keyringErr)
	seedLocalCredential(t, "local-key")
	saveTestConfig(t, "file-key")

	err := DeleteCredential(CredentialName)
	if !errors.Is(err, keyringErr) {
		t.Fatalf("DeleteCredential error = %v, want wrapped keyring error", err)
	}
	localCredentialMissing(t)
	cfg, loadErr := config.Load()
	if loadErr != nil {
		t.Fatalf("load config: %v", loadErr)
	}
	if _, ok := cfg[credentialsKey]; ok {
		t.Fatal("config credential was not cleared after logout")
	}
	if _, ok := cfg[userInfoKey]; ok {
		t.Fatal("config user info was not cleared after logout")
	}
}

func TestDeleteCredentialIgnoresNotFound(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()

	if err := DeleteCredential(CredentialName); err != nil {
		t.Fatalf("DeleteCredential on absent stores: %v", err)
	}
	localCredentialMissing(t)
}
