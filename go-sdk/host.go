/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/microsoft/dev-tunnels-ssh/src/go/ssh"
	"github.com/microsoft/dev-tunnels-ssh/src/go/tcp"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/i18n"
)

// Session tuning constants shared by Host and Connect sessions. Kept as
// package-level constants so Host and Connect cannot drift apart.
const (
	keepAliveIntervalSeconds = 10              // SSH keepalive interval (seconds)
	wsMaxHandshakeRetries    = 5               // WebSocket handshake retry attempts per session
	hostForwardingTimeout    = 3 * time.Second // wait for host-side forwardings
	connectForwardingTimeout = 2 * time.Second // wait for connect-side forwardings
	keyRotationThreshold     = 0               // disable key rotation (host key is process-wide)
	keepAliveFailThreshold   = 5               // consecutive keepalive failures before forcing reconnect
	gatewayPortTimeout       = 5 * time.Second // wait for the gateway port notification
	// portNotificationReadTimeout bounds the single read of a potential port
	// notification. Kept below gatewayPortTimeout so a stalled notification still
	// leaves time for the caller's 5s path to react.
	portNotificationReadTimeout = 2 * time.Second
)

// HostConfig is the configuration for hosting a tunnel.
type HostConfig struct {
	TunnelID string // tunnel ID
	Ports    []int  // local ports to forward (empty means issued by the gateway)
	JWTToken string // JWT token (mutually exclusive with APIKey)
	APIKey   string // API key (mutually exclusive with JWTToken)

	// OnReady runs once the session is ready, with the hosted ports. May be nil.
	OnReady func(ports []int)
}

type relayPortMessage struct {
	Type  string   `json:"@type"`
	Ports []uint16 `json:"ports"`
}

var (
	hostKeyOnce       sync.Once
	persistentHostKey ssh.KeyPair
	hostKeyErr        error
)

// ensureHostKey generates a process-wide SSH host key.
// If generation fails, the error is cached and returned on subsequent calls, avoiding silent use of a nil key.
func ensureHostKey() error {
	hostKeyOnce.Do(func() {
		persistentHostKey, hostKeyErr = ssh.GenerateKeyPair(ssh.AlgoPKEcdsaSha2P256)
	})
	return hostKeyErr
}

// Host starts the Host hosting service.
//
// This is a blocking call that returns when ctx is canceled or the connection is fully lost;
// brief network interruptions are reconnected automatically.
//
// Workflow:
//  1. Connect WebSocket to wss://<tunnelId>.<gatewayHost>/<tunnelId>
//  2. Establish an SSH session over the WebSocket
//  3. Accept relay channels and create an inner SSH session for each
//  4. Forward traffic from the remote side to the local port
//
// hostAbortDecision returns true when the reconnect loop must stop instead of
// retrying: duplicate host before the first connection, gateway rejection
// (quota/tunnel), or failed authentication (retrying cannot fix those).
// everConnected reports whether the session was connected at least once.
func (d *Devbridge) hostAbortDecision(tunnelID string, everConnected bool) func(error) bool {
	return func(err error) bool {
		if errors.Is(err, ErrDuplicateHost) && !everConnected {
			d.logger.Debug("duplicate host, tunnel already has a listener", "tunnelID", tunnelID)
			return true
		}
		if gatewayRejectedError(err) {
			d.logger.Debug("connection rejected by gateway", "tunnelID", tunnelID, "err", err)
			return true
		}
		// Expired/invalid credentials cannot be fixed by retrying: abort immediately.
		if errors.Is(err, ErrAuthFailed) {
			d.logger.Debug("authentication failed, not retrying", "tunnelID", tunnelID, "err", err)
			return true
		}
		return false
	}
}

func (d *Devbridge) Host(ctx context.Context, cfg HostConfig) error {
	if err := ensureHostKey(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(i18n.MsgHostKeyFailed), err)
	}
	if err := validateTunnelID(cfg.TunnelID); err != nil {
		return err
	}

	// Auth fallback: use the Devbridge instance's API key when cfg does not specify one.
	apiKey := cfg.APIKey
	if apiKey == "" && cfg.JWTToken == "" {
		apiKey = d.apiKey
		if apiKey == "" {
			return ErrMissingAPIKey
		}
	}

	header, subprotocols := buildWSHeader(cfg.JWTToken, apiKey, d.wsHeaders)
	header.Set("Cookie", "APP_COOKIE=7")

	sniHost := cfg.TunnelID + "." + d.gatewayHost
	wsURL := "wss://" + sniHost + "/" + cfg.TunnelID

	params := sessionParams{
		wsURL:        wsURL,
		sniHost:      sniHost,
		header:       header,
		subprotocols: subprotocols,
		tunnelID:     cfg.TunnelID,
		ports:        cfg.Ports,
	}

	everConnected := false
	return d.reconnectLoop(ctx, func() (bool, error) {
		return d.runHostSession(ctx, params, cfg.OnReady)
	}, reconnectDecision{
		// onConnected runs after shouldStop, so everConnected is the prior value.
		shouldStop: d.hostAbortDecision(cfg.TunnelID, everConnected),
		onReconnect: func(err error) {
			d.statusln(i18n.T(i18n.MsgReconnecting))
		},
		onConnected: func() {
			everConnected = true
		},
	})
}

