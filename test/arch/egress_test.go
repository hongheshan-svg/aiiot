package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The addresses of voice vendors can be set by a tenant, so every connection to
// one goes through internal/infra/egress. Three rules keep it so:
//
//  1. the voice capability imports only what is listed below, and uses of the
//     packages that can connect only what is listed below;
//  2. only the files listed below build a guard or change the process policy;
//  3. every package that can open an outbound connection is listed below.
//
// They read source files, one at a time and without types. That stops mistakes,
// not someone who means to get around them. Out of reach are:
//
//   - a listed package, or a module of the allow-list, opening connections for
//     its caller: a helper exported by a listed package, a new method of an SDK
//     or a driver registered elsewhere;
//   - a *http.Client that a method named Client returns without its being a
//     guard's, or one changed after it was made;
//   - reflection, unsafe, go:linkname, assembly and the C code of cgo.

const egressPath = module + "internal/infra/egress"

// Third-party packages the voice capability may import. To add one, make sure
// that it opens no connection of its own, or only through a client it is given,
// and for the latter add to voiceSymbols what may be used of it.
var voiceModules = []string{
	"entgo.io/ent/dialect/sql",
	"github.com/anthropics/anthropic-sdk-go/v2",
	"github.com/anthropics/anthropic-sdk-go/v2/option",
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param",
	"github.com/coder/websocket",
	"github.com/google/uuid",
	"github.com/prometheus/client_golang/prometheus",
	"golang.org/x/text/language",
	"golang.org/x/text/language/display",
	"golang.org/x/text/unicode/norm",
}

// What the voice capability may use of the packages that can connect. A
// constructor is here only if unguarded looks at its arguments.
var voiceSymbols = map[string]*symbols{
	// Client only as the type of a field or a parameter.
	"net/http": {names: []string{"Header", "NewRequestWithContext"}, prefixes: []string{"Method", "Status"}, types: []string{"Client"}},
	"net":      {names: []string{"Error", "ParseIP"}},
	"github.com/coder/websocket": {
		names: []string{"CloseStatus", "Conn", "Dial", "DialOptions", "ErrMessageTooBig"}, prefixes: []string{"Message", "Status"},
	},
	"github.com/anthropics/anthropic-sdk-go/v2": {
		names:    []string{"NewClient", "NewBetaTextBlock", "NewBetaToolUseBlock", "NewBetaUserMessage", "Bool", "String", "Error"},
		prefixes: []string{"Beta", "AnthropicBeta"}, types: []string{"Client"},
	},
	"github.com/anthropics/anthropic-sdk-go/v2/option": {
		names: []string{"RequestOption", "WithAPIKey", "WithBaseURL", "WithHTTPClient", "WithMaxRetries", "WithoutEnvironmentDefaults"},
	},
}

type symbols struct{ names, prefixes, types []string }

// The files that may build a guard or set the policy of the process, besides
// the egress package and tests.
var policyFiles = map[string]string{
	"cmd/aiiotd/commands.go":   "the server's wiring applies the settings; the demo build allows private addresses there",
	"tool/egresscheck/main.go": "builds a guard with the operator's lists to report what the server would refuse",
}

// The files that may dial the operator's own services, on private addresses,
// besides the egress package and tests.
var operatorFiles = map[string]string{
	"internal/capability/voice/speaker/httpembed/httpembed.go": "the speaker embedding service, for the platform's set-up only",
}

