/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"huawei.com/devbridge/internal/i18n"
)

const (
	hoursPerDay       = 24   // hours rendered as one day
	secondsPerHour    = 3600 // unix seconds in one hour
	durationPrecision = 10   // fractional digit when rounding durations
	padKeyGap         = 5    // blank column between key and value
)

// kvPair is a key/value column pair rendered by printKV.
type kvPair = [][2]string

func printKV(kv kvPair) {
	maxKeyWidth := 0
	for _, pair := range kv {
		w := i18n.DisplayWidth(pair[0])
		maxKeyWidth = max(maxKeyWidth, w)
	}
	for _, pair := range kv {
		keyWithColon := pair[0] + ":"
		paddedKey := i18n.PadRight(keyWithColon, maxKeyWidth+padKeyGap)
		fmt.Printf("%s%s\n", paddedKey, pair[1])
	}
}

// computeColumnWidths returns the display width each table column needs,
// accounting for the header row and every cell (wide runes count double).
func computeColumnWidths(headers []string, rows [][]string) []int {
	colWidths := make([]int, len(headers))
	for i, h := range headers {
		colWidths[i] = i18n.DisplayWidth(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if i >= len(colWidths) {
				continue
			}
			if w := i18n.DisplayWidth(cell); w > colWidths[i] {
				colWidths[i] = w
			}
		}
	}
	return colWidths
}

// printTableRow prints one padded table row (header or data) with two-space
// column separators.
func printTableRow(cells []string, colWidths []int, isHeader bool) {
	for i, cell := range cells {
		if i < len(colWidths) {
			fmt.Print(i18n.PadRight(cell, colWidths[i]))
		}
		if i < len(cells)-1 {
			fmt.Print("  ")
		}
	}
	_ = isHeader
	fmt.Println()
}

func printTable(headers []string, rows [][]string) {
	colWidths := computeColumnWidths(headers, rows)
	printTableRow(headers, colWidths, true)
	for _, row := range rows {
		printTableRow(row, colWidths, false)
	}
}

func formatTunnelExpiration(tunnelExpiration int64) string {
	return formatDuration(float64(tunnelExpiration))
}

func formatTunnelRemaining(expireAt int64) string {
	now := time.Now().Unix()
	remaining := expireAt - now
	if remaining <= 0 {
		return i18n.T(i18n.Msg.Common.Expired)
	}
	return formatDuration(float64(remaining) / secondsPerHour)
}

// formatDuration renders an hour count with day/hour units, rounding up
// (ceiling) to 0.1 hour before choosing the unit. Ceiling first keeps a
// 24-hour tunnel consistent between create (static: exactly 24h -> 1 day) and
// show/list (remaining: 24h minus a few seconds -> would otherwise round to
// 24 hours).
func formatDuration(hours float64) string {
	rounded := math.Ceil(hours*durationPrecision) / durationPrecision
	if rounded >= hoursPerDay {
		return formatRemaining(rounded/hoursPerDay, i18n.T(i18n.Msg.Common.Day), i18n.T(i18n.Msg.Common.Days))
	}
	return formatRemaining(rounded, i18n.T(i18n.Msg.Common.Hour), i18n.T(i18n.Msg.Common.Hours))
}

func formatRemaining(v float64, singular, plural string) string {
	rounded := math.Ceil(v*durationPrecision) / durationPrecision

	unit := plural
	if rounded == 1 {
		unit = singular
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64) + " " + unit
}

var byteUnits = []string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}

func formatBytes(b int64) string {
	const unit = 1024.0
	f := float64(b)
	i := 0
	for f >= unit && i < len(byteUnits)-1 {
		f /= unit
		i++
	}

	f = math.Round(f*durationPrecision) / durationPrecision
	return strconv.FormatFloat(f, 'f', -1, 64) + " " + byteUnits[i]
}

func formatTime(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}
