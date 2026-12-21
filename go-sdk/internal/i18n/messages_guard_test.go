/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

// Format-string guard for the mechanism gap described in issue #66.
//
// Message copy is a printf template, and call sites use it in three shapes:
//
//	wrap site     fmt.Errorf(i18n.T(i18n.MsgX), args...)            - the copy
//	                                                              IS the format string
//	template site fmt.Errorf("%s: %w", i18n.T(i18n.MsgX), err)      - the copy is a
//	                                                              plain string argument
//	display site  statusf/statusln/Sprintf(i18n.T(i18n.MsgX), ...)  - terminal output
//
// None of these are checkable by the compiler or by go vet (vet skips a
// non-constant format string, and the template-site copy is not a format
// string at all), so four classes of edit land silently:
//
//	ZH/EN drift  a placeholder edited on one side only -> "%!d(MISSING)"
//	             output, or the trailing arguments shift into the wrong verb.
//	%w -> %v     both are legal verbs and the rendered text is identical, but
//	             the wrapped error degrades to a plain string: errors.Is and
//	             errors.As stop matching and the error chain is broken with no
//	             visible symptom beyond "behaviour changed, logs look normal".
//	             The same silent break happens for %s, %q and %+v: any verb
//	             other than %w drops the chain, so the guard resolves the
//	             static type of every argument (go/types) and requires %w for
//	             every argument that implements error.
//	literal %w   a message used as a plain string argument (template site)
//	             keeps its verbs verbatim, so the user sees "%w" in the text;
//	             such copy must carry no placeholder at all.
//	display sink statusln does no formatting, so a placeholder in copy it
//	             prints reaches the terminal verbatim; statusf/Sprintf render
//	             "%!x(MISSING)" when the call does not pass matching arguments.
//
// messages.go is parsed instead of being copied into a registry, so every
// package-level Message is covered the moment it is added. The call-site scan
// type-checks every package of the go-sdk module (export data comes from the
// regular build cache via `go list -export`, which `go test` has already
// populated); cli/ carries its own independent i18n table. Any failure of the
// scan itself is fatal: a guard that silently degrades would pass exactly the
// regressions it exists to catch.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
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

// verbVariants returns the placeholder sequences a message must be checked
// against. The languages normally agree (the cross-language test enforces
// it), so only ZH is returned and each finding is reported once; when the
// variants disagree both are returned, because the tests may also run in
// isolation and the drift itself must still be caught here.
func verbVariants(def messageDef) [][]string {
	zh, en := placeholders(def.zh), placeholders(def.en)
	if strings.Join(en, ",") == strings.Join(zh, ",") {
		return [][]string{zh}
	}
	return [][]string{zh, en}
}

// messageDefs maps message names to their parsed definition.
func messageDefs(t *testing.T) map[string]messageDef {
	t.Helper()
	defs := map[string]messageDef{}
	for _, def := range loadMessages(t) {
		defs[def.name] = def
	}
	return defs
}

// checkedFile is one non-test source file of the go-sdk module, parsed and
// type-checked together with the rest of its package.
type checkedFile struct {
	file *ast.File
	rel  string
	info *types.Info
}

// sdkScan is the type-checked view of the whole go-sdk module.
type sdkScan struct {
	fset  *token.FileSet
	files []checkedFile
}

