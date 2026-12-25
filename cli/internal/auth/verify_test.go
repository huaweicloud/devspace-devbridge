/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"huawei.com/devbridge/internal/config"
)

type verifyRequest struct {
	method string
	path   string
	apiKey string
}

func captureVerifyRequest(t *testing.T, status int) (string, <-chan verifyRequest) {
	t.Helper()
	got := make(chan verifyRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- verifyRequest{
			method: r.Method,
			path:   r.URL.Path,
			apiKey: r.Header.Get(headerXAPIKey),
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}

func TestVerifyAPIKeyUsesDedicatedDomain(t *testing.T) {
	serverURL, got := captureVerifyRequest(t, http.StatusNoContent)

	oldNS, oldDefault := config.NSServerDomain, config.DefaultServerDomain
	config.NSServerDomain = serverURL + "/"
	config.DefaultServerDomain = "http://127.0.0.1:1"
	t.Cleanup(func() {
		config.NSServerDomain = oldNS
		config.DefaultServerDomain = oldDefault
	})

	if err := VerifyAPIKey("devbridge_test_key"); err != nil {
		t.Fatalf("VerifyAPIKey returned error: %v", err)
	}

	select {
	case req := <-got:
		if req.method != http.MethodPost {
			t.Fatalf("verify method = %q, want %q", req.method, http.MethodPost)
		}
		if req.path != authCheckPath {
			t.Fatalf("verify path = %q, want %q", req.path, authCheckPath)
		}
		if req.apiKey != "devbridge_test_key" {
			t.Fatalf("X-API-Key = %q, want the full API key", req.apiKey)
		}
	case <-time.After(time.Second):
		t.Fatal("verify request did not reach the NS server")
	}
}

func TestVerifyAPIKeyKeepsCustomServerDomain(t *testing.T) {
	serverURL, got := captureVerifyRequest(t, http.StatusNoContent)

	oldNS, oldDefault := config.NSServerDomain, config.DefaultServerDomain
	config.NSServerDomain = "https://ns.developer.myhuaweicloud.com"
	config.DefaultServerDomain = serverURL
	t.Cleanup(func() {
		config.NSServerDomain = oldNS
		config.DefaultServerDomain = oldDefault
	})

	if err := VerifyAPIKey("devbridge_test_key"); err != nil {
		t.Fatalf("VerifyAPIKey returned error: %v", err)
	}
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Fatal("legacy custom SERVER_DOMAIN did not receive the verify request")
	}
}

func TestVerifyAPIKeyAcceptsSuccessStatuses(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			serverURL, got := captureVerifyRequest(t, status)
			oldNS := config.NSServerDomain
			config.NSServerDomain = serverURL
			t.Cleanup(func() { config.NSServerDomain = oldNS })

			if err := VerifyAPIKey("devbridge_test_key"); err != nil {
				t.Fatalf("status %d: VerifyAPIKey returned error: %v", status, err)
			}
			<-got
		})
	}
}

func TestVerifyAPIKeyRejectsUnauthorized(t *testing.T) {
	serverURL, got := captureVerifyRequest(t, http.StatusUnauthorized)
	oldNS := config.NSServerDomain
	config.NSServerDomain = serverURL
	t.Cleanup(func() { config.NSServerDomain = oldNS })

	if err := VerifyAPIKey("devbridge_invalid_key"); err == nil {
		t.Fatal("VerifyAPIKey accepted a 401 response")
	}
	<-got
}
