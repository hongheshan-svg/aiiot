package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The addresses of voice vendors can be set by a tenant, so every connection to
// one goes through internal/infra/egress. These are the ways around it that a
// source file can show.
func TestVendorsDialThroughEgress(t *testing.T) {
	watchSources(t)
	files := 0
	require.NoError(t, filepath.WalkDir("../../internal/capability/voice", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		require.Empty(t, unguarded(f), path)
		return nil
	}))
	require.Greater(t, files, 20, "the test looks at nothing")
}

// unguarded lists what in f could open a connection that egress does not see.
func unguarded(f *ast.File) []string {
	forbidden := map[string][]string{
		"net/http":   {"DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm", "Client", "Transport"},
		"net":        {"Dial", "DialTimeout", "DialTCP", "DialUDP", "DialIP", "Dialer"},
		"crypto/tls": {"Dial", "DialWithDialer", "Dialer"},
	}
	imports := map[string]string{} // local name to path
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		name := path[strings.LastIndex(path, "/")+1:]
		if strings.HasSuffix(path, "/anthropic-sdk-go/v2") {
			name = "anthropic"
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = path
	}
	// uses reports whether n mentions the name of a package or a field.
	uses := func(n ast.Node, name string) (found bool) {
		ast.Inspect(n, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == name {
				found = true
			}
			return !found
		})
		return found
	}
	var out []string
	// A field or parameter may name the types; creating or using one may not.
	types := map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			if star, ok := n.Type.(*ast.StarExpr); ok {
				types[star.X] = true
			}
		case *ast.SelectorExpr:
			x, ok := n.X.(*ast.Ident)
			if ok && !types[n] && slices.Contains(forbidden[imports[x.Name]], n.Sel.Name) {
				out = append(out, x.Name+"."+n.Sel.Name)
			}
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok {
				break
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok {
				break
			}
			switch {
			case imports[x.Name] == "github.com/coder/websocket" && sel.Sel.Name == "Dial":
				if !uses(n, "HTTPClient") {
					out = append(out, "websocket.Dial without an HTTPClient")
				}
			case strings.Contains(imports[x.Name], "anthropic-sdk-go") && sel.Sel.Name == "NewClient":
				if !uses(f, "WithHTTPClient") {
					out = append(out, "an Anthropic client without WithHTTPClient")
				}
			}
		}
		return true
	})
	return out
}

func TestUnguarded(t *testing.T) {
	check := func(src string) []string {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\n"+src, 0)
		require.NoError(t, err)
		return unguarded(f)
	}
	for _, src := range []string{
		`import "net/http"; var c = http.DefaultClient`,
		`import "net/http"; func f() { http.Get("x") }`,
		`import h "net/http"; var c = &h.Client{}`,
		`import "net"; func f() { net.Dial("tcp", "x") }`,
		`import "net"; var d net.Dialer`,
		`import "github.com/coder/websocket"; func f() { websocket.Dial(nil, "x", nil) }`,
		`import sdk "github.com/anthropics/anthropic-sdk-go/v2"; var c = sdk.NewClient()`,
	} {
		require.NotEmpty(t, check(src), src)
	}
	for _, src := range []string{
		`import "net/http"; type t struct{ c *http.Client }; func f(c *http.Client) { c.Do(nil) }`,
		`import "net/http"; var h = http.Header{}`,
		`import "github.com/coder/websocket"; func f() { websocket.Dial(nil, "x", &websocket.DialOptions{HTTPClient: g()}) }`,
	} {
		require.Empty(t, check(src), src)
	}
}
