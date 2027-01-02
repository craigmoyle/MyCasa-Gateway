package route

import (
	"net"
	"net/http"
	"strings"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-Gateway/service"
	"go.uber.org/zap"
)

type GatewayRoute struct {
	management *service.Management
}

func NewGatewayRoute(management *service.Management) *GatewayRoute {
	return &GatewayRoute{
		management: management,
	}
}

// rewriteRequestSourceIP makes sure the services behind the gateway see who is really calling. They skip the token
// check for loopback, and an address they cannot parse makes them use their direct peer, which is the gateway's own
// loopback. So every address passed on must parse, and X-Forwarded-For is only believed from a proxy on this box.
// The reverse proxy appends RemoteAddr after this returns.
func rewriteRequestSourceIP(r *http.Request) {
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")

	r.Header.Del("X-Forwarded-For")
	r.Header.Del("X-Real-IP")

	host, port, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return
	}
	host = withoutZone(host)
	r.RemoteAddr = net.JoinHostPort(host, port)

	last := strings.TrimSpace(forwarded[len(forwarded)-1])
	if peer := net.ParseIP(host); last == "" || peer == nil || !peer.IsLoopback() {
		return
	}

	// a reverse proxy on this box: pass on the caller it saw
	if last = withoutZone(last); net.ParseIP(last) == nil {
		last = "0.0.0.0" // unknown, and in particular not loopback: a token is needed
	}
	r.Header.Set("X-Forwarded-For", last)
}

// withoutZone turns "fe80::1%eth0" into "fe80::1".
func withoutZone(host string) string {
	address, _, _ := strings.Cut(host, "%")
	return address
}

func (g *GatewayRoute) GetRoute() *http.ServeMux {
	gatewayMux := http.NewServeMux()
	gatewayMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w = securityHeaderWriter{w}

		if r.URL.Path == "/ping" {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write([]byte("pong from gateway service")); err != nil {
				logger.Error("Failed to `pong` in resposne to `ping`", zap.Any("error", err))
			}
			return
		}

		proxy := g.management.GetProxy(r.URL.Path)

		if proxy == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		// to fix https://github.com/IceWhaleTech/CasaOS/security/advisories/GHSA-32h8-rgcj-2g3c#event-102885
		// API V1 and V2 both read ip from request header. So the fix is effective for v1 and v2.
		rewriteRequestSourceIP(r)

		proxy.ServeHTTP(w, r)
	})

	return gatewayMux
}
