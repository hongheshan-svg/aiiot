// Package console serves the web console that `make build` compiles into the
// binary. A build without it, as `go build` on a fresh checkout makes, says so
// at the console's path.
//
// The files are those of web/admin, built for the real admin API into
// build/site, which is not committed.
package console

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
)

// all: keeps build/.gitignore, so that there is something to embed before the
// console is built.
//
//go:embed all:build
var embedded embed.FS

// Embedded returns the console compiled into this binary, which may be none.
func Embedded() fs.FS {
	f, err := fs.Sub(embedded, "build/site")
	if err != nil {
		panic(err) // the path is constant
	}
	return f
}

// Options says what to serve and where.
type Options struct {
	// Path is where, starting and ending with "/", as the configuration has
	// checked it.
	Path  string
	Files fs.FS
	// Origins besides its own that the console may load pictures and sound from
	// and send requests to, as "https://host:port".
	Origins []string
}

// marker is what web/admin puts into a build that talks to the server. A build
// with the demo's fake backend does not have it and is not served: it would
// show made-up data as if it were the platform's.
const marker = `<meta name="aiiot-backend" content="http">`

const notBuilt = `This server was built without the web console.
Build it with "make build", which needs Node and pnpm; see web/admin/README.md.

本服务器编译时没有带上网页控制台。用 "make build" 编译（需要 Node 和 pnpm），见 web/admin/README.md。
`

var baseTag = regexp.MustCompile(`<base href="[^"]*"`)

var contentTypes = map[string]string{
	".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".json": "application/json",
	".map": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg",
	".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".wasm": "application/wasm",
}

type handler struct {
	files fs.FS
	index []byte // nil: the console is not built in
	csp   string
}

// Mount serves the console on r. "/" leads to it as long as nothing else
// claims that path.
func Mount(r chi.Router, o Options) {
	h := &handler{files: o.Files, csp: policy(o.Origins)}
	if index, err := fs.ReadFile(o.Files, "index.html"); err == nil && bytes.Contains(index, []byte(marker)) {
		h.index = baseTag.ReplaceAll(index, []byte(`<base href="`+o.Path+`"`))
	}
	bare := strings.TrimSuffix(o.Path, "/")
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		r.Method(method, o.Path+"*", h)
		r.Method(method, bare, http.RedirectHandler(o.Path, http.StatusPermanentRedirect))
	}
	// Not a route of its own: whoever registers "/", now or later, wins.
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/" && (req.Method == http.MethodGet || req.Method == http.MethodHead) {
			http.Redirect(w, req, o.Path, http.StatusFound)
			return
		}
		http.NotFound(w, req)
	})
}

// policy is the content security policy. Scripts come from the server only.
// Styles may be inline: the diagram and component libraries of the console
// write them at run time.
func policy(origins []string) string {
	others := ""
	for _, o := range origins {
		others += " " + o
	}
	return strings.Join([]string{
		"default-src 'none'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		// Pictures and sound: what is made in the page, and addresses that
		// operators enter, such as a sample of a voice.
		"img-src 'self' data: blob: https:" + others,
		"media-src 'self' data: blob: https:" + others,
		"font-src 'self' data:",
		"connect-src 'self'" + others,
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Content-Security-Policy", h.csp)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Permissions-Policy", "microphone=(self), camera=(), geolocation=(), display-capture=(), payment=(), usb=(), serial=(), bluetooth=(), hid=(), midi=()")

	name := strings.TrimPrefix(path.Clean("/"+chi.URLParam(r, "*")), "/")
	if h.index == nil {
		header.Set("Cache-Control", "no-store")
		header.Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(notBuilt))
		return
	}
	kind, isFile := contentTypes[path.Ext(name)]
	if name != "assets" && !strings.HasPrefix(name, "assets/") && !isFile && path.Ext(name) != ".gz" {
		// A page of the application: the script looks at the address.
		header.Set("Cache-Control", "no-store")
		header.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(h.index)
		return
	}
	// The compressed copies are served in place of their originals only.
	body, err := fs.ReadFile(h.files, name)
	if err != nil || !isFile {
		header.Set("Cache-Control", "no-store")
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	header.Set("Content-Type", kind)
	header.Set("Cache-Control", "no-cache")
	// The build puts a hash of the content into these names.
	if strings.HasPrefix(name, "assets/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if compressed, err := fs.ReadFile(h.files, name+".gz"); err == nil {
		header.Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			header.Set("Content-Encoding", "gzip")
			body = compressed
		}
	}
	_, _ = w.Write(body)
}
