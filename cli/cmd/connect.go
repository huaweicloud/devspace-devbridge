/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os/signal"
	"syscall"
	"time"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"
	"github.com/spf13/cobra"

	"huawei.com/devbridge/internal/auth"
	"huawei.com/devbridge/internal/config"
	"huawei.com/devbridge/internal/i18n"
)

var hostPorts []int
var hostDescription string
var hostExpiration int
var connectToken string
var hostToken string
var hostAPIKey string
var connectAPIKey string

func portResultsToInt(results []devbridge.Port) []int {
	ports := make([]int, len(results))
	for i, p := range results {
		ports[i] = p.Port
	}
	return ports
}

func validatePorts(ports []int) error {
	if len(ports) == 0 {
		return fmt.Errorf("%s", i18n.T(i18n.Msg.Connect.PortsRequired))
	}
	for _, p := range ports {
		if p == devbridge.AllPortsSentinel {
			continue
		}
		if !isValidPort(p) {
			return fmt.Errorf(i18n.T(i18n.Msg.Connect.InvalidPortNumber), p)
		}
	}
	return nil
}

func isValidPort(port int) bool {
	return port > 0 && port <= math.MaxUint16
}

// sessionConfig holds the inputs shared by the host and connect sides.
type sessionConfig struct {
	tunnelID string
	ports    []int
	jwtToken string
}

func resolveHostConfig(cmd *cobra.Command, args []string) (sessionConfig, error) {
	if hostAPIKey != "" {
		auth.SetOverrideAPIKey(hostAPIKey)
	}
	if hostToken != "" {

		if len(args) == 0 || args[0] == "" {
			return sessionConfig{}, fmt.Errorf("%s", i18n.T(i18n.Msg.Connect.TokenRequiresTunnelID))
		}
		if cmd.Flags().Changed("ports") {
			fmt.Println(i18n.T(i18n.Msg.Connect.TokenModePortsNote))
		}
		return sessionConfig{tunnelID: args[0], jwtToken: hostToken}, nil
	}

	tunnelID, ports, err := resolveHostTunnelPorts(cmd, args)
	if err != nil {
		return sessionConfig{}, err
	}
	config := sessionConfig{tunnelID: tunnelID, ports: ports}

	if hostAPIKey == "" {
		client := newSDKClient()
		tokenResult, err := client.IssueToken(context.Background(), tunnelID, "host")
		if err != nil {
			return sessionConfig{}, fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.HostTokenFailed), err)
		}
		config.jwtToken = tokenResult.Token
	}
	return config, nil
}

// listTunnelPorts returns the tunnel id and its configured ports, failing when there are none.
func listTunnelPorts(client *devbridge.Devbridge, tunnelID string) (string, []int, error) {
	portsResult, err := client.ListPorts(context.Background(), tunnelID)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.ListPortsFailed), err)
	}
	ports := portResultsToInt(portsResult)
	if len(ports) == 0 {
		return "", nil, fmt.Errorf(i18n.T(i18n.Msg.Connect.NoPortsConfigured), tunnelID)
	}
	return tunnelID, ports, nil
}

// replaceTunnelPorts makes the tunnel's configured port set match ports, like
// `devtunnel host <tunnel-id> -p ...`. Listed ports that don't exist yet are
// created with the default auto protocol and deny-anonymous policy; configured
// ports that are not listed are deleted. Creation runs before deletion so a
// failure never leaves the tunnel empty.
func replaceTunnelPorts(client *devbridge.Devbridge, tunnelID string, ports []int) error {
	existing, err := client.ListPorts(context.Background(), tunnelID)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.ListPortsFailed), err)
	}
	existingSet := make(map[int]struct{}, len(existing))
	for _, p := range existing {
		existingSet[p.Port] = struct{}{}
	}
	wantedSet := make(map[int]struct{}, len(ports))
	for _, p := range ports {
		wantedSet[p] = struct{}{}
	}

	for _, p := range ports {
		if _, ok := existingSet[p]; ok {
			continue
		}
		allowAnon := false
		if err := client.CreatePort(context.Background(), tunnelID, p, "auto", &allowAnon); err != nil {
			return fmt.Errorf(i18n.T(i18n.Msg.Connect.CreatePortFailed), p, tunnelID, err)
		}
		existingSet[p] = struct{}{}
	}
	for _, p := range existing {
		if _, ok := wantedSet[p.Port]; ok {
			continue
		}
		if err := client.DeletePort(context.Background(), tunnelID, p.Port); err != nil {
			return fmt.Errorf(i18n.T(i18n.Msg.Port.DeleteFailed), p.Port, err)
		}
	}
	return nil
}

// createTunnelForPorts creates a temporary tunnel with an anonymous auto-protocol port for each port.
func createTunnelForPorts(client *devbridge.Devbridge, cmd *cobra.Command, ports []int) (string, error) {
	slog.Debug("Creating new tunnel", "ports", ports)
	var exp *int
	if cmd.Flags().Changed("expiration") {
		exp = &hostExpiration
	}
	result, err := client.CreateTunnel(
		context.Background(),
		fmt.Sprintf("tunnel-%d-%d", ports[0], time.Now().UnixMilli()%10000),
		hostDescription, exp)
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Tunnel.CreateFailed), err)
	}
	tunnelID := result.ID
	fmt.Printf(i18n.T(i18n.Msg.Connect.TunnelCreated), tunnelID)

	allowAnon := true
	for _, p := range ports {
		if err := client.CreatePort(context.Background(), tunnelID, p, "auto", &allowAnon); err != nil {
			return "", fmt.Errorf(i18n.T(i18n.Msg.Connect.CreatePortFailed), p, tunnelID, err)
		}
	}
	return tunnelID, nil
}