// loadSDKTree type-checks every package of the go-sdk module.
//
// `go list -export -deps -json ./...` reports each package together with the
// path of its export data in the build cache (the same cache `go test` itself
// just used to compile the module, so this adds no build work). Dependencies
// are imported from that export data; module packages are checked from
// source so every call site keeps its AST-to-type mapping. A failure of the
// pipeline is fatal: the guard must not fall back to a weaker scan, which
// would silently pass the regressions it is supposed to catch.
func loadSDKTree(t *testing.T) *sdkScan {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve module root: %v", err)
	}

	cmd := exec.Command("go", "list", "-export", "-deps", "-json", "./...")
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go list -export -deps (dir %s): %v\n%s", root, err, stderr.String())
	}

	type listPkg struct {
		ImportPath string
		Dir        string
		Export     string
		GoFiles    []string
	}
	exports := map[string]string{}
	var local []*listPkg
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var p listPkg
		if err := dec.Decode(&p); err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		if p.Export != "" {
			exports[p.ImportPath] = p.Export
		}
		// Module packages live at or under the module root; dependencies
		// resolve from the module cache instead. The root package's Dir is
		// the module root itself.
		if (p.Dir == root || strings.HasPrefix(p.Dir, root+string(filepath.Separator))) && len(p.GoFiles) > 0 {
			local = append(local, &p)
		}
	}
	if len(local) == 0 {
		t.Fatalf("no go-sdk packages found under %s: the guard cannot scan call sites", root)
	}

	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		file, ok := exports[path]
		if !ok {
			return nil, fmt.Errorf("no export data for %q", path)
		}
		return os.Open(file)
	})

	scan := &sdkScan{fset: fset}
	for _, p := range local {
		files := make([]*ast.File, 0, len(p.GoFiles))
		for _, name := range p.GoFiles {
			path := filepath.Join(p.Dir, name)
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			files = append(files, file)
		}
		var typeErrs []string
		conf := types.Config{
			Importer:    imp,
			FakeImportC: true,
			Error: func(err error) {
				typeErrs = append(typeErrs, err.Error())
			},
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
		if _, err := conf.Check(p.ImportPath, fset, files, info); err != nil {
			t.Fatalf("type-check %s: %v\n%s", p.ImportPath, err, strings.Join(typeErrs, "\n"))
		}
		for i, file := range files {
			rel, relErr := filepath.Rel(root, filepath.Join(p.Dir, p.GoFiles[i]))
			if relErr != nil {
				rel = filepath.Join(p.Dir, p.GoFiles[i])
			}
			scan.files = append(scan.files, checkedFile{file: file, rel: rel, info: info})
		}
	}
	return scan
}

// position returns "file:line" for a node in the scan.
func (s *sdkScan) position(cf checkedFile, node ast.Node) string {
	return fmt.Sprintf("%s:%d", cf.rel, s.fset.Position(node.Pos()).Line)
}

// errorInterface is the universe's error interface.
var errorInterface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// isErrorArg reports whether the argument expression has a static type that
// implements error (the go/types answer, so a *typed nil*, a custom error
// struct and a plain error variable are all treated alike).
func isErrorArg(cf checkedFile, expr ast.Expr) bool {
	tv, ok := cf.info.Types[expr]
	if !ok || tv.Type == nil {
		return false
	}
	return types.Implements(tv.Type, errorInterface)
}

// isFmtSelector reports whether fun is fmt.<name>.
func isFmtSelector(fun ast.Expr, name string) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "fmt"
}

// isMethodNamed reports whether fun calls <receiver>.<name>() for any
// receiver (statusf/statusln are Devbridge methods; the name plus the i18n
// argument shape is unambiguous inside this module).
func isMethodNamed(fun ast.Expr, name string) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

