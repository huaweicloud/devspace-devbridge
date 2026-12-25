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

// maxStdinAPIKeyBytes limits how much piped stdin is read.
const maxStdinAPIKeyBytes = 4096

// errStdinAPIKeyTooLong reports oversized stdin.
var errStdinAPIKeyTooLong = errors.New(i18n.T(i18n.Msg.Auth.APIKeyTooLong))

// EnvAPIKey returns HW_API_KEY with surrounding whitespace removed.
func EnvAPIKey() string {
	return strings.TrimSpace(os.Getenv(envHWAPIKey))
}

// IsTerminal reports whether f is an interactive terminal.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fd := f.Fd()
	return term.IsTerminal(int(fd)) || isatty.IsCygwinTerminal(fd)
}

// ResolveLoginAPIKey prefers flag, then env, then non-terminal stdin.
// An empty result means use the existing credential or browser login.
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
	// Read one byte past the limit to reject oversized input.
	body, err := io.ReadAll(io.LimitReader(stdin, maxStdinAPIKeyBytes+1))
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Auth.MissingAPIKey), err)
	}
	if len(body) > maxStdinAPIKeyBytes {
		return "", errStdinAPIKeyTooLong
	}
	return strings.TrimSpace(string(body)), nil
}