// The packages that open outbound connections, or run other programs.
var dialers = map[string]string{
	"cmd/aiiot-load":                              "load tool: connects to the deployment the operator names",
	"internal/capability/voice/asr/doubao":        "speech recognition, over volc",
	"internal/capability/voice/speaker/httpembed": "speaker embedding service, through egress",
	"internal/capability/voice/internal/volc":     "WebSocket to the speech vendor, through egress",
	"internal/capability/voice/llm/anthropic":     "model API by the vendor SDK, through egress",
	"internal/capability/voice/llm/openaicompat":  "model API, through egress",
	"internal/capability/voice/tts/doubao":        "speech synthesis, over volc",
	"internal/gateway/gatewaytest":                "test helper that connects to the gateway under test",
	"internal/infra/blob/s3blob":                  "object storage that the operator configures",
	"internal/infra/bus/natsbus":                  "NATS that the operator configures",
	"internal/infra/egress":                       "the guarded dialer",
	"internal/infra/notify/smtp":                  "mail server that a tenant may choose, dialled through egress",
	"internal/infra/push":                         "builds and reads the requests of the push channels",
	"internal/infra/push/apns":                    "Apple's push service, through egress",
	"internal/infra/push/fcm":                     "Firebase Cloud Messaging, through egress",
	"internal/infra/push/jpush":                   "JPush, through egress",
	"internal/infra/kv/rediskv":                   "Redis that the operator configures",
	"internal/infra/store":                        "the database that the operator configures",
	"internal/infra/store/internal/migrategen":    "developer tool: runs programs and connects to a scratch database",
	"internal/infra/store/storetest":              "test helper that connects to a test database",
	"internal/sim":                                "the device simulator connects to a server",
	"internal/sim/mqttclient":                     "MQTT client of the device simulator",
	"tool/egresscheck":                            "developer tool: resolves vendor hosts",
}

// The packages that import something able to connect and do not: they serve, or
// use types and address parsing. unguarded holds them to that.
var servers = map[string]string{
	"cmd/aiiotd":            "listen addresses",
	"internal/api":          "serves",
	"internal/api/adminapi": "serves; validates addresses",
	"internal/api/apitest":  "test helper with an in-process server",
	"internal/api/appapi":   "serves",
	"internal/api/console":  "serves the console's files",
	"internal/api/rest":     "serves",
	"internal/app":          "signals",
	"internal/audio/opus":   "cgo binding to libopus",
	"internal/capability/voice/llm/internal/wire": "classifies network errors",
	"internal/capability/voice/provider":          "status codes",
	"internal/firmware":                           "serves firmware downloads",
	"internal/gateway/protocol":                   "serves",
	"internal/gateway/protocol/dtu":               "listens for devices",
	"internal/gateway/protocol/xiaozhi":           "serves devices",
	"internal/gateway/transport":                  "serves devices",
	"internal/gateway/transport/websocket":        "accepts device connections",
	"internal/gateway/transport/mqtt":             "serves devices with an embedded broker",
	"internal/gateway/transport/udp":              "serves the audio of devices",
	"internal/httpserver":                         "serves",
	"internal/infra/blob":                         "serves signed downloads",
	"internal/infra/blob/localblob":               "serves signed downloads",
	"internal/infra/config":                       "parses listen addresses",
	"internal/infra/infratest":                    "test helper",
	"internal/infra/service":                      "classifies network errors",
	"internal/modbus":                             "frames on a connection it is given",
}

// Third-party packages that open no connection. Any other one counts as able to,
// so that a new library is looked at.
var harmless = []string{
	"ariga.io/atlas/", "entgo.io/ent$", "entgo.io/ent/", "github.com/go-chi/chi/", "golang.org/x/text/",
	"github.com/danielgtaylor/huma/", "github.com/go-viper/mapstructure/", "github.com/google/uuid",
	"github.com/knadh/koanf/v2", "github.com/knadh/koanf/parsers/", "github.com/knadh/koanf/providers/confmap", "github.com/knadh/koanf/providers/env/",
	"github.com/prometheus/client_golang/prometheus$", "github.com/prometheus/client_golang/prometheus/collectors", "github.com/prometheus/client_golang/prometheus/promhttp",
	"github.com/santhosh-tekuri/jsonschema/", "github.com/spf13/cobra", "github.com/stretchr/testify/",
	"go.yaml.in/yaml/", "golang.org/x/crypto/argon2", "golang.org/x/image/", "modernc.org/sqlite",
	// An MQTT broker and its packet codec: neither has a way to dial.
	"github.com/mochi-mqtt/server/v2$", "github.com/mochi-mqtt/server/v2/packets$",
}

// canConnect reports whether importing path gives a way to open a connection.
func canConnect(path string) bool {
	if strings.HasPrefix(path, module) {
		return false
	}
	if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") {
		return !slices.ContainsFunc(harmless, func(h string) bool {
			if exact, ok := strings.CutSuffix(h, "$"); ok {
				return path == exact
			}
			return strings.HasPrefix(path, h)
		})
	}
	switch path {
	case "net/url", "net/netip", "net/mail":
		return false
	case "crypto/tls", "os/exec", "syscall", "log/syslog", "plugin", "C":
		return true
	}
	return path == "net" || strings.HasPrefix(path, "net/")
}

