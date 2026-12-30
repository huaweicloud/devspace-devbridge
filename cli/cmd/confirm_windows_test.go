//go:build windows

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func openNamedPipe(t *testing.T, name string) *os.File {
	t.Helper()
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatalf("encode pipe name: %v", err)
	}
	h, err := windows.CreateNamedPipe(
		path,
		windows.PIPE_ACCESS_DUPLEX,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT,
		1, 4096, 4096, 0, nil,
	)
	if err != nil {
		t.Fatalf("create named pipe %s: %v", name, err)
	}
	f := os.NewFile(uintptr(h), name)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestConfirmIsTTYRecognizesMSYSPseudoTerminal(t *testing.T) {
	oldIsTTY := confirmIsTTY
	t.Cleanup(func() { confirmIsTTY = oldIsTTY })

	name := fmt.Sprintf(`\\.\pipe\msys-%d-pty0-from-master`, time.Now().UnixNano())
	if !confirmIsTTY(openNamedPipe(t, name)) {
		t.Fatal("confirmIsTTY rejected an MSYS pseudo-terminal pipe")
	}
}

func TestConfirmIsTTYRejectsOrdinaryNamedPipe(t *testing.T) {
	oldIsTTY := confirmIsTTY
	t.Cleanup(func() { confirmIsTTY = oldIsTTY })

	name := fmt.Sprintf(`\\.\pipe\devbridge-test-%d`, time.Now().UnixNano())
	if confirmIsTTY(openNamedPipe(t, name)) {
		t.Fatal("confirmIsTTY accepted an ordinary named pipe")
	}
}
