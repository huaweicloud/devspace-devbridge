/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/i18n"
)

// Reconnect backoff shared by Host and Connect.
const (
	backoffShiftCap      = 4 // exponent cap: 3s<<4 = 48s clamped to 30s max
	maxReconnectAttempts = 5
	baseReconnectDelay   = 3 * time.Second
	maxReconnectDelay    = 30 * time.Second
)

// reconnectSession runs one session attempt; connected reports whether it became usable.
type reconnectSession func() (connected bool, err error)

// reconnectDecision customizes each reconnect iteration: shouldStop reports a
// non-recoverable error, onConnected runs after a session connects, and
// onReconnect runs before the backoff wait.
type reconnectDecision struct {
	shouldStop  func(err error) bool
	onConnected func()
	onReconnect func(err error)
	// wait pauses before the next attempt; nil uses waitReconnectDelay.
	wait func(ctx context.Context, delay time.Duration) error
}

// reconnectLoop runs session attempts with exponential backoff until ctx is
// canceled, a stop error occurs, or maxReconnectAttempts consecutive failures
// are exhausted. A connected session resets the failure count; cancellation returns nil.
func (d *Devbridge) reconnectLoop(ctx context.Context, run reconnectSession, decision reconnectDecision) error {
	consecutiveFailures := 0
	for {
		connected, err := run()
		if ctx.Err() != nil {
			return nil
		}
		if decision.shouldStop != nil && decision.shouldStop(err) {
			return err
		}
		if connected {
			consecutiveFailures = 0
			if decision.onConnected != nil {
				decision.onConnected()
			}
		} else {
			consecutiveFailures++
		}
		if consecutiveFailures >= maxReconnectAttempts {
			d.logger.Debug("reconnect exhausted", "maxAttempts", maxReconnectAttempts, "err", err)
			return fmt.Errorf(i18n.T(i18n.MsgReconnectExhausted), maxReconnectAttempts, err)
		}

		if decision.onReconnect != nil {
			decision.onReconnect(err)
		}

		wait := decision.wait
		if wait == nil {
			wait = waitReconnectDelay
		}
		if err := wait(ctx, reconnectDelay(consecutiveFailures)); err != nil {
			return nil
		}
	}
}

// waitReconnectDelay waits for delay or returns the context error when canceled.
func waitReconnectDelay(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// reconnectDelay returns the exponential backoff for the nth consecutive failure:
// 3s base, doubling, capped at 30s. Non-positive counts use the base delay.
func reconnectDelay(failureCount int) time.Duration {
	if failureCount < 1 {
		failureCount = 1
	}
	shift := min(failureCount-1, backoffShiftCap)
	return min(baseReconnectDelay<<uint(shift), maxReconnectDelay)
}

// gatewayRejectedError reports whether err is a terminal gateway rejection
// (quota exceeded, tunnel not found, or upgrade required); duplicate host and
// host offline are handled by the caller as retryable.
func gatewayRejectedError(err error) bool {
	// A tunnel whose Host has not registered yet exists: host offline is
	// transient and stays retryable for both Host and Connect.
	if errors.Is(err, ErrHostOffline) {
		return false
	}
	if errors.Is(err, ErrQuotaExceeded) || errors.Is(err, ErrTunnelNotFound) {
		return true
	}
	// CLI version below the gateway minimum (HTTP 426): retrying cannot change
	// the version, so stop immediately rather than entering a retry storm.
	return IsUpgradeRequired(err)
}
