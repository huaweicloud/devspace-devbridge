/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// formatVerbs returns the ordered list of argument-consuming format directives
// in a printf-style template, normalized to "<[index]><verb>", for example:
//
//	"%d"    -> "d"
//	"%[2]s" -> "[2]s"
//	"%+v"   -> "v"
//	"%w"    -> "w"
//
// A literal "%%" yields no directive. Comparing this sequence between the ZH
// and EN variants detects the failure mode described in issue #66: a "%w"
// mistakenly written as "%v" (or a dropped/added placeholder) keeps the
// rendered text looking identical and passes both the compiler and go vet, yet
// silently breaks the error chain for errors.Is / errors.As.
func formatVerbs(s string) ([]string, error) {
	var verbs []string
	for i := 0; i < len(s); {
		if s[i] != '%' {
			i++
			continue
		}
		start := i
		i++                            // consume '%'
		if i < len(s) && s[i] == '%' { // "%%" is a literal percent sign
			i++
			continue
		}
		// Optional explicit argument index: %[n]...
		idx := ""
		if i < len(s) && s[i] == '[' {
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j < len(s) && s[j] == ']' {
				idx = s[i : j+1]
				i = j + 1
			}
		}
		// Flags.
		for i < len(s) && strings.IndexByte("+-# 0", s[i]) >= 0 {
			i++
		}
		// Width.
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		// Precision.
		if i < len(s) && s[i] == '.' {
			i++
			for i < len(s) && s[i] >= '0' && s[i] <= '9' {
				i++
			}
		}
		if i >= len(s) {
			return nil, fmt.Errorf("dangling '%%' at offset %d in %q", start, s)
		}
		verb := s[i]
		i++
		if strings.IndexByte("vTtbcdoOxXUeEfFgGsqwp", verb) < 0 {
			return nil, fmt.Errorf("invalid verb %%%c at offset %d in %q", verb, start, s)
		}
		verbs = append(verbs, idx+string(verb))
	}
	return verbs, nil
}

// messageEntry pairs a Message value with its reflection path for readable
// failure output.
type messageEntry struct {
	path string
	msg  Message
}

// collectMessages walks the Msg registry via reflection and returns every
// Message value with a dotted path (e.g. "Msg.Tunnel.FooBar"). Using reflection
// means newly added messages are covered automatically without editing the test.
func collectMessages() []messageEntry {
	msgType := reflect.TypeOf(Message{})
	var out []messageEntry
	var walk func(path string, v reflect.Value)
	walk = func(path string, v reflect.Value) {
		if v.Kind() != reflect.Struct {
			return
		}
		if v.Type() == msgType {
			out = append(out, messageEntry{path: path, msg: v.Interface().(Message)})
			return
		}
		for i := 0; i < v.NumField(); i++ {
			walk(path+"."+v.Type().Field(i).Name, v.Field(i))
		}
	}
	walk("Msg", reflect.ValueOf(Msg))
	return out
}

// TestMessagesPlaceholderConsistency is the guard for issue #66. Every
// user-facing message must use the same ordered sequence of format directives
// in Chinese and English. A mismatch usually means only one translation was
// edited, or a %w was mistyped as %v — both silently break errors.Is/As even
// though the command output and error text look correct.
func TestMessagesPlaceholderConsistency(t *testing.T) {
	entries := collectMessages()
	if len(entries) == 0 {
		t.Fatal("no Message values found via reflection over Msg — did the registry shape change?")
	}

	var failures []string
	for _, e := range entries {
		if e.msg.ZH == "" && e.msg.EN == "" {
			continue // not populated; nothing to compare
		}
		zh, err := formatVerbs(e.msg.ZH)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: invalid ZH template: %v", e.path, err))
			continue
		}
		en, err := formatVerbs(e.msg.EN)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: invalid EN template: %v", e.path, err))
			continue
		}
		if !reflect.DeepEqual(zh, en) {
			failures = append(failures, fmt.Sprintf(
				"%s: ZH/EN placeholder verbs differ\n"+
					"      ZH verbs: %v\n"+
					"      EN verbs: %v\n"+
					"      ZH: %q\n"+
					"      EN: %q",
				e.path, zh, en, e.msg.ZH, e.msg.EN))
		}
	}

	if len(failures) > 0 {
		t.Fatalf("i18n ZH/EN format verbs are inconsistent in %d message(s). "+
			"Keep %%w / %%d / %%s etc. in sync across both languages — a mistyped %%w "+
			"breaks errors.Is/As silently:\n\n%s",
			len(failures), strings.Join(failures, "\n\n"))
	}
}
