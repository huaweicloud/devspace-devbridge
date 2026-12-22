/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"huawei.com/devbridge/internal/i18n"
)

var (
	portNumber    int
	portProtocol  string
	portAllowAnon bool
	portDenyAnon  bool
)

var validProtocols = map[string]bool{
	"http":  true,
	"https": true,
	"auto":  true,
}

func validateProtocolLocal(protocol string) error {
	if !validProtocols[protocol] {
		return fmt.Errorf(i18n.T(i18n.Msg.Port.InvalidProtocol), protocol)
	}
	return nil
}

// resolveAllowAnon resolves --allow-anonymous / --deny-anonymous into the
// allow-anonymous boolean. It returns (nil, nil) when neither flag is set,
// meaning "leave unchanged", and an error when both flags are set.
func resolveAllowAnon(cmd *cobra.Command) (*bool, error) {
	allowSet := cmd.Flags().Changed("allow-anonymous")
	denySet := cmd.Flags().Changed("deny-anonymous")
	if allowSet && denySet {
		return nil, errors.New(i18n.T(i18n.Msg.Port.FlagAllowAnonConflict))
	}
	if allowSet {
		v, _ := cmd.Flags().GetBool("allow-anonymous")
		return &v, nil
	}
	if denySet {
		v, _ := cmd.Flags().GetBool("deny-anonymous")
		allow := !v
		return &allow, nil
	}
	return nil, nil
}

var portCmd = &cobra.Command{
	Use:   "port",
	Short: i18n.T(i18n.Msg.Port.PortShort),
}

var portCreateCmd = &cobra.Command{
	Use:   "create [tunnel-id]",
	Short: i18n.T(i18n.Msg.Port.PortCreateShort),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		tunnelID, err := getTunnelIDArg(args)
		if err != nil {
			return err
		}
		if err := validateProtocolLocal(portProtocol); err != nil {
			return err
		}
		allowAnon, err := resolveAllowAnon(cmd)
		if err != nil {
			return err
		}
		if allowAnon == nil {
			deny := false
			allowAnon = &deny
		}
		client := newSDKClient()
		if err := client.CreatePort(context.Background(), tunnelID, portNumber, portProtocol, allowAnon); err != nil {
			return fmt.Errorf(i18n.T(i18n.Msg.Port.AddFailed), portNumber, err)
		}
		fmt.Println(i18n.T(i18n.Msg.Port.PortCreated))
		printPortChangeHint(tunnelID)
		return nil
	}),
}

var portListCmd = &cobra.Command{
	Use:   "list [tunnel-id]",
	Short: i18n.T(i18n.Msg.Port.PortListShort),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		tunnelID, err := getTunnelIDArg(args)
		if err != nil {
			return err
		}
		client := newSDKClient()
		ports, err := client.ListPorts(context.Background(), tunnelID)
		if err != nil {
			return err
		}
		if len(ports) == 0 {
			fmt.Println(i18n.T(i18n.Msg.Port.PortListEmpty))
			return nil
		}
		headers := []string{
			i18n.T(i18n.Msg.Port.Port),
			i18n.T(i18n.Msg.Port.Protocol),
			i18n.T(i18n.Msg.Port.AllowAnonymous),
			i18n.T(i18n.Msg.Port.TunnelID),
		}
		var rows [][]string
		for _, p := range ports {
			rows = append(rows, []string{
				strconv.Itoa(p.Port),
				p.Protocol,
				strconv.FormatBool(p.AllowAnonymous),
				p.TunnelID,
			})
		}
		printTable(headers, rows)
		return nil
	}),
}

var portShowCmd = &cobra.Command{
	Use:   "show [tunnel-id]",
	Short: i18n.T(i18n.Msg.Port.PortShowShort),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		tunnelID, err := getTunnelIDArg(args)
		if err != nil {
			return err
		}
		client := newSDKClient()
		result, err := client.ShowPort(context.Background(), tunnelID, portNumber)
		if err != nil {
			return err
		}
		printKV(kvPair{
			{i18n.T(i18n.Msg.Tunnel.TunnelID), result.TunnelID},
			{i18n.T(i18n.Msg.Port.Port), strconv.Itoa(result.Port)},
			{i18n.T(i18n.Msg.Port.Protocol), result.Protocol},
			{i18n.T(i18n.Msg.Port.AllowAnonymous), strconv.FormatBool(result.AllowAnonymous)},
		})
		return nil
	}),
}

