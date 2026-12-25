/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"fmt"
	"io"
	"os"
	"strings"

	"huawei.com/devbridge/internal/i18n"
)

// maxStdinAPIKeyBytes bounds how much of a piped stdin is read while resolving
// the login key, so that an accidental large stream cannot exhaust memory.
const maxStdinAPIKeyBytes = 4096

// EnvAPIKey returns the API key supplied through the HW_API_KEY environment
// variable, with surrounding whitespace removed.
//
// Passing the key through the environment keeps it out of shell history and
// process arguments.
func EnvAPIKey() string {
	return strings.TrimSpace(os.Getenv(envHWAPIKey))
}

// IsTerminal reports whether f refers to an interactive terminal. A nil file or
// any stat failure is treated as non-interactive, which is the safe default: a
// key is only read from stdin when the input is piped.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// ResolveLoginAPIKey resolves the API key used by `auth login`.
//
// Priority: explicit --api-key flag > HW_API_KEY environment variable > piped
// stdin (only when stdin is not an interactive terminal). The environment and
// stdin sources avoid putting the secret into process argv, where other local
// users could read it via ps or /proc/<pid>/cmdline.
//
// An empty key returned with a nil error means no source provided the key; the
// caller then falls back to an already stored credential or browser login.
func ResolveLoginAPIKey(flagKey, envKey string, stdin io.Reader, stdinIsTerminal bool) (string, error) {
	if key := strings.TrimSpace(flagKey); key != "" {
		return key, nil
	}
	if key := strings.TrimSpace(envKey); key != "" {
		return key, nil
	}
	if stdinIsTerminal || stdin == nil {
		return "", nil
	}
	body, err := io.ReadAll(io.LimitReader(stdin, maxStdinAPIKeyBytes))
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Auth.MissingAPIKey), err)
	}
	return strings.TrimSpace(string(body)), nil
}