func TestEgress(t *testing.T) {
	watchSources(t)
	found := map[string]bool{}
	files := 0
	require.NoError(t, filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(filepath.ToSlash(path), "../../")
		if d.IsDir() {
			if name := d.Name(); rel != "../.." && (strings.HasPrefix(name, ".") && name != ".." || name == "node_modules" || name == "testdata" || rel == "docs/reference" ||
				// Programs of their own, each a module the server does not build.
				rel == "services") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		findings, connects := unguarded(rel, f)
		require.Empty(t, findings, rel)
		if connects {
			found[filepath.ToSlash(filepath.Dir(rel))] = true
		}
		return nil
	}))
	require.Greater(t, files, 200, "the test looks at nothing")
	// The lists hold nothing that is no longer there.
	for _, list := range []map[string]string{dialers, servers} {
		for dir := range list {
			require.True(t, found[dir], "%s is listed and imports nothing that connects", dir)
		}
	}
	require.Subset(t, slices.Concat(slices.Collect(maps.Keys(dialers)), slices.Collect(maps.Keys(servers))), slices.Collect(maps.Keys(found)))
}

// unguarded lists what is against the rules in the file at path, relative to
// the root of the repository, and reports whether it imports anything that can
// connect.
func unguarded(path string, f *ast.File) (out []string, connects bool) {
	dir := filepath.ToSlash(filepath.Dir(path))
	voice := dir == "internal/capability/voice" || strings.HasPrefix(dir, "internal/capability/voice/")
	_, dials := dialers[dir]
	_, serves := servers[dir]
	add := func(s string) { out = append(out, s) }

	imports := map[string]string{} // local name to path
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		name := p[strings.LastIndex(p, "/")+1:]
		if strings.HasSuffix(p, "/anthropic-sdk-go/v2") {
			name = "anthropic"
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = p
		if name == "." && (canConnect(p) || p == egressPath) {
			add("a dot import of " + p + " hides what is used of it")
		}
		if canConnect(p) {
			connects = true
			// A library that connects, and these packages of the standard
			// library, have no use in a package that only serves.
			library := strings.Contains(p, ".") && p != "github.com/coder/websocket"
			if serves && (library || slices.Contains([]string{"os/exec", "net/smtp", "net/rpc", "net/http/httputil", "log/syslog", "plugin"}, p)) {
				add(p + " connects or runs programs, and " + dir + " is listed as not connecting")
			}
			if !dials && !serves {
				add(p + " can open connections and " + dir + " is on no list: add it to dialers or servers in test/arch/egress_test.go with the reason")
			}
		}
		first, _, _ := strings.Cut(p, "/")
		switch {
		case !voice || strings.HasPrefix(p, module):
		case strings.Contains(first, "."):
			if !slices.Contains(voiceModules, p) {
				add("the voice capability may not import " + p + ": add it to voiceModules in test/arch/egress_test.go if it cannot connect past egress")
			}
		case canConnect(p) && voiceSymbols[p] == nil:
			add("the voice capability may not import " + p + ": add it to voiceSymbols in test/arch/egress_test.go with what may be used of it")
		}
	}

	// of returns the path and the name that e selects from a package.
	of := func(e ast.Expr) (string, string) {
		if sel, ok := e.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok {
				return imports[x.Name], sel.Sel.Name
			}
		}
		return "", ""
	}
	// guarded reports whether e is a call of a method named Client.
	guarded := func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Client"
	}
	withClient := func(n ast.Node) (found bool) {
		ast.Inspect(n, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if p, name := of(call.Fun); strings.HasSuffix(p, "/option") && name == "WithHTTPClient" {
					found = true
				}
			}
			return !found
		})
		return found
	}

	// Names of types in fields and parameters, and functions that are called.
	types, called := map[ast.Expr]bool{}, map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			if star, ok := n.Type.(*ast.StarExpr); ok {
				types[star.X] = true
			}
			types[n.Type] = true
		case *ast.CallExpr:
			called[n.Fun] = true
		}
		return true
	})

	inspect := func(n ast.Node, function *ast.BlockStmt) {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			p, name := of(n)
			if p == "" {
				return
			}
			if _, listed := policyFiles[path]; p == egressPath && !listed && dir != "internal/infra/egress" &&
				slices.Contains([]string{"AllowingPrivate", "SetPolicy", "New", "Options"}, name) {
				add("egress." + name + " sets what may be dialled: only the files in policyFiles may")
			}
			if _, listed := operatorFiles[path]; p == egressPath && !listed && dir != "internal/infra/egress" &&
				(name == "Operator" || name == "OperatorPrivate") {
				add("egress." + name + " reaches private addresses: only the files in operatorFiles may")
			}
			if allowed := voiceSymbols[p]; voice && allowed != nil {
				if !(slices.Contains(allowed.names, name) || types[n] && slices.Contains(allowed.types, name) ||
					slices.ContainsFunc(allowed.prefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })) {
					add("the voice capability may not use " + name + " of " + p + ": see voiceSymbols in test/arch/egress_test.go")
				}
				if (p == "github.com/coder/websocket" && name == "Dial" || strings.HasSuffix(p, "/anthropic-sdk-go/v2") && name == "NewClient") && !called[n] {
					add(name + " of " + p + " may only be called, not passed around")
				}
			}
			forbidden := map[string][]string{
				"net/http":                   {"DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm", "Client", "Transport"},
				"net":                        {"Dial", "DialTimeout", "DialTCP", "DialUDP", "DialIP", "DialUnix", "Dialer"},
				"crypto/tls":                 {"Dial", "DialWithDialer", "Dialer"},
				"github.com/coder/websocket": {"Dial"},
			}
			if serves && !types[n] && slices.Contains(forbidden[p], name) {
				add(name + " of " + p + " connects, and " + dir + " is listed as not connecting")
			}
		case *ast.CompositeLit:
			p, name := of(n.Type)
			if voice && voiceSymbols[p] != nil && name == "Client" {
				add("a client of " + p + " is built without its options")
			}
		case *ast.CallExpr:
			p, name := of(n.Fun)
			switch {
			case voice && p == "github.com/coder/websocket" && name == "Dial":
				ok := false
				if len(n.Args) == 3 {
					if ref, isRef := n.Args[2].(*ast.UnaryExpr); isRef {
						if lit, isLit := ref.X.(*ast.CompositeLit); isLit {
							for _, el := range lit.Elts {
								if kv, isKV := el.(*ast.KeyValueExpr); isKV {
									if key, _ := kv.Key.(*ast.Ident); key != nil && key.Name == "HTTPClient" {
										ok = guarded(kv.Value)
									}
								}
							}
						}
					}
				}
				if !ok {
					add("websocket.Dial needs &websocket.DialOptions{HTTPClient: guard.Client()} written out")
				}
			case voice && strings.HasSuffix(p, "/anthropic-sdk-go/v2") && name == "NewClient":
				// The option is among the arguments, or in the list that is
				// spread into them, as it was written in the same function.
				ok := slices.ContainsFunc(n.Args, func(a ast.Expr) bool { return withClient(a) })
				if n.Ellipsis.IsValid() && function != nil {
					if list, isIdent := n.Args[0].(*ast.Ident); isIdent {
						ast.Inspect(function, func(m ast.Node) bool {
							if as, isAssign := m.(*ast.AssignStmt); isAssign && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
								lhs, _ := as.Lhs[0].(*ast.Ident)
								if lit, isLit := as.Rhs[0].(*ast.CompositeLit); isLit && lhs != nil && lhs.Name == list.Name && withClient(lit) {
									ok = true
								}
							}
							return true
						})
					}
				}
				if !ok {
					add("an Anthropic client without option.WithHTTPClient")
				}
			case voice && strings.HasSuffix(p, "/anthropic-sdk-go/v2/option") && name == "WithHTTPClient":
				if len(n.Args) != 1 || !guarded(n.Args[0]) {
					add("option.WithHTTPClient takes guard.Client() written out")
				}
			}
		}
	}
	for _, decl := range f.Decls {
		var body *ast.BlockStmt
		if fn, ok := decl.(*ast.FuncDecl); ok {
			body = fn.Body
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if n != nil {
				inspect(n, body)
			}
			return true
		})
	}
	return out, connects
}

