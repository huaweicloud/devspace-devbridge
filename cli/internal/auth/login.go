/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"time"

	"github.com/cli/browser"

	"huawei.com/devbridge/internal/i18n"
)

// Credential carries the devbridge API key obtained at login.
type Credential struct {
	APIKey string `json:"api_key" yaml:"api_key"`
}

// UserInfo identifies the logged-in user in login command output.
type UserInfo struct {
	UserName string `json:"user_name" yaml:"user_name"`
	UserID   string `json:"user_id"   yaml:"user_id"`
}

type callbackResponse struct {
	APIKey   string `json:"apiKey"`
	UserName string `json:"userName"`
	UserID   string `json:"userId"`
}

type loginCallbackEnvelope struct {
	ErrorCode string           `json:"error_code"`
	ErrorMsg  string           `json:"error_msg"`
	Result    callbackResponse `json:"result"`
}

type loginError struct {
	Code    string
	Message string
}

func (e *loginError) Error() string {
	return fmt.Sprintf(i18n.T(i18n.Msg.Auth.ErrorCodeMsg), e.Code, e.Message)
}

var (
	errMissingAPIKey = errors.New(i18n.T(i18n.Msg.Auth.MissingAPIKey))
	errLoginTimeout  = errors.New(i18n.T(i18n.Msg.Auth.LoginTimeout))
)

const (
	loginOriginParam = "devbridge"
	loginPageURL     = "%s/space/devbridge/redirect?%s"
	apiKeyPagePath   = "/space/devbridge?tab=apikey"
	envHWAPIKey      = "HW_API_KEY"

	loginSuccessCode = "0000"

	loginTimeout         = 5 * time.Minute // browser login wait
	maxCallbackBodyBytes = 4096            // login callback body limit
)

// LoginURL is the Huawei Cloud developer-station page that starts the browser login flow.
var LoginURL = "https://devstation.ulanqab.huawei.com"

// browserSessionAvailable reports whether a graphical session exists for a
// browser login to make sense. Headless Linux (no DISPLAY, no WAYLAND_DISPLAY)
// cannot open a browser even when xdg-open exists, so the CLI skips the wait
// loop entirely and points at the API key path instead.
func browserSessionAvailable(getenv func(string) string, goos string) bool {
	if goos != "linux" {
		return true
	}
	return getenv("DISPLAY") != "" || getenv("WAYLAND_DISPLAY") != ""
}

// buildLoginRedirectURL assembles the developer-station login page URL with
// the local callback port and UI-language parameters.
func buildLoginRedirectURL(port int) string {
	lang := "en-us"
	if i18n.DetectSystemLang() == i18n.ZH {
		lang = "zh-cn"
	}
	params := url.Values{}
	params.Set("origin", loginOriginParam)
	params.Set("language", lang)
	params.Set("callback", fmt.Sprintf("%d", port))
	return fmt.Sprintf(loginPageURL, LoginURL, params.Encode())
}

// openLoginPage opens the login page in the browser, returning a hint error
// with the manual-login fallback URL when no browser is available.
func openLoginPage(redirectURL string) error {
	slog.Debug(i18n.T(i18n.Msg.Auth.OpenBrowser))
	if err := browser.OpenURL(redirectURL); err != nil {
		slog.Debug("open browser failed", "err", err)
		apikeyPageURL := LoginURL + apiKeyPagePath
		return fmt.Errorf(i18n.T(i18n.Msg.Auth.NoBrowserHint), apikeyPageURL)
	}
	slog.Debug(i18n.T(i18n.Msg.Auth.BrowserOpened))
	fmt.Println(fmt.Sprintf(i18n.T(i18n.Msg.Auth.LoginWaitHint), LoginURL+apiKeyPagePath))
	return nil
}

// waitForLoginCallback serves the local callback endpoint and blocks until the
// browser posts the result, the handler reports an error, or the timeout
// expires.
func waitForLoginCallback(listener net.Listener) (Credential, *UserInfo, error) {
	resultCh := make(chan callbackResponse, 1)
	errCh := make(chan error, 1)

	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handleLoginCallback(w, r, LoginURL, resultCh, errCh)
		}),
	}
	go func() {
		if err := server.Serve(listener); err != nil &&
			!errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			slog.Debug("login callback server error", "err", err)
		}
	}()

	slog.Debug("waiting for browser login callback")
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	defer cancel()

	select {
	case resp := <-resultCh:
		cred := Credential{
			APIKey: resp.APIKey,
		}
		var userInfo *UserInfo
		if resp.UserName != "" || resp.UserID != "" {
			userInfo = &UserInfo{UserName: resp.UserName, UserID: resp.UserID}
		}
		return cred, userInfo, nil
	case err := <-errCh:
		return Credential{}, nil, err
	case <-ctx.Done():
		return Credential{}, nil, fmt.Errorf("%w\n%s", errLoginTimeout, fmt.Sprintf(i18n.T(i18n.Msg.Auth.LoginTimeoutHint), LoginURL+apiKeyPagePath))
	}
}

func hcBrowserLogin() (Credential, *UserInfo, error) {
	// Headless Linux cannot open a browser at all (even when xdg-open exists):
	// fail fast with the API key guidance instead of waiting out the timeout.
	if !browserSessionAvailable(os.Getenv, runtime.GOOS) {
		return Credential{}, nil, fmt.Errorf(i18n.T(i18n.Msg.Auth.NoBrowserHint), LoginURL+apiKeyPagePath)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Credential{}, nil, err
	}
	defer func() {
		if err := listener.Close(); err != nil {
			slog.Debug("login listener close failed", "err", err)
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port

	if err := openLoginPage(buildLoginRedirectURL(port)); err != nil {
		return Credential{}, nil, err
	}

	return waitForLoginCallback(listener)
}

func handleLoginCallback(
	w http.ResponseWriter, r *http.Request, origin string,
	resultCh chan<- callbackResponse, errCh chan<- error,
) {
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCallbackBodyBytes))
	if err != nil {
		errCh <- err
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	resp, err := parseLoginCallbackBody(body)
	if err != nil {
		errCh <- err
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if resp.APIKey == "" {
		errCh <- errMissingAPIKey
		http.Error(w, "missing api key", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("OK")); err != nil {
		slog.Debug("login callback write failed", "err", err)
	}
	resultCh <- resp
}

func parseLoginCallbackBody(body []byte) (callbackResponse, error) {
	var envelope loginCallbackEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return callbackResponse{}, err
	}
	if envelope.ErrorCode != loginSuccessCode {
		apikeyPageURL := LoginURL + apiKeyPagePath
		return callbackResponse{}, fmt.Errorf("%s: %w\n%s", i18n.T(i18n.Msg.Auth.LoginFailed), &loginError{
			Code:    envelope.ErrorCode,
			Message: envelope.ErrorMsg,
		}, fmt.Sprintf(i18n.T(i18n.Msg.Auth.LoginErrorHint), apikeyPageURL))
	}
	return envelope.Result, nil
}

// HCAuth authenticates with the given API key (or launches browser login when empty)
// and returns the credential together with the authenticated user info.
func HCAuth(apiKey string) (Credential, *UserInfo, error) {
	if apiKey != "" {
		return Credential{
			APIKey: apiKey,
		}, nil, nil
	}
	return hcBrowserLogin()
}
