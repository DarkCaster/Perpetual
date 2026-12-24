package httputil

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DarkCaster/Perpetual/assert"
)

func TestNewSOCKS5Transport(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/", nil)
	assert.NoErr(t, err)

	base, ok := http.DefaultTransport.(*http.Transport)
	assert.True(t, ok)
	assert.True(t, base != nil)

	baseProxy, err := base.Proxy(req)
	assert.NoErr(t, err)

	tests := []struct {
		name     string
		addr     string
		login    string
		password string
	}{
		{name: "domain", addr: "proxy.example:1080"},
		{name: "fully qualified domain", addr: "proxy.example.:65535"},
		{name: "single-label hostname", addr: "proxy:1"},
		{name: "IPv4", addr: "127.0.0.1:1080"},
		{name: "IPv6", addr: "[::1]:1080"},
		{
			name:     "credentials with special characters",
			addr:     "proxy.example:1080",
			login:    "user@example",
			password: "p:a/ss%word",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := SOCKS5Config{Addr: tt.addr}
			if tt.login != "" {
				config.Auth = tt.login + ":" + tt.password
			}

			transport, err := NewSOCKS5Transport(config)
			assert.NoErr(t, err)
			//assert.<missing>(t, base, transport) // need compare pointers are the same
			t.Cleanup(transport.CloseIdleConnections)

			proxy, err := transport.Proxy(req)
			assert.NoErr(t, err)
			assert.True(t, proxy != nil)
			assert.Equal(t, "socks5", proxy.Scheme)
			assert.Equal(t, tt.addr, proxy.Host)

			if tt.login == "" {
				assert.True(t, proxy.User == nil)
			} else {
				assert.True(t, proxy.User != nil)
				assert.Equal(t, tt.login, proxy.User.Username())
				password, ok := proxy.User.Password()
				assert.True(t, ok)
				assert.Equal(t, tt.password, password)
			}

			currentBaseProxy, err := base.Proxy(req)
			assert.NoErr(t, err)
			assert.Equal(t, baseProxy, currentBaseProxy, "default proxy configuration changed")
		})
	}
}

func TestNewSOCKS5TransportRejectsInvalidConfig(t *testing.T) {
	const addr = "proxy.example:1080"
	const secret = "test-secret-not-for-errors"

	tests := []struct {
		name    string
		config  SOCKS5Config
		wantErr string
	}{
		{"missing address", SOCKS5Config{}, "address is required"},
		{"credentials without address", SOCKS5Config{Auth: "user:" + secret}, "address is required"},
		{"missing host", SOCKS5Config{Addr: ":1080"}, "invalid SOCKS5 proxy address"},
		{"invalid hostname", SOCKS5Config{Addr: "-proxy.example:1080"}, "invalid SOCKS5 proxy address"},
		{"missing port", SOCKS5Config{Addr: "proxy.example"}, "invalid SOCKS5 proxy address"},
		{"unbracketed IPv6", SOCKS5Config{Addr: "::1:1080"}, "invalid SOCKS5 proxy address"},
		{"bracketed domain", SOCKS5Config{Addr: "[proxy.example]:1080"}, "invalid SOCKS5 proxy address"},
		{"URL instead of address", SOCKS5Config{Addr: "socks5://user:" + secret + "@" + addr}, "invalid SOCKS5 proxy address"},
		{"empty port", SOCKS5Config{Addr: "proxy.example:"}, "invalid SOCKS5 proxy port"},
		{"nonnumeric port", SOCKS5Config{Addr: "proxy.example:socks"}, "invalid SOCKS5 proxy port"},
		{"zero port", SOCKS5Config{Addr: "proxy.example:0"}, "invalid SOCKS5 proxy port"},
		{"port out of range", SOCKS5Config{Addr: "proxy.example:65536"}, "invalid SOCKS5 proxy port"},
		{"missing credential separator", SOCKS5Config{Addr: addr, Auth: secret}, "expected login:password"},
		{"empty login", SOCKS5Config{Addr: addr, Auth: ":" + secret}, "expected login:password"},
		{"empty password", SOCKS5Config{Addr: addr, Auth: secret + ":"}, "expected login:password"},
		{"login too long", SOCKS5Config{Addr: addr, Auth: strings.Repeat("a", 256) + ":" + secret}, "at most 255 bytes"},
		{"password too long", SOCKS5Config{Addr: addr, Auth: "user:" + secret + strings.Repeat("a", 256)}, "at most 255 bytes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport, err := NewSOCKS5Transport(tt.config)
			assert.True(t, transport == nil)
			assert.True(t, err != nil)
			assert.True(t, strings.Contains(err.Error(), tt.wantErr))
			assert.False(t, strings.Contains(err.Error(), secret))
		})
	}
}

func TestSOCKS5TransportRoutesRequests(t *testing.T) {
	for _, tt := range []struct {
		name string
		auth string
	}{
		{name: "without authentication"},
		{name: "with authentication", auth: "proxy-user:p:a/ss%word"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			addr, done := startSOCKS5TestProxy(t, tt.auth, false)
			transport, err := NewSOCKS5Transport(SOCKS5Config{Addr: addr, Auth: tt.auth})
			assert.NoErr(t, err)
			t.Cleanup(transport.CloseIdleConnections)

			client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
			req, err := http.NewRequest(http.MethodGet, "http://llm.example.invalid:8080/v1/models", nil)
			assert.NoErr(t, err)
			req.Header.Set("Authorization", "Bearer origin-token")

			resp, requestErr := client.Do(req)
			if resp != nil {
				defer resp.Body.Close()
			}
			assert.NoErr(t, <-done, "mock proxy failed")
			assert.NoErr(t, requestErr)
			assert.Equal(t, http.StatusOK, resp.StatusCode)

			body, err := io.ReadAll(resp.Body)
			assert.NoErr(t, err)
			assert.Equal(t, "ok", string(body))
		})
	}
}

