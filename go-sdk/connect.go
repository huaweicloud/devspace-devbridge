/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package sdk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/microsoft/dev-tunnels-ssh/src/go/ssh"
	"github.com/microsoft/dev-tunnels-ssh/src/go/tcp"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/i18n"
)

// ConnectConfig is the configuration for connecting to a tunnel.
type ConnectConfig struct {
	TunnelID string // tunnel ID
	Ports    []int  // ports to forward (empty means delivered by the host via SSH)
	JWTToken string // JWT token (mutually exclusive with APIKey)
	APIKey   string // API key (mutually exclusive with JWTToken)
	LocalIP  string // local listen address, defaults to 127.0.0.1

	// OnReady is called once the session is ready (local port mappings established), with the list of mappings.
	// It fires once per established connection or reconnect. May be nil.
	OnReady func(forwardings []Forwarding)
}

// Forwarding describes a port forwarding mapping.
type Forwarding struct {
	LocalPort  int    // local port
	RemotePort int    // remote port
	LocalIP    string // local listen address
}

// Connect starts the Connect connection service. It blocks until ctx is canceled
// or the connection is fully lost, reconnecting after brief network interruptions.
func (d *Devbridge) Connect(ctx context.Context, cfg ConnectConfig) error {
	if err := validateTunnelID(cfg.TunnelID); err != nil {
		return err
	}
	if cfg.LocalIP == "" {
		cfg.LocalIP = "127.0.0.1"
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
	sniHost := cfg.TunnelID + "." + d.gatewayHost
	wsURL := "wss://" + sniHost + "/"

	factory := newListenerFactory(len(cfg.Ports), cfg.LocalIP, d.outputWriter, d.logger)
	params := sessionParams{
		wsURL:        wsURL,
		sniHost:      sniHost,
		header:       header,
		subprotocols: subprotocols,
		tunnelID:     cfg.TunnelID,
		ports:        cfg.Ports,
	}

	state := &connectRetryState{}
	return d.reconnectLoop(ctx, func() (bool, error) {
		return d.runConnectSession(ctx, params, factory, cfg.OnReady)
	}, reconnectDecision{
		shouldStop: d.connectAbortDecision(ctx, cfg.TunnelID, state, d.probeTunnelExists),
		onReconnect: func(err error) {
			// A Host-offline close, or a tunnel-not-found close that Connect
			// retries because the tunnel is known to exist, usually means the
			// gateway restarted and the Host has not registered yet.
			if errors.Is(err, ErrHostOffline) ||
				(errors.Is(err, ErrTunnelNotFound) && state.knowsTunnelExists()) {
				d.statusln(i18n.T(i18n.MsgHostOfflineRetrying))
				return
			}
			d.statusf(i18n.T(i18n.MsgReconnectingWithErr), err)
		},
		onConnected: func() {
			state.everConnected = true
		},
	})
}

// connectRetryState carries tunnel-existence evidence between reconnect
// attempts. everConnected is set after a successful session; tunnelExists
// caches a positive REST probe result made before the first connection.
type connectRetryState struct {
	everConnected bool
	tunnelExists  bool
}

// knowsTunnelExists reports whether Connect has evidence that the tunnel exists.
func (s *connectRetryState) knowsTunnelExists() bool {
	return s.everConnected || s.tunnelExists
}

// connectAbortDecision returns the stop predicate for Connect retries.
//
// ErrHostOffline means the tunnel exists but its Host has not registered yet, so
// it is always retried with the shared bounded backoff. ErrTunnelNotFound is
// ambiguous on older gateways during a Host restart: if this process has
// connected before, or a one-time existence probe confirms that the tunnel
// exists, it is retried; otherwise Connect stops immediately (including when
// the probe fails, so a broken REST path cannot cause a retry storm).
func (d *Devbridge) connectAbortDecision(
	ctx context.Context,
	tunnelID string,
	state *connectRetryState,
	tunnelProbe func(context.Context, string) (bool, error),
) func(error) bool {
	return func(err error) bool {
		if errors.Is(err, ErrHostOffline) {
			d.logger.Debug("host offline, waiting for host registration", "tunnelID", tunnelID)
			return false
		}
		if errors.Is(err, ErrTunnelNotFound) {
			if state.knowsTunnelExists() {
				d.logger.Debug("tunnel not found but tunnel is known to exist, retrying", "tunnelID", tunnelID)
				return false
			}
			if tunnelProbe == nil {
				d.logger.Debug("tunnel not found, no existence probe available", "tunnelID", tunnelID)
				return true
			}
			exists, probeErr := tunnelProbe(ctx, tunnelID)
			if probeErr != nil {
				d.logger.Debug("tunnel existence probe failed, not retrying",
					"tunnelID", tunnelID, "err", probeErr)
				return true
			}
			if !exists {
				d.logger.Debug("tunnel does not exist, not retrying", "tunnelID", tunnelID)
				return true
			}
			state.tunnelExists = true
			d.logger.Debug("tunnel exists, host may still be registering; retrying", "tunnelID", tunnelID)
			return false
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

// tunnelNotFoundAPICode is the REST business code for a missing tunnel, kept in
// sync with the CLI's TunnelNotFoundCode.
const tunnelNotFoundAPICode = "10002"

// probeTunnelExists checks through the REST API whether the tunnel still exists.
// It reports (false, nil) only for the gateway's tunnel-not-found business error;
// transport, server, auth, and missing-credential failures return an error so
// Connect can stop conservatively.
func (d *Devbridge) probeTunnelExists(ctx context.Context, tunnelID string) (bool, error) {
	if d.api == nil || d.apiKey == "" {
		return false, ErrMissingAPIKey
	}
	if _, err := d.ShowTunnel(ctx, tunnelID); err != nil {
		if code, ok := IsAPIError(err); ok && code == tunnelNotFoundAPICode {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// connectSSHSession dials the WebSocket and runs the SSH client handshake, returning
// the live session (the caller must close it).
func (d *Devbridge) connectSSHSession(
	ctx context.Context, params sessionParams, factory *listenerFactory,
) (*ssh.ClientSession, error) {
	netConn, err := d.dialWebSocket(ctx, params, wsMaxHandshakeRetries)
	if err != nil {
		return nil, fmt.Errorf("websocket connection failed: %w", err)
	}

	config := ssh.NewNoSecurityConfig()
	config.KeepAliveIntervalSeconds = keepAliveIntervalSeconds
	tcp.AddPortForwardingService(config)

	session := ssh.NewClientSession(config)
	session.Trace = sshTraceFunc(d.logger)

	pfs := tcp.GetPortForwardingService(&session.Session)
	if pfs == nil {
		if cerr := session.Close(); cerr != nil {
			d.logger.Debug("ssh session close failed", "err", cerr)
		}
		closeConn(d, netConn)
		return nil, fmt.Errorf(i18n.T(i18n.MsgPortForwardingUnavailable))
	}
	factory.reset()
	pfs.ListenerFactory = factory

	if err = session.Connect(ctx, netConn); err != nil {
		if cerr := session.Close(); cerr != nil {
			d.logger.Debug("ssh session close failed", "err", cerr)
		}
		err = parseSSHCloseError(err)
		closeConn(d, netConn)
		return nil, fmt.Errorf("SSH client connect failed: %w", err)
	}
	return session, nil
}

func (d *Devbridge) runConnectSession(
	ctx context.Context, params sessionParams, factory *listenerFactory, onReady func([]Forwarding),
) (bool, error) {
	session, err := d.connectSSHSession(ctx, params, factory)
	if err != nil {
		return false, err
	}
	defer func() {
		if err := session.Close(); err != nil {
			d.logger.Debug("ssh session close failed", "err", err)
		}
	}()
	// The session is connected from here on; later failures still report
	// connected=true so the reconnect loop keeps retrying with fresh state.
	d.statusf(i18n.T(i18n.MsgConnectedToTunnel), params.tunnelID)

	// Filter out the "all ports" sentinel value (-1). Such a tunnel can only be reached by URL for any port,
	// so the connect side does not need to create a local listener for -1.
	realPorts := filterForwardPorts(params.ports)

	if len(realPorts) > 0 {
		d.statusln(i18n.T(i18n.MsgModeActiveForwarding))
	} else if len(params.ports) > 0 {
		d.statusf(i18n.T(i18n.MsgAllPortsURLHint), params.tunnelID, d.gatewayHost)
	} else {
		d.statusln(i18n.T(i18n.MsgModePassiveForwarding))
	}

	if len(realPorts) > 0 {
		factory.waitForForwardings(hostForwardingTimeout)
	} else {
		factory.waitForForwardings(connectForwardingTimeout)
	}
	factory.printForwardings()

	d.statusln(i18n.T(i18n.MsgAutoReconnectEnabled))

	if onReady != nil {
		onReady(factory.snapshotForwardings())
	}

	select {
	case <-session.Session.Done():
		return true, fmt.Errorf(i18n.T(i18n.MsgSessionClosed))
	case <-ctx.Done():
		return true, nil
	}
}

type listenerFactory struct {
	mu                 sync.Mutex
	pendingForwardings []string
	forwardings        []Forwarding
	portOverrides      map[int]int
	listeners          []net.Listener
	expectedCount      int
	allReceived        chan struct{}
	localIP            string
	outputWriter       io.Writer
	logger             *slog.Logger
}

func newListenerFactory(
	expectedCount int, localIP string, outputWriter io.Writer, logger *slog.Logger,
) *listenerFactory {
	return &listenerFactory{
		expectedCount: expectedCount,
		allReceived:   make(chan struct{}),
		portOverrides: make(map[int]int),
		localIP:       localIP,
		outputWriter:  outputWriter,
		logger:        logger,
	}
}

// CreateTCPListener implements the tcp.ListenerFactory interface.
func (f *listenerFactory) CreateTCPListener(
	remotePort int,
	_ string,
	localPort int,
	canChangeLocalPort bool,
) (net.Listener, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if override, ok := f.portOverrides[remotePort]; ok {
		localPort = override
	}

	listener, err := net.Listen("tcp", net.JoinHostPort(f.localIP, strconv.Itoa(localPort)))
	if err != nil {
		if canChangeLocalPort {
			return f.listenOnRandomPortLocked(remotePort, localPort)
		}
		return nil, fmt.Errorf(i18n.T(i18n.MsgPortInUse), localPort, err)
	}
	f.portOverrides[remotePort] = localPort
	f.listeners = append(f.listeners, listener)
	f.recordForwarding(localPort, remotePort, fmt.Sprintf("Forwarding localhost: %s%d%s -> tunnel port: %s%d%s\n",
		colorCyan, localPort, colorReset, colorCyan, remotePort, colorReset))
	return listener, nil
}

// listenOnRandomPortLocked switches to a random port when the local port is in use. The caller must hold f.mu.
func (f *listenerFactory) listenOnRandomPortLocked(remotePort, originalPort int) (net.Listener, error) {
	listener, err := net.Listen("tcp", net.JoinHostPort(f.localIP, "0"))
	if err != nil {
		return nil, err
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	f.portOverrides[remotePort] = actualPort
	f.listeners = append(f.listeners, listener)
	f.recordForwarding(actualPort, remotePort, fmt.Sprintf(
		"Forwarding localhost: %s%d%s -> tunnel port: %s%d%s (port %s%d%s in use)\n",
		colorCyan, actualPort, colorReset, colorCyan, remotePort, colorReset, colorYellow, originalPort, colorReset))
	return listener, nil
}

// closeConn closes conn on an error path, logging any close error at debug level.
func closeConn(d *Devbridge, conn net.Conn) {
	if err := conn.Close(); err != nil {
		d.logger.Debug("conn close failed", "err", err)
	}
}

// recordForwarding records a port mapping and wakes waiters. The caller must hold f.mu.
func (f *listenerFactory) recordForwarding(localPort, remotePort int, msg string) {
	f.forwardings = append(f.forwardings, Forwarding{LocalPort: localPort, RemotePort: remotePort, LocalIP: f.localIP})
	f.pendingForwardings = append(f.pendingForwardings, msg)
	if len(f.pendingForwardings) >= f.expectedCount && f.expectedCount > 0 {
		select {
		case <-f.allReceived:
		default:
			close(f.allReceived)
		}
	}
}

// snapshotForwardings returns a copy of the currently established port mappings.
func (f *listenerFactory) snapshotForwardings() []Forwarding {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.forwardings)
}

func (f *listenerFactory) printForwardings() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, msg := range f.pendingForwardings {
		_, _ = fmt.Fprint(f.outputWriter, msg)
	}
}

func (f *listenerFactory) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.listeners {
		if err := l.Close(); err != nil {
			f.logger.Debug("listener close failed", "err", err)
		}
	}
	f.listeners = nil
	f.pendingForwardings = nil
	f.forwardings = nil
	f.allReceived = make(chan struct{})
}

func (f *listenerFactory) waitForForwardings(timeout time.Duration) {
	select {
	case <-f.allReceived:
	case <-time.After(timeout):
	}
}