func TestUnguarded(t *testing.T) {
	check := func(path, src string) []string {
		f, err := parser.ParseFile(token.NewFileSet(), path, "package x\n"+src, 0)
		require.NoError(t, err)
		out, _ := unguarded(path, f)
		return out
	}
	const (
		adapter = "internal/capability/voice/llm/openaicompat/x.go"
		ws      = `import "github.com/coder/websocket"; `
		sdk     = `import ("github.com/anthropics/anthropic-sdk-go/v2"; "github.com/anthropics/anthropic-sdk-go/v2/option"); `
		eg      = `import "github.com/hongheshan-svg/aiiot/internal/infra/egress"; `
	)
	for _, src := range []string{
		`import "net/http"; var c = http.DefaultClient`,
		`import . "net/http"; var c = DefaultClient`,
		`import "net/http"; func f() { http.Get("x") }`,
		`import h "net/http"; var c = &h.Client{}`,
		`import "net/http"; var c http.Client`,
		`import "net"; func f() { net.Dial("tcp", "x") }`,
		`import "net"; func f() { net.DialUnix("unix", nil, nil) }`,
		`import "net"; var d net.Dialer`,
		`import "net/smtp"; func f() { smtp.SendMail("x", nil, "", nil, nil) }`,
		`import "net/http/httputil"; var p = &httputil.ReverseProxy{}`,
		`import "os/exec"; func f() { exec.Command("curl", "x") }`,
		`import "github.com/gorilla/websocket"; var d = websocket.DefaultDialer`,
		`import "github.com/openai/openai-go"; var c = openai.NewClient()`,
		`import "google.golang.org/grpc"; func f() { grpc.NewClient("x") }`,
		ws + `func f() { websocket.Dial(nil, "x", nil) }`,
		ws + `func f() { websocket.Dial(nil, "x", &websocket.DialOptions{HTTPClient: nil}) }`,
		ws + `func f() { websocket.Dial(nil, "x", opts) }`,
		ws + `var d = websocket.Dial`,
		sdk + `var s = anthropic.NewMessageService()`,
		sdk + `var c = anthropic.NewClient()`,
		sdk + `var c = anthropic.Client{}`,
		sdk + `var n = anthropic.NewClient`,
		sdk + `var _ = option.WithHTTPClient; var c = anthropic.NewClient()`,
		sdk + `var o = option.WithHTTPClient(g.Client()); func f() { anthropic.NewClient() }`,
		sdk + `var c = anthropic.NewClient(option.WithHTTPClient(nil))`,
		eg + `var g = egress.AllowingPrivate()`,
		eg + `func f() { egress.SetPolicy(p) }`,
		eg + `var g = egress.New(egress.Options{AllowPrivate: true})`,
		`import . "github.com/hongheshan-svg/aiiot/internal/infra/egress"; var g = AllowingPrivate()`,
	} {
		require.NotEmpty(t, check(adapter, src), src)
	}
	// Outside the voice capability.
	for _, src := range []string{
		eg + `var g = egress.AllowingPrivate()`,
		`import "net/http"; func f() { http.Get("x") }`,
		`import "github.com/minio/minio-go/v7"`,
	} {
		require.NotEmpty(t, check("internal/character/x.go", src), src)
		require.NotEmpty(t, check("internal/api/x.go", src), "a package that only serves: "+src)
	}
	for _, src := range []string{
		`import "net/http"; type t struct{ c *http.Client }; func f(c *http.Client) { c.Do(nil) }`,
		`import "net/http"; var h = http.Header{}`,
		ws + `func f() { websocket.Dial(nil, "x", &websocket.DialOptions{HTTPClient: g.Or().Client()}) }`,
		sdk + `func f() { opts := []option.RequestOption{option.WithHTTPClient(g.Client())}; anthropic.NewClient(opts...) }`,
		eg + `var g *egress.Guard = egress.Default()`,
	} {
		require.Empty(t, check(adapter, src), src)
	}
}
