/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"context"
	"fmt"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"
	"github.com/spf13/cobra"

	"huawei.com/devbridge/internal/i18n"
)

var limitsCmd = &cobra.Command{
	Use:   "limits",
	Short: i18n.T(i18n.Msg.Limits.LimitsShort),
	Args:  cobra.NoArgs,
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		client := newSDKClient()
		result, err := client.GetLimits(context.Background())
		if err != nil {
			return err
		}
		printLimitsDetail(result)
		return nil
	}),
}

const percentScale = 100 // percent conversion factor

func printLimitsDetail(l *devbridge.Limits) {
	current := l.QuotaBytes - l.RemainingBytes
	currentStr := formatBytes(current)
	if l.QuotaBytes > 0 {
		percent := float64(current) * percentScale / float64(l.QuotaBytes)
		currentStr = fmt.Sprintf("%s (%.0f%%)", currentStr, percent)
	}
	printKV(kvPair{
		{i18n.T(i18n.Msg.Limits.QuotaResetAt), formatTime(l.ResetAt)},
		{i18n.T(i18n.Msg.Limits.QuotaBytes), formatBytes(l.QuotaBytes)},
		{i18n.T(i18n.Msg.Limits.Current), currentStr},
		{i18n.T(i18n.Msg.Limits.ActiveTunnels), fmt.Sprintf("%d", l.ActiveTunnels)},
		{i18n.T(i18n.Msg.Limits.MaxTunnels), fmt.Sprintf("%d", l.MaxTunnels)},
		{i18n.T(i18n.Msg.Limits.MaxPortsPerTunnel), fmt.Sprintf("%d", l.MaxPortsPerTunnel)},
		{i18n.T(i18n.Msg.Limits.MaxHostsPerTunnel), fmt.Sprintf("%d", l.MaxHostsPerTunnel)},
		{i18n.T(i18n.Msg.Limits.MaxTunnelBandwidth), formatBytes(l.MaxTunnelBandwidthBytesPerSecond) + "/s"},
		{i18n.T(i18n.Msg.Limits.MaxHTTPRequestsPerMinutePerPort), fmt.Sprintf("%d", l.MaxHTTPRequestsPerMinutePerPort)},
		{i18n.T(i18n.Msg.Limits.MaxConnectionsPerPort), fmt.Sprintf("%d", l.MaxConnectionsPerPort)},
	})
}

func init() {
	RootCmd.AddCommand(limitsCmd)
}
