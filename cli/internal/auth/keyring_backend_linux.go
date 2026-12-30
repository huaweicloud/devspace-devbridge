//go:build linux

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"errors"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	secretServiceName = "org.freedesktop.secrets"

	dbusServiceName = "org.freedesktop.DBus"
	dbusServicePath = "/org/freedesktop/DBus"

	dbusErrorServiceUnknown = "org.freedesktop.DBus.Error.ServiceUnknown"
	dbusErrorNameHasNoOwner = "org.freedesktop.DBus.Error.NameHasNoOwner"
)

var (
	keyringBusOnce sync.Once
	keyringBusOK   bool
)

// secretServiceAvailable reports whether the Secret Service is owned or can be
// D-Bus-activated. A healthy desktop often has the service activatable before
// it is running, so NameHasOwner alone would misclassify it as unavailable.
func secretServiceAvailable(hasOwner bool, activatable []string) bool {
	if hasOwner {
		return true
	}
	for _, name := range activatable {
		if name == secretServiceName {
			return true
		}
	}
	return false
}

func keyringServicePresent(conn *dbus.Conn) bool {
	obj := conn.Object(dbusServiceName, dbus.ObjectPath(dbusServicePath))
	var hasOwner bool
	_ = obj.Call("org.freedesktop.DBus.NameHasOwner", 0, secretServiceName).Store(&hasOwner)
	if hasOwner {
		return true
	}
	var activatable []string
	if err := obj.Call("org.freedesktop.DBus.ListActivatableNames", 0).Store(&activatable); err != nil {
		return false
	}
	return secretServiceAvailable(false, activatable)
}

// isKeyringBackendUnavailable reports whether err says the Secret Service
// backend itself is absent (service not owned and not activatable), as opposed
// to a real keyring operation failure.
func isKeyringBackendUnavailable(err error) bool {
	if err == nil {
		return false
	}
	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) {
		return isDbusServiceGone(dbusErr.Name)
	}
	var dbusErrPtr *dbus.Error
	if errors.As(err, &dbusErrPtr) && dbusErrPtr != nil {
		return isDbusServiceGone(dbusErrPtr.Name)
	}
	return false
}

func isDbusServiceGone(name string) bool {
	return name == dbusErrorServiceUnknown || name == dbusErrorNameHasNoOwner
}

// keyringBackendUsable reports whether the D-Bus session bus is reachable
// without autolaunching one AND the Secret Service is available; headless
// hosts without a session bus or a Secret Service fall back to the local
// credential file.
func keyringBackendUsable() bool {
	keyringBusOnce.Do(func() {
		conn, err := dbus.SessionBusPrivateNoAutoStartup()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		keyringBusOK = keyringServicePresent(conn)
	})
	return keyringBusOK
}