func resolveHostTunnelPorts(cmd *cobra.Command, args []string) (string, []int, error) {
	client := newSDKClient()

	if len(args) > 0 && args[0] != "" {
		explicitPorts := cmd.Flags().Changed("ports")
		if explicitPorts {
			if err := validatePorts(hostPorts); err != nil {
				return "", nil, err
			}
			if err := replaceTunnelPorts(client, args[0], hostPorts); err != nil {
				return "", nil, err
			}
			return args[0], hostPorts, nil
		}
		if _, _, err := listTunnelPorts(client, args[0]); err != nil {
			return "", nil, err
		}
		// Without -p, return nil so the Host refreshes the port set at runtime
		// through the REST API (Issue #50).
		return args[0], nil, nil
	}

	if !cmd.Flags().Changed("ports") {
		defaultID, err := config.LoadDefaultTunnel()
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.NoTunnelIDNoPorts), err)
		}
		// Same as above: API-resolved ports stay dynamic so the running Host
		// keeps refreshing them instead of pinning a static snapshot.
		if _, _, err := listTunnelPorts(client, defaultID); err != nil {
			return "", nil, err
		}
		return defaultID, nil, nil
	}

	if err := validatePorts(hostPorts); err != nil {
		return "", nil, err
	}

	newID, err := createTunnelForPorts(client, cmd, hostPorts)
	if err != nil {
		return "", nil, err
	}
	return newID, hostPorts, nil
}

var hostCmd = &cobra.Command{
	Use:   "host [tunnel-id]",
	Short: i18n.T(i18n.Msg.Connect.HostShort),
	Long:  i18n.T(i18n.Msg.Connect.HostLong),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		config, err := resolveHostConfig(cmd, args)
		if err != nil {
			return err
		}
		tunnelID, ports, jwtToken := config.tunnelID, config.ports, config.jwtToken

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		client := newSDKClient()
		return client.Host(ctx, devbridge.HostConfig{
			TunnelID: tunnelID,
			Ports:    ports,
			JWTToken: jwtToken,
			APIKey:   hostAPIKey,
		})
	}),
}

func resolveConnectConfig(args []string) (sessionConfig, error) {
	if connectAPIKey != "" {
		auth.SetOverrideAPIKey(connectAPIKey)
	}

	tunnelID, err := resolveConnectTunnelID(args)
	if err != nil {
		return sessionConfig{}, err
	}
	if connectToken != "" {
		return sessionConfig{tunnelID: tunnelID, jwtToken: connectToken}, nil
	}

	client := newSDKClient()
	portsResult, err := client.ListPorts(context.Background(), tunnelID)
	if err != nil {
		return sessionConfig{}, fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.ListPortsFailed), err)
	}
	if len(portsResult) == 0 {
		return sessionConfig{}, fmt.Errorf(i18n.T(i18n.Msg.Connect.NoPortsConfigured), tunnelID)
	}
	config := sessionConfig{tunnelID: tunnelID, ports: portResultsToInt(portsResult)}

	if connectAPIKey == "" {
		tokenResult, err := client.IssueToken(context.Background(), tunnelID, "connect")
		if err != nil {
			return sessionConfig{}, fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.ConnectTokenFailed), err)
		}
		config.jwtToken = tokenResult.Token
	}
	return config, nil
}

func resolveConnectTunnelID(args []string) (string, error) {
	if connectToken != "" {

		if len(args) == 0 || args[0] == "" {
			return "", fmt.Errorf("%s", i18n.T(i18n.Msg.Connect.TokenRequiresTunnelID))
		}
		return args[0], nil
	}
	if len(args) > 0 && args[0] != "" {
		return args[0], nil
	}
	id, err := config.LoadDefaultTunnel()
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Connect.TunnelIDRequired), err)
	}
	return id, nil
}

var connectCmd = &cobra.Command{
	Use:   "connect [tunnel-id]",
	Short: i18n.T(i18n.Msg.Connect.ConnectShort),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		config, err := resolveConnectConfig(args)
		if err != nil {
			return err
		}
		tunnelID, ports, jwtToken := config.tunnelID, config.ports, config.jwtToken

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		client := newSDKClient()
		return client.Connect(ctx, devbridge.ConnectConfig{
			TunnelID: tunnelID,
			Ports:    ports,
			JWTToken: jwtToken,
			APIKey:   connectAPIKey,
		})
	}),
}

func init() {
	RootCmd.AddCommand(hostCmd)
	RootCmd.AddCommand(connectCmd)
	hostCmd.Flags().IntSliceVarP(&hostPorts, "ports", "p", nil, i18n.T(i18n.Msg.Connect.FlagPorts))
	hostCmd.Flags().StringVarP(&hostDescription, "description", "d", "", i18n.T(i18n.Msg.Connect.FlagDescription))
	hostCmd.Flags().IntVarP(&hostExpiration, "expiration", "e", 0,
		i18n.T(i18n.Msg.Connect.FlagExpiration))
	hostCmd.Flags().StringVarP(&hostToken, "token", "t", "",
		i18n.T(i18n.Msg.Connect.FlagHostToken))
	hostCmd.Flags().StringVarP(&hostAPIKey, "api-key", "k", "",
		i18n.T(i18n.Msg.Connect.FlagHostAPIKey))
	connectCmd.Flags().StringVarP(&connectToken, "token", "t", "",
		i18n.T(i18n.Msg.Connect.FlagConnectToken))
	connectCmd.Flags().StringVarP(&connectAPIKey, "api-key", "k", "",
		i18n.T(i18n.Msg.Connect.FlagConnectAPIKey))
}