func TestSOCKS5TransportDoesNotFallBackToDirectConnection(t *testing.T) {
	var directRequests atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		directRequests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(origin.Close)

	addr, done := startSOCKS5TestProxy(t, "", true)
	transport, err := NewSOCKS5Transport(SOCKS5Config{Addr: addr})
	assert.NoErr(t, err)
	t.Cleanup(transport.CloseIdleConnections)

	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, requestErr := client.Get(origin.URL)
	if resp != nil {
		resp.Body.Close()
	}
	assert.NoErr(t, <-done, "mock proxy failed")
	assert.True(t, requestErr != nil)
	assert.True(t, resp == nil)
	assert.Equal(t, directRequests.Load(), 0)
}

// startSOCKS5TestProxy serves one connection. After the handshake, the mock
// responds as the HTTP origin so the test needs neither DNS nor an upstream.
func startSOCKS5TestProxy(t *testing.T, auth string, reject bool) (string, <-chan error) {
	t.Helper()

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	assert.NoErr(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	assert.NoErr(t, listener.SetDeadline(time.Now().Add(5*time.Second)))

	done := make(chan error, 1)
	go func() {
		conn, err := listener.AcceptTCP()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()

		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			done <- err
			return
		}
		done <- serveSOCKS5TestRequest(conn, auth, reject)
	}()

	return listener.Addr().String(), done
}

func serveSOCKS5TestRequest(conn net.Conn, auth string, reject bool) error {
	reader := bufio.NewReader(conn)
	var greeting [2]byte
	if _, err := io.ReadFull(reader, greeting[:]); err != nil {
		return fmt.Errorf("read greeting: %w", err)
	}
	if greeting[0] != 5 {
		return fmt.Errorf("unexpected SOCKS version %d", greeting[0])
	}

	methods := make([]byte, greeting[1])
	if _, err := io.ReadFull(reader, methods); err != nil {
		return fmt.Errorf("read authentication methods: %w", err)
	}
	if reject {
		_, err := conn.Write([]byte{5, 0xff}) // No acceptable authentication method.
		return err
	}

	var method byte
	if auth != "" {
		method = 2 // Username/password authentication.
	}
	if !slices.Contains(methods, method) {
		return fmt.Errorf("client did not offer authentication method %d", method)
	}
	if _, err := conn.Write([]byte{5, method}); err != nil {
		return err
	}

	if method == 2 {
		version, err := reader.ReadByte()
		if err != nil {
			return err
		}
		if version != 1 {
			return fmt.Errorf("unexpected username/password authentication version %d", version)
		}

		login, err := readSOCKS5TestString(reader)
		if err != nil {
			return fmt.Errorf("read proxy login: %w", err)
		}
		password, err := readSOCKS5TestString(reader)
		if err != nil {
			return fmt.Errorf("read proxy password: %w", err)
		}
		wantLogin, wantPassword, _ := strings.Cut(auth, ":")
		if login != wantLogin || password != wantPassword {
			return fmt.Errorf("incorrect proxy credentials")
		}
		if _, err := conn.Write([]byte{1, 0}); err != nil {
			return err
		}
	}

	var connect [4]byte
	if _, err := io.ReadFull(reader, connect[:]); err != nil {
		return fmt.Errorf("read CONNECT header: %w", err)
	}
	if connect != [4]byte{5, 1, 0, 3} {
		return fmt.Errorf("expected SOCKS5 CONNECT with a domain name, got %v", connect)
	}

	host, err := readSOCKS5TestString(reader)
	if err != nil {
		return fmt.Errorf("read destination host: %w", err)
	}
	var port [2]byte
	if _, err := io.ReadFull(reader, port[:]); err != nil {
		return fmt.Errorf("read destination port: %w", err)
	}
	if host != "llm.example.invalid" || binary.BigEndian.Uint16(port[:]) != 8080 {
		return fmt.Errorf("unexpected CONNECT destination %s:%d", host, binary.BigEndian.Uint16(port[:]))
	}

	if _, err := conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); err != nil {
		return err
	}

	req, err := http.ReadRequest(reader)
	if err != nil {
		return fmt.Errorf("read tunneled HTTP request: %w", err)
	}
	defer req.Body.Close()

	if req.Method != http.MethodGet || req.Host != "llm.example.invalid:8080" || req.RequestURI != "/v1/models" {
		return fmt.Errorf("unexpected tunneled HTTP request")
	}
	if req.Header.Get("Authorization") != "Bearer origin-token" || len(req.Header.Values("Proxy-Authorization")) != 0 {
		return fmt.Errorf("origin authorization changed or proxy authorization leaked into the HTTP request")
	}

	_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
	return err
}

func readSOCKS5TestString(reader *bufio.Reader) (string, error) {
	length, err := reader.ReadByte()
	if err != nil {
		return "", err
	}
	data := make([]byte, length)
	_, err = io.ReadFull(reader, data)
	return string(data), err
}
