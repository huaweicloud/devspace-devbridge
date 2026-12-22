/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/microsoft/dev-tunnels-ssh/src/go/ssh"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/i18n"
)

const (
	subprotocolDevBridge = "devbridge-v1"

	// Dial timing: handshake timeout, retry backoff base and cap.
	dialHandshakeTimeout = 30 * time.Second
	dialRetryBaseDelay   = 1 * time.Second
	dialRetryMaxDelay    = 30 * time.Second
	relayChannelType     = "relay"

	// Application close codes (RFC 6455 private range 4000-4999) sent by the
	// gateway to signal business errors. Keep the numeric values in sync with
	// the relay-gateway side.
	closeCodeQuotaExceeded  websocket.StatusCode = 4001
	closeCodeTunnelNotFound websocket.StatusCode = 4002
	closeCodeDuplicateHost  websocket.StatusCode = 4003

	// ANSI color codes for user-facing terminal output
	colorCyan   = "\033[36m"
	colorYellow = "\033[33m"
	colorReset  = "\033[0m"
)

// sessionParams bundles the inputs shared by a host/connect session: the
// WebSocket dial target and handshake, plus the tunnel and ports context.
// Grouping them avoids an unwieldy per-session function signature.
type sessionParams struct {
	wsURL        string
	sniHost      string
	header       http.Header
	subprotocols []string
	tunnelID     string
	ports        []int
}

// buildWSHeader builds the WebSocket handshake header.
//
// Authentication is exclusive:
//   - JWT: passed via Sec-WebSocket-Protocol
//   - API Key: passed via the X-API-Key header
func buildWSHeader(jwtToken, apiKey string, extra http.Header) (http.Header, []string) {
	header := http.Header{}
	subprotocols := []string{subprotocolDevBridge}
	if apiKey != "" {
		header.Set("X-API-Key", apiKey)
	}
	if jwtToken != "" {
		subprotocols = append(subprotocols, jwtToken)
	}
	for k, vs := range extra {
		for _, v := range vs {
			header.Add(k, v)
		}
	}
	return header, subprotocols
}

// dialWebSocket establishes a WebSocket connection, converts it to a net.Conn, and retries with backoff.
func (d *Devbridge) dialWebSocket(
	ctx context.Context, params sessionParams, maxRetries int,
) (net.Conn, error) {
	dialCtx, dialCancel := context.WithTimeout(ctx, dialHandshakeTimeout)
	defer dialCancel()

	conn, err := d.dialWithRetry(dialCtx, params.wsURL, &websocket.DialOptions{
		HTTPClient:   d.getWSHTTPClient(params.sniHost),
		HTTPHeader:   params.header,
		Subprotocols: params.subprotocols,
	}, maxRetries)
	if err != nil {
		return nil, err
	}
	return websocket.NetConn(ctx, conn, websocket.MessageBinary), nil
}

// getWSHTTPClient returns the HTTP client used for the WebSocket handshake.
// Key detail: DialContext is overridden to dial the gateway address, with TLS SNI set to sniHost.
func (d *Devbridge) getWSHTTPClient(sniHost string) *http.Client {
	dialer := &net.Dialer{}
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS12,
				MaxVersion:         tls.VersionTLS13,
				ServerName:         sniHost,
				ClientSessionCache: d.tlsSessionCache,
			},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, d.gatewayAddr)
			},
		},
	}
}

// dialWithRetry dials the WebSocket with exponential backoff and retries.
// terminalDialStatus maps an HTTP dial-response status that cannot be fixed
// by retrying (409 duplicate host, 401/403 bad credentials, 426 upgrade
// required) to its typed error, consuming the response body. It returns nil
// for statuses that should be retried (or when no response accompanied the
// dial error).
func (d *Devbridge) terminalDialStatus(resp *http.Response) error {
	if resp == nil {
		return nil
	}
	switch resp.StatusCode {
	case http.StatusConflict:
		// 409 Conflict: this tunnel already has a host
		closeRespBody(resp)
		return ErrDuplicateHost
	case http.StatusUnauthorized, http.StatusForbidden:
		// 401/403: expired or invalid credentials. Terminal — retrying cannot
		// fix the token.
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			d.logger.Debug("dial auth-error body read failed", "err", err)
		}
		closeRespBody(resp)
		return &AuthFailedError{StatusCode: resp.StatusCode, Message: gatewayMessage(body)}
	case http.StatusUpgradeRequired:
		// 426: CLI version below the gateway minimum. Terminal — retrying
		// does not change the version.
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			d.logger.Debug("dial upgrade-error body read failed", "err", err)
		}
		closeRespBody(resp)
		return &UpgradeRequiredError{Message: gatewayMessage(body)}
	default:
		// Retryable status (or transport error): fall through to the retry loop.
	}
	return nil
}

