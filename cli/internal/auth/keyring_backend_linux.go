//go:build linux

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"sync"

	"github.com/godbus/dbus/v5"
)

var (
	keyringBusOnce sync.Once
	keyringBusOK   bool
)

// keyringBackendUsable reports whether a D-Bus session bus is reachable without
// autolaunching one; headless hosts then fall back to the local credential file.
func keyringBackendUsable() bool {
	keyringBusOnce.Do(func() {
		conn, err := dbus.SessionBusPrivateNoAutoStartup()
		if err != nil {
			return
		}
		_ = conn.Close()
		keyringBusOK = true
	})
	return keyringBusOK
}
