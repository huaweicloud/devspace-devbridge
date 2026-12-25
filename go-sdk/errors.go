/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/httpclient"
	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/i18n"
)

// ErrMissingAPIKey is returned when no API key was configured.
var ErrMissingAPIKey = errors.New("missing API key: set it via Config.APIKey or HW_API_KEY env var")

// ErrAuthFailed is the sentinel for terminal authentication failures (expired
// or invalid token/API key). It is matched with errors.Is so the reconnect loop
// aborts immediately instead of treating the failure as a retriable network flap.
var ErrAuthFailed = errors.New("authentication failed")

// AuthFailedError carries the authentication detail while still unwrapping to
// ErrAuthFailed. StatusCode is the handshake HTTP status when the failure
// happened during the WebSocket handshake (401/403), or 0 for other paths.
type AuthFailedError struct {
	StatusCode int
	Message    string
}

func (e *AuthFailedError) Error() string {
	base := i18n.T(i18n.MsgAuthFailed)
	if detail := strings.TrimSpace(e.Message); detail != "" {
		return fmt.Sprintf("%s: %s", base, detail)
	}
	return base
}

// Unwrap lets errors.Is(err, ErrAuthFailed) succeed.
func (e *AuthFailedError) Unwrap() error { return ErrAuthFailed }

// ErrTunnelNotFound reports a tunnel that does not exist (or was closed).
var ErrTunnelNotFound = errors.New("tunnel not found")

// ErrDuplicateHost reports a duplicate host registration on the same tunnel.
var ErrDuplicateHost = errors.New("host already connected for this tunnel")

// ErrQuotaExceeded reports an exhausted account quota (tunnels or concurrent connections).
var ErrQuotaExceeded = errors.New("account quota exceeded")

// QuotaExceededError carries the gateway's retry hint from a WebSocket 4001
// close reason (for example "retry after 1s"). It unwraps to ErrQuotaExceeded
// so errors.Is keeps matching; the reconnect loop still treats quota rejection
// as terminal, and callers can read RetryAfter to decide when to retry.
type QuotaExceededError struct {
	RetryAfter time.Duration
	Reason     string
}

func (e *QuotaExceededError) Error() string {
	reason := strings.TrimSpace(e.Reason)
	if e.RetryAfter > 0 {
		hint := fmt.Sprintf(i18n.T(i18n.MsgQuotaExceededRetryAfter), e.RetryAfter.String())
		if reason == "" {
			return fmt.Sprintf("%s (%s)", ErrQuotaExceeded.Error(), hint)
		}
		if strings.Contains(reason, e.RetryAfter.String()) {
			// The reason already ends with the backoff hint (for example
			// "too many concurrent connections; retry after 1s"), so the
			// wait duration is already on the wire; a separate hint suffix
			// would duplicate it.
			return fmt.Sprintf("%s (%s)", ErrQuotaExceeded.Error(), reason)
		}
		return fmt.Sprintf("%s (%s: %s)", ErrQuotaExceeded.Error(), hint, reason)
	}
	if reason != "" {
		return fmt.Sprintf("%s: %s", ErrQuotaExceeded.Error(), reason)
	}
	return ErrQuotaExceeded.Error()
}

// Unwrap lets errors.Is(err, ErrQuotaExceeded) succeed.
func (e *QuotaExceededError) Unwrap() error { return ErrQuotaExceeded }

// ErrInvalidTunnelID reports a tunnel id that failed validation.
var ErrInvalidTunnelID = errors.New("invalid tunnel id")

// ErrInvalidTunnelName reports a tunnel name that failed validation.
var ErrInvalidTunnelName = errors.New(
	"invalid tunnel name: only Chinese characters, letters, digits, " +
		"hyphens, length 1-64")

// ErrInvalidTunnelDescription reports a tunnel description that failed validation.
var ErrInvalidTunnelDescription = errors.New(
	"invalid tunnel description: only Chinese characters, letters, digits, " +
		"length 0-64")

// ErrInvalidPort reports a port outside the 1-65535 range.
var ErrInvalidPort = errors.New("invalid port number: must be 1-65535")

// ErrInvalidProtocol reports a protocol other than http, https or auto.
var ErrInvalidProtocol = errors.New("invalid protocol: must be http, https, or auto")

// ErrInvalidScope reports a token scope other than host or connect.
var ErrInvalidScope = errors.New("invalid token scope: must be host or connect")

// APIError represents a business error returned by the server.
type APIError = httpclient.APIError

// IsAPIError reports whether err is an APIError and returns its code.
func IsAPIError(err error) (string, bool) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code, true
	}
	return "", false
}

// UpgradeRequiredError indicates the server rejected a request because the
// client version is below the required minimum (HTTP 426 Upgrade Required).
type UpgradeRequiredError = httpclient.UpgradeRequiredError

// IsUpgradeRequired reports whether err indicates an upgrade-required response.
func IsUpgradeRequired(err error) bool {
	var ue *UpgradeRequiredError
	return errors.As(err, &ue)
}
