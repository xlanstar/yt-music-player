//go:build ignore

// Checks logging (go run scripts/check-logs.go): a package that logs
// silences zerolog in its tests, and log events take typed fields and
// build no string, which would cost even when their level is off.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
)

const (
	logPath     = "github.com/rs/zerolog/log"
	zerologPath = "github.com/rs/zerolog"
)

// builders are the packages whose calls build strings.
var builders = map[string]bool{"fmt": true, "strconv": true, "strings": true}

// untyped are the event's methods that format or reflect; golangci's
// forbidigo can't see them, as it skips methods called on a call's result.
var untyped = map[string]bool{"Msgf": true, "Interface": true, "Any": true, "Fields": true}

type pkg struct{ logs, tests, silenced bool }

func main() {
	out, err := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "--", "*.go").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "git ls-files:", err)
		os.Exit(2)
	}
	fset := token.NewFileSet()
	pkgs := map[string]*pkg{}
	bad := false
	for name := range strings.FieldsSeq(string(out)) {
		if strings.Contains(name, "/testdata/") || strings.HasPrefix(name, "scripts/") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			bad = true
			continue
		}
		dir := path.Dir(name)
		if pkgs[dir] == nil {
			pkgs[dir] = &pkg{}
		}
		p, names := pkgs[dir], imports(f)
		if strings.HasSuffix(name, "_test.go") {
			p.tests = true
			p.silenced = p.silenced || silences(f, names[zerologPath])
			continue
		}
		if logName := names[logPath]; logName != "" {
			p.logs = true
			for _, pos := range built(f, logName, names) {
				fmt.Fprintf(os.Stderr, "%s: a log event builds a string or takes an untyped field; use typed fields (Str, Err, Int, Stringer), or Func\n", fset.Position(pos))
				bad = true
			}
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(pkgs)) {
		if p := pkgs[dir]; p.logs && p.tests && !p.silenced {
			fmt.Fprintf(os.Stderr, "%s: logs, so its TestMain sets zerolog.SetGlobalLevel(zerolog.Disabled)\n", dir)
			bad = true
		}
	}
	if bad {
		os.Exit(1)
	}
}

// imports maps a file's import paths to the names it uses for them.
func imports(f *ast.File) map[string]string {
	names := map[string]string{}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		name := path.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		names[p] = name
	}
	return names
}

// silences reports whether f calls zerolog.SetGlobalLevel(zerolog.Disabled).
func silences(f *ast.File, zl string) bool {
	if zl == "" {
		return false
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && isPkgSel(call.Fun, zl, "SetGlobalLevel") && len(call.Args) == 1 && isPkgSel(call.Args[0], zl, "Disabled") {
			found = true
		}
		return !found
	})
	return found
}

// built returns where a log event takes an untyped field or its calls'
// arguments build strings.
func built(f *ast.File, logName string, names map[string]string) []token.Pos {
	pkgOf := map[string]bool{}
	for p, name := range names {
		if builders[p] {
			pkgOf[name] = true
		}
	}
	var at []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !inEvent(call, logName) {
			return true
		}
		if sel := call.Fun.(*ast.SelectorExpr).Sel; untyped[sel.Name] {
			at = append(at, sel.Pos())
		}
		for _, arg := range call.Args {
			ast.Inspect(arg, func(n ast.Node) bool {
				if _, isFunc := n.(*ast.FuncLit); isFunc {
					return false // Func's body runs only once the level is on.
				}
				if buildsString(n, pkgOf) {
					at = append(at, n.Pos())
				}
				return true
			})
		}
		return true
	})
	return at
}

// buildsString reports whether n itself builds a string: a call into the
// builders, by the names in pkgOf, a String or Error call, or a
// concatenation with a literal.
func buildsString(n ast.Node, pkgOf map[string]bool) bool {
	switch n := n.(type) {
	case *ast.CallExpr:
		sel, ok := n.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if id, ok := sel.X.(*ast.Ident); ok && pkgOf[id.Name] {
			return true
		}
		return len(n.Args) == 0 && (sel.Sel.Name == "String" || sel.Sel.Name == "Error")
	case *ast.BinaryExpr:
		return n.Op == token.ADD && (isString(n.X) || isString(n.Y))
	}
	return false
}

// inEvent reports whether call is a method call on a chain that starts at
// the log package, as in log.Debug().Str(...).Msg(...).
func inEvent(call *ast.CallExpr, logName string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	for x := sel.X; ; {
		inner, ok := x.(*ast.CallExpr)
		if !ok {
			return false
		}
		s, ok := inner.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if id, ok := s.X.(*ast.Ident); ok {
			return id.Name == logName
		}
		x = s.X
	}
}

func isPkgSel(e ast.Expr, pkgName, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkgName
}

func isString(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING
}
