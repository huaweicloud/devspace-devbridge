/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/renameio/v2/maybe"
	"github.com/zalando/go-keyring"

	"huawei.com/devbridge/internal/config"
	"huawei.com/devbridge/internal/i18n"
)

// CredentialName is the keyring service name under which devbridge credentials are stored.
const CredentialName = "HWCLOUD"

const (
	credentialsKey = "credentials"
	userInfoKey    = "user-info"
)

const (
	// keyringSetAttempts bounds keyring write retries.
	keyringSetAttempts = 3
	credentialFileName = "credentials"
)

// Credential storage prefers the OS keyring, then the local fallback file.
var (
	keyringAvailable     = keyringBackendUsable
	keyringSet           = keyring.Set
	keyringGet           = keyring.Get
	keyringDelete        = keyring.Delete
	keyringSetRetryDelay = 20 * time.Millisecond
	fallbackWarned       atomic.Bool
)

// credentialFilePath returns the local fallback credential file.
func credentialFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".huawei", "devbridge", credentialFileName), nil
}

func encodeCredential(cred *Credential) string {
	return base64.StdEncoding.EncodeToString([]byte(cred.APIKey))
}

func decodeCredential(blob string) (*Credential, bool) {
	data, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return nil, false
	}
	return &Credential{APIKey: string(data)}, true
}

func setKeyringWithRetry(name, blob string) error {
	var err error
	for attempt := 1; attempt <= keyringSetAttempts; attempt++ {
		if err = keyringSet(name, "Credentials", blob); err == nil {
			return nil
		}
		if isKeyringBackendUnavailable(err) {
			break
		}
		if attempt == keyringSetAttempts {
			break
		}
		slog.Debug("keyring write failed, retrying", "attempt", attempt, "err", err)
		time.Sleep(keyringSetRetryDelay * time.Duration(attempt))
	}
	return err
}

// writeLocalCredential writes the fallback credential with owner-only permissions.
func writeLocalCredential(cred *Credential) (string, error) {
	path, err := credentialFilePath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	if err := maybe.WriteFile(path, []byte(cred.APIKey), 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func loadLocalCredential() (*Credential, error) {
	path, err := credentialFilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	apiKey := strings.TrimSpace(string(data))
	if apiKey == "" {
		return nil, nil
	}
	return &Credential{APIKey: apiKey}, nil
}

func removeLocalCredential() error {
	path, err := credentialFilePath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func warnKeyringFallback(path string) {
	if !fallbackWarned.Swap(true) {
		_, _ = fmt.Fprintln(os.Stderr, fmt.Sprintf(i18n.T(i18n.Msg.Auth.KeyringFallbackWarning), path))
	}
}

// StoreCredential persists the credential and optional user info for the named account.
func StoreCredential(name string, cred *Credential, userInfo *UserInfo) error {
	if cred == nil || cred.APIKey == "" {
		return fmt.Errorf("%s", i18n.T(i18n.Msg.Auth.MissingAPIKey))
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Auth.LoadConfigFailed), err)
	}
	if userInfo != nil {
		cfg[userInfoKey] = userInfoToMap(userInfo)
	}

	if keyringAvailable() {
		if err := setKeyringWithRetry(name, encodeCredential(cred)); err == nil {
			cleanupErr := removeLocalCredential()
			delete(cfg, credentialsKey)
			if err := config.Save(cfg); err != nil {
				return err
			}
			if cleanupErr != nil {
				return fmt.Errorf("remove local credential fallback: %w", cleanupErr)
			}
			return nil
		}
	}

	path, err := writeLocalCredential(cred)
	if err != nil {
		return fmt.Errorf("store credential in local file: %w", err)
	}
	warnKeyringFallback(path)
	// Drop any legacy copy of the credential.
	delete(cfg, credentialsKey)
	if err := config.Save(cfg); err != nil {
		return err
	}
	return nil
}

func loadKeyringCredential(name string) *Credential {
	if !keyringAvailable() {
		return nil
	}
	blob, err := keyringGet(name, "Credentials")
	if err != nil {
		if !errors.Is(err, keyring.ErrNotFound) {
			slog.Debug("failed to read credential from system keyring; falling back to local file", "err", err)
		}
		return nil
	}
	cred, ok := decodeCredential(blob)
	if !ok || cred.APIKey == "" {
		slog.Warn("credential in system keyring is invalid; trying local fallback")
		return nil
	}
	return cred
}

// LoadCredential returns the stored credential and user info for the named account.
func LoadCredential(name string) (*Credential, *UserInfo, error) {
	cfgCred, cfgUserInfo := loadFromConfig()
	cred := loadKeyringCredential(name)
	if cred == nil {
		local, err := loadLocalCredential()
		if err != nil {
			slog.Warn("failed to read local credential file", "err", err)
		}
		cred = local
	}

	// Legacy credentials written to config.yaml by older versions.
	if cred == nil {
		cred = cfgCred
	}
	if cred == nil || cred.APIKey == "" {
		return nil, nil, fmt.Errorf("%s", i18n.T(i18n.Msg.Auth.NoCredential))
	}
	return cred, cfgUserInfo, nil
}

// DeleteCredential removes the stored credential and user info for the named account.
func DeleteCredential(name string) error {
	var errs []error
	if keyringAvailable() {
		if err := keyringDelete(name, "Credentials"); err != nil && !errors.Is(err, keyring.ErrNotFound) && !isKeyringBackendUnavailable(err) {
			errs = append(errs, fmt.Errorf("delete credential from keyring: %w", err))
		}
	}
	if err := removeLocalCredential(); err != nil {
		errs = append(errs, fmt.Errorf("remove local credential file: %w", err))
	}
	if err := clearConfigCredential(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func clearConfigCredential() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	delete(cfg, credentialsKey)
	delete(cfg, userInfoKey)
	return config.Save(cfg)
}

func userInfoToMap(userInfo *UserInfo) map[string]any {
	return map[string]any{
		"user_name": userInfo.UserName,
		"user_id":   userInfo.UserID,
	}
}

func parseCredAndUserFromMap(cfg map[string]any) (*Credential, *UserInfo) {
	var cred *Credential
	if v, ok := cfg[credentialsKey]; ok {
		if m, ok := v.(map[string]any); ok {
			cred = &Credential{
				APIKey: getString(m, "api_key"),
			}
		}
	}
	var userInfo *UserInfo
	if v, ok := cfg[userInfoKey]; ok {
		if m, ok := v.(map[string]any); ok {
			userInfo = &UserInfo{
				UserName: getString(m, "user_name"),
				UserID:   getString(m, "user_id"),
			}
		}
	}
	return cred, userInfo
}

func getString(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func loadFromConfig() (*Credential, *UserInfo) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil
	}
	return parseCredAndUserFromMap(cfg)
}
