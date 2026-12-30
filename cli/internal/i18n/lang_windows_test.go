//go:build windows

/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

import "testing"

func TestLangFromLANGID(t *testing.T) {
	cases := []struct {
		name   string
		langID uint16
		want   Lang
	}{
		{name: "zh-CN", langID: 0x0804, want: ZH},
		{name: "zh-TW", langID: 0x0404, want: ZH},
		{name: "zh-HK", langID: 0x0C04, want: ZH},
		{name: "zh-SG", langID: 0x1004, want: ZH},
		{name: "en-US", langID: 0x0409, want: EN},
		{name: "en-GB", langID: 0x0809, want: EN},
		{name: "ja-JP", langID: 0x0411, want: EN},
		{name: "neutral", langID: 0x0000, want: EN},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := langFromLANGID(tc.langID); got != tc.want {
				t.Fatalf("langFromLANGID(%#04x) = %q, want %q", tc.langID, got, tc.want)
			}
		})
	}
}

func TestDetectSystemLangUsesWin32LANGID(t *testing.T) {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		t.Setenv(key, "")
	}
	r, _, _ := procGetUserDefaultUILanguage.Call()
	want := langFromLANGID(uint16(r))
	if got := DetectSystemLang(); got != want {
		t.Fatalf("DetectSystemLang() = %q, want %q for OS UI LANGID %#04x", got, want, uint16(r))
	}
}
