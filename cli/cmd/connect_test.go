/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
)

// hostPortsTestTunnelID is the tunnel ID used by the host port-resolution tests.
const hostPortsTestTunnelID = "abcd2345"

type hostPortsCreateCall struct {
	Port           int
	Protocol       string
	AllowAnonymous bool
}

// hostPortsTestState records the port requests made by resolveHostTunnelPorts.
type hostPortsTestState struct {
	mu      sync.Mutex
	ports   []int
	created []hostPortsCreateCall
	deleted []int
	gets    int
}

func (s *hostPortsTestState) snapshot() (ports []int, created []hostPortsCreateCall, deleted []int, gets int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.ports...), append([]hostPortsCreateCall(nil), s.created...), append([]int(nil), s.deleted...), s.gets
}

// hostPortsTestCmd builds a host-like command whose -p flag binds hostPorts.
func hostPortsTestCmd(t *testing.T, flagArgs ...string) *cobra.Command {
	t.Helper()
	oldPorts := hostPorts
	hostPorts = nil
	t.Cleanup(func() { hostPorts = oldPorts })

	cmd := &cobra.Command{Use: "host"}
	cmd.Flags().IntSliceVarP(&hostPorts, "ports", "p", nil, "")
	if err := cmd.Flags().Parse(flagArgs); err != nil {
		t.Fatalf("parse flags %v: %v", flagArgs, err)
	}
	return cmd
}