// hostSessionDiagnostics holds a host session's shutdown state: a one-shot
// disconnect signal and the last close reason captured for logging.
type hostSessionDiagnostics struct {
	disconnected chan struct{}
	closedMu     sync.Mutex
	closedArgs   *ssh.SessionClosedEventArgs
}

func newHostSessionDiagnostics() *hostSessionDiagnostics {
	return &hostSessionDiagnostics{disconnected: make(chan struct{}, 1)}
}

func (d *Devbridge) runHostSession(ctx context.Context, params sessionParams, onReady func([]int)) (bool, error) {
	outerSession, netConn, err := d.connectOuterSession(ctx, params)
	if err != nil {
		return false, err
	}
	defer func() {
		if err := outerSession.Close(); err != nil {
			d.logger.Debug("outer session close failed", "err", err)
		}
		if err := netConn.Close(); err != nil {
			d.logger.Debug("conn close failed", "err", err)
		}
	}()

	d.logger.Debug("host: outer SSH session established", "tunnelID", params.tunnelID)

	diag := newHostSessionDiagnostics()
	d.installSessionCallbacks(outerSession, params.tunnelID, diag)

	pn := newPortNotifier()
	go d.startHostAcceptLoop(ctx, outerSession, params.ports, pn)

	if len(params.ports) == 0 {
		if err := d.waitForGatewayPorts(ctx, outerSession, params.tunnelID, pn, diag); err != nil {
			return true, err
		}
	}

	printPorts := params.ports
	if len(params.ports) == 0 {
		printPorts = pn.ports
	}
	d.reportReady(params.tunnelID, printPorts, onReady)

	return d.waitSessionEnd(ctx, outerSession, params.tunnelID, diag)
}

func (d *Devbridge) connectOuterSession(
	ctx context.Context, params sessionParams,
) (*ssh.ClientSession, net.Conn, error) {
	netConn, err := d.dialWebSocket(ctx, params, wsMaxHandshakeRetries)
	if err != nil {
		if errors.Is(err, ErrDuplicateHost) {
			return nil, nil, fmt.Errorf("%s: %w", i18n.T(i18n.MsgOuterSSHFailed), err)
		}
		return nil, nil, err
	}

	outerConfig := ssh.NewNoSecurityConfig()
	outerConfig.KeepAliveIntervalSeconds = keepAliveIntervalSeconds
	outerConfig.KeyRotationThreshold = keyRotationThreshold
	tcp.AddPortForwardingService(outerConfig)
	outerSession := ssh.NewClientSession(outerConfig)
	outerSession.Trace = sshTraceFunc(d.logger)

	if err := outerSession.Connect(ctx, netConn); err != nil {
		if cerr := outerSession.Close(); cerr != nil {
			d.logger.Debug("outer session close failed", "err", cerr)
		}
		if cerr := netConn.Close(); cerr != nil {
			d.logger.Debug("conn close failed", "err", cerr)
		}
		return nil, nil, fmt.Errorf("%s: %w", i18n.T(i18n.MsgOuterSSHFailed), parseSSHCloseError(err))
	}
	return outerSession, netConn, nil
}

func (d *Devbridge) installSessionCallbacks(
	outerSession *ssh.ClientSession, tunnelID string, diag *hostSessionDiagnostics,
) {
	outerSession.OnDisconnected = func() {
		select {
		case diag.disconnected <- struct{}{}:
		default:
		}
	}
	outerSession.OnClosed = func(args *ssh.SessionClosedEventArgs) {
		diag.closedMu.Lock()
		diag.closedArgs = args
		diag.closedMu.Unlock()
		d.logger.Debug("host: session closed (diagnostic)",
			"tunnelID", tunnelID,
			"reason", args.Reason,
			"message", args.Message,
			"err", args.Err)
	}
	outerSession.OnKeepAliveFailed = func(count int) {
		if count >= keepAliveFailThreshold {
			d.logger.Error(
				fmt.Sprintf("keepalive failed %d times, forcing reconnect", keepAliveFailThreshold),
				"tunnelID", tunnelID)
			if err := outerSession.Close(); err != nil {
				d.logger.Debug("outer session close failed", "err", err)
			}
		}
	}
}

