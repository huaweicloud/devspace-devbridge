/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

// Package sdk provides a Go client for the DevBridge tunnel service:
// REST API management for tunnels and ports, plus Host hosting and Connect connection capabilities.
package sdk

import (
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"

	"github.com/huaweicloud/devspace-devbridge/go-sdk/internal/httpclient"
)

// Default API and WebSocket gateway endpoints used when none are configured.
const (
	DefaultAPIBaseURL  = "https://bridge.developer.myhuaweicloud.com"
	DefaultGatewayAddr = "gateway.devbridge-s2.hwtunnel.com:443"
	DefaultGatewayHost = "devbridge-s2.hwtunnel.com"
)

// AllPortsSentinel is the "all ports" sentinel (-1) used for visitor URL access.
// SSH port forwarding must not forward it.
const AllPortsSentinel = -1

// Config holds the SDK client configuration. A zero Config is valid —
// missing fields fall back to environment variables and sensible defaults.
type Config struct {
	// APIKey authenticates REST API requests (X-API-Key header).
	// Defaults to HW_API_KEY environment variable.
	APIKey string

	// APIBaseURL is the REST API base URL.
	// Defaults to DefaultAPIBaseURL.
	APIBaseURL string

	// GatewayAddr is the WebSocket gateway address (host:port).
	// Defaults to DefaultGatewayAddr.
	GatewayAddr string

	// GatewayHost is the WebSocket gateway SNI host.
	// Defaults to DefaultGatewayHost.
	GatewayHost string

	// WSHeaders are extra headers merged into every WebSocket handshake. The SDK
	// only forwards them; a nil map adds nothing.
	WSHeaders http.Header

	// OutputWriter receives user-facing output; defaults to os.Stdout. Set it to
	// io.Discard to silence it.
	OutputWriter io.Writer

	// HTTPClient is used for REST API requests instead of the SDK default when
	// non-nil, letting callers inject a custom transport or headers.
	HTTPClient *http.Client
}

// resolve returns a copy with defaults and env-var fallbacks applied.
func (cfg Config) resolve() Config {
	out := cfg
	if out.APIBaseURL == "" {
		out.APIBaseURL = DefaultAPIBaseURL
	}
	if out.GatewayAddr == "" {
		out.GatewayAddr = DefaultGatewayAddr
	}
	if out.GatewayHost == "" {
		out.GatewayHost = DefaultGatewayHost
	}
	if out.APIKey == "" {
		out.APIKey = os.Getenv("HW_API_KEY")
	}
	if out.OutputWriter == nil {
		out.OutputWriter = os.Stdout
	}
	return out
}

// Devbridge is the DevBridge SDK client.
type Devbridge struct {
	apiKey          string
	gatewayAddr     string
	gatewayHost     string
	wsHeaders       http.Header
	logger          *slog.Logger
	outputWriter    io.Writer
	api             *httpclient.Client
	tlsSessionCache tls.ClientSessionCache
}

// New creates a new SDK client from cfg. A zero Config is valid: APIKey falls back
// to HW_API_KEY and other fields to their defaults.
func New(cfg Config) *Devbridge {
	resolved := cfg.resolve()
	d := &Devbridge{
		apiKey:          resolved.APIKey,
		gatewayAddr:     resolved.GatewayAddr,
		gatewayHost:     resolved.GatewayHost,
		wsHeaders:       resolved.WSHeaders,
		logger:          slog.Default(),
		outputWriter:    resolved.OutputWriter,
		api:             httpclient.New(resolved.APIKey, resolved.APIBaseURL, resolved.HTTPClient, slog.Default()),
		tlsSessionCache: tls.NewLRUClientSessionCache(32),
	}
	go warmDNS(d.gatewayAddr)
	return d
}

// warmDNS primes the OS DNS cache for the gateway address; failures are ignored.
func warmDNS(gatewayAddr string) {
	host, _, err := net.SplitHostPort(gatewayAddr)
	if err != nil {
		host = gatewayAddr
	}
	if net.ParseIP(host) != nil {
		return
	}
	if _, err := net.LookupHost(host); err != nil {
		// DNS pre-warm is best-effort: failures surface later in the actual
		// request path, so they are only noted here, not propagated.
		slog.Default().Debug("dns pre-warm failed", "host", host, "err", err)
	}
}

func (d *Devbridge) statusf(format string, args ...any) {
	_, _ = fmt.Fprintf(d.outputWriter, format, args...)
}

func (d *Devbridge) statusln(args ...any) {
	_, _ = fmt.Fprintln(d.outputWriter, args...)
}

var (
	tunnelIDRegexp   = regexp.MustCompile(`^[a-z2-7]{8}$`)
	tunnelNameRegexp = regexp.MustCompile(`^[\x{4e00}-\x{9fa5}A-Za-z0-9]` +
		`([\x{4e00}-\x{9fa5}A-Za-z0-9-]{0,62}[\x{4e00}-\x{9fa5}A-Za-z0-9])?$`)
	tunnelDescRegexp = regexp.MustCompile(`^[\x{4e00}-\x{9fa5}A-Za-z0-9]{0,64}$`)
)

func validateTunnelID(id string) error {
	if !tunnelIDRegexp.MatchString(id) {
		return fmt.Errorf("%w: %q (only lowercase letters and digits 2-7 allowed, length must be 8)", ErrInvalidTunnelID, id)
	}
	return nil
}

func validateTunnelName(name string) error {
	if !tunnelNameRegexp.MatchString(name) {
		return fmt.Errorf("%w: got %q", ErrInvalidTunnelName, name)
	}
	return nil
}

func validateTunnelDescription(description string) error {
	if !tunnelDescRegexp.MatchString(description) {
		return fmt.Errorf("%w: got %q", ErrInvalidTunnelDescription, description)
	}
	return nil
}

func validatePortNumber(port int) error {
	if port == AllPortsSentinel {
		return nil
	}
	if port <= 0 || port > math.MaxUint16 {
		return fmt.Errorf("%w: got %d", ErrInvalidPort, port)
	}
	return nil
}

// filterForwardPorts drops the AllPortsSentinel (-1), which is only valid for
// visitor URL access and cannot be forwarded over SSH.
func filterForwardPorts(ports []int) []int {
	return slices.DeleteFunc(slices.Clone(ports), func(p int) bool { return p == AllPortsSentinel })
}

func validateProtocol(protocol string) error {
	switch protocol {
	case "http", "https", "auto", "":
		return nil
	default:
		return fmt.Errorf("%w: got %s", ErrInvalidProtocol, protocol)
	}
}

func validateScope(scope string) error {
	if scope != "host" && scope != "connect" {
		return fmt.Errorf("%w: got %s", ErrInvalidScope, scope)
	}
	return nil
}
