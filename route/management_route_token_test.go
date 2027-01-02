package route

import (
	"bytes"
	"crypto/ecdsa"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"gotest.tools/v3/assert"
)

// A refresh token is signed with the same key as an access token but lives far longer; only the latter opens the API.
func TestManagementAPIRejectsRefreshToken(t *testing.T) {
	defer setup(t)(t)

	privateKey, publicKey, err := jwt.GenerateKeyPair()
	assert.NilError(t, err)
	jwks, err := jwt.GenerateJwksJSON(publicKey)
	assert.NilError(t, err)
	userService := httptest.NewServer(jwt.JWKSHandler(jwks))
	defer userService.Close()
	assert.NilError(t, os.WriteFile(filepath.Join(_state.GetRuntimePath(), external.UserServiceAddressFilename), []byte(userService.URL), 0o600))

	for _, token := range []struct {
		name string
		get  func(string, *ecdsa.PrivateKey, int) (string, error)
		ok   bool
	}{
		{"access", jwt.GetAccessToken, true},
		{"refresh", jwt.GetRefreshToken, false},
	} {
		signed, err := token.get("user", privateKey, 1)
		assert.NilError(t, err)

		for _, c := range []struct{ method, path, body string }{
			{http.MethodPost, "/v1/gateway/routes", `{"path":"test","target":"http://localhost:8080"}`},
			{http.MethodPut, "/v1/gateway/port", `{"port":"123"}`},
		} {
			req := httptest.NewRequest(c.method, c.path, bytes.NewBufferString(c.body))
			req.RemoteAddr = "192.168.1.50:5555"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", signed)
			w := httptest.NewRecorder()
			_router.ServeHTTP(w, req)
			assert.Equal(t, token.ok, w.Code < 300, "%s token, %s %s: %d", token.name, c.method, c.path, w.Code)
			if !token.ok {
				assert.Equal(t, http.StatusUnauthorized, w.Code)
			}
		}
	}
}
