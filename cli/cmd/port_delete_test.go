/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"bufio"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"

	"huawei.com/devbridge/internal/config"
	"huawei.com/devbridge/internal/i18n"
)

const (
	portDeleteTestTunnelID = "abcd2345"
	portDeleteTestPort     = 8080
)

// portDeleteTestHome isolates HOME (and the Windows equivalent used by
// os.UserHomeDir) so the CLI config file never touches the real user config.
func portDeleteTestHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

// newPortDeleteTestServer records DELETE request paths and answers with the
// given statuses (default 200).
func newPortDeleteTestServer(t *testing.T, statuses ...int) (*httptest.Server, *[]string) {
	t.Helper()
	paths := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/tunnels/", func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Method != http.MethodDelete {
			t.Errorf("unexpected method %q, want DELETE", r.Method)
		}
		status := http.StatusOK
		if len(statuses) > 0 {
			status = statuses[len(paths)-1]
		}
		w.WriteHeader(status)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &paths
}

// redirectPortDeleteServer points the CLI API server domain at the test server.
func redirectPortDeleteServer(t *testing.T, srv *httptest.Server) {
	t.Helper()
	old := config.DefaultServerDomain
	config.DefaultServerDomain = srv.URL
	t.Cleanup(func() { config.DefaultServerDomain = old })
}

// stubPortDeleteClient replaces the SDK client factory with one bound to the
// redirected test server (no credentials needed).
func stubPortDeleteClient(t *testing.T) {
	t.Helper()
	old := newSDKClient
	newSDKClient = func() *devbridge.Devbridge { return config.NewClient("", "test") }
	t.Cleanup(func() { newSDKClient = old })
}

// runPortDelete executes portDeleteCmd.RunE under controlled conditions:
// flagArgs are parsed as CLI flags, tty controls TTY detection, and answer
// (possibly empty) is served to the confirmation reader.
func runPortDelete(t *testing.T, args, flagArgs []string, tty bool, answer string) (string, error) {
	t.Helper()

	if f := portDeleteCmd.Flags().Lookup("yes"); f != nil {
		if err := portDeleteCmd.Flags().Set("yes", "false"); err != nil {
			t.Fatalf("reset --yes flag: %v", err)
		}
	}
	if f := portDeleteCmd.Flags().Lookup("port-number"); f != nil {
		if err := portDeleteCmd.Flags().Set("port-number", fmt.Sprint(portDeleteTestPort)); err != nil {
			t.Fatalf("reset --port-number flag: %v", err)
		}
	}
	if len(flagArgs) > 0 {
		if err := portDeleteCmd.Flags().Parse(flagArgs); err != nil {
			t.Fatalf("parse flags %v: %v", flagArgs, err)
		}
	}
	t.Cleanup(func() {
		if f := portDeleteCmd.Flags().Lookup("yes"); f != nil {
			_ = portDeleteCmd.Flags().Set("yes", "false")
		}
	})

	oldIsTTY := confirmIsTTY
	confirmIsTTY = func(f *os.File) bool { return tty }
	t.Cleanup(func() { confirmIsTTY = oldIsTTY })

	oldReader := confirmReader
	confirmReader = bufio.NewReader(strings.NewReader(answer))
	t.Cleanup(func() { confirmReader = oldReader })

	var out bytes.Buffer
	oldStdout := os.Stdout
	oldStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	os.Stdout = w
	os.Stderr = w

	runErr := func() error {
		defer func() {
			os.Stdout = oldStdout
			os.Stderr = oldStderr
			_ = w.Close()
		}()
		return portDeleteCmd.RunE(portDeleteCmd, args)
	}()
	_, _ = out.ReadFrom(r)
	_ = r.Close()
	return out.String(), runErr
}

func portDeleteSuccessMessage() string {
	return fmt.Sprintf(i18n.T(i18n.Msg.Port.DeleteSuccess), portDeleteTestPort, portDeleteTestTunnelID)
}

func portDeletePath() string {
	return fmt.Sprintf("/v1/tunnels/%s/ports/%d", portDeleteTestTunnelID, portDeleteTestPort)
}

// --- portDeleteCmd confirmation regression tests (Issue #84) ---

