/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

// Package config loads and persists CLI settings such as the default tunnel and gateway hosts.
package config

import (
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"
)

// versionTransport adds the CLI version to the User-Agent of REST requests.
type versionTransport struct {
	base      http.RoundTripper
	userAgent string
}

func (t versionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", t.userAgent)
	return t.base.RoundTrip(req)
}

// userAgent builds the User-Agent value: devbridge-cli/<version> (<OS>/<arch>; stable).
func userAgent(version string) string {
	osName := runtime.GOOS
	if osName != "" {
		osName = strings.ToUpper(osName[:1]) + osName[1:]
	}
	return fmt.Sprintf("devbridge-cli/%s (%s/%s; stable)", version, osName, runtime.GOARCH)
}

const apiRequestTimeout = 30 * time.Second // REST API request timeout

// NewClient builds a Devbridge SDK client for the default server domain.
func NewClient(apiKey, version string) *devbridge.Devbridge {
	cfg := devbridge.Config{
		APIBaseURL:  DefaultServerDomain,
		GatewayAddr: ResolveGatewayAddr(),
		GatewayHost: ResolveGatewayHost(apiKey),
		APIKey:      apiKey,
		WSHeaders: http.Header{
			"User-Agent": {userAgent(version)},
		},
		HTTPClient: &http.Client{
			Timeout: apiRequestTimeout,
			Transport: versionTransport{
				base:      http.DefaultTransport,
				userAgent: userAgent(version),
			},
		},
	}

	return devbridge.New(cfg)
}
