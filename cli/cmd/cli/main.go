/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

// Package main is the devbridge CLI entry point: it builds the root command and executes it.
package main

import (
	"os"
	"path/filepath"

	"huawei.com/devbridge/cmd"
)

func main() {
	cmd.RootCmd.Use = filepath.Base(os.Args[0])
	if err := cmd.RootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
