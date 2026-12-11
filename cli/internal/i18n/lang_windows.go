//go:build windows

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	primaryLangMask       = 0x3FF // LANGID primary-language bits
	langChineseSimplified = 0x04  // Chinese (Simplified) primary language
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")
)

// DetectSystemLang returns the OS UI language via the Win32 GetUserDefaultUILanguage call.
func DetectSystemLang() Lang {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if val := os.Getenv(key); val != "" {
			lower := strings.ToLower(val)
			if strings.HasPrefix(lower, "zh") {
				return ZH
			}
			if strings.HasPrefix(lower, "en") {
				return EN
			}
		}
	}
	r, _, callErr := procGetUserDefaultUILanguage.Call()
	if callErr != nil && !strings.HasPrefix(callErr.Error(), "Attempting to call") {
		// Call errors for this stable Win32 API are practically unreachable;
		// fall through to the default (English) language on failure.
		return EN
	}
	langID := uint16(r)
	if langID&primaryLangMask == langChineseSimplified {
		return ZH
	}
	return EN
}

var _ = unsafe.Sizeof(0)
