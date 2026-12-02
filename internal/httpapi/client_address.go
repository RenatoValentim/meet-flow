package httpapi

import (
	"net"
	"net/http"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

const forwardedForHeader = "X-Forwarded-For"

// WithTrustedProxy takes the client address from the last X-Forwarded-For entry, but only for requests
// that arrive from proxy, the address of the configured reverse proxy (DOS-4). Every other request is
// identified by its own network address.
func WithTrustedProxy(proxy string) Option {
	return func(a *api, _ *http.ServeMux) {
		a.trustedProxy = proxy
	}
}

func hostOf(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	return host
}

func (a *api) clientAddress(r *http.Request) string {
	host := hostOf(r.RemoteAddr)
	forwarded := r.Header.Get(forwardedForHeader)
	if a.trustedProxy == "" || host != a.trustedProxy || forwarded == "" {
		return host
	}
	hops := strings.Split(forwarded, ",")
	return strings.TrimSpace(hops[len(hops)-1])
}

func clientOf(r *http.Request) string {
	return ratelimit.ClientOf(r.Context())
}
