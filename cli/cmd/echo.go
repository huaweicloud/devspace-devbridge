/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"huawei.com/devbridge/internal/i18n"
	"huawei.com/devbridge/internal/netutil"
)

const (
	echoPingTimeout       = 10 * time.Second
	defaultPingIntervalMS = 1000
)

var (
	echoPort      int
	echoInterface string
)

var (
	pingInterval int
)

func validatePingURI(rawURI string) error {
	u, err := url.Parse(rawURI)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf(i18n.T(i18n.Msg.Echo.InvalidPingURI), rawURI)
	}
	return nil
}

// runPingLoop probes uri until the context is cancelled (SIGINT/SIGTERM) or a
// probe fails. Business-level errors (the tunneled service's own 4xx/5xx
// responses) carry a nil Err and never stop the loop, so a recovering tunnel
// is observed again. Transport-level failures — tunnel disconnected, gateway
// error, or the request not reaching the tunnel infrastructure — print the
// error line and end the loop immediately with that error (exit code 1),
// matching devtunnel ping.
func runPingLoop(ctx context.Context, uri string, probe func(context.Context, string) *netutil.PingResult, interval time.Duration, out io.Writer) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		result := probe(ctx, uri)
		if ctx.Err() != nil {
			return nil
		}
		if result.Err != nil {
			// Fail fast: print the error line and exit with code 1.
			_, _ = fmt.Fprintf(out, i18n.T(i18n.Msg.Echo.PingResultErr),
				result.StatusText, result.Latency.Milliseconds(), result.Err)
			return result.Err
		}
		_, _ = fmt.Fprintf(out, i18n.T(i18n.Msg.Echo.PingResultOK),
			result.StatusText, result.Latency.Milliseconds())

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

var echoCmd = &cobra.Command{
	Use:   "echo",
	Short: i18n.T(i18n.Msg.Echo.EchoShort),
	Args:  cobra.NoArgs,
	RunE: runError(func(cmd *cobra.Command, args []string) error {

		if cmd.Flags().Changed("port") && (echoPort < minPort || echoPort > maxPort) {
			return fmt.Errorf(i18n.T(i18n.Msg.Echo.InvalidPortNumber), echoPort)
		}
		listenAddr := fmt.Sprintf("%s:%d", echoInterface, echoPort)
		return runHTTPEcho(listenAddr)
	}),
}

var pingCmd = &cobra.Command{
	Use:   "ping <uri>",
	Short: i18n.T(i18n.Msg.Ping.PingShort),
	Args:  cobra.ExactArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		uri := args[0]
		if err := validatePingURI(uri); err != nil {
			return err
		}
		if pingInterval <= 0 {
			return fmt.Errorf(i18n.T(i18n.Msg.Echo.IntervalMustBePositive), pingInterval)
		}
		interval := time.Duration(pingInterval) * time.Millisecond

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		probe := func(ctx context.Context, uri string) *netutil.PingResult {
			return netutil.PingURI(ctx, uri, echoPingTimeout)
		}
		err := runPingLoop(ctx, uri, probe, interval, cmd.OutOrStdout())
		return err
	}),
}

func runHTTPEcho(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("%s at: http://%s\n", i18n.T(i18n.Msg.Echo.EchoStarted), ln.Addr().String())
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleHTTPEcho)
	server := &http.Server{Handler: mux}
	return server.Serve(ln)
}

func handleHTTPEcho(w http.ResponseWriter, r *http.Request) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s: %s\n", i18n.T(i18n.Msg.Echo.Method), r.Method))
	sb.WriteString(fmt.Sprintf("%s: %s\n", i18n.T(i18n.Msg.Echo.URL), r.URL.String()))
	sb.WriteString(fmt.Sprintf("%s: %s\n", i18n.T(i18n.Msg.Echo.Host), r.Host))
	sb.WriteString(fmt.Sprintf("%s: %s\n", i18n.T(i18n.Msg.Echo.RemoteAddr), r.RemoteAddr))
	sb.WriteString(fmt.Sprintf("%s: %s\n", i18n.T(i18n.Msg.Echo.Proto), r.Proto))
	sb.WriteString(fmt.Sprintf("%s:\n", i18n.T(i18n.Msg.Echo.Headers)))
	for k, v := range r.Header {
		sb.WriteString(fmt.Sprintf("  %s: %v\n", k, v))
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(sb.String())); err != nil {
		slog.Debug("echo response write failed", "err", err)
	}
}

func init() {
	echoCmd.Flags().IntVarP(&echoPort, "port", "p", 0, i18n.T(i18n.Msg.Common.FlagEchoPort))
	echoCmd.Flags().StringVarP(&echoInterface, "interface", "i", "127.0.0.1", i18n.T(i18n.Msg.Common.FlagInterface))
	RootCmd.AddCommand(echoCmd)

	pingCmd.Flags().IntVarP(&pingInterval, "interval", "i",
		defaultPingIntervalMS, i18n.T(i18n.Msg.Common.FlagPingInterval))
	RootCmd.AddCommand(pingCmd)
}
