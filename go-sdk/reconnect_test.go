/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestReconnectDelay(t *testing.T) {
	tests := []struct {
		name  string
		count int
		want  time.Duration
	}{
		{"zero-never-zero", 0, 3 * time.Second},
		{"negative-never-zero", -3, 3 * time.Second},
		{"first-failure", 1, 3 * time.Second},
		{"second-failure", 2, 6 * time.Second},
		{"third-failure", 3, 12 * time.Second},
		{"fourth-failure", 4, 24 * time.Second},
		{"fifth-capped", 5, 30 * time.Second},
		{"capped", 100, 30 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reconnectDelay(tt.count); got != tt.want {
				t.Fatalf("reconnectDelay(%d) = %v, want %v", tt.count, got, tt.want)
			}
		})
	}
}

func TestReconnectLoopExhaustsHostOffline(t *testing.T) {
	d := newTestDevbridge()
	state := &connectRetryState{}
	attempts := 0
	var waits []time.Duration

	err := d.reconnectLoop(context.Background(), func() (bool, error) {
		attempts++
		return false, fmt.Errorf("SSH client connect failed: %w", ErrHostOffline)
	}, reconnectDecision{
		shouldStop: d.connectAbortDecision(context.Background(), "abcd2345", state, nil),
		wait: func(_ context.Context, delay time.Duration) error {
			waits = append(waits, delay)
			return nil
		},
	})

	if attempts != maxReconnectAttempts {
		t.Fatalf("attempts = %d, want %d", attempts, maxReconnectAttempts)
	}
	wantWaits := []time.Duration{3 * time.Second, 6 * time.Second, 12 * time.Second, 24 * time.Second}
	if !slices.Equal(waits, wantWaits) {
		t.Fatalf("waits = %v, want %v", waits, wantWaits)
	}
	if !errors.Is(err, ErrHostOffline) {
		t.Fatalf("exhausted error must wrap ErrHostOffline, got %v", err)
	}
}

func TestReconnectLoopStopsWhenTunnelProbeFails(t *testing.T) {
	d := newTestDevbridge()
	state := &connectRetryState{}
	attempts, waits := 0, 0

	err := d.reconnectLoop(context.Background(), func() (bool, error) {
		attempts++
		return false, fmt.Errorf("SSH client connect failed: %w", ErrTunnelNotFound)
	}, reconnectDecision{
		shouldStop: d.connectAbortDecision(context.Background(), "abcd2345", state,
			func(context.Context, string) (bool, error) {
				return false, errors.New("probe unavailable")
			}),
		wait: func(context.Context, time.Duration) error {
			waits++
			return nil
		},
	})

	if !errors.Is(err, ErrTunnelNotFound) {
		t.Fatalf("error = %v, want ErrTunnelNotFound", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (probe failure must fail fast)", attempts)
	}
	if waits != 0 {
		t.Fatalf("waits = %d, want 0 (no backoff on probe failure)", waits)
	}
}

func TestGatewayRejectedErrorTreatsHostOfflineAsRetryable(t *testing.T) {
	if gatewayRejectedError(ErrHostOffline) {
		t.Fatal("host offline must be retryable")
	}
	for _, err := range []error{
		ErrQuotaExceeded,
		ErrTunnelNotFound,
		&UpgradeRequiredError{Message: "upgrade"},
	} {
		if !gatewayRejectedError(err) {
			t.Fatalf("gatewayRejectedError(%v) = false, want true", err)
		}
	}
}
