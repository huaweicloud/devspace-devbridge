/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"encoding/base64"
	"errors"
	"fmt"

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

// Credential storage prefers the OS keyring. The config file is used only
// when the keyring backend is unavailable.
var keyringAvailable = keyringBackendUsable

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

// StoreCredential persists the credential and optional user info for the named account.
func StoreCredential(name string, cred *Credential, userInfo *UserInfo) error {
	blob := encodeCredential(cred)

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Auth.LoadConfigFailed), err)
	}

	if keyringAvailable() {
		if err := keyring.Set(name, "Credentials", blob); err != nil {
			return fmt.Errorf("store credential in keyring: %w", err)
		}
		delete(cfg, credentialsKey)
	} else {
		cfg[credentialsKey] = credToMap(cred)
	}

	if userInfo != nil {
		cfg[userInfoKey] = userInfoToMap(userInfo)
	}

	return config.Save(cfg)
}

// LoadCredential returns the stored credential and user info for the named account.
func LoadCredential(name string) (*Credential, *UserInfo, error) {
	cfgCred, cfgUserInfo := loadFromConfig()
	if keyringAvailable() {
		blob, err := keyring.Get(name, "Credentials")
		if err != nil {
			if errors.Is(err, keyring.ErrNotFound) {
				return nil, nil, fmt.Errorf("%s", i18n.T(i18n.Msg.Auth.NoCredential))
			}
			return nil, nil, fmt.Errorf("load credential from keyring: %w", err)
		}
		if cred, ok := decodeCredential(blob); ok && cred.APIKey != "" {
			return cred, cfgUserInfo, nil
		}
		return nil, nil, fmt.Errorf("%s", i18n.T(i18n.Msg.Auth.NoCredential))
	}

	if cfgCred != nil {
		return cfgCred, cfgUserInfo, nil
	}
	return nil, nil, fmt.Errorf("%s", i18n.T(i18n.Msg.Auth.NoCredential))
}

// DeleteCredential removes the stored credential and user info for the named account.
func DeleteCredential(name string) error {
	var keyringErr error
	if keyringAvailable() {
		if err := keyring.Delete(name, "Credentials"); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			keyringErr = err
		}
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	delete(cfg, credentialsKey)
	delete(cfg, userInfoKey)
	if err := config.Save(cfg); err != nil {
		return err
	}
	if keyringErr != nil {
		return fmt.Errorf("delete credential from keyring: %w", keyringErr)
	}
	return nil
}

func credToMap(cred *Credential) map[string]any {
	return map[string]any{
		"api_key": cred.APIKey,
	}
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
