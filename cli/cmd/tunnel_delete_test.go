package cmd

import (
	"bufio"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"

	"huawei.com/devbridge/internal/config"
	"huawei.com/devbridge/internal/i18n"
)

// deleteTestHome isolates HOME (and the Windows equivalent used by
// os.UserHomeDir) so the CLI config file never touches the real user config.
func deleteTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

// newDeleteTunnelTestServer counts DELETE requests per tunnel path and answers
// with the given statuses (default 200).
func newDeleteTunnelTestServer(t *testing.T, statuses ...int) (*httptest.Server, *[]string) {
	t.Helper()
	tunnelIDs := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/tunnels/", func(w http.ResponseWriter, r *http.Request) {
		tunnelIDs = append(tunnelIDs, strings.TrimPrefix(r.URL.Path, "/v1/tunnels/"))
		if r.Method != http.MethodDelete {
			t.Errorf("unexpected method %q, want DELETE", r.Method)
		}
		status := http.StatusOK
		if len(statuses) > 0 {
			status = statuses[len(tunnelIDs)-1]
		}
		w.WriteHeader(status)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &tunnelIDs
}

// redirectDeleteTunnelServer points the CLI API server domain at the test server.
func redirectDeleteTunnelServer(t *testing.T, srv *httptest.Server) {
	t.Helper()
	old := config.DefaultServerDomain
	config.DefaultServerDomain = srv.URL
	t.Cleanup(func() { config.DefaultServerDomain = old })
}

// stubDeleteTunnelClient replaces the SDK client factory with one bound to the
// redirected test server (no credentials needed).
func stubDeleteTunnelClient(t *testing.T) {
	t.Helper()
	old := newSDKClient
	newSDKClient = func() *devbridge.Devbridge { return config.NewClient("", "test") }
	t.Cleanup(func() { newSDKClient = old })
}

// runTunnelDelete executes deleteCmd.RunE under controlled conditions: yesFlag
// is parsed as a CLI flag, tty controls TTY detection, and answer (when
// non-empty) is served to the confirmation reader.
func runTunnelDelete(t *testing.T, args []string, flagArgs []string, tty bool, answer string) (string, error) {
	t.Helper()

	if f := deleteCmd.Flags().Lookup("yes"); f != nil {
		if err := deleteCmd.Flags().Set("yes", "false"); err != nil {
			t.Fatalf("reset --yes flag: %v", err)
		}
	}
	if len(flagArgs) > 0 {
		if err := deleteCmd.Flags().Parse(flagArgs); err != nil {
			t.Fatalf("parse flags %v: %v", flagArgs, err)
		}
	}
	t.Cleanup(func() {
		if f := deleteCmd.Flags().Lookup("yes"); f != nil {
			_ = deleteCmd.Flags().Set("yes", "false")
		}
	})

	oldIsTTY := confirmIsTTY
	confirmIsTTY = func(f *os.File) bool { return tty }
	t.Cleanup(func() { confirmIsTTY = oldIsTTY })

	oldReader := confirmReader
	confirmReader = nil
	if answer != "" {
		confirmReader = bufio.NewReader(strings.NewReader(answer))
	}
	t.Cleanup(func() { confirmReader = oldReader })

	var out bytes.Buffer
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	os.Stdout = w

	runErr := func() error {
		defer func() {
			os.Stdout = oldStdout
			_ = w.Close()
		}()
		return deleteCmd.RunE(deleteCmd, args)
	}()
	_, _ = out.ReadFrom(r)
	_ = r.Close()
	return out.String(), runErr
}

// --- deleteCmd confirmation regression tests (Issue #80) ---

func TestTunnelDeleteInteractiveDenyAborts(t *testing.T) {
	deleteTestHome(t)
	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	out, err := runTunnelDelete(t, []string{"abcd2345"}, nil, true, "n\n")
	if err == nil {
		t.Fatal("delete after 'n' returned nil error, want abort")
	}
	if !strings.Contains(err.Error(), i18n.T(i18n.Msg.Tunnel.DeleteAborted)) {
		t.Errorf("error = %q, want abort message", err)
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times after abort, want 0", got)
	}
	if !strings.Contains(out, "abcd2345") {
		t.Errorf("prompt does not name the tunnel ID: %q", out)
	}
}

func TestTunnelDeleteInteractiveEmptyAnswerAborts(t *testing.T) {
	deleteTestHome(t)
	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	_, err := runTunnelDelete(t, []string{"abcd2345"}, nil, true, "\n")
	if err == nil {
		t.Fatal("delete after empty line returned nil error, want abort")
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times after empty answer, want 0", got)
	}
}