// closeRespBody closes a dial response body, logging at debug level: the
// dial already failed at this point, so a close error carries no extra
// information worth surfacing.
func closeRespBody(resp *http.Response) {
	if err := resp.Body.Close(); err != nil {
		// Best-effort body release on the error path; see the caller comments.
		_ = err
	}
}

// noteDialAttempt reports the first-attempt failure status to the user:
// a 429 surfaces the gateway's rejection reason and honors a Retry-After
// response header (delay-seconds form) as the wait hint for the next dial;
// anything else logs the generic retrying notice.
func (d *Devbridge) noteDialAttempt(resp *http.Response, attempt int) (error, time.Duration, bool) {
	if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			d.logger.Debug("dial 429 body read failed", "err", err)
		}
		retryAfter := parseRetryAfterHeader(resp.Header.Get("Retry-After"))
		closeRespBody(resp)
		reason := strings.TrimSpace(string(body))
		if attempt == 0 {
			d.statusf(i18n.T(i18n.MsgGatewayRejected), reason)
		}
		return fmt.Errorf(i18n.T(i18n.MsgGatewayRejected429), reason), retryAfter, true
	}
	if attempt == 0 {
		d.statusln(i18n.T(i18n.MsgConnectionFailedRetrying))
	}
	return nil, 0, false
}

// parseRetryAfterHeader converts a `Retry-After` response header in the
// delay-seconds form into a duration. The HTTP-date form is not understood
// and yields 0, letting callers fall back to their own backoff.
func parseRetryAfterHeader(v string) time.Duration {
	sec, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || sec <= 0 {
		return 0
	}
	return time.Duration(sec) * time.Second
}

// sleepBeforeRetry waits for the exponential backoff (with random jitter)
// between dial attempts, honoring ctx cancellation. A positive retryAfter
// (from a 429 Retry-After header) raises the wait floor: the pause is never
// shorter than the gateway-suggested interval. The timer is stopped on
// cancellation so nothing is left firing into the void.
func sleepBeforeRetry(ctx context.Context, attempt int, retryAfter time.Duration) error {
	delay := min(dialRetryBaseDelay*time.Duration(1<<uint(attempt)), dialRetryMaxDelay)
	jittered := time.Duration(rand.Int64N(int64(delay)))
	if retryAfter > jittered {
		jittered = retryAfter
	}
	timer := time.NewTimer(jittered)
	select {
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-timer.C:
	}
	return nil
}

func (d *Devbridge) dialWithRetry(
	ctx context.Context, url string, opts *websocket.DialOptions, maxRetries int,
) (*websocket.Conn, error) {
	var lastErr error
	var lastResp *http.Response
	for attempt := 0; attempt <= maxRetries; attempt++ {
		d.logger.Debug("WebSocket handshake attempt",
			"attempt", attempt+1, "maxRetries", maxRetries, "url", url)

		conn, resp, err := websocket.Dial(ctx, url, opts)
		if err == nil {
			d.logger.Debug("WebSocket handshake succeeded", "attempt", attempt+1, "url", url)
			return conn, nil
		}
		lastErr = err
		if resp != nil {
			lastResp = resp
		}

		if terminal := d.terminalDialStatus(resp); terminal != nil {
			return nil, terminal
		}

		var retryAfter time.Duration
		if replaced, ra, ok := d.noteDialAttempt(resp, attempt); ok {
			lastErr = replaced
			retryAfter = ra
		}

		if attempt == maxRetries {
			break
		}

		if err := sleepBeforeRetry(ctx, attempt, retryAfter); err != nil {
			return nil, fmt.Errorf(i18n.T(i18n.MsgDialCancelled), err)
		}
	}
	finalErr := lastErr
	if suffix := respMetaSuffix(lastResp); suffix != "" {
		finalErr = fmt.Errorf("%w%s", lastErr, suffix)
	}
	return nil, fmt.Errorf(i18n.T(i18n.MsgDialFailedRetries), maxRetries, finalErr)
}

// respMetaSuffix returns a user-facing origin suffix for a failed handshake
// response, or the empty string when the response never reached the gateway (no
// X-Served-By header). A nil response has no headers and also yields "".
func respMetaSuffix(resp *http.Response) string {
	if resp == nil || resp.Header.Get("X-Served-By") == "" {
		return ""
	}
	return fmt.Sprintf(i18n.T(i18n.MsgWSResponseOrigin),
		resp.Header.Get("X-Served-By"), resp.Header.Get("X-Request-Id"))
}

