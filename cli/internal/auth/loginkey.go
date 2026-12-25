/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mattn/go-isatty"
	"golang.org/x/term"

	"huawei.com/devbridge/internal/i18n"
)

// maxStdinAPIKeyBytes bounds how much of piped stdin is read while resolving
// the login key, so an accidental large stream cannot exhaust memory.
const maxStdinAPIKeyBytes = 4096

// errStdinAPIKeyTooLong reports stdin that exceeds maxStdinAPIKeyBytes.
var errStdinAPIKeyTooLong = errors.New(i18n.T(i18n.Msg.Auth.APIKeyTooLong))

// EnvAPIKey returns the API key supplied through the HW_API_KEY environment
// variable, with surrounding whitespace removed. Keeping the key in the
// environment avoids exposing it in shell history or process arguments.
func EnvAPIKey() string {
	return strings.TrimSpace(os.Getenv(envHWAPIKey))
}

// IsTerminal reports whether f refers to an interactive terminal.
//
// A nil file is treated as non-interactive. stdin is only read automatically
// when it is not a terminal, so an ordinary interactive `devbridge auth login`
// never blocks waiting for piped input.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fd := f.Fd()
	return term.IsTerminal(int(fd)) || isatty.IsCygwinTerminal(fd)
}

// ResolveLoginAPIKey resolves the API key used by `auth login`.
//
// Priority: explicit --api-key flag > HW_API_KEY environment variable > piped
// stdin (only when stdin is not an interactive terminal). Environment and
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
	// Read one byte past the limit so oversized stdin is rejected instead of
	// being silently truncated into a different (and invalid) API key.
	body, err := io.ReadAll(io.LimitReader(stdin, maxStdinAPIKeyBytes+1))
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Auth.MissingAPIKey), err)
	}
	if len(body) > maxStdinAPIKeyBytes {
		return "", errStdinAPIKeyTooLong
	}
	return strings.TrimSpace(string(body)), nil
}
