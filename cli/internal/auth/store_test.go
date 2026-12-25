/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"errors"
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

func TestKeyringTakesPriorityOverConfig(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	saveTestConfig(t, "from-file")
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

func TestKeyringAvailableDoesNotFallBackToConfig(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	saveTestConfig(t, "stale-file-key")

	cred, _, err := LoadCredential(CredentialName)
	if err == nil || cred != nil {
		t.Fatalf("LoadCredential = (%+v, %v), want no credential without config fallback", cred, err)
	}
}

func TestLoadCredentialReportsKeyringErrorWithoutConfigFallback(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyringErr := errors.New("keyring locked")
	keyring.MockInitWithError(keyringErr)
	saveTestConfig(t, "stale-file-key")

	cred, _, err := LoadCredential(CredentialName)
	if !errors.Is(err, keyringErr) {
		t.Fatalf("LoadCredential error = %v, want wrapped keyring error", err)
	}
	if cred != nil {
		t.Fatalf("LoadCredential returned %+v, want nil credential", cred)
	}
}

func TestStoreCredentialDoesNotFallBackOnKeyringFailure(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyringErr := errors.New("keyring locked")
	keyring.MockInitWithError(keyringErr)

	err := StoreCredential(CredentialName, &Credential{APIKey: "new-key"}, nil)
	if !errors.Is(err, keyringErr) {
		t.Fatalf("StoreCredential error = %v, want wrapped keyring error", err)
	}
	cfgCred, _ := loadFromConfig()
	if cfgCred != nil {
		t.Fatalf("keyring failure wrote config credential: %+v", cfgCred)
	}
}

func TestStoreCredentialFallsBackToConfigOnlyWhenKeyringUnavailable(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, false)
	keyring.MockInitWithError(errors.New("keyring must not be called"))

	if err := StoreCredential(CredentialName, &Credential{APIKey: "file-key"}, nil); err != nil {
		t.Fatalf("StoreCredential: %v", err)
	}
	cfgCred, _ := loadFromConfig()
	if cfgCred == nil || cfgCred.APIKey != "file-key" {
		t.Fatalf("config credential = %+v, want file-key", cfgCred)
	}
	cred, _, err := LoadCredential(CredentialName)
	if err != nil || cred == nil || cred.APIKey != "file-key" {
		t.Fatalf("LoadCredential = (%+v, %v), want file-key", cred, err)
	}
}

func TestStoreCredentialClearsConfigCredentialOnKeyringSuccess(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	saveTestConfig(t, "old-file-key")

	if err := StoreCredential(CredentialName, &Credential{APIKey: "keyring-key"}, nil); err != nil {
		t.Fatalf("StoreCredential: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, ok := cfg[credentialsKey]; ok {
		t.Fatalf("config still contains credentials after keyring write: %#v", cfg[credentialsKey])
	}
	blob, err := keyring.Get(CredentialName, "Credentials")
	if err != nil {
		t.Fatalf("read keyring: %v", err)
	}
	cred, ok := decodeCredential(blob)
	if !ok || cred.APIKey != "keyring-key" {
		t.Fatalf("keyring credential = %+v, want keyring-key", cred)
	}
}

func TestDeleteCredentialClearsKeyringAndConfig(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyring.MockInit()
	saveTestConfig(t, "file-key")
	if err := keyring.Set(CredentialName, "Credentials", encodeCredential(&Credential{APIKey: "keyring-key"})); err != nil {
		t.Fatalf("seed keyring: %v", err)
	}

	if err := DeleteCredential(CredentialName); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}
	if _, err := keyring.Get(CredentialName, "Credentials"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("keyring Get error = %v, want ErrNotFound", err)
	}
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

func TestDeleteCredentialReportsKeyringFailure(t *testing.T) {
	isolateStoreHome(t)
	setKeyringAvailable(t, true)
	keyringErr := errors.New("keyring locked")
	keyring.MockInitWithError(keyringErr)
	saveTestConfig(t, "file-key")

	err := DeleteCredential(CredentialName)
	if !errors.Is(err, keyringErr) {
		t.Fatalf("DeleteCredential error = %v, want wrapped keyring error", err)
	}
	cfg, loadErr := config.Load()
	if loadErr != nil {
		t.Fatalf("load config: %v", loadErr)
	}
	if _, ok := cfg[credentialsKey]; ok {
		t.Fatal("config credential was not cleared after logout")
	}
}
