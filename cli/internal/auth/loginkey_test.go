/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"errors"
	"io"
	"os"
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
		stdinIsNil bool
		want       string
	}{
		{name: "flag wins over env and stdin", flagKey: "flag-key", envKey: "env-key", stdin: "stdin-key", want: "flag-key"},
		{name: "env wins over stdin", envKey: "env-key", stdin: "stdin-key", want: "env-key"},
		{name: "stdin used when piped", stdin: "stdin-key", want: "stdin-key"},
		{name: "stdin ignored on terminal", stdin: "stdin-key", stdinIsTTY: true, want: ""},
		{name: "nil stdin", stdinIsNil: true, want: ""},
		{name: "no source", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdin io.Reader = strings.NewReader(tt.stdin)
			if tt.stdinIsNil {
				stdin = nil
			}
			got, err := ResolveLoginAPIKey(tt.flagKey, tt.envKey, stdin, tt.stdinIsTTY)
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
		{name: "whitespace only means no key", stdin: "\n\t \r\n", want: ""},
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

func TestResolveLoginAPIKeyStdinLimit(t *testing.T) {
	atLimit := strings.Repeat("a", maxStdinAPIKeyBytes)
	got, err := ResolveLoginAPIKey("", "", strings.NewReader(atLimit), false)
	if err != nil {
		t.Fatalf("ResolveLoginAPIKey() error = %v for a key at the limit", err)
	}
	if got != atLimit {
		t.Fatalf("ResolveLoginAPIKey() returned %d bytes, want %d", len(got), len(atLimit))
	}

	tooLong := strings.Repeat("a", maxStdinAPIKeyBytes+1)
	if _, err := ResolveLoginAPIKey("", "", strings.NewReader(tooLong), false); !errors.Is(err, errStdinAPIKeyTooLong) {
		t.Fatalf("ResolveLoginAPIKey() error = %v, want errStdinAPIKeyTooLong", err)
	}
}

func TestEnvAPIKey(t *testing.T) {
	t.Setenv(envHWAPIKey, "  env-key  ")
	if got := EnvAPIKey(); got != "env-key" {
		t.Fatalf("EnvAPIKey() = %q, want %q", got, "env-key")
	}
	if cred := loadFromEnv(); cred == nil || cred.APIKey != "env-key" {
		t.Fatalf("loadFromEnv() = %+v, want trimmed env key", cred)
	}
	t.Setenv(envHWAPIKey, "")
	if got := EnvAPIKey(); got != "" {
		t.Fatalf("EnvAPIKey() = %q, want empty", got)
	}
	if cred := loadFromEnv(); cred != nil {
		t.Fatalf("loadFromEnv() = %+v, want nil for empty env", cred)
	}
}

func TestIsTerminal(t *testing.T) {
	if IsTerminal(nil) {
		t.Fatal("IsTerminal(nil) = true, want false")
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer r.Close()
	defer w.Close()
	if IsTerminal(r) {
		t.Fatal("IsTerminal(pipe) = true, want false")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) {
	return 0, errors.New("boom")
}

var _ io.Reader = errReader{}
