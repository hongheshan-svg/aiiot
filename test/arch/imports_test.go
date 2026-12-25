package arch

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const module = "github.com/hongheshan-svg/aiiot/"

// pkg is what go list says about a package. Imports and Deps leave out what
// only tests import.
type pkg struct {
	ImportPath string
	Imports    []string
	Deps       []string // transitive
}

// violations returns the breaches of the rules:
//
//   - internal/core depends on nothing of the module outside itself;
//   - capabilities do not depend on the gateway;
//   - the device registry depends on neither the gateway nor a capability;
//   - accounts (internal/iam) depend on neither the HTTP layer, the gateway nor
//     a capability;
//   - the API (internal/api) imports no capability, no infrastructure driver
//     and nothing of the gateway but its downlink;
//   - no protocol adapter depends on another;
//   - only cmd/aiiotd imports a time series driver;
//   - a domain package, such as internal/telemetry, depends on neither a
//     capability, the gateway nor a time series driver;
//   - only cmd/aiiotd imports a concrete adapter, a capability or a vendor
//     adapter from outside its own tree. Fakes and test helpers are excepted.
func violations(pkgs []pkg) []string {
	var out []string
	report := func(from, to, rule string) {
		out = append(out, fmt.Sprintf("%s -> %s: %s", from, to, rule))
	}
	for _, p := range pkgs {
		from, ok := strings.CutPrefix(p.ImportPath, module)
		if !ok {
			continue
		}
		for _, dep := range p.Deps {
			to, ok := strings.CutPrefix(dep, module)
			if !ok {
				continue
			}
			if within(from, "internal/core") && !within(to, "internal/core") {
				report(from, to, "core imports nothing else of the module")
			}
			if within(from, "internal/capability") && within(to, "internal/gateway") {
				report(from, to, "capabilities do not import the gateway")
			}
			if within(from, "internal/device") && (within(to, "internal/gateway") || within(to, "internal/capability")) {
				report(from, to, "the device registry imports neither the gateway nor capabilities")
			}
			if within(from, "internal/telemetry") && (within(to, "internal/capability") || within(to, "internal/gateway") || tsdbDriver(to) != "") {
				report(from, to, "a domain package imports no capability, gateway or time series driver")
			}
			if within(from, "internal/iam") && (within(to, "internal/api") || within(to, "internal/httpserver") ||
				within(to, "internal/app") || within(to, "internal/gateway") || within(to, "internal/capability")) {
				report(from, to, "accounts import no HTTP layer, gateway or capability")
			}
			if a, b := adapter(from), adapter(to); a != "" && b != "" && a != b {
				report(from, to, "adapters do not import each other")
			}
		}
		for _, imp := range p.Imports {
			to, ok := strings.CutPrefix(imp, module)
			if ok && within(from, "internal/api") {
				switch {
				case within(to, "internal/capability"):
					report(from, to, "the API imports no capability")
				case driverPackage(to):
					report(from, to, "the API imports no driver")
				case within(to, "internal/gateway") && !within(to, "internal/gateway/downlink"):
					report(from, to, "of the gateway the API imports only the downlink")
				}
			}
			if !ok || from == "cmd/aiiotd" || helper(from) || helper(to) {
				continue
			}
			for _, root := range []string{adapter(to), capability(to), vendor(to), tsdbDriver(to)} {
				if root != "" && !within(from, root) {
					report(from, to, "only cmd/aiiotd imports "+root)
					break
				}
			}
		}
	}
	return out
}

func within(path, root string) bool { return path == root || strings.HasPrefix(path, root+"/") }

// helper reports a fake or a test helper.
func helper(path string) bool {
	return strings.HasSuffix(path, "/fake") || strings.HasSuffix(path, "test")
}

// root returns the first n elements of path if it lies under prefix, else "".
func root(path, prefix string, n int) string {
	parts := strings.Split(path, "/")
	if !strings.HasPrefix(path, prefix) || len(parts) < n {
		return ""
	}
	return strings.Join(parts[:n], "/")
}

// driverPackage reports a driver of an infrastructure interface, such as
// internal/infra/kv/rediskv.
func driverPackage(path string) bool {
	for _, kind := range []string{"blob", "bus", "kv", "notify"} {
		if strings.HasPrefix(path, "internal/infra/"+kind+"/") {
			return true
		}
	}
	return false
}

// adapter is the tree of the protocol adapter that path belongs to.
func adapter(path string) string { return root(path, "internal/gateway/protocol/", 4) }

// tsdbDriver is the time series driver that path belongs to.
func tsdbDriver(path string) string { return root(path, "internal/infra/tsdb/", 4) }

// capability is the tree of the capability that path belongs to.
func capability(path string) string { return root(path, "internal/capability/", 3) }

// vendor is the vendor adapter that path belongs to, such as
// internal/capability/voice/asr/doubao.
func vendor(path string) string {
	if strings.Contains(strings.TrimPrefix(path, "internal/"), "/internal/") {
		return ""
	}
	return root(path, "internal/capability/", 5)
}