var portUpdateCmd = &cobra.Command{
	Use:   "update [tunnel-id]",
	Short: i18n.T(i18n.Msg.Port.PortUpdateShort),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		tunnelID, err := getTunnelIDArg(args)
		if err != nil {
			return err
		}
		client := newSDKClient()
		allowAnon, err := resolveAllowAnon(cmd)
		if err != nil {
			return err
		}
		if err := client.UpdatePort(context.Background(), tunnelID, portNumber, allowAnon); err != nil {
			return err
		}
		fmt.Println(i18n.T(i18n.Msg.Port.PortUpdated))
		printPortChangeHint(tunnelID)
		return nil
	}),
}

var portDeleteCmd = &cobra.Command{
	Use:   "delete [tunnel-id]",
	Short: i18n.T(i18n.Msg.Port.PortDeleteShort),
	Args:  cobra.MaximumNArgs(1),
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		tunnelID, err := getTunnelIDArg(args)
		if err != nil {
			return err
		}
		if err := confirmOrAbort(cmd, "yes", fmt.Sprintf(i18n.T(i18n.Msg.Port.ConfirmDeletePort), portNumber, tunnelID)); err != nil {
			return err
		}
		client := newSDKClient()
		if err := client.DeletePort(context.Background(), tunnelID, portNumber); err != nil {
			return fmt.Errorf(i18n.T(i18n.Msg.Port.DeleteFailed), portNumber, err)
		}
		// Do not report a silent success: a Host started with explicit ports
		// does not pick this change up until it is restarted.
		fmt.Printf(i18n.T(i18n.Msg.Port.DeleteSuccess), portNumber, tunnelID)
		printPortChangeHint(tunnelID)
		return nil
	}),
}

// printPortChangeHint tells the user how the port change reaches a running
// Host. Dynamic port mode picks it up at runtime; explicit-port (static) mode
// requires a restart, and the exact restart command is shown.
func printPortChangeHint(tunnelID string) {
	fmt.Printf(i18n.T(i18n.Msg.Port.PortChangeHint)+"\n", tunnelID)
}

func init() {
	portCreateCmd.Flags().IntVarP(&portNumber, "port-number", "p", 0, i18n.T(i18n.Msg.Port.FlagPortRequired))
	portCreateCmd.Flags().StringVar(&portProtocol, "protocol", "auto", i18n.T(i18n.Msg.Port.FlagProtocol))
	portCreateCmd.Flags().BoolVarP(&portAllowAnon, "allow-anonymous", "a", false, i18n.T(i18n.Msg.Port.FlagAllowAnon))
	portCreateCmd.Flags().BoolVar(&portDenyAnon, "deny-anonymous", false, i18n.T(i18n.Msg.Port.FlagDenyAnon))
	_ = portCreateCmd.MarkFlagRequired("port-number")

	portShowCmd.Flags().IntVarP(&portNumber, "port-number", "p", 0, i18n.T(i18n.Msg.Port.FlagPortNumber))
	_ = portShowCmd.MarkFlagRequired("port-number")

	portUpdateCmd.Flags().IntVarP(&portNumber, "port-number", "p", 0, i18n.T(i18n.Msg.Port.FlagPortNumber))
	portUpdateCmd.Flags().BoolVarP(&portAllowAnon, "allow-anonymous", "a", false, i18n.T(i18n.Msg.Port.FlagAllowAnon))
	portUpdateCmd.Flags().BoolVar(&portDenyAnon, "deny-anonymous", false, i18n.T(i18n.Msg.Port.FlagDenyAnon))
	_ = portUpdateCmd.MarkFlagRequired("port-number")

	portDeleteCmd.Flags().IntVarP(&portNumber, "port-number", "p", 0, i18n.T(i18n.Msg.Port.FlagPortNumber))
	portDeleteCmd.Flags().BoolP("yes", "y", false, i18n.T(i18n.Msg.Common.FlagYes))
	_ = portDeleteCmd.MarkFlagRequired("port-number")

	portCmd.AddCommand(portCreateCmd, portListCmd, portShowCmd, portUpdateCmd, portDeleteCmd)
	RootCmd.AddCommand(portCmd)
}
