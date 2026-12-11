/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

import (
	"os"
	"strings"
)

// Lang is a supported user-interface language.
type Lang string

const (
	ZH Lang = "zh"
	EN Lang = "en"
)

// Message holds the Chinese and English variants of a user-facing string.
type Message struct {
	ZH string
	EN string
}

var currentLang = detectLang()

func detectLang() Lang {
	if env := os.Getenv("DEVBRIDGE_LANG"); env != "" {
		if strings.HasPrefix(strings.ToLower(env), "zh") {
			return ZH
		}
		return EN
	}
	return EN
}

// T resolves a Message in the active language (see SetLang).
func T(msg Message) string {
	if currentLang == ZH {
		return msg.ZH
	}
	return msg.EN
}
