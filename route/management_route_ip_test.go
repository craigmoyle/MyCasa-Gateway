package route

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"github.com/labstack/echo/v4"
	"gotest.tools/v3/assert"
)

// Regression: Echo >= 4.16 RealIP() ignores X-Forwarded-For unless e.IPExtractor is set, which would
// make every request proxied by the Gateway (peer 127.0.0.1) look like loopback and skip JWT.
func TestLoopbackJWTSkipperHonoursForwardedFor(t *testing.T) {
	body, err := json.Marshal(&model.Route{Path: "test", Target: "http://localhost:8080"})
	assert.NilError(t, err)

	tests := []struct {
		name       string
		remoteAddr string
		xff        string
		want       int
	}{
		{"loopback peer, no XFF (local service)", "127.0.0.1:1234", "", http.StatusCreated},
		{"loopback peer, XFF loopback (local service via gateway)", "127.0.0.1:1234", "127.0.0.1", http.StatusCreated},
		{"ipv6 loopback peer, XFF ::1", "[::1]:1234", "::1", http.StatusCreated},
		{"loopback peer, XFF LAN (proxied LAN request)", "127.0.0.1:1234", "192.168.1.50", http.StatusUnauthorized},
		{"loopback peer, XFF spoofed loopback then LAN", "127.0.0.1:1234", "127.0.0.1, 192.168.1.50", http.StatusUnauthorized},
		{"loopback peer, XFF LAN then loopback", "127.0.0.1:1234", "192.168.1.50, 127.0.0.1", http.StatusUnauthorized},
		{"loopback peer, XFF garbage", "127.0.0.1:1234", "not-an-ip", http.StatusCreated}, // falls back to the direct peer, as before the bump
		{"LAN peer, XFF loopback (bypass attempt)", "192.168.1.50:1234", "127.0.0.1", http.StatusUnauthorized},
		{"LAN peer, XFF ::1 (bypass attempt)", "192.168.1.50:1234", "::1", http.StatusUnauthorized},
		{"LAN peer, no XFF", "192.168.1.50:1234", "", http.StatusUnauthorized},
	}

	for _, method := range []struct{ method, path string }{
		{http.MethodPost, "/v1/gateway/routes"},
		{http.MethodPut, "/v1/gateway/port"},
	} {
		for _, tc := range tests {
			t.Run(method.method+" "+tc.name, func(t *testing.T) {
				defer setup(t)(t)

				b := body
				want := tc.want
				if method.method == http.MethodPut {
					b, _ = json.Marshal(&model.ChangePortRequest{Port: "123"})
					if want == http.StatusCreated {
						want = http.StatusOK
					}
				}

				req, _ := http.NewRequest(method.method, method.path, bytes.NewReader(b))
				req.RemoteAddr = tc.remoteAddr
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				if tc.xff != "" {
					req.Header.Set(echo.HeaderXForwardedFor, tc.xff)
				}

				w := httptest.NewRecorder()
				_router.ServeHTTP(w, req)
				assert.Equal(t, want, w.Code)
			})
		}
	}
}

// End to end: client -> Gateway reverse proxy -> management API, the way requests really arrive.
func TestGatewayProxyDoesNotTreatLANClientAsLoopback(t *testing.T) {
	defer setup(t)(t)

	mgmtServer := httptest.NewServer(_router)
	defer mgmtServer.Close()

	management := service.NewManagementService(_state)
	assert.NilError(t, management.CreateRoute(&model.Route{Path: "/v1/gateway", Target: mgmtServer.URL}))
	gateway := NewGatewayRoute(management).GetRoute()

	body, _ := json.Marshal(&model.ChangePortRequest{Port: "123"})

	for _, tc := range []struct {
		name, remoteAddr, xff string
		want                  int
	}{
		{"LAN client", "192.168.1.50:5555", "", http.StatusUnauthorized},
		{"LAN client spoofing loopback XFF", "192.168.1.50:5555", "127.0.0.1", http.StatusUnauthorized},
		{"LAN client spoofing ::1 XFF", "192.168.1.50:5555", "::1, ::1", http.StatusUnauthorized},
		{"LAN client behind local reverse proxy", "127.0.0.1:5555", "192.168.1.50", http.StatusUnauthorized},
		{"LAN client behind local reverse proxy spoofing XFF", "127.0.0.1:5555", "127.0.0.1, 192.168.1.50", http.StatusUnauthorized},
		{"local client", "127.0.0.1:5555", "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/v1/gateway/port", bytes.NewReader(body))
			req.RemoteAddr = tc.remoteAddr
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			if tc.xff != "" {
				req.Header.Set(echo.HeaderXForwardedFor, tc.xff)
			}

			w := httptest.NewRecorder()
			gateway.ServeHTTP(w, req)
			assert.Equal(t, tc.want, w.Code)
		})
	}
}