// sshTraceFunc returns a trace function that logs SSH protocol events: errors
// at error level, everything else at debug level.
func sshTraceFunc(logger *slog.Logger) ssh.TraceFunc {
	if logger == nil {
		return nil
	}
	return func(level ssh.TraceLevel, eventID int, message string) {
		lvl := slog.LevelDebug
		if level == ssh.TraceLevelError {
			lvl = slog.LevelError
		}
		logger.LogAttrs(context.Background(), lvl, "ssh trace",
			slog.Int("eventID", eventID),
			slog.String("msg", message))
	}
}

// parseSSHCloseError extracts a typed business error from a WebSocket close
// error. Two wire formats are recognised:
//   - application close codes 4001/4002/4003 (designed protocol)
//   - close code 1008 (StatusPolicyViolation) carrying a reason text, which is
//     what the gateway currently sends before the application codes land
func parseSSHCloseError(err error) error {
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		return err
	}
	switch ce.Code {
	case closeCodeQuotaExceeded:
		// Always return the typed error so callers can rely on errors.As:
		// RetryAfter stays 0 when the reason carries no backoff hint.
		delay, _ := parseRetryAfter(ce.Reason)
		return &QuotaExceededError{RetryAfter: delay, Reason: ce.Reason}
	case closeCodeTunnelNotFound:
		return ErrTunnelNotFound
	case closeCodeDuplicateHost:
		return ErrDuplicateHost
	case websocket.StatusPolicyViolation:
		return parsePolicyViolationReason(err, ce.Reason)
	default: // unknown close code: keep the raw close error
	}
	return err
}

// parsePolicyViolationReason maps a 1008 close reason (sent by old gateways
// before the application close codes landed) to its typed business error.
// An unmapped reason keeps the raw close error.
func parsePolicyViolationReason(err error, reason string) error {
	normalized := strings.ToLower(strings.TrimSpace(reason))
	switch {
	case normalized == "account quota exceeded":
		// Always return the typed error so callers can rely on errors.As:
		// RetryAfter stays 0 when the reason carries no backoff hint.
		delay, _ := parseRetryAfter(reason)
		return &QuotaExceededError{RetryAfter: delay, Reason: reason}
	case normalized == "tunnel not found":
		return ErrTunnelNotFound
	case normalized == "tunnel already registered":
		return ErrDuplicateHost
	// Old gateways use 1008+reason for concurrency overflow; treat it as a quota rejection so reconnectLoop stops,
	// and honor a trailing "retry after Ns" hint when present.
	case strings.HasPrefix(normalized, "too many concurrent connections"):
		// Always return the typed error so callers can rely on errors.As:
		// RetryAfter stays 0 when the reason carries no backoff hint.
		delay, _ := parseRetryAfter(reason)
		return &QuotaExceededError{RetryAfter: delay, Reason: reason}
	default: // unknown reason: keep the raw close error
	}
	return err
}

// parseRetryAfter extracts a Go duration from a close reason such as
// "retry after 1s" (the gateway's 4001 reason text). It returns false when the
// reason carries no positive duration, so callers fall back to the plain
// sentinel error.
func parseRetryAfter(reason string) (time.Duration, bool) {
	lower := strings.ToLower(strings.TrimSpace(reason))
	const prefix = "retry after"
	idx := strings.Index(lower, prefix)
	if idx < 0 {
		return 0, false
	}
	rest := strings.TrimSpace(lower[idx+len(prefix):])
	if end := strings.IndexAny(rest, " \t,;("); end >= 0 {
		rest = rest[:end]
	}
	rest = strings.TrimRight(rest, ".,;:!?)]}")
	delay, err := time.ParseDuration(rest)
	if err != nil || delay <= 0 {
		return 0, false
	}
	return delay, true
}

// gatewayMessage extracts the human-readable message from a gateway rejection
// body. The gateway emits two shapes: {"code":"4xxxx","message":"..."} for business
// rejections and {"error":"..."} for the auth rejection path (writeJSONError).
// Falls back to the raw body when the JSON shape is absent or empty.
func gatewayMessage(body []byte) string {
	var b struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &b) == nil {
		if msg := strings.TrimSpace(b.Message); msg != "" {
			return msg
		}
		if msg := strings.TrimSpace(b.Error); msg != "" {
			return msg
		}
	}
	return strings.TrimSpace(string(body))
}