func TestPortDeleteInteractiveDenyAborts(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	out, err := runPortDelete(t, []string{portDeleteTestTunnelID}, nil, true, "n\n")
	if err == nil {
		t.Fatal("port delete after 'n' returned nil error, want abort")
	}
	if !strings.Contains(err.Error(), i18n.T(i18n.Msg.Common.DeleteAborted)) {
		t.Errorf("error = %q, want abort message", err)
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times after abort, want 0", got)
	}
	if !strings.Contains(out, portDeleteTestTunnelID) || !strings.Contains(out, fmt.Sprint(portDeleteTestPort)) {
		t.Errorf("prompt does not name tunnel ID and port: %q", out)
	}
}

func TestPortDeleteInteractiveEmptyAnswerAborts(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	_, err := runPortDelete(t, []string{portDeleteTestTunnelID}, nil, true, "\n")
	if err == nil {
		t.Fatal("port delete after empty line returned nil error, want abort")
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times after empty answer, want 0", got)
	}
}

func TestPortDeleteInteractiveEOFAborts(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	_, err := runPortDelete(t, []string{portDeleteTestTunnelID}, nil, true, "")
	if err == nil {
		t.Fatal("port delete on EOF returned nil error, want abort")
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times after EOF, want 0", got)
	}
}

func TestPortDeleteInteractiveYesProceeds(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	out, err := runPortDelete(t, []string{portDeleteTestTunnelID}, nil, true, "y\n")
	if err != nil {
		t.Fatalf("port delete after 'y': %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != portDeletePath() {
		t.Fatalf("DELETE paths = %v, want [%s]", *calls, portDeletePath())
	}
	if !strings.Contains(out, portDeleteSuccessMessage()) {
		t.Errorf("stdout missing success message: %q", out)
	}
}

func TestPortDeleteInteractiveYesWordProceeds(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	_, err := runPortDelete(t, []string{portDeleteTestTunnelID}, nil, true, "YES\n")
	if err != nil {
		t.Fatalf("port delete after 'YES': %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != portDeletePath() {
		t.Fatalf("DELETE paths = %v, want [%s]", *calls, portDeletePath())
	}
}

func TestPortDeleteNonInteractiveWithoutYesFails(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	_, err := runPortDelete(t, []string{portDeleteTestTunnelID}, nil, false, "")
	if err == nil {
		t.Fatal("non-interactive port delete without --yes returned nil error")
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Errorf("error = %q, want hint mentioning --yes", err)
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times without --yes, want 0", got)
	}
}

func TestPortDeleteYesFlagDeletesPort(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	out, err := runPortDelete(t, []string{portDeleteTestTunnelID}, []string{"--yes"}, false, "")
	if err != nil {
		t.Fatalf("port delete --yes: %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != portDeletePath() {
		t.Fatalf("DELETE paths = %v, want [%s]", *calls, portDeletePath())
	}
	if !strings.Contains(out, portDeleteSuccessMessage()) {
		t.Errorf("stdout missing success message: %q", out)
	}
}

func TestPortDeleteShortYesFlagRegisteredAndDeletes(t *testing.T) {
	flag := portDeleteCmd.Flags().Lookup("yes")
	if flag == nil {
		t.Fatal("port delete command has no --yes flag")
	}
	if flag.Shorthand != "y" {
		t.Errorf("--yes shorthand = %q, want \"y\"", flag.Shorthand)
	}

	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	_, err := runPortDelete(t, []string{portDeleteTestTunnelID}, []string{"-y"}, false, "")
	if err != nil {
		t.Fatalf("port delete -y: %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != portDeletePath() {
		t.Fatalf("DELETE paths = %v, want [%s]", *calls, portDeletePath())
	}
}

func TestPortDeleteFailureDoesNotPrintSuccess(t *testing.T) {
	portDeleteTestHome(t)
	srv, calls := newPortDeleteTestServer(t, http.StatusForbidden)
	redirectPortDeleteServer(t, srv)
	stubPortDeleteClient(t)

	out, err := runPortDelete(t, []string{portDeleteTestTunnelID}, []string{"--yes"}, false, "")
	if err == nil {
		t.Fatal("port delete failure returned nil error")
	}
	if got := len(*calls); got != 1 {
		t.Fatalf("DELETE called %d times, want 1", got)
	}
	if strings.Contains(out, portDeleteSuccessMessage()) {
		t.Errorf("stdout printed success message on failure: %q", out)
	}
}

func TestPortDeleteHelpShowsYesFlag(t *testing.T) {
	flag := portDeleteCmd.Flags().Lookup("yes")
	if flag == nil || flag.Shorthand != "y" {
		t.Fatalf("port delete --yes/-y flag not registered: %+v", flag)
	}
}
