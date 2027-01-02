package route

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"gotest.tools/v3/assert"
)

func TestGatewaySecurityHeaders(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/own":
			w.Header().Set("Content-Security-Policy", "sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
		case "/upgrade":
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"))
		}
	}))
	defer backend.Close()

	state := service.NewState()
	assert.NilError(t, state.SetRuntimePath(t.TempDir()))
	management := service.NewManagementService(state)
	for _, path := range []string{"/own", "/plain", "/upgrade"} {
		assert.NilError(t, management.CreateRoute(&model.Route{Path: path, Target: backend.URL}))
	}
	gateway := httptest.NewServer(NewGatewayRoute(management).GetRoute())
	defer gateway.Close()

	for path, csp := range map[string]string{
		"/ping":    "frame-ancestors 'self'",
		"/missing": "frame-ancestors 'self'",
		"/plain":   "frame-ancestors 'self'",
		"/own":     "sandbox",
	} {
		resp, err := http.Get(gateway.URL + path)
		assert.NilError(t, err)
		resp.Body.Close()

		for header, want := range map[string]string{
			"Content-Security-Policy": csp,
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "SAMEORIGIN",
			"Referrer-Policy":         "no-referrer",
		} {
			assert.DeepEqual(t, []string{want}, resp.Header.Values(header))
		}
	}

	// websockets still get through
	conn, err := net.Dial("tcp", gateway.Listener.Addr().String())
	assert.NilError(t, err)
	defer conn.Close()
	_, err = conn.Write([]byte("GET /upgrade HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"))
	assert.NilError(t, err)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	assert.NilError(t, err)
	assert.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
}

func TestStaticCacheControl(t *testing.T) {
	www := t.TempDir()
	for _, name := range []string{"index.html", "app.0123abcd.js", "css/app.0123abcd.css", "js/custom.js"} {
		file := filepath.Join(www, name)
		assert.NilError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		assert.NilError(t, os.WriteFile(file, []byte("x"), 0o600))
	}

	state := service.NewState()
	assert.NilError(t, state.SetWWWPath(www))
	static := NewStaticRoute(state).GetRoute()

	const immutable = "public, max-age=31536000, immutable"

	for _, c := range []struct {
		path   string
		status int
		cache  string
	}{
		{"/", http.StatusOK, "no-cache"},
		{"/index.html", http.StatusOK, "no-cache"},
		{"/app.0123abcd.js", http.StatusOK, immutable},
		{"/css/app.0123abcd.css", http.StatusOK, immutable},
		{"/js/custom.js", http.StatusOK, ""},
		{"/gone.0123abcd.js", http.StatusNotFound, ""}, // a cached 404 would outlive the update
	} {
		r := httptest.NewRequest(http.MethodGet, c.path, nil)
		// files report the process start as their mtime, so this would 304 after a UI update
		r.Header.Set("If-Modified-Since", "Fri, 01 Jan 2100 00:00:00 GMT")
		if c.cache != "no-cache" {
			r.Header.Del("If-Modified-Since")
		}
		w := httptest.NewRecorder()
		static.ServeHTTP(w, r)
		assert.Equal(t, c.status, w.Code, c.path)
		assert.Equal(t, c.cache, w.Header().Get("Cache-Control"), c.path)
	}
}
