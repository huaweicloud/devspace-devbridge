/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const expectedSubprotocolCount = 2 // devbridge-v1 + jwt-token

func TestParseSSHCloseError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{
			name: "quota exceeded",
			err:  websocket.CloseError{Code: closeCodeQuotaExceeded, Reason: "quota exceeded for account 1"},
			want: ErrQuotaExceeded,
		},
		{
			name: "tunnel not found",
			err:  websocket.CloseError{Code: closeCodeTunnelNotFound, Reason: "tunnel abc not found"},
			want: ErrTunnelNotFound,
		},
		{
			name: "duplicate host",
			err:  websocket.CloseError{Code: closeCodeDuplicateHost, Reason: "tunnel abc already registered"},
			want: ErrDuplicateHost,
		},
		{
			name: "unknown close code passes through",
			err:  websocket.CloseError{Code: websocket.StatusInternalError, Reason: "connect session failed"},
			want: websocket.CloseError{Code: websocket.StatusInternalError, Reason: "connect session failed"},
		},
		{
			name: "policy violation mapping for concurrent connections over quota",
			err:  websocket.CloseError{Code: websocket.StatusPolicyViolation, Reason: "too many concurrent connections"},
			want: ErrQuotaExceeded,
		},
		{
			name: "non close error passes through",
			err:  errors.New("some other error"),
			want: errors.New("some other error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseSSHCloseError(tt.err)
			assertCloseErrorEqual(t, got, tt.want)
		})
	}
}

// assertCloseErrorEqual compares a parseSSHCloseError result against the
// wanted error: sentinel errors match via errors.Is, other errors by value
// or CloseError structure.
func assertCloseErrorEqual(t *testing.T, got, want error) {
	t.Helper()
	if errors.Is(want, ErrQuotaExceeded) ||
		errors.Is(want, ErrTunnelNotFound) ||
		errors.Is(want, ErrDuplicateHost) {
		if !errors.Is(got, want) {
			t.Fatalf("parseSSHCloseError() = %v, want %v", got, want)
		}
		return
	}

	var gotCE, wantCE websocket.CloseError
	gotOK := errors.As(got, &gotCE)
	wantOK := errors.As(want, &wantCE)
	if !gotOK && !wantOK {
		if got.Error() != want.Error() {
			t.Fatalf("parseSSHCloseError() = %q, want %q", got, want)
		}
		return
	}
	if gotOK != wantOK || gotCE != wantCE {
		t.Fatalf("parseSSHCloseError() = %v (AsCloseErr=%v), want %v (AsCloseErr=%v)", got, gotOK, want, wantOK)
	}
}

func TestParseSSHCloseErrorRetryAfter(t *testing.T) {
	err := parseSSHCloseError(websocket.CloseError{Code: closeCodeQuotaExceeded, Reason: "retry after 1s"})
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("errors.Is(err, ErrQuotaExceeded) = false, err = %v", err)
	}
	var quotaErr *QuotaExceededError
	if !errors.As(err, &quotaErr) {
		t.Fatalf("errors.As(err, *QuotaExceededError) = false, err = %v", err)
	}
	if quotaErr.RetryAfter != time.Second {
		t.Fatalf("RetryAfter = %v, want 1s", quotaErr.RetryAfter)
	}
	if !strings.Contains(err.Error(), "1s") {
		t.Fatalf("error message %q does not surface the suggested wait", err.Error())
	}
}

func TestParseSSHCloseErrorAlwaysTyped(t *testing.T) {
	// A 4001 close without a backoff hint must still return the typed error
	// so callers can rely on errors.As; RetryAfter falls back to 0.
	err := parseSSHCloseError(websocket.CloseError{
		Code:   closeCodeQuotaExceeded,
		Reason: "quota exceeded for account 1",
	})
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("errors.Is(err, ErrQuotaExceeded) = false, err = %v", err)
	}
	var quotaErr *QuotaExceededError
	if !errors.As(err, &quotaErr) {
		t.Fatalf("errors.As(err, *QuotaExceededError) = false, err = %v", err)
	}
	if quotaErr.RetryAfter != 0 {
		t.Fatalf("RetryAfter = %v, want 0", quotaErr.RetryAfter)
	}
}

func TestParsePolicyViolationAlwaysTyped(t *testing.T) {
	// Old gateways send 1008 + "too many concurrent connections" without a
	// trailing retry hint; the typed error must still be returned.
	err := parseSSHCloseError(websocket.CloseError{
		Code:   websocket.StatusPolicyViolation,
		Reason: "too many concurrent connections",
	})
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("errors.Is(err, ErrQuotaExceeded) = false, err = %v", err)
	}
	var quotaErr *QuotaExceededError
	if !errors.As(err, &quotaErr) {
		t.Fatalf("errors.As(err, *QuotaExceededError) = false, err = %v", err)
	}
	if quotaErr.RetryAfter != 0 {
		t.Fatalf("RetryAfter = %v, want 0", quotaErr.RetryAfter)
	}
}

func TestQuotaExceededErrorNoDuplicateHint(t *testing.T) {
	// When the close reason already carries the backoff phrase, the wait
	// duration must appear only once in the error string.
	err := &QuotaExceededError{
		RetryAfter: time.Second,
		Reason:     "too many concurrent connections; retry after 1s",
	}
	if got := strings.Count(err.Error(), "1s"); got != 1 {
		t.Fatalf("error message %q mentions the wait duration %d times, want 1", err.Error(), got)
	}
	if !strings.Contains(err.Error(), "too many concurrent connections") {
		t.Fatalf("error message %q does not preserve the close reason", err.Error())
	}
}