// tCallMessage reports the i18n.MsgX name when arg is i18n.T(i18n.MsgX).
func tCallMessage(arg ast.Expr) (string, bool) {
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

// constFormat returns the constant format string of a printf-style call.
func constFormat(call *ast.CallExpr) (string, bool) {
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	format, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return format, true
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

// TestWrapSitesKeepErrorChain checks every fmt.Errorf call in the SDK that
// involves i18n copy - as the format string itself or as a string argument
// of a constant template - plus the error-verb rule for the remaining
// constant-template calls:
//
//   - an argument whose static type implements error must be rendered with
//     %w. %v, %s, %q, %+v all render the same text but turn the wrapped
//     error into a string, so errors.Is/errors.As/Unwrap silently stop
//     matching. The verbs come from the message copy (wrap sites) or from
//     the constant template, and the argument types from go/types.
//   - the copy used as a wrap-site format string may not use %v at all
//     (keep the whitelist tight: a non-error value renders fine with a
//     dedicated verb such as %d or %s).
//   - a message interpolated as a plain string argument (template site,
//     e.g. fmt.Errorf("%s: %w", i18n.T(i18n.MsgX), err)) must carry no
//     placeholder: i18n.T does no formatting, so any verb in the copy
//     reaches the user verbatim (a literal "%w" in the rendered text).
//   - the number of verbs must equal the number of arguments the call
//     passes, which catches a dropped placeholder (%!d(MISSING)) and
//     arguments shifted into the wrong verb.
func TestWrapSitesKeepErrorChain(t *testing.T) {
	defs := messageDefs(t)
	scan := loadSDKTree(t)
	wrapSites, templateSites := 0, 0

	for _, cf := range scan.files {
		ast.Inspect(cf.file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !isFmtSelector(call.Fun, "Errorf") {
				return true
			}
			pos := scan.position(cf, call)
			args := call.Args[1:]

			if msgName, ok := tCallMessage(call.Args[0]); ok {
				wrapSites++
				checkWrapSite(t, defs, scan, cf, pos, call, msgName)
				return true
			}

			format, isConst := constFormat(call)
			if !isConst {
				// A non-constant, non-i18n format string: the verbs cannot
				// be resolved statically; go vet owns the constant cases.
				return true
			}
			verbs := placeholders(format)

			// Error arguments must keep %w in every fmt.Errorf with a
			// constant template, whether or not i18n copy is involved.
			checkErrorVerbs(t, scan, cf, pos, verbs, args)

			for i, arg := range args {
				if msgName, ok := tCallMessage(arg); ok {
					templateSites++
					checkTemplateCopy(t, defs, pos, i, verbs, msgName)
				}
			}

			if got, want := len(args), len(verbs); got != want {
				t.Errorf("%s: format string %q has %d placeholder(s) but the call passes %d argument(s) - a missing placeholder renders %%!x(MISSING) and shifts the rest",
					pos, format, want, got)
			}
			return true
		})
	}
	if wrapSites == 0 {
		t.Fatalf("no fmt.Errorf(i18n.T(...)) wrap sites found in the SDK: the guard is not scanning the module")
	}
	if templateSites == 0 {
		t.Fatalf(`no fmt.Errorf("...: %%w", i18n.T(...)) template sites found in the SDK: the guard is not scanning the module`)
	}
	t.Logf("checked %d wrap sites and %d template sites", wrapSites, templateSites)
}

// checkWrapSite validates a call whose format string is i18n.T(i18n.MsgX).
func checkWrapSite(t *testing.T, defs map[string]messageDef, scan *sdkScan, cf checkedFile, pos string, call *ast.CallExpr, msgName string) {
	t.Helper()
	def, known := defs[msgName]
	if !known {
		t.Errorf("%s: format string references %s, which is not declared in %s",
			pos, msgName, messagesSource)
		return
	}
	args := call.Args[1:]
	for _, verbs := range verbVariants(def) {
		for _, verb := range verbs {
			if verb == "v" {
				t.Errorf("%s: %s is used as a fmt.Errorf format string and contains %%v - use %%w so errors.Is/errors.As keep matching the wrapped error",
					pos, msgName)
			}
		}
		checkErrorVerbs(t, scan, cf, pos, verbs, args)
	}
	if got, want := len(args), len(placeholders(def.zh)); got != want {
		t.Errorf("%s: %s has %d placeholder(s) but the call passes %d argument(s) - a missing placeholder renders %%!x(MISSING) and shifts the rest",
			pos, msgName, want, got)
	}
}

// checkErrorVerbs requires every error-typed argument to be rendered with %w.
func checkErrorVerbs(t *testing.T, scan *sdkScan, cf checkedFile, pos string, verbs []string, args []ast.Expr) {
	t.Helper()
	for i, arg := range args {
		if i >= len(verbs) {
			return // arity mismatch is reported separately
		}
		if verbs[i] == "w" || !isErrorArg(cf, arg) {
			continue
		}
		t.Errorf("%s: fmt.Errorf renders an error argument with %%%s - only %%w wraps the error, any other verb silently drops the chain for errors.Is/As/Unwrap",
			pos, verbs[i])
	}
}

// checkTemplateCopy validates a message interpolated as a plain string
// argument of a constant template (the recommended fmt.Errorf("%s: %w",
// i18n.T(i18n.MsgX), err) shape). i18n.T returns the raw copy, so a verb
// inside it is printed verbatim - a literal "%w" the user can see.
func checkTemplateCopy(t *testing.T, defs map[string]messageDef, pos string, argIndex int, verbs []string, msgName string) {
	t.Helper()
	def, known := defs[msgName]
	if !known {
		t.Errorf("%s: string argument references %s, which is not declared in %s",
			pos, msgName, messagesSource)
		return
	}
	zh, en := placeholders(def.zh), placeholders(def.en)
	if len(zh) == 0 && len(en) == 0 {
		return
	}
	verb := "string"
	if argIndex < len(verbs) {
		verb = verbs[argIndex]
	}
	t.Errorf("%s: %s is rendered as a plain string (verb %%%s) but its copy carries placeholder verbs (ZH %v, EN %v) - i18n.T does not format, so the user would see a literal verb such as %%w; keep template-site copy placeholder-free",
		pos, msgName, verb, zh, en)
}

// TestDisplaySitesMatchPlaceholders checks the copy rendered for display:
//
//   - statusf/Sprintf(i18n.T(i18n.MsgX), args...): the placeholder count of
//     the copy must equal the argument count, or the terminal shows
//     "%!x(MISSING)". %v stays legal here: the argument is rendered, not
//     wrapped, so the error chain is not at stake.
//   - statusln(i18n.T(i18n.MsgX)): Fprintln does no formatting, so the copy
//     must be placeholder-free or the raw verb reaches the terminal.
func TestDisplaySitesMatchPlaceholders(t *testing.T) {
	defs := messageDefs(t)
	scan := loadSDKTree(t)
	printfSites, printlnSites := 0, 0

	for _, cf := range scan.files {
		ast.Inspect(cf.file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			msgName, ok := tCallMessage(call.Args[0])
			if !ok {
				return true
			}
			def, known := defs[msgName]
			if !known {
				t.Errorf("%s: display site references %s, which is not declared in %s",
					scan.position(cf, call), msgName, messagesSource)
				return true
			}
			if isFmtSelector(call.Fun, "Sprintf") || isMethodNamed(call.Fun, "statusf") {
				printfSites++
				if got, want := len(call.Args)-1, len(placeholders(def.zh)); got != want {
					t.Errorf("%s: %s has %d placeholder(s) but the call passes %d argument(s) - a missing placeholder renders %%!x(MISSING) and shifts the rest",
						scan.position(cf, call), msgName, want, got)
				}
				return true
			}
			if isMethodNamed(call.Fun, "statusln") {
				printlnSites++
				if zh, en := placeholders(def.zh), placeholders(def.en); len(zh) > 0 || len(en) > 0 {
					t.Errorf("%s: %s goes to statusln, which does no formatting - its copy must carry no placeholder (ZH %v, EN %v), otherwise the raw verb such as %%w reaches the terminal verbatim",
						scan.position(cf, call), msgName, zh, en)
				}
			}
			return true
		})
	}
	if printfSites == 0 {
		t.Fatalf("no statusf/Sprintf(i18n.T(...)) display sites found in the SDK: the guard is not scanning the module")
	}
	if printlnSites == 0 {
		t.Fatalf("no statusln(i18n.T(...)) display sites found in the SDK: the guard is not scanning the module")
	}
	t.Logf("checked %d formatting and %d plain display sites", printfSites, printlnSites)
}
