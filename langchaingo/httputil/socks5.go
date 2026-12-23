package httputil

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SOCKS5Config describes a SOCKS5 proxy and its optional credentials.
type SOCKS5Config struct {
	// Addr is the proxy's host and port. IPv6 addresses must be bracketed.
	Addr string
	// Auth is an optional login:password pair. The password may contain colons.
	Auth string
}

// NewSOCKS5Transport clones http.DefaultTransport and configures the clone
// to send requests through the specified SOCKS5 proxy. The proxy resolves
// destination hostnames. If the proxy fails, requests do not fall back to a
// direct connection.
//
// Addr is required. When no proxy is configured, callers should keep using
// their existing transport instead.
func NewSOCKS5Transport(config SOCKS5Config) (*http.Transport, error) {
	if config.Addr == "" {
		return nil, errors.New("SOCKS5 proxy address is required")
	}

	host, port, err := net.SplitHostPort(config.Addr)
	if err != nil || !validSOCKS5Host(host, strings.HasPrefix(config.Addr, "[")) {
		return nil, errors.New("invalid SOCKS5 proxy address: expected host:port")
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return nil, errors.New("invalid SOCKS5 proxy port: expected a number from 1 to 65535")
	}

	proxyURL := &url.URL{Scheme: "socks5", Host: config.Addr}
	if config.Auth != "" {
		login, password, ok := strings.Cut(config.Auth, ":")
		if !ok || login == "" || password == "" {
			return nil, errors.New("invalid SOCKS5 proxy credentials: expected login:password")
		}
		if len(login) > 255 || len(password) > 255 {
			return nil, errors.New("invalid SOCKS5 proxy credentials: login and password must each be at most 255 bytes")
		}
		proxyURL.User = url.UserPassword(login, password)
	}

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok || base == nil {
		return nil, errors.New("cannot configure SOCKS5 proxy: http.DefaultTransport is not an *http.Transport")
	}
	transport := base.Clone()
	transport.Proxy = http.ProxyURL(proxyURL)
	return transport, nil
}

func validSOCKS5Host(host string, bracketed bool) bool {
	if bracketed {
		return strings.Contains(host, ":") && net.ParseIP(host) != nil
	}
	if net.ParseIP(host) != nil {
		return true
	}

	// Allow single-label hostnames and fully qualified DNS names with a final dot.
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			switch {
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-':
			default:
				return false
			}
		}
	}
	return true
}
