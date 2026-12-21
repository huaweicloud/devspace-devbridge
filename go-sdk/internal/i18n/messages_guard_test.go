/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

// Format-string guard for the mechanism gap described in issue #66.
//
// Every Message variant is a printf template that call sites hand to
// fmt.Errorf as the format string. Two classes of edit are invisible to the
// compiler, to go vet (it cannot check a non-constant format string) and to
// the behaviour tests, so they land silently:
//
//	ZH/EN drift  a placeholder edited on one side only -> "%!d(MISSING)"
//	             output, or the trailing arguments shift into the wrong verb.
//	%w -> %v     both are legal verbs and the rendered text is identical, but
//	             the wrapped error degrades to a plain string: errors.Is and
//	             errors.As stop matching and the error chain is broken with no
//	             visible symptom beyond "behaviour changed, logs look normal".
//
// messages.go is parsed instead of being copied into a registry, so every
// package-level Message is covered the moment it is added and there is no
// second list to keep in sync. The instantiation-site scan covers the go-sdk
// module; cli/ carries its own independent i18n table.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const messagesSource = "messages.go"

// messageDef is one parsed package-level Message from messages.go.
type messageDef struct {
	name string
	pos  token.Position
	zh   string
	en   string
}

// loadMessages parses messages.go and returns every Message it declares.
func loadMessages(t *testing.T) []messageDef {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, messagesSource, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", messagesSource, err)
	}
	var defs []messageDef
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range valueSpec.Names {
				expr := valueOf(valueSpec, i)
				if expr == nil {
					continue
				}
				lit, ok := expr.(*ast.CompositeLit)
				if !ok || !isMessageLiteral(lit) {
					continue
				}
				defs = append(defs, decodeMessage(t, fset, name.Name, lit))
			}
		}
	}
	if len(defs) == 0 {
		t.Fatalf("no Message definitions found in %s: the guard cannot verify anything", messagesSource)
	}
	return defs
}

// valueOf returns the initialiser of the i-th name of a var spec.
func valueOf(spec *ast.ValueSpec, i int) ast.Expr {
	switch {
	case len(spec.Values) == len(spec.Names):
		return spec.Values[i]
	case len(spec.Values) == 1:
		return spec.Values[0]
	default:
		return nil
	}
}

// isMessageLiteral reports whether lit is a Message{...} composite literal.
func isMessageLiteral(lit *ast.CompositeLit) bool {
	ident, ok := lit.Type.(*ast.Ident)
	return ok && ident.Name == "Message"
}

// decodeMessage reads the ZH and EN strings of one Message literal.
func decodeMessage(t *testing.T, fset *token.FileSet, name string, lit *ast.CompositeLit) messageDef {
	t.Helper()
	def := messageDef{name: name, pos: fset.Position(lit.Pos())}
	fields := map[string]string{}
	for i, elt := range lit.Elts {
		key, value := "", elt
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			ident, ok := kv.Key.(*ast.Ident)
			if !ok {
				t.Fatalf("%s: unsupported Message field key %T", name, kv.Key)
			}
			key, value = ident.Name, kv.Value
		} else {
			if i > 1 {
				t.Fatalf("%s: positional Message literal has more than the ZH/EN fields", name)
			}
			key = []string{"ZH", "EN"}[i]
		}
		basic, ok := value.(*ast.BasicLit)
		if !ok || basic.Kind != token.STRING {
			t.Fatalf("%s: %s is not a string literal; the format-string guard cannot verify computed copy", name, key)
		}
		unquoted, err := strconv.Unquote(basic.Value)
		if err != nil {
			t.Fatalf("%s: unquote %s: %v", name, key, err)
		}
		fields[key] = unquoted
	}
	for _, key := range []string{"ZH", "EN"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("%s: missing the %s field", name, key)
		}
	}
	def.zh, def.en = fields["ZH"], fields["EN"]
	return def
}

// placeholders returns the ordered printf verbs of format: "port %d in use:
// %w" -> ["d", "w"]. "%%" is a literal percent and yields no verb; a verb cut
// off at the end of the string yields a marker so the tests fail loudly.
func placeholders(format string) []string {
	var verbs []string
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		for i < len(format) && strings.ContainsRune("+-# 0123456789.*[]", rune(format[i])) {
			i++
		}
		if i >= len(format) {
			verbs = append(verbs, "%!(EOF)")
			break
		}
		if format[i] == '%' {
			continue
		}
		verbs = append(verbs, string(format[i]))
	}
	return verbs
}

