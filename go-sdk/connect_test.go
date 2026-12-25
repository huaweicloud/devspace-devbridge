/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/httpclient"
)

func TestConnectAbortDecisionRetriesHostOffline(t *testing.T) {
	d := newTestDevbridge()
	state := &connectRetryState{}
	probeCalls := 0
	decision := d.connectAbortDecision(context.Background(), "abcd2345", state,
		func(context.Context, string) (bool, error) {
			probeCalls++
			return false, nil
		})

	if decision(fmt.Errorf("SSH client connect failed: %w", ErrHostOffline)) {
		t.Fatal("host offline must be retried, not abort Connect")
	}
	if probeCalls != 0 {
		t.Fatalf("host offline must not trigger the tunnel existence probe, calls = %d", probeCalls)
	}
}

func TestConnectAbortDecisionTunnelNotFound(t *testing.T) {
	errTunnelNotFound := fmt.Errorf("SSH client connect failed: %w", ErrTunnelNotFound)
	tests := []struct {
		name             string
		everConnected    bool
		probe            func(context.Context, string) (bool, error)
		wantStop         bool
		wantProbeCalls   int
		wantTunnelExists bool
	}{
		{
			name:          "ever connected retries without probe",
			everConnected: true,
			probe: func(context.Context, string) (bool, error) {
				return false, errors.New("probe must not run")
			},
			wantStop:       false,
			wantProbeCalls: 0,
		},
		{
			name: "probe confirms tunnel exists",
			probe: func(context.Context, string) (bool, error) {
				return true, nil
			},
			wantStop:         false,
			wantProbeCalls:   1,
			wantTunnelExists: true,
		},
		{
			name: "probe reports tunnel missing",
			probe: func(context.Context, string) (bool, error) {
				return false, nil
			},
			wantStop:       true,
			wantProbeCalls: 1,
		},
		{
			name: "probe fails",
			probe: func(context.Context, string) (bool, error) {
				return false, errors.New("REST unavailable")
			},
			wantStop:       true,
			wantProbeCalls: 1,
		},
		{
			name:           "no probe available",
			probe:          nil,
			wantStop:       true,
			wantProbeCalls: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDevbridge()
			state := &connectRetryState{everConnected: tc.everConnected}
			calls := 0
			var probe func(context.Context, string) (bool, error)
			if tc.probe != nil {
				probe = func(ctx context.Context, tunnelID string) (bool, error) {
					calls++
					return tc.probe(ctx, tunnelID)
				}
			}
			decision := d.connectAbortDecision(context.Background(), "abcd2345", state, probe)
			if got := decision(errTunnelNotFound); got != tc.wantStop {
				t.Fatalf("shouldStop = %v, want %v", got, tc.wantStop)
			}
			if calls != tc.wantProbeCalls {
				t.Fatalf("probe calls = %d, want %d", calls, tc.wantProbeCalls)
			}
			if state.tunnelExists != tc.wantTunnelExists {
				t.Fatalf("tunnelExists = %v, want %v", state.tunnelExists, tc.wantTunnelExists)
			}
		})
	}
}

func TestConnectAbortDecisionCachesPositiveTunnelProbe(t *testing.T) {
	d := newTestDevbridge()
	state := &connectRetryState{}
	calls := 0
	decision := d.connectAbortDecision(context.Background(), "abcd2345", state,
		func(context.Context, string) (bool, error) {
			calls++
			return true, nil
		})

	for i := 0; i < 3; i++ {
		if decision(ErrTunnelNotFound) {
			t.Fatalf("call %d: retryable tunnel-not-found must not abort", i+1)
		}
	}
	if calls != 1 {
		t.Fatalf("probe calls = %d, want 1 (positive result must be cached)", calls)
	}
}

func TestConnectAbortDecisionTerminalAndTransientErrors(t *testing.T) {
	d := newTestDevbridge()
	state := &connectRetryState{}
	decision := d.connectAbortDecision(context.Background(), "abcd2345", state,
		func(context.Context, string) (bool, error) {
			t.Fatal("probe must not run for non-tunnel-not-found errors")
			return false, nil
		})

	tests := []struct {
		name     string
		err      error
		wantStop bool
	}{
		{"quota exceeded", fmt.Errorf("wrapped: %w", ErrQuotaExceeded), true},
		{"upgrade required", fmt.Errorf("wrapped: %w", &UpgradeRequiredError{Message: "upgrade"}), true},
		{"auth failed", fmt.Errorf("wrapped: %w", &AuthFailedError{StatusCode: http.StatusUnauthorized}), true},
		{"transient network error", errors.New("connection reset"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := decision(tc.err); got != tc.wantStop {
				t.Fatalf("shouldStop = %v, want %v", got, tc.wantStop)
			}
		})
	}
}

func TestProbeTunnelExists(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantExists bool
		wantErr    bool
	}{
		{"existing tunnel", http.StatusOK, `{}`, true, false},
		{
			"missing tunnel business error",
			http.StatusNotFound,
			`{"error":{"code":"10002","message":"tunnel not found"}}`,
			false,
			false,
		},
		{
			"server failure",
			http.StatusInternalServerError,
			`{"error":{"code":"500","message":"boom"}}`,
			false,
			true,
		},
		{
			"other business error",
			http.StatusBadRequest,
			`{"error":{"code":"10001","message":"bad request"}}`,
			false,
			true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotKey string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotKey = r.Header.Get("X-API-Key")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			d := newTestDevbridge()
			d.apiKey = "test-api-key"
			d.api = httpclient.New("test-api-key", srv.URL, srv.Client(), d.logger)

			exists, err := d.probeTunnelExists(context.Background(), "abcd2345")
			if (err != nil) != tc.wantErr {
				t.Fatalf("probeTunnelExists() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if exists != tc.wantExists {
				t.Fatalf("probeTunnelExists() exists = %v, want %v", exists, tc.wantExists)
			}
			if gotPath != "/v1/tunnels/abcd2345" {
				t.Fatalf("probe path = %q, want %q", gotPath, "/v1/tunnels/abcd2345")
			}
			if gotKey != "test-api-key" {
				t.Fatalf("probe X-API-Key = %q, want %q", gotKey, "test-api-key")
			}
		})
	}
}

func TestProbeTunnelExistsWithoutRESTCredential(t *testing.T) {
	d := newTestDevbridge()
	d.apiKey = ""

	exists, err := d.probeTunnelExists(context.Background(), "abcd2345")
	if exists {
		t.Fatal("probe without REST credentials must not report an existing tunnel")
	}
	if !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("probeTunnelExists() err = %v, want ErrMissingAPIKey", err)
	}
}
