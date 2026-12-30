//go:build !linux

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

// keyringBackendUsable always returns true: other platforms use the OS keychain directly.
func keyringBackendUsable() bool { return true }

// isKeyringBackendUnavailable reports whether the keychain backend is absent;
// non-Linux platforms have no D-Bus Secret Service detection to perform.
func isKeyringBackendUnavailable(error) bool { return false }