func TestDependencyDirections(t *testing.T) {
	watchSources(t)
	for _, tags := range []string{"", "demo"} {
		cmd := exec.Command("go", "list", "-tags="+tags, "-json=ImportPath,Imports,Deps", "./...")
		cmd.Dir = "../.."
		out, err := cmd.Output()
		require.NoError(t, err)
		var pkgs []pkg
		for d := json.NewDecoder(strings.NewReader(string(out))); ; {
			var p pkg
			err := d.Decode(&p)
			if errors.Is(err, io.EOF) {
				break
			}
			require.NoError(t, err)
			pkgs = append(pkgs, p)
		}
		// Guard against a rule that passes because it looks at nothing.
		for _, want := range []string{"internal/core", "internal/telemetry", "internal/capability/voice", "internal/gateway/protocol/xiaozhi", "internal/iam", "internal/api/appapi"} {
			require.True(t, slices.ContainsFunc(pkgs, func(p pkg) bool { return p.ImportPath == module+want }), want)
		}
		require.Empty(t, violations(pkgs), "tags %q", tags)
	}
}

// The operator commands work for every protocol: they ask the adapter through the
// optional interfaces of package protocol. Only the plugin lists name one.
func TestOnlyPluginListsNameAdapters(t *testing.T) {
	files, err := filepath.Glob("../../cmd/aiiotd/*.go")
	require.NoError(t, err)
	named := false
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		require.NoError(t, err)
		for _, imp := range f.Imports {
			path, ok := strings.CutPrefix(strings.Trim(imp.Path.Value, `"`), module)
			if !ok || adapter(path) == "" {
				continue
			}
			named = true
			require.True(t, strings.HasPrefix(filepath.Base(file), "plugins"), "%s imports %s", file, path)
		}
	}
	require.True(t, named, "the test looks at nothing")
}

// watchSources looks at every Go file, so that go test does not reuse a cached
// result after one has changed: it cannot see what the go list process reads.
func watchSources(t *testing.T) {
	for _, dir := range []string{"../../cmd", "../../internal", "../../test"} {
		require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") {
				_, err = os.Stat(path)
			}
			return err
		}))
	}
}

func TestViolations(t *testing.T) {
	broken := func(from, to string) []string {
		return violations([]pkg{{ImportPath: module + from, Imports: []string{module + to}, Deps: []string{module + to}}})
	}
	for _, c := range [][2]string{
		{"internal/iam", "internal/api/rest"},
		{"internal/iam", "internal/httpserver"},
		{"internal/iam", "internal/gateway/token"},
		{"internal/iam", "internal/capability"},
		{"internal/api/appapi", "internal/capability"},
		{"internal/api/appapi", "internal/capability/voice/credential"},
		{"internal/api", "internal/gateway"},
		{"internal/api/adminapi", "internal/gateway/session"},
		{"internal/api/rest", "internal/infra/kv/memkv"},
		{"internal/api", "internal/infra/notify/fake"},
		{"internal/core", "internal/infra"},
		{"internal/core/plugin", "internal/gateway/transport"},
		{"internal/capability", "internal/gateway/transport"},
		{"internal/capability/voice/tts", "internal/gateway/downlink"},
		{"internal/device", "internal/gateway/session"},
		{"internal/device", "internal/capability"},
		{"internal/gateway/protocol/mqtt", "internal/gateway/protocol/xiaozhi"},
		{"internal/gateway/session", "internal/gateway/protocol/xiaozhi"},
		{"internal/app", "internal/capability/voice"},
		{"internal/capability/telemetry", "internal/capability/voice/llm"},
		{"internal/capability/voice", "internal/capability/voice/asr/doubao"},
		{"internal/capability/telemetry", "internal/infra/tsdb/storetsdb"},
		{"internal/telemetry", "internal/capability"},
		{"internal/telemetry", "internal/gateway/transport"},
		{"internal/telemetry", "internal/infra/tsdb/storetsdb"},
	} {
		require.NotEmpty(t, broken(c[0], c[1]), "%s -> %s", c[0], c[1])
	}
	for _, c := range [][2]string{
		{"internal/iam", "internal/infra/store"},
		{"internal/api/appapi", "internal/gateway/downlink"},
		{"internal/api/rest", "internal/infra/kv"},
		{"internal/core", "internal/core/plugin"},
		{"internal/gateway/session", "internal/capability"},
		{"internal/gateway/session", "internal/gateway/protocol"},
		{"internal/gateway/session", "internal/device"},
		{"internal/gateway/protocol/xiaozhi", "internal/gateway/protocol"},
		{"internal/capability/voice", "internal/capability/voice/asr"},
		{"internal/capability/voice/asr/doubao", "internal/capability/voice/internal/volc"},
		{"internal/gateway/gatewaytest", "internal/capability"},
		{"internal/app", "internal/capability/voice/asr/fake"},
		{"cmd/aiiotd", "internal/gateway/protocol/xiaozhi"},
		{"cmd/aiiotd", "internal/capability/voice/asr/doubao"},
		{"cmd/aiiotd", "internal/infra/tsdb/storetsdb"},
		{"internal/capability/telemetry", "internal/infra/tsdb"},
		{"internal/capability/telemetry", "internal/telemetry"},
		{"internal/telemetry", "internal/infra/tsdb"},
	} {
		require.Empty(t, broken(c[0], c[1]), "%s -> %s", c[0], c[1])
	}
}
