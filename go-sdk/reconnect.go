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

// Reconnect tuning shared by Host and Connect. Both session loops use the
// same exponential backoff so a service behaves consistently whether it is
// hosting a tunnel or connecting to one.
const (
	backoffShiftCap      = 4 // exponent cap: 3s<<4 = 48s clamped to 30s max
	maxReconnectAttempts = 5
	baseReconnectDelay   = 3 * time.Second
	maxReconnectDelay    = 30 * time.Second
)

// reconnectSession is a single attempt to establish and run one session.
// connected reports whether the session reached a usable state before ending
// (host: relay channels accepted; connect: forwarding established).
type reconnectSession func() (connected bool, err error)

// reconnectDecision lets callers customize per-iteration behavior:
//   - shouldStop reports a non-recoverable error that must abort immediately
//     (e.g. quota exceeded, tunnel not found, duplicate host before first connect).
//     It runs before state updates, so callbacks reading pre-iteration state
//     (like everConnected) see the previous session's value.
//   - onConnected runs once a session connects (before the failure counter resets).
//   - onReconnect runs before waiting for the backoff delay (e.g. status output).
type reconnectDecision struct {
	shouldStop  func(err error) bool
	onConnected func()
	onReconnect func(err error)
}

// reconnectLoop runs session attempts with exponential backoff (3s base,
// doubling, capped at 30s) until ctx is canceled, a stop error occurs, or
// maxReconnectAttempts consecutive failures are exhausted.
//
// The first attempt runs immediately; failures are counted consecutively and
// reset once a session connects. On ctx cancellation it returns nil.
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

		// A reused timer (instead of time.After in the loop) avoids leaking
		// a fresh Timer object every iteration before GC can collect it.
		timer := time.NewTimer(reconnectDelay(consecutiveFailures))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// reconnectDelay returns the exponential backoff for the nth consecutive
// failure: base 3s doubling each time, capped at 30s. A zero (or negative)
// count is clamped to the base delay so a session that connected and then
// dropped does not trigger an infinite no-interval reconnect storm.
func reconnectDelay(failureCount int) time.Duration {
	if failureCount < 1 {
		failureCount = 1
	}
	shift := min(failureCount-1, backoffShiftCap)
	return min(baseReconnectDelay<<uint(shift), maxReconnectDelay)
}

// gatewayRejectedError reports whether err is a terminal gateway rejection
// (quota exceeded or tunnel not found) that must not be retried.
// Duplicate host is deliberately excluded: Host treats it as fatal only
// before the first successful connect, and retriable afterwards.
func gatewayRejectedError(err error) bool {
	if errors.Is(err, ErrQuotaExceeded) || errors.Is(err, ErrTunnelNotFound) {
		return true
	}
	// CLI version below the gateway minimum (HTTP 426): retrying cannot change
	// the version, so stop immediately rather than entering a retry storm.
	return IsUpgradeRequired(err)
}
