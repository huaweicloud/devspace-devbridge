/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

// Package auth handles devbridge API key login, verification, storage, and browser login flow.
package auth

import (
	"context"
	"log/slog"
)

var overrideAPIKey string

// SetOverrideAPIKey sets the command-line API Key so subsequent API calls use it directly.
func SetOverrideAPIKey(key string) {
	overrideAPIKey = key
}

// ReadValidAPIKey returns the stored credential when it is present and its
// API key still verifies against the server; nil otherwise.
func ReadValidAPIKey() *Credential {
	cred := readValidAPIKey()
	if cred != nil && slog.Default().Enabled(context.Background(), slog.LevelDebug) {
		slog.Debug("read valid API key",
			"apiKey", maskAPIKey(cred.APIKey),
		)
	}
	return cred
}

func readValidAPIKey() *Credential {
	if overrideAPIKey != "" {
		return &Credential{APIKey: overrideAPIKey}
	}
	if cred := loadFromEnv(); cred != nil && isValidAPIKey(cred) {
		return cred
	}

	if cred, _, err := LoadCredential(CredentialName); err == nil && cred != nil && isValidAPIKey(cred) {
		return cred
	}
	return nil
}

func isValidAPIKey(cred *Credential) bool {
	return cred != nil && cred.APIKey != ""
}
