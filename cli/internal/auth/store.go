/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"encoding/base64"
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

	if keyringBackendUsable() {
		if err := keyring.Set(name, "Credentials", blob); err == nil {
			delete(cfg, credentialsKey)
		} else {
			cfg[credentialsKey] = credToMap(cred)
		}
	} else {
		// No session bus (headless/service environment): skip the D-Bus
		// keyring entirely instead of autolaunching leak-prone daemons, and
		// store the credential in the config file.
		cfg[credentialsKey] = credToMap(cred)
	}

	if userInfo != nil {
		cfg[userInfoKey] = userInfoToMap(userInfo)
	}

	return config.Save(cfg)
}

// LoadCredential returns the stored credential and user info for the named account.
func LoadCredential(name string) (*Credential, *UserInfo, error) {

	var cred *Credential
	if keyringBackendUsable() {
		if blob, err := keyring.Get(name, "Credentials"); err == nil && blob != "" {
			if c, ok := decodeCredential(blob); ok {
				cred = c
			}
		}
	}

	cfgCred, cfgUserInfo := loadFromConfig()
	if cred == nil {
		cred = cfgCred
	}
	if cred == nil {
		return nil, nil, fmt.Errorf("%s", i18n.T(i18n.Msg.Auth.NoCredential))
	}

	return cred, cfgUserInfo, nil
}

// DeleteCredential removes the stored credential and user info for the named account.
func DeleteCredential(name string) error {
	if keyringBackendUsable() {
		_ = keyring.Delete(name, "Credentials")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	delete(cfg, credentialsKey)
	delete(cfg, userInfoKey)
	return config.Save(cfg)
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
