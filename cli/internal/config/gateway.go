/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package config

import (
	"strings"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"
)

// ServerAddr is the WebSocket gateway address (host:port), injected via ldflags.
var ServerAddr = devbridge.DefaultGatewayAddr

// ServerHost is the WebSocket gateway SNI host, injected via ldflags.
var ServerHost = devbridge.DefaultGatewayHost

// DevboxHost is the SNI host for devbox-scoped API keys, injected via ldflags.
var DevboxHost = "devbox-s2.hwtunnel.com"

// DevbridgeHost is the SNI host for devbridge-scoped API keys, injected via ldflags.
var DevbridgeHost = devbridge.DefaultGatewayHost

// ResolveGatewayAddr returns the WebSocket gateway address.
func ResolveGatewayAddr() string {
	return ServerAddr
}

// ResolveGatewayHost returns the gateway SNI host for apiKey, inferred from the
// API key scope and falling back to the build default.
func ResolveGatewayHost(apiKey string) string {
	switch {
	case strings.HasPrefix(apiKey, "devbox_"):
		return DevboxHost
	case strings.HasPrefix(apiKey, "devbridge_"):
		return DevbridgeHost
	default: // unknown key scopes fall back to the generic gateway host
	}
	return ServerHost
}
