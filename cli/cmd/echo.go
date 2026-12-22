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

type pingStats struct {
	total    int
	failures int
}

func validatePingURI(rawURI string) error {
	u, err := url.Parse(rawURI)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf(i18n.T(i18n.Msg.Echo.InvalidPingURI), rawURI)
	}
	return nil
}

// runPingLoop probes uri until the context is cancelled (SIGINT/SIGTERM).
// A single failed probe never terminates the loop: the failure is reported
// and the loop keeps waiting for the next interval so a recovering tunnel
// is observed again — same semantics as devtunnel ping. When the loop ends,
// the returned error reflects the probe outcomes: all probes succeeded (or
// none ran) → nil (exit code 0); any probe failed → error (exit code 1),
// mirroring ICMP ping's exit status.
func runPingLoop(ctx context.Context, uri string, probe func(context.Context, string) *netutil.PingResult, interval time.Duration, out io.Writer) (pingStats, error) {
	stats := pingStats{}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return stats, pingSummaryError(stats)
		default:
		}

		result := probe(ctx, uri)
		if ctx.Err() != nil {
			return stats, pingSummaryError(stats)
		}
		stats.total++
		if result.Err != nil {
			stats.failures++
			_, _ = fmt.Fprintf(out, i18n.T(i18n.Msg.Echo.PingResultErr),
				result.StatusText, result.Latency.Milliseconds(), result.Err)
		} else {
			_, _ = fmt.Fprintf(out, i18n.T(i18n.Msg.Echo.PingResultOK),
				result.StatusText, result.Latency.Milliseconds())
		}

		select {
		case <-ctx.Done():
			return stats, pingSummaryError(stats)
		case <-ticker.C:
		}
	}
}

// pingSummaryError summarizes the run on exit, mirroring ICMP ping's closing
// statistics: a summary line always prints; a non-nil error is returned only
// when some probe failed, which maps to exit code 1.
func pingSummaryError(stats pingStats) error {
	if stats.total == 0 {
		return nil
	}
	if stats.failures > 0 {
		return fmt.Errorf(i18n.T(i18n.Msg.Echo.PingFailedSummary), stats.total, stats.failures)
	}
	return nil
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
		_, err := runPingLoop(ctx, uri, probe, interval, cmd.OutOrStdout())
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
