/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package i18n

// Format-string guards for i18n message templates: ZH/EN placeholder drift,
// %w error chains in fmt.Errorf, and display sites with mismatched arguments.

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
	"slices"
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

// placeholders returns the printf verbs of format in order; "%%" yields none.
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

// verbVariants returns the placeholder sequences to check; ZH alone unless ZH and EN differ.
func verbVariants(def messageDef) [][]string {
	zh, en := placeholders(def.zh), placeholders(def.en)
	if slices.Equal(en, zh) {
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

// checkedFile is a parsed and type-checked go-sdk source file.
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

// loadSDKTree type-checks every package of the go-sdk module via go list -export.
// A scan failure is fatal so the guard cannot silently weaken.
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

// isErrorArg reports whether expr's static type implements error.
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

// isMethodNamed reports whether fun calls <receiver>.<name>().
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

// TestMessagePlaceholdersMatchAcrossLanguages checks that ZH and EN messages use the same placeholder sequence.
func TestMessagePlaceholdersMatchAcrossLanguages(t *testing.T) {
	defs := loadMessages(t)
	for _, def := range defs {
		zh, en := placeholders(def.zh), placeholders(def.en)
		if !slices.Equal(zh, en) {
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

// TestWrapSitesKeepErrorChain checks that fmt.Errorf calls involving i18n copy
// use %w for error-typed arguments, that wrap-site copy avoids %v, and that
// interpolated templates carry no stray placeholders.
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

// checkTemplateCopy checks that a message interpolated into a constant template
// carries no format verbs.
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

// TestDisplaySitesMatchPlaceholders checks that statusf/Sprintf copy has matching
// argument counts and statusln copy has no placeholders.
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