// hostPortsTestServer serves the tunnel ports API over an in-memory port list.
func hostPortsTestServer(t *testing.T, initial []int) (*httptest.Server, *hostPortsTestState) {
	t.Helper()
	state := &hostPortsTestState{ports: append([]int(nil), initial...)}
	basePath := "/v1/tunnels/" + hostPortsTestTunnelID + "/ports"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != basePath && !strings.HasPrefix(r.URL.Path, basePath+"/") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			state.mu.Lock()
			state.gets++
			rows := make([]map[string]any, 0, len(state.ports))
			for _, p := range state.ports {
				rows = append(rows, map[string]any{
					"tunnelId":       hostPortsTestTunnelID,
					"port":           p,
					"protocol":       "auto",
					"allowAnonymous": true,
				})
			}
			state.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rows)
		case http.MethodPost:
			var req struct {
				Port           int    `json:"port"`
				Protocol       string `json:"protocol"`
				AllowAnonymous *bool  `json:"allowAnonymous"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode create port request: %v", err)
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			allowAnon := req.AllowAnonymous != nil && *req.AllowAnonymous
			state.mu.Lock()
			state.ports = append(state.ports, req.Port)
			state.created = append(state.created, hostPortsCreateCall{
				Port:           req.Port,
				Protocol:       req.Protocol,
				AllowAnonymous: allowAnon,
			})
			state.mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			port, ok := hostPortsTestPortFromPath(r.URL.Path, basePath)
			if !ok {
				t.Errorf("unexpected delete path %s", r.URL.Path)
				http.NotFound(w, r)
				return
			}
			state.mu.Lock()
			state.deleted = append(state.deleted, port)
			kept := state.ports[:0]
			for _, p := range state.ports {
				if p != port {
					kept = append(kept, p)
				}
			}
			state.ports = kept
			state.mu.Unlock()
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected method %s %s", r.Method, r.URL.Path)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, state
}

func hostPortsTestPortFromPath(path, basePath string) (int, bool) {
	suffix := strings.TrimPrefix(path, basePath+"/")
	if suffix == "" || suffix == path {
		return 0, false
	}
	port := 0
	for _, c := range suffix {
		if c < '0' || c > '9' {
			return 0, false
		}
		port = port*10 + int(c-'0')
	}
	return port, true
}

func TestResolveHostTunnelPortsKeepsExplicitPortsForExistingTunnel(t *testing.T) {
	testHome(t)
	srv, state := hostPortsTestServer(t, []int{8080, 9090})
	redirectConfigServer(t, srv)
	stubSDKClient(t)

	cmd := hostPortsTestCmd(t, "-p", "8080", "-p", "9090")
	tunnelID, ports, err := resolveHostTunnelPorts(cmd, []string{hostPortsTestTunnelID})
	if err != nil {
		t.Fatalf("resolveHostTunnelPorts: %v", err)
	}
	if tunnelID != hostPortsTestTunnelID {
		t.Fatalf("tunnelID = %q, want %q", tunnelID, hostPortsTestTunnelID)
	}
	if !reflect.DeepEqual(ports, []int{8080, 9090}) {
		t.Fatalf("ports = %v, want [8080 9090] (explicit -p must select static mode)", ports)
	}
	current, created, deleted, _ := state.snapshot()
	if len(created) != 0 || len(deleted) != 0 {
		t.Fatalf("matching port list must not change config: created %v, deleted %v, current %v", created, deleted, current)
	}
}

func TestResolveHostTunnelPortsWithoutPortsStaysDynamic(t *testing.T) {
	testHome(t)
	srv, _ := hostPortsTestServer(t, []int{8080, 9090})
	redirectConfigServer(t, srv)
	stubSDKClient(t)

	cmd := hostPortsTestCmd(t)
	tunnelID, ports, err := resolveHostTunnelPorts(cmd, []string{hostPortsTestTunnelID})
	if err != nil {
		t.Fatalf("resolveHostTunnelPorts: %v", err)
	}
	if tunnelID != hostPortsTestTunnelID {
		t.Fatalf("tunnelID = %q, want %q", tunnelID, hostPortsTestTunnelID)
	}
	if ports != nil {
		t.Fatalf("ports = %v, want nil (dynamic mode must let the Host refresh ports)", ports)
	}
}

func TestResolveHostTunnelPortsRejectsInvalidExplicitPort(t *testing.T) {
	testHome(t)
	srv, state := hostPortsTestServer(t, []int{8080})
	redirectConfigServer(t, srv)
	stubSDKClient(t)

	cmd := hostPortsTestCmd(t, "-p", "70000")
	_, _, err := resolveHostTunnelPorts(cmd, []string{hostPortsTestTunnelID})
	if err == nil {
		t.Fatal("resolveHostTunnelPorts accepted port 70000")
	}
	if !strings.Contains(err.Error(), "70000") {
		t.Fatalf("error %q must name the invalid port", err)
	}
	_, created, deleted, gets := state.snapshot()
	if len(created) != 0 || len(deleted) != 0 || gets != 0 {
		t.Fatalf("invalid port must fail before API calls: created %v, deleted %v, gets %d", created, deleted, gets)
	}
}

func TestResolveHostTunnelPortsAddsExplicitPortsOnEmptyTunnel(t *testing.T) {
	testHome(t)
	srv, state := hostPortsTestServer(t, nil)
	redirectConfigServer(t, srv)
	stubSDKClient(t)

	cmd := hostPortsTestCmd(t, "-p", "8080")
	tunnelID, ports, err := resolveHostTunnelPorts(cmd, []string{hostPortsTestTunnelID})
	if err != nil {
		t.Fatalf("resolveHostTunnelPorts: %v", err)
	}
	if tunnelID != hostPortsTestTunnelID || !reflect.DeepEqual(ports, []int{8080}) {
		t.Fatalf("resolved (%q, %v), want (%q, [8080])", tunnelID, ports, hostPortsTestTunnelID)
	}
	current, created, deleted, _ := state.snapshot()
	wantCreated := []hostPortsCreateCall{{Port: 8080, Protocol: "auto", AllowAnonymous: false}}
	if !reflect.DeepEqual(created, wantCreated) {
		t.Fatalf("created = %v, want %v", created, wantCreated)
	}
	if len(deleted) != 0 || !reflect.DeepEqual(current, []int{8080}) {
		t.Fatalf("deleted = %v, current = %v, want none deleted and tunnel ports [8080]", deleted, current)
	}
}

func TestResolveHostTunnelPortsReplacesExistingTunnelPorts(t *testing.T) {
	testHome(t)
	srv, state := hostPortsTestServer(t, []int{8080, 9090})
	redirectConfigServer(t, srv)
	stubSDKClient(t)

	cmd := hostPortsTestCmd(t, "-p", "9090", "-p", "3000")
	tunnelID, ports, err := resolveHostTunnelPorts(cmd, []string{hostPortsTestTunnelID})
	if err != nil {
		t.Fatalf("resolveHostTunnelPorts: %v", err)
	}
	if tunnelID != hostPortsTestTunnelID || !reflect.DeepEqual(ports, []int{9090, 3000}) {
		t.Fatalf("resolved (%q, %v), want (%q, [9090 3000])", tunnelID, ports, hostPortsTestTunnelID)
	}
	current, created, deleted, _ := state.snapshot()
	wantCreated := []hostPortsCreateCall{{Port: 3000, Protocol: "auto", AllowAnonymous: false}}
	sort.Ints(current)
	sort.Ints(deleted)
	if !reflect.DeepEqual(created, wantCreated) {
		t.Fatalf("created = %v, want %v", created, wantCreated)
	}
	if !reflect.DeepEqual(deleted, []int{8080}) {
		t.Fatalf("deleted = %v, want [8080]", deleted)
	}
	if !reflect.DeepEqual(current, []int{3000, 9090}) {
		t.Fatalf("tunnel ports = %v, want [3000 9090]", current)
	}
}