// TestMessagePlaceholdersMatchAcrossLanguages asserts that the ZH and EN
// variant of every message carry the same placeholder sequence, so a copy
// edit on one side cannot desynchronise the rendered arguments.
func TestMessagePlaceholdersMatchAcrossLanguages(t *testing.T) {
	defs := loadMessages(t)
	for _, def := range defs {
		zh, en := placeholders(def.zh), placeholders(def.en)
		if strings.Join(zh, ",") != strings.Join(en, ",") {
			t.Errorf("%s:%d %s: placeholder sequence differs between languages: ZH %v in %q, EN %v in %q - edit both variants together",
				messagesSource, def.pos.Line, def.name, zh, def.zh, en, def.en)
			continue
		}
		for _, seq := range [][]string{zh, en} {
			for _, verb := range seq {
				if verb == "%!(EOF)" {
					t.Errorf("%s:%d %s: message ends in a truncated verb - escape a literal percent as %%%%",
						messagesSource, def.pos.Line, def.name)
				}
			}
		}
	}
	t.Logf("checked %d messages in %s", len(defs), messagesSource)
}

// TestWrapSitesKeepErrorChain checks every fmt.Errorf(i18n.T(i18n.MsgX), ...)
// site in the SDK against the message it wraps:
//
//   - %v is rejected: both verbs render the same text, but %v turns the wrapped
//     error into a string, so errors.Is/errors.As silently stop matching. Only
//     %w keeps the chain.
//   - the number of verbs must equal the number of arguments the call passes,
//     which catches a dropped placeholder (%!d(MISSING)) and arguments shifted
//     into the wrong verb.
//
// Messages that are only rendered for display (for example
// MsgReconnectingWithErr) are not format strings of a wrap site and keep %v.
func TestWrapSitesKeepErrorChain(t *testing.T) {
	defs := map[string]messageDef{}
	for _, def := range loadMessages(t) {
		defs[def.name] = def
	}

	root := filepath.Join("..", "..")
	sites := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return fmt.Errorf("parse %s: %w", path, parseErr)
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !isFmtErrorf(call.Fun) {
				return true
			}
			msgName, ok := wrappedMessage(call.Args[0])
			if !ok {
				return true
			}
			sites++
			line := fset.Position(call.Pos()).Line
			def, known := defs[msgName]
			if !known {
				t.Errorf("%s:%d: format string references %s, which is not declared in %s",
					rel, line, msgName, messagesSource)
				return true
			}
			for _, seq := range [][]string{placeholders(def.zh), placeholders(def.en)} {
				for _, verb := range seq {
					if verb == "v" {
						t.Errorf("%s:%d: %s is used as a fmt.Errorf format string and contains %%v - use %%w so errors.Is/errors.As keep matching the wrapped error",
							rel, line, msgName)
					}
				}
			}
			if got, want := len(call.Args)-1, len(placeholders(def.zh)); got != want {
				t.Errorf("%s:%d: %s has %d placeholder(s) but the call passes %d argument(s) - a missing placeholder renders %%!x(MISSING) and shifts the rest",
					rel, line, msgName, want, got)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scan %s: %v", root, err)
	}
	if sites == 0 {
		t.Fatalf("no fmt.Errorf(i18n.T(...)) sites found under %s: the guard is not scanning the SDK tree", root)
	}
	t.Logf("checked %d wrap sites under %s", sites, root)
}

// isFmtErrorf reports whether fun is the fmt.Errorf selector.
func isFmtErrorf(fun ast.Expr) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Errorf" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "fmt"
}

// wrappedMessage reports the i18n.MsgX name when arg is i18n.T(i18n.MsgX).
func wrappedMessage(arg ast.Expr) (string, bool) {
	call, ok := arg.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	fun, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || fun.Sel.Name != "T" {
		return "", false
	}
	msg, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || !strings.HasPrefix(msg.Sel.Name, "Msg") {
		return "", false
	}
	return msg.Sel.Name, true
}
