/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"huawei.com/devbridge/internal/i18n"
)

// confirmReader reads the y/N answer; tests may replace it.
var confirmReader *bufio.Reader

// confirmIsTTY reports whether f is an interactive terminal; tests may replace it.
var confirmIsTTY = func(f *os.File) bool {
	fd := f.Fd()
	return term.IsTerminal(int(fd)) || isatty.IsCygwinTerminal(fd)
}

// confirmOrAbort requires a y/Y answer unless the yes flag is set; it refuses
// non-interactive input instead of prompting.
func confirmOrAbort(cmd *cobra.Command, flagNameYes, prompt string) error {
	yes, err := cmd.Flags().GetBool(flagNameYes)
	if err == nil && yes {
		return nil
	}
	if !confirmIsTTY(os.Stdin) {
		return fmt.Errorf("%s", i18n.T(i18n.Msg.Common.ConfirmNonInteractive))
	}
	fmt.Fprint(cmd.ErrOrStderr(), prompt)
	if confirmReader == nil {
		confirmReader = bufio.NewReader(os.Stdin)
	}
	line, err := confirmReader.ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("%s", i18n.T(i18n.Msg.Common.DeleteAborted))
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer == "y" || answer == "yes" {
		return nil
	}
	return fmt.Errorf("%s", i18n.T(i18n.Msg.Common.DeleteAborted))
}
