package console

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

const index = `<!doctype html><html><head><meta name="aiiot-backend" content="http"><base href="/admin/" /></head><body></body></html>`

func built() fs.FS {
	return fstest.MapFS{
		"index.html":            {Data: []byte(index)},
		"assets/app-1a2b.js":    {Data: []byte("console.log(1)")},
		"assets/app-1a2b.js.gz": {Data: []byte("gzipped")},
		"assets/app-1a2b.css":   {Data: []byte("body{}")},
	}
}

func serve(t *testing.T, o Options, claim bool) func(method, path string, header ...string) (*http.Response, string) {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {})
	r.Route("/api", func(r chi.Router) { r.Get("/thing", func(http.ResponseWriter, *http.Request) {}) })
	Mount(r, o)
	if claim { // a role that starts later takes the root
		r.Get("/", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "mine") })
	}
	return func(method, path string, header ...string) (*http.Response, string) {
		req := httptest.NewRequest(method, path, nil)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		res := w.Result()
		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res, string(b)
	}
}

func TestPagesAndAssets(t *testing.T) {
	get := serve(t, Options{Path: "/admin/", Files: built()}, false)
	for _, path := range []string{"/admin/", "/admin/devices", "/admin/devices/a.b", "/admin/index.html"} {
		res, body := get("GET", path)
		require.Equal(t, 200, res.StatusCode, path)
		require.Equal(t, index, body, path)
		require.Equal(t, "no-store", res.Header.Get("Cache-Control"), path)
		require.Equal(t, "text/html; charset=utf-8", res.Header.Get("Content-Type"))
	}
	res, body := get("GET", "/admin/assets/app-1a2b.js")
	require.Equal(t, 200, res.StatusCode)
	require.Equal(t, "console.log(1)", body)
	require.Contains(t, res.Header.Get("Cache-Control"), "immutable")
	require.Contains(t, res.Header.Get("Content-Type"), "javascript")
	require.Empty(t, res.Header.Get("Content-Encoding"))

	res, body = get("GET", "/admin/assets/app-1a2b.js", "Accept-Encoding", "br, gzip")
	require.Equal(t, "gzipped", body)
	require.Equal(t, "gzip", res.Header.Get("Content-Encoding"))
	require.Equal(t, "Accept-Encoding", res.Header.Get("Vary"))
	require.Contains(t, res.Header.Get("Content-Type"), "javascript")
	res, _ = get("GET", "/admin/assets/app-1a2b.css", "Accept-Encoding", "gzip")
	require.Empty(t, res.Header.Get("Content-Encoding"), "nothing prepared")

	for _, path := range []string{"/admin/assets/gone.js", "/admin/assets/", "/admin/assets", "/admin/old.css",
		"/admin/assets/app-1a2b.js.gz", "/admin/assets/../../secret.js"} {
		res, body := get("GET", path)
		require.Equal(t, 404, res.StatusCode, path)
		require.NotContains(t, body, "<html", path)
		require.NotContains(t, res.Header.Get("Cache-Control"), "immutable", path)
	}

	res, _ = get("GET", "/admin")
	require.Equal(t, 308, res.StatusCode)
	require.Equal(t, "/admin/", res.Header.Get("Location"))
	res, _ = get("POST", "/admin/devices")
	require.Equal(t, 405, res.StatusCode)
}

func TestSecurityHeaders(t *testing.T) {
	get := serve(t, Options{Path: "/admin/", Files: built(), Origins: []string{"https://files.example.com"}}, false)
	for _, path := range []string{"/admin/", "/admin/assets/app-1a2b.js", "/admin/assets/gone.js"} {
		res, _ := get("GET", path)
		csp := res.Header.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'none'", "script-src 'self';", "frame-ancestors 'none'", "base-uri 'self'",
			"https://files.example.com"} {
			require.Contains(t, csp, want, path)
		}
		require.NotContains(t, csp, "unsafe-eval")
		require.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))
		require.Equal(t, "DENY", res.Header.Get("X-Frame-Options"))
		require.Equal(t, "no-referrer", res.Header.Get("Referrer-Policy"))
		require.Contains(t, res.Header.Get("Permissions-Policy"), "microphone=(self)")
		require.Contains(t, res.Header.Get("Permissions-Policy"), "camera=()")
	}
}

func TestRootLeadsToTheConsoleUnlessClaimed(t *testing.T) {
	get := serve(t, Options{Path: "/console/", Files: built()}, false)
	res, _ := get("GET", "/")
	require.Equal(t, 302, res.StatusCode)
	require.Equal(t, "/console/", res.Header.Get("Location"))
	res, _ = get("GET", "/nothing")
	require.Equal(t, 404, res.StatusCode)
	res, _ = get("GET", "/api/nothing")
	require.Equal(t, 404, res.StatusCode)
	// The page says where it is served.
	_, body := get("GET", "/console/devices")
	require.Contains(t, body, `<base href="/console/" />`)

	get = serve(t, Options{Path: "/admin/", Files: built()}, true)
	_, body = get("GET", "/")
	require.Equal(t, "mine", body)
}

func TestABuildWithoutTheConsoleSaysSo(t *testing.T) {
	for name, files := range map[string]fs.FS{
		"nothing built": fstest.MapFS{".gitignore": {}},
		// Such as a plain `pnpm build`: it would show made-up data.
		"the demo's fake backend": fstest.MapFS{"index.html": {Data: []byte("<html><base href=\"/admin/\" /></html>")}},
	} {
		get := serve(t, Options{Path: "/admin/", Files: files}, false)
		for _, path := range []string{"/admin/", "/admin/devices"} {
			res, body := get("GET", path)
			require.Equal(t, 404, res.StatusCode, name)
			require.Contains(t, body, "without the web console", name)
			require.Contains(t, body, "make build", name)
			require.True(t, strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain"), name)
		}
	}
}
