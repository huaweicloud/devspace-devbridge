/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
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

var pingInterval int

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
		if pingInterval <= 0 {
			return fmt.Errorf(i18n.T(i18n.Msg.Echo.IntervalMustBePositive), pingInterval)
		}
		interval := time.Duration(pingInterval) * time.Millisecond

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return nil
			default:
				result := netutil.PingURI(ctx, uri, echoPingTimeout)
				if ctx.Err() != nil {
					return nil
				}
				statusText := result.StatusText
				if result.Err != nil {
					fmt.Printf(i18n.T(i18n.Msg.Echo.PingResultErr),
						statusText,
						result.Latency.Milliseconds(), result.Err)
					return nil
				}
				fmt.Printf(i18n.T(i18n.Msg.Echo.PingResultOK),
					statusText,
					result.Latency.Milliseconds())
			}
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
			}
		}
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
