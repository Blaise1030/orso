package main

// The architecture rules of tests/architecture.rs, as checks on the syntax go/parser sees:
// imports, call expressions and composite literals in every non-test file of wails/.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

const orso = "github.com/Blaise1030/orso/wails"

// The composers build and wire everything: server, cmd/orso and the root package.
var composers = []string{orso, orso + "/server", orso + "/cmd/orso"}

// codeField is the position of Code in a positional platform.Error literal.
var codeField = func() int {
	f, _ := reflect.TypeFor[platform.Error]().FieldByName("Code")
	return f.Index[0]
}()

func isOrso(path string) bool { return path == orso || strings.HasPrefix(path, orso+"/") }

// violations lists every rule the file at rel (slash-separated, relative to wails/) breaks.
func violations(rel string, f *ast.File) []string {
	dir := filepath.ToSlash(filepath.Dir(rel))
	inPlatform := dir == "platform" || strings.HasPrefix(dir, "platform/")
	composer := dir == "." || dir == "server" || dir == "cmd/orso"
	var out []string
	fail := func(msg string) {
		out = append(out, rel+": "+msg)
	}

	imports := map[string]string{} // local name -> import path
	for _, spec := range f.Imports {
		path := strings.Trim(spec.Path.Value, `"`)
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = path
		if name == "." && isOrso(path) {
			fail("dot-imports " + path + "; the rules read package names, so import it by name (F5.2, F5.4)")
		}
		if inPlatform && isOrso(path) && path != orso+"/platform" && !strings.HasPrefix(path, orso+"/platform/") {
			fail("platform imports " + path + "; platform must not depend on modules or composers (F5.1)")
		}
		for _, c := range composers {
			if !composer && path == c {
				fail("imports the composer " + path + "; only composers wire modules (F5.2)")
			}
		}
	}
	// pkgCall is the import path and function name of a call like pkg.Fn(…), or "" for any other call.
	pkgCall := func(call *ast.CallExpr) (string, string) {
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return "", ""
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return "", ""
		}
		return imports[id.Name], sel.Sel.Name
	}
	// Which argument names the program, for each function that starts one. F5.3 reads syntax only:
	// git named through a variable (g := "git"; exec.Command(g)) is not caught.
	program := map[string]int{"os/exec.Command": 0, "os/exec.CommandContext": 1, "os.StartProcess": 0, "syscall.Exec": 0}

	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			path, fn := pkgCall(n)
			if !composer && fn == "Register" && isOrso(path) {
				fail("calls " + path + ".Register; only composers register modules (F5.2)")
			}
			if i, ok := program[path+"."+fn]; ok && !inPlatform && i < len(n.Args) {
				arg := n.Args[i]
				lit, isLit := arg.(*ast.BasicLit)
				inner, isCall := arg.(*ast.CallExpr)
				if isLit && lit.Kind == token.STRING && strings.Trim(lit.Value, "`\"") == "git" {
					fail("starts git with " + path + "." + fn + "; git is started only in platform (F5.3)")
				} else if isCall {
					if p, f := pkgCall(inner); p == orso+"/platform" && f == "GitProgram" {
						fail("starts git with " + path + "." + fn + "; git is started only in platform (F5.3)")
					}
				}
			}
		case *ast.CompositeLit:
			sel, ok := n.Type.(*ast.SelectorExpr)
			if !ok || inPlatform || sel.Sel.Name != "Error" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || imports[id.Name] != orso+"/platform" {
				return true
			}
			setsCode := false
			for i, e := range n.Elts {
				kv, keyed := e.(*ast.KeyValueExpr)
				if !keyed {
					setsCode = setsCode || i == codeField
				} else if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Code" {
					setsCode = true
				}
			}
			if setsCode {
				fail("builds a platform.Error with a Code; use a platform constructor (F5.4)")
			}
		}
		return true
	})
	return out
}

