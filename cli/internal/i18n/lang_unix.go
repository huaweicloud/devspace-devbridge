//go:build !windows

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

import (
	"os"
	"strings"
)

// DetectSystemLang returns the OS UI language from the LC_ALL/LC_MESSAGES/LANG locale variables.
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
	return EN
}