func TestQuotaExceededErrorHintWithoutReason(t *testing.T) {
	err := &QuotaExceededError{RetryAfter: 2 * time.Second}
	if !strings.Contains(err.Error(), "2s") {
		t.Fatalf("error message %q does not surface the suggested wait", err.Error())
	}
}

func TestParseRetryAfterHeader(t *testing.T) {
	tests := []struct {
		name string
		v    string
		want time.Duration
	}{
		{name: "delay seconds", v: "3", want: 3 * time.Second},
		{name: "padded seconds", v: " 12 ", want: 12 * time.Second},
		{name: "http-date form unsupported", v: "Wed, 21 Oct 2026 07:28:00 GMT", want: 0},
		{name: "negative", v: "-1", want: 0},
		{name: "empty", v: "", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseRetryAfterHeader(tt.v); got != tt.want {
				t.Fatalf("parseRetryAfterHeader(%q) = %v, want %v", tt.v, got, tt.want)
			}
		})
	}
}

func TestNoteDialAttemptRetryAfter(t *testing.T) {
	d := New(Config{})
	resp := &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": []string{"5"}},
		Body:       io.NopCloser(strings.NewReader("too many concurrent connections")),
	}
	_, retryAfter, ok := d.noteDialAttempt(resp, 0)
	if !ok {
		t.Fatalf("noteDialAttempt() ok = false, want true")
	}
	if retryAfter != 5*time.Second {
		t.Fatalf("noteDialAttempt() retryAfter = %v, want 5s", retryAfter)
	}

	resp2 := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader("")),
	}
	if _, _, ok := d.noteDialAttempt(resp2, 0); ok {
		t.Fatalf("noteDialAttempt() ok = true for non-429 response, want false")
	}
}

func TestSleepBeforeRetryHonorsRetryAfter(t *testing.T) {
	// The pause must never be shorter than the gateway-suggested interval.
	start := time.Now()
	if err := sleepBeforeRetry(context.Background(), 0, 30*time.Millisecond); err != nil {
		t.Fatalf("sleepBeforeRetry() = %v", err)
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Fatalf("sleepBeforeRetry() waited %v, want >= 30ms", elapsed)
	}

	if err := sleepBeforeRetry(context.Background(), 0, 0); err != nil {
		t.Fatalf("sleepBeforeRetry() = %v", err)
	}
}

func TestParseSSHCloseErrorPolicyViolationRetryAfter(t *testing.T) {
	err := parseSSHCloseError(websocket.CloseError{
		Code:   websocket.StatusPolicyViolation,
		Reason: "Too many concurrent connections; retry after 2s",
	})
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("errors.Is(err, ErrQuotaExceeded) = false, err = %v", err)
	}
	var quotaErr *QuotaExceededError
	if !errors.As(err, &quotaErr) {
		t.Fatalf("errors.As(err, *QuotaExceededError) = false, err = %v", err)
	}
	if quotaErr.RetryAfter != 2*time.Second {
		t.Fatalf("RetryAfter = %v, want 2s", quotaErr.RetryAfter)
	}
	if !strings.Contains(quotaErr.Error(), "Too many concurrent connections") {
		t.Fatalf("error message %q does not preserve the close reason", quotaErr.Error())
	}
}

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		name   string
		reason string
		want   time.Duration
		ok     bool
	}{
		{name: "plain duration", reason: "retry after 1s", want: time.Second, ok: true},
		{name: "prefix text", reason: "too many concurrent connections; retry after 2s", want: 2 * time.Second, ok: true},
		{name: "trailing period", reason: "retry after 1s.", want: time.Second, ok: true},
		{name: "trailing parenthesis", reason: "too many concurrent connections; retry after 2s)", want: 2 * time.Second, ok: true},
		{name: "missing hint", reason: "account quota exceeded", ok: false},
		{name: "invalid duration", reason: "retry after soon", ok: false},
		{name: "zero duration", reason: "retry after 0s", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseRetryAfter(tt.reason)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("parseRetryAfter(%q) = (%v, %v), want (%v, %v)", tt.reason, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestBuildWSHeader(t *testing.T) {
	hdr, sub := buildWSHeader("jwt-token", "api-key", http.Header{
		"User-Agent": []string{"devbridge-cli/test (Linux/amd64; stable)"},
	})

	if got := hdr.Get("X-API-Key"); got != "api-key" {
		t.Fatalf("X-API-Key = %q, want %q", got, "api-key")
	}
	if got := hdr.Get("User-Agent"); got != "devbridge-cli/test (Linux/amd64; stable)" {
		t.Fatalf("User-Agent = %q, want version header injected", got)
	}
	if len(sub) != expectedSubprotocolCount || sub[0] != subprotocolDevBridge || sub[1] != "jwt-token" {
		t.Fatalf("subprotocols = %v, want [%q jwt-token]", sub, subprotocolDevBridge)
	}

	// A nil extra map adds nothing and keeps the header minimal.
	hdr2, _ := buildWSHeader("", "api-key", nil)
	if _, ok := hdr2["User-Agent"]; ok {
		t.Fatalf("nil extra headers must not add User-Agent, got %v", hdr2)
	}
	if hdr2.Get("X-API-Key") != "api-key" {
		t.Fatalf("X-API-Key = %q, want %q", hdr2.Get("X-API-Key"), "api-key")
	}
}
