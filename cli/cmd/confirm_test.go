/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package cmd

import (
	"os"
	"testing"
)

func TestConfirmIsTTYRejectsNonInteractiveFiles(t *testing.T) {
	oldIsTTY := confirmIsTTY
	t.Cleanup(func() { confirmIsTTY = oldIsTTY })

	cases := []struct {
		name string
		open func(t *testing.T) *os.File
	}{
		{
			name: "character device",
			open: func(t *testing.T) *os.File {
				f, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
				if err != nil {
					t.Fatalf("open %s: %v", os.DevNull, err)
				}
				t.Cleanup(func() { _ = f.Close() })
				return f
			},
		},
		{
			name: "regular file",
			open: func(t *testing.T) *os.File {
				f, err := os.CreateTemp(t.TempDir(), "stdin")
				if err != nil {
					t.Fatalf("create temp file: %v", err)
				}
				t.Cleanup(func() { _ = f.Close() })
				return f
			},
		},
		{
			name: "pipe",
			open: func(t *testing.T) *os.File {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatalf("create pipe: %v", err)
				}
				t.Cleanup(func() {
					_ = r.Close()
					_ = w.Close()
				})
				return r
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if confirmIsTTY(tc.open(t)) {
				t.Fatalf("confirmIsTTY reported %s as a terminal", tc.name)
			}
		})
	}
}