func (d *Devbridge) waitForGatewayPorts(
	ctx context.Context, outerSession *ssh.ClientSession, tunnelID string,
	pn *portNotifier, diag *hostSessionDiagnostics,
) error {
	select {
	case <-pn.ready:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(gatewayPortTimeout):
		d.logger.Warn("timeout waiting for port notification from gateway")
	case <-diag.disconnected:
		d.logDiagnosticClose(tunnelID, diag)
		return fmt.Errorf(i18n.T(i18n.MsgSessionDisconnected))
	case <-outerSession.Session.Done():
		d.logDiagnosticClose(tunnelID, diag)
		return fmt.Errorf(i18n.T(i18n.MsgSessionClosed))
	}
	return nil
}

func (d *Devbridge) reportReady(tunnelID string, ports []int, onReady func([]int)) {
	realPorts := filterForwardPorts(ports)
	if len(realPorts) == 0 && len(ports) > 0 {
		d.statusln(i18n.T(i18n.MsgAllPortsAnyPort))
		d.statusf(i18n.T(i18n.MsgAccessServiceAt), tunnelID, d.gatewayHost)
	}
	for _, p := range realPorts {
		d.statusf(i18n.T(i18n.MsgHostingPort), colorCyan, p, colorReset)
	}
	for _, p := range realPorts {
		d.statusf(i18n.T(i18n.MsgTunnelURL), tunnelID, p, d.gatewayHost)
	}
	d.statusln(i18n.T(i18n.MsgReadyToAccept))
	d.statusln(i18n.T(i18n.MsgAutoReconnectEnabled))
	if onReady != nil {
		onReady(realPorts)
	}
}

func (d *Devbridge) waitSessionEnd(
	ctx context.Context, outerSession *ssh.ClientSession, tunnelID string, diag *hostSessionDiagnostics,
) (bool, error) {
	for {
		select {
		case <-diag.disconnected:
			d.logDiagnosticClose(tunnelID, diag)
			return true, fmt.Errorf(i18n.T(i18n.MsgSessionDisconnected))
		case <-outerSession.Session.Done():
			d.logDiagnosticClose(tunnelID, diag)
			return true, fmt.Errorf(i18n.T(i18n.MsgSessionClosed))
		case <-ctx.Done():
			return true, nil
		}
	}
}

// logDiagnosticClose logs why the host connection was lost (diagnostic only).
func (d *Devbridge) logDiagnosticClose(tunnelID string, diag *hostSessionDiagnostics) {
	diag.closedMu.Lock()
	a := diag.closedArgs
	diag.closedMu.Unlock()
	if a == nil {
		d.logger.Debug("host connection lost (no close event captured)", "tunnelID", tunnelID)
		return
	}
	d.logger.Debug("host connection lost",
		"tunnelID", tunnelID,
		"reason", a.Reason,
		"message", a.Message,
		"err", a.Err)
}

type portNotifier struct {
	ready    chan struct{}
	ports    []int
	received atomic.Bool
}

func newPortNotifier() *portNotifier {
	return &portNotifier{ready: make(chan struct{})}
}

// maybeConsumePortNotification treats the first relay channel as the gateway's
// port notification when it parses as a RelayRequest. On a match it consumes
// the channel (the stream is closed inside readPortNotification), wakes
// waiters, and returns consumed=true. Otherwise it returns the stream wrapping
// the channel with its buffered bytes preserved, so the caller can forward it
// as normal data without losing anything.
func (d *Devbridge) maybeConsumePortNotification(
	channel *ssh.Channel, ports []int, pn *portNotifier,
) (stream *ssh.Stream, consumed bool) {
	if pn.received.Load() {
		return nil, false
	}
	// Only the first relay channel can be the notification; any later one is
	// normal data.
	var notifPorts []int
	stream, notifPorts, consumed = readPortNotification(channel)
	if !consumed {
		return stream, false
	}
	if len(ports) == 0 {
		pn.ports = notifPorts
	}
	pn.received.Store(true)
	close(pn.ready)
	return nil, true
}

// dispatchAcceptedChannel routes one accepted channel: a relay channel whose
// first bytes are the port notification is consumed; other relay channels are
// handed to handleRelayChannel with the effective port list (falling back to
// the notifier's ports when the host did not know them); non-relay channels
// are drained with a debug log.
func (d *Devbridge) dispatchAcceptedChannel(
	ctx context.Context, channel *ssh.Channel, ports []int, pn *portNotifier,
) {
	if channel.ChannelType != relayChannelType {
		d.logger.Debug("host: draining non-relay channel",
			"channelType", channel.ChannelType, "channelID", channel.ChannelID)
		return
	}
	stream, consumed := d.maybeConsumePortNotification(channel, ports, pn)
	if consumed {
		return
	}
	effectivePorts := ports
	if len(effectivePorts) == 0 {
		effectivePorts = pn.ports
	}
	go d.handleRelayChannel(ctx, channel, stream, effectivePorts)
}

