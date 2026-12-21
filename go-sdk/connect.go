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

// Connect starts the Connect connection service.
//
// This is a blocking call that returns when ctx is canceled or the connection is fully lost;
// brief network interruptions are reconnected automatically.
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

	return d.reconnectLoop(ctx, func() (bool, error) {
		return d.runConnectSession(ctx, params, factory, cfg.OnReady)
	}, reconnectDecision{
		// Gateway explicitly rejects (quota exceeded / tunnel not found): abort immediately, no retry.
		shouldStop: func(err error) bool {
			if gatewayRejectedError(err) {
				d.logger.Debug("connection rejected by gateway", "tunnelID", cfg.TunnelID, "err", err)
				return true
			}
			// Expired/invalid credentials cannot be fixed by retrying: abort immediately.
			if errors.Is(err, ErrAuthFailed) {
				d.logger.Debug("authentication failed, not retrying", "tunnelID", cfg.TunnelID, "err", err)
				return true
			}
			return false
		},
		onReconnect: func(err error) {
			d.statusf(i18n.T(i18n.MsgReconnectingWithErr), err)
		},
	})
}

// connectSSHSession dials the WebSocket and drives the SSH client handshake
// on top of it, wiring the listener factory into the port-forwarding service.
// It returns the live session (the caller must close it) and reports whether
// the underlying net.Conn is still open on error (false: already closed).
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

// closeConn closes a net.Conn on an error path, logging at debug level:
// at this point the connection is already broken, so the close error, if any,
// carries no additional information worth surfacing.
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
	return append([]Forwarding(nil), f.forwardings...)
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