func TestTunnelDeleteInteractiveYesProceeds(t *testing.T) {
	deleteTestHome(t)
	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	out, err := runTunnelDelete(t, []string{"abcd2345"}, nil, true, "y\n")
	if err != nil {
		t.Fatalf("delete after 'y': %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != "abcd2345" {
		t.Fatalf("DELETE calls = %v, want [abcd2345]", *calls)
	}
	if !strings.Contains(out, i18n.T(i18n.Msg.Tunnel.TunnelDeleted)) {
		t.Errorf("stdout missing success message: %q", out)
	}
}

func TestTunnelDeleteNonInteractiveWithoutYesFails(t *testing.T) {
	deleteTestHome(t)
	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	_, err := runTunnelDelete(t, []string{"abcd2345"}, nil, false, "")
	if err == nil {
		t.Fatal("non-interactive delete without --yes returned nil error")
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Errorf("error = %q, want hint mentioning --yes", err)
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times without --yes, want 0", got)
	}
}

func TestTunnelDeleteYesFlagDeletesTunnel(t *testing.T) {
	deleteTestHome(t)
	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	_, err := runTunnelDelete(t, []string{"abcd2345"}, []string{"--yes"}, false, "")
	if err != nil {
		t.Fatalf("delete --yes: %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != "abcd2345" {
		t.Fatalf("DELETE calls = %v, want [abcd2345]", *calls)
	}
}

func TestTunnelDeleteShortYesFlagRegisteredAndDeletes(t *testing.T) {
	flag := deleteCmd.Flags().Lookup("yes")
	if flag == nil {
		t.Fatal("delete command has no --yes flag")
	}
	if flag.Shorthand != "y" {
		t.Errorf("--yes shorthand = %q, want \"y\"", flag.Shorthand)
	}

	deleteTestHome(t)
	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	_, err := runTunnelDelete(t, []string{"abcd2345"}, []string{"-y"}, false, "")
	if err != nil {
		t.Fatalf("delete -y: %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != "abcd2345" {
		t.Fatalf("DELETE calls = %v, want [abcd2345]", *calls)
	}
}

func TestTunnelDeleteDefaultTunnelConfirmShowsIDAndDenyKeepsDefault(t *testing.T) {
	deleteTestHome(t)
	if err := config.StoreDefaultTunnel("abcd2345"); err != nil {
		t.Fatalf("store default tunnel: %v", err)
	}

	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	out, err := runTunnelDelete(t, nil, nil, true, "n\n")
	if err == nil {
		t.Fatal("denied default-tunnel delete returned nil error")
	}
	if got := len(*calls); got != 0 {
		t.Fatalf("DELETE called %d times after abort, want 0", got)
	}
	if !strings.Contains(out, "abcd2345") {
		t.Errorf("prompt does not name the resolved default tunnel ID: %q", out)
	}
	if id, _ := config.LoadDefaultTunnel(); id != "abcd2345" {
		t.Errorf("default tunnel = %q after abort, want abcd2345", id)
	}
}

func TestTunnelDeleteDefaultTunnelWithYesClearsDefault(t *testing.T) {
	deleteTestHome(t)
	if err := config.StoreDefaultTunnel("abcd2345"); err != nil {
		t.Fatalf("store default tunnel: %v", err)
	}

	srv, calls := newDeleteTunnelTestServer(t)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	out, err := runTunnelDelete(t, nil, []string{"--yes"}, false, "")
	if err != nil {
		t.Fatalf("delete default tunnel --yes: %v", err)
	}
	if got := len(*calls); got != 1 || (*calls)[0] != "abcd2345" {
		t.Fatalf("DELETE calls = %v, want [abcd2345]", *calls)
	}
	if _, err := config.LoadDefaultTunnel(); err == nil {
		t.Error("default tunnel still set after successful delete")
	}
	if !strings.Contains(out, i18n.T(i18n.Msg.Tunnel.DefaultTunnelCleared)) {
		t.Errorf("stdout missing cleared hint: %q", out)
	}
}

func TestTunnelDeleteFailureKeepsDefaultTunnel(t *testing.T) {
	deleteTestHome(t)
	if err := config.StoreDefaultTunnel("abcd2345"); err != nil {
		t.Fatalf("store default tunnel: %v", err)
	}

	srv, calls := newDeleteTunnelTestServer(t, http.StatusForbidden)
	redirectDeleteTunnelServer(t, srv)
	stubDeleteTunnelClient(t)

	_, err := runTunnelDelete(t, nil, []string{"--yes"}, false, "")
	if err == nil {
		t.Fatal("delete failure returned nil error")
	}
	if got := len(*calls); got != 1 {
		t.Fatalf("DELETE called %d times, want 1", got)
	}
	if id, _ := config.LoadDefaultTunnel(); id != "abcd2345" {
		t.Errorf("default tunnel = %q after failed delete, want abcd2345", id)
	}
}
