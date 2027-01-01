package route

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
)

// The services behind the gateway trust loopback without a token, and fall back to their direct peer (the gateway,
// so loopback) when any forwarded address does not parse. What reaches them has to be right.
func TestForwardedAddressSeenByServices(t *testing.T) {
	var seen string
	backend := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("X-Forwarded-For")
	}))
	defer backend.Close()
	target, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)

	for _, c := range []struct {
		name, peer string
		forwarded  []string
		want       string
	}{
		{"network client", "192.168.1.5:5000", nil, "192.168.1.5"},
		{"network client claiming to be local", "192.168.1.5:5000", []string{"::1"}, "192.168.1.5"},
		{"link-local client: the zone is dropped", "[fe80::1%eth0]:5000", nil, "fe80::1"},
		{"local proxy over IPv4", "127.0.0.1:5000", []string{"192.168.1.5"}, "192.168.1.5, 127.0.0.1"},
		{"local proxy over IPv6", "[::1]:5000", []string{"192.168.1.5"}, "192.168.1.5, ::1"},
		{"local proxy adding a second header", "127.0.0.1:5000", []string{"::1", "192.168.1.5"}, "192.168.1.5, 127.0.0.1"},
		{"local proxy passing a zone", "127.0.0.1:5000", []string{"fe80::2%eth0"}, "fe80::2, 127.0.0.1"},
		{"local proxy passing junk is not treated as local", "127.0.0.1:5000", []string{"unknown"}, "0.0.0.0, 127.0.0.1"},
		{"local caller", "127.0.0.1:5000", nil, "127.0.0.1"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.peer
		for _, v := range c.forwarded {
			r.Header.Add("X-Forwarded-For", v)
		}
		seen = ""
		rewriteRequestSourceIP(r)
		proxy.ServeHTTP(httptest.NewRecorder(), r)
		if seen != c.want {
			t.Errorf("%s: services saw %q, want %q", c.name, seen, c.want)
		}
	}
}
