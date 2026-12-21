/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestResolveLoginAPIKeyPriority(t *testing.T) {
	tests := []struct {
		name       string
		flagKey    string
		envKey     string
		stdin      string
		stdinIsTTY bool
		want       string
	}{
		{name: "flag wins over env and stdin", flagKey: "flag-key", envKey: "env-key", stdin: "stdin-key", want: "flag-key"},
		{name: "env wins over stdin", envKey: "env-key", stdin: "stdin-key", want: "env-key"},
		{name: "stdin used when piped", stdin: "stdin-key", want: "stdin-key"},
		{name: "stdin ignored on terminal", stdin: "stdin-key", stdinIsTTY: true, want: ""},
		{name: "no source", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveLoginAPIKey(tt.flagKey, tt.envKey, strings.NewReader(tt.stdin), tt.stdinIsTTY)
			if err != nil {
				t.Fatalf("ResolveLoginAPIKey() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("ResolveLoginAPIKey() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveLoginAPIKeyTrimsWhitespace(t *testing.T) {
	tests := []struct {
		name    string
		flagKey string
		envKey  string
		stdin   string
		want    string
	}{
		{name: "flag", flagKey: "  key-flag\n", want: "key-flag"},
		{name: "env", envKey: "\tkey-env  ", want: "key-env"},
		{name: "stdin trailing newline", stdin: "key-stdin\n", want: "key-stdin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveLoginAPIKey(tt.flagKey, tt.envKey, strings.NewReader(tt.stdin), false)
			if err != nil {
				t.Fatalf("ResolveLoginAPIKey() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("ResolveLoginAPIKey() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveLoginAPIKeyReadError(t *testing.T) {
	if _, err := ResolveLoginAPIKey("", "", errReader{}, false); err == nil {
		t.Fatal("expected error from failing stdin, got nil")
	}
}

func TestResolveLoginAPIKeyNilStdin(t *testing.T) {
	got, err := ResolveLoginAPIKey("", "", nil, false)
	if err != nil {
		t.Fatalf("ResolveLoginAPIKey() error = %v", err)
	}
	if got != "" {
		t.Fatalf("ResolveLoginAPIKey() = %q, want empty", got)
	}
}

func TestIsTerminalNilFile(t *testing.T) {
	if IsTerminal(nil) {
		t.Fatal("IsTerminal(nil) = true, want false")
	}
}

func TestEnvAPIKey(t *testing.T) {
	t.Setenv(envHWAPIKey, "  env-key  ")
	if got := EnvAPIKey(); got != "env-key" {
		t.Fatalf("EnvAPIKey() = %q, want %q", got, "env-key")
	}
	t.Setenv(envHWAPIKey, "")
	if got := EnvAPIKey(); got != "" {
		t.Fatalf("EnvAPIKey() = %q, want empty", got)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) {
	return 0, errors.New("boom")
}

var _ io.Reader = errReader{}