// Every non-test .go file in today's tree breaks no rule, with no exemptions (F5.5).
func TestArchitectureHoldsForWails(t *testing.T) {
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata" || path == "static/embedded") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		checked++
		for _, v := range violations(filepath.ToSlash(path), f) {
			t.Error(v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 100 {
		t.Fatalf("checked only %d files; the walk is not reading wails/", checked)
	}
}

// One source per rule, parsed as if it lived at path.
func TestArchitectureRules(t *testing.T) {
	cases := []struct {
		name, path, src string
		broken          bool
	}{
		{"F5.1 platform imports a module", "platform/gittest/repo.go", `package gittest
import "github.com/Blaise1030/orso/wails/changes"
var _ = changes.New`, true},
		{"F5.1 platform imports platform", "platform/gittest/repo.go", `package gittest
import "github.com/Blaise1030/orso/wails/platform"
var _ = platform.BadReq`, false},
		{"F5.2 module imports server", "chat/x.go", `package chat
import "github.com/Blaise1030/orso/wails/server"
var _ = server.New`, true},
		{"F5.2 module imports cmd/orso", "chat/x.go", `package chat
import _ "github.com/Blaise1030/orso/wails/cmd/orso"`, true},
		{"F5.2 module imports the root package", "chat/x.go", `package chat
import _ "github.com/Blaise1030/orso/wails"`, true},
		{"F5.2 module registers another module", "chat/x.go", `package chat
import "github.com/Blaise1030/orso/wails/files"
func wire() { files.Register(nil, nil) }`, true},
		{"F5.2 module registers itself", "changes/http.go", `package changes
import "net/http"
func Register(mux *http.ServeMux) { New().Register(mux) }
func other(s *Service, mux *http.ServeMux) { s.Register(mux); Register(mux) }`, false},
		{"F5.2 composer registers a module", "server/server.go", `package server
import "github.com/Blaise1030/orso/wails/files"
func wire() { files.Register(nil, nil) }`, false},
		{"F5.3 exec.Command git", "chat/x.go", `package chat
import "os/exec"
func run() { exec.Command("git", "status") }`, true},
		{"F5.3 exec.CommandContext git", "chat/x.go", `package chat
import "os/exec"
func run() { exec.CommandContext(nil, "git", "status") }`, true},
		{"F5.3 os.StartProcess git", "chat/x.go", `package chat
import "os"
func run() { os.StartProcess("git", nil, nil) }`, true},
		{"F5.3 syscall.Exec GitProgram", "chat/x.go", `package chat
import ("syscall"; "github.com/Blaise1030/orso/wails/platform")
func run() { syscall.Exec(platform.GitProgram(), nil, nil) }`, true},
		{"F5.3 platform starts git", "platform/gitbin.go", `package platform
import "os/exec"
func run() { exec.Command("git", "status") }`, false},
		{"F5.3 another program", "chat/x.go", `package chat
import "os/exec"
func run(path string) { exec.Command("npm", "git"); exec.Command(path) }`, false},
		{"F5.4 platform.Error literal with Code", "chat/x.go", `package chat
import "github.com/Blaise1030/orso/wails/platform"
var e = &platform.Error{Status: 502, Code: "AGENT_ERR", Message: "x"}`, true},
		{"F5.4 positional platform.Error literal", "chat/x.go", `package chat
import "github.com/Blaise1030/orso/wails/platform"
var e = platform.Error{502, "AGENT_ERR", "x", "", nil}`, true},
		{"F5.4 platform.Error literal without Code", "chat/x.go", `package chat
import "github.com/Blaise1030/orso/wails/platform"
var e = platform.Error{Message: "x"}`, false},
		{"F5.2 module dot-imports another module", "chat/x.go", `package chat
import . "github.com/Blaise1030/orso/wails/files"
func wire() { Register(nil, nil) }`, true},
		{"F5.2 module registers with an outside package", "chat/x.go", `package chat
import "github.com/prometheus/client_golang/prometheus"
func wire() { prometheus.Register(nil) }`, false},
		{"F5.4 dot-imported platform.Error literal", "chat/x.go", `package chat
import . "github.com/Blaise1030/orso/wails/platform"
var e = &Error{Code: "AGENT_ERR"}`, true},
		{"F5.4 platform builds its own Error", "platform/error.go", `package platform
var e = &Error{Status: 400, Code: "BADREQ"}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), c.path, c.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			got := violations(c.path, f)
			if !c.broken {
				if len(got) != 0 {
					t.Fatalf("want no violation, got %q", got)
				}
				return
			}
			rule := strings.Fields(c.name)[0]
			if len(got) != 1 || !strings.HasPrefix(got[0], c.path+": ") || !strings.Contains(got[0], rule) {
				t.Fatalf("want one %s violation naming %s, got %q", rule, c.path, got)
			}
		})
	}
}