func (d *Devbridge) startHostAcceptLoop(
	ctx context.Context, outerSession *ssh.ClientSession, ports []int, pn *portNotifier,
) {
	for {
		channel, err := outerSession.AcceptChannel(ctx)
		if err != nil {
			return
		}
		d.dispatchAcceptedChannel(ctx, channel, ports, pn)
	}
}

// readPortNotification reports whether a relay channel is the gateway's port
// notification. When isNotif is false it returns the stream already wrapping the
// channel so the caller can forward any buffered bytes as data without losing them.
// When isNotif is true the notification has been consumed and the stream closed.
func readPortNotification(channel *ssh.Channel) (*ssh.Stream, []int, bool) {
	stream := ssh.NewStream(channel)
	buf := make([]byte, 4096)
	n, err := readWithTimeout(stream, buf, portNotificationReadTimeout)
	if err != nil {
		// Timeout or read failure means this is not a notification channel (the
		// gateway sends it right after opening). Close it to unblock the pending
		// read goroutine (Stream has no cancel-read API); the caller reconnects.
		// The close error is intentionally not surfaced: the stream is already
		// in a failed state, so a close failure carries no extra information.
		if cerr := stream.Close(); cerr != nil {
			_ = cerr // best-effort unblock; see comment above
		}
		return nil, nil, false
	}
	ports, isNotif := parsePortNotification(buf[:n])
	if isNotif {
		if cerr := stream.Close(); cerr != nil {
			_ = cerr // notification already parsed; close only releases the channel
		}
		return nil, ports, true
	}
	return stream, nil, false
}

// readWithTimeout reads up to len(buf) bytes from r, bounding the wait with a
// timeout. It never blocks forever on a stream that stays open without data.
// The caller must close the underlying stream on timeout to unblock the read
// goroutine.
func readWithTimeout(r io.Reader, buf []byte, timeout time.Duration) (int, error) {
	type result struct {
		n   int
		err error
	}
	ch := make(chan result, 1)
	go func() {
		n, err := r.Read(buf)
		ch <- result{n: n, err: err}
	}()
	select {
	case res := <-ch:
		return res.n, res.err
	case <-time.After(timeout):
		return 0, fmt.Errorf("read timed out after %s", timeout)
	}
}

// parsePortNotification returns the ports of a RelayRequest payload, or false when
// the payload is not a valid port notification.
func parsePortNotification(data []byte) ([]int, bool) {
	var msg relayPortMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, false
	}
	if msg.Type != "RelayRequest" {
		return nil, false
	}
	ports := make([]int, len(msg.Ports))
	for i, p := range msg.Ports {
		ports[i] = int(p)
	}
	return ports, true
}

func (d *Devbridge) handleRelayChannel(ctx context.Context, channel *ssh.Channel, stream *ssh.Stream, ports []int) {
	innerConfig := ssh.NewNoSecurityConfig()
	tcp.AddPortForwardingService(innerConfig)
	innerSession := ssh.NewServerSession(innerConfig)
	innerSession.Credentials = &ssh.ServerCredentials{PublicKeys: []ssh.KeyPair{persistentHostKey}}
	innerSession.Trace = sshTraceFunc(d.logger)

	if stream == nil {
		stream = ssh.NewStream(channel)
	}
	if err := innerSession.Connect(ctx, stream); err != nil {
		d.logger.Error("inner SSH session failed", "channelID", channel.ChannelID, "err", err)
		if cerr := innerSession.Close(); cerr != nil {
			d.logger.Debug("inner session close failed", "err", cerr)
		}
		return
	}
	d.logger.Debug("host: inner SSH server session established", "channelID", channel.ChannelID)

	pfs := tcp.GetPortForwardingService(&innerSession.Session)
	if pfs != nil && len(ports) > 0 {
		// Filter out the "all ports" sentinel value (-1): it is not a valid listening port and should not be forwarded.
		for _, port := range filterForwardPorts(ports) {
			if _, err := pfs.ForwardFromRemotePort(ctx, "127.0.0.1", port, "127.0.0.1", port); err != nil {
				d.logger.Error("forward port failed", "port", port, "err", err)
			}
		}
	}

	go func() {
		defer func() {
			if err := innerSession.Close(); err != nil {
				d.logger.Debug("inner session close failed", "err", err)
			}
		}()
		for {
			if _, err := innerSession.AcceptChannel(ctx); err != nil {
				return
			}
		}
	}()
}
