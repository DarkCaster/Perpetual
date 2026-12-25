package llm

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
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

func TestNewSOCKS5TransportFromEnv(t *testing.T) {
	const addr = "proxy.example:1080"
	const secret = "socks5-test-secret"

	tests := []struct {
		name    string
		prefix  string
		addr    string
		auth    string
		wantErr string
	}{
		{name: "fully disabled", prefix: "OPENAI"},
		{name: "addr disabled auth present", prefix: "OPENAI98237", auth: "proxy-user:" + secret},
		{name: "unnumbered profile without auth", prefix: "OPENAI", addr: addr},
		{name: "numbered profile with auth", prefix: "GENERIC98237", addr: addr, auth: "proxy-user:" + secret},
		{name: "invalid port", prefix: "GENERIC", addr: "proxy.example:65536", wantErr: "invalid SOCKS5 proxy port"},
		{name: "invalid credentials", prefix: "GENERIC98237", addr: addr, auth: secret, wantErr: "expected login:password"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addrVar := tt.prefix + "_SOCKS5_ADDR"
			authVar := tt.prefix + "_SOCKS5_AUTH"

			if tt.addr != "" {
				t.Setenv(addrVar, tt.addr)
			}
			if tt.auth != "" {
				t.Setenv(authVar, tt.auth)
			}

			var debug llmDebug
			transport, err := newSOCKS5TransportFromEnv(tt.prefix, &debug)

			switch {
			case tt.wantErr != "":
				assert.True(t, strings.Contains(err.Error(), tt.wantErr))
				assert.True(t, strings.Contains(err.Error(), addrVar))
				assert.True(t, strings.Contains(err.Error(), authVar))
				assert.False(t, strings.Contains(err.Error(), secret))
				assert.True(t, transport == nil)
				assert.True(t, len(debug.Format()) == 0)
			case tt.addr == "":
				assert.NoErr(t, err)
				assert.True(t, transport == nil)
				assert.True(t, len(debug.Format()) == 0)
			default:
				assert.NoErr(t, err)
				proxyTransport, ok := transport.(*http.Transport)
				assert.True(t, ok)
				assert.True(t, proxyTransport != nil)
				t.Cleanup(proxyTransport.CloseIdleConnections)
				assert.Equal(t, "[proxy:socks5]", debug.Format())
			}
		})
	}
}

func TestLLMConnectorsUseProfileSOCKS5Proxy(t *testing.T) {
	const proxyAuth = "proxy-user:p:a/ss%word"

	tests := []struct {
		name      string
		operation string
		auth      string
		stream    bool
		failure   llmSOCKS5TestFailure
		wantErr   string
	}{
		{name: "chat without auth", operation: "ANNOTATE"},
		{name: "streaming chat with auth", operation: "ANNOTATE", auth: proxyAuth, stream: true},
		{name: "embeddings without auth", operation: "EMBED"},
		{name: "embeddings with auth", operation: "EMBED", auth: proxyAuth},
		{
			name:      "rejected proxy does not fall back",
			operation: "ANNOTATE",
			auth:      proxyAuth,
			failure:   llmSOCKS5TestRejectMethods,
			wantErr:   "no acceptable authentication methods",
		},
		{
			name:      "streaming chat with rejected authentication methods",
			operation: "ANNOTATE",
			auth:      proxyAuth,
			stream:    true,
			failure:   llmSOCKS5TestRejectMethods,
			wantErr:   "no acceptable authentication methods",
		},
		{
			name:      "embeddings with rejected authentication methods",
			operation: "EMBED",
			auth:      proxyAuth,
			failure:   llmSOCKS5TestRejectMethods,
			wantErr:   "no acceptable authentication methods",
		},
		{
			name:      "chat with rejected credentials",
			operation: "ANNOTATE",
			auth:      proxyAuth,
			failure:   llmSOCKS5TestRejectCredentials,
			wantErr:   "username/password authentication failed",
		},
		{
			name:      "streaming chat with rejected credentials",
			operation: "ANNOTATE",
			auth:      proxyAuth,
			stream:    true,
			failure:   llmSOCKS5TestRejectCredentials,
			wantErr:   "username/password authentication failed",
		},
		{
			name:      "embeddings with rejected credentials",
			operation: "EMBED",
			auth:      proxyAuth,
			failure:   llmSOCKS5TestRejectCredentials,
			wantErr:   "username/password authentication failed",
		},
	}

	for _, provider := range []string{"OPENAI", "GENERIC", "ANTHROPIC"} {
		isAnthropic := provider == "ANTHROPIC"
		for _, tt := range tests {
			if isAnthropic && tt.operation == "EMBED" {
				continue
			}
			t.Run(provider+"/"+tt.name, func(t *testing.T) {
				// Anthropic always streams responses through the connector.
				stream := tt.stream || isAnthropic

				// The proxy serves the response itself. Any request to this
				// server indicates that the connector bypassed the proxy.
				var directRequests atomic.Int32
				origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					directRequests.Add(1)
					w.WriteHeader(http.StatusTeapot)
				}))
				t.Cleanup(origin.Close)

				addr, done := startLLMSOCKS5TestProxy(
					t, provider, strings.TrimPrefix(origin.URL, "http://"), tt.auth, tt.operation == "EMBED", stream, tt.failure,
				)

				prefix := provider + "98237"
				t.Setenv("LLM_PROVIDER_OP_"+tt.operation, prefix)
				t.Setenv(prefix+"_AUTH", "origin-test-token")
				t.Setenv(prefix+"_BASE_URL", origin.URL+"/v1")
				t.Setenv(prefix+"_MODEL_OP_"+tt.operation, "test-model")
				switch {
				case isAnthropic:
					t.Setenv(prefix+"_MAX_TOKENS_OP_"+tt.operation, "64")
				case stream:
					t.Setenv(prefix+"_ENABLE_STREAMING_OP_"+tt.operation, "1")
				default:
					t.Setenv(prefix+"_ENABLE_STREAMING_OP_"+tt.operation, "0")
				}
				// Neither an unnumbered profile nor an operation-specific
				// setting should override this profile's proxy configuration.
				t.Setenv(provider+"_SOCKS5_ADDR", "invalid unnumbered address")
				t.Setenv(provider+"_SOCKS5_AUTH", "invalid unnumbered credentials")
				t.Setenv(prefix+"_SOCKS5_ADDR_OP_"+tt.operation, "invalid operation address")
				t.Setenv(prefix+"_SOCKS5_AUTH_OP_"+tt.operation, "invalid operation credentials")
				t.Setenv(prefix+"_SOCKS5_ADDR", addr)
				t.Setenv(prefix+"_SOCKS5_AUTH", tt.auth)

				var rawLog strings.Builder
				connector, err := NewLLMConnector(tt.operation, "system prompt", "ack", nil, func(v ...any) {
					_, _ = fmt.Fprint(&rawLog, v...)
				})
				assert.NoErr(t, err)

				debug := connector.GetDebugString()
				assert.True(t, strings.Contains(debug, "[proxy:socks5]"))
				assert.False(t, strings.Contains(debug, addr))
				assert.False(t, strings.Contains(debug, "proxy-user"))
				assert.False(t, strings.Contains(debug, "p:a/ss%word"))

				var (
					vectors    [][]float32
					content    string
					status     QueryStatus
					requestErr error
				)
				if tt.operation == "EMBED" {
					vectors, status, requestErr = connector.CreateEmbeddings(DocEmbed, "test.txt", "embed this")
				} else {
					prompt := AddPlainTextFragment(NewMessage(UserRequest), "hello")
					content, status, requestErr = connector.Query(false, false, prompt)
				}

				if tt.wantErr != "" {
					if requestErr == nil {
						t.Fatal("expected a SOCKS5 proxy error")
					}
					assert.Equal(t, QueryFailed, status)
					assert.True(t, content == "")
					assert.True(t, len(vectors) == 0)
					assert.True(t, strings.Contains(requestErr.Error(), "socks connect"),
						"SOCKS5 operation details were lost")
					assert.True(t, strings.Contains(requestErr.Error(), tt.wantErr),
						"SOCKS5 failure reason was lost")
					assert.False(t, strings.Contains(requestErr.Error(), "network error: failed to reach API server"))
				} else {
					assert.NoErr(t, requestErr)
					assert.Equal(t, QueryOk, status)
					if tt.operation == "EMBED" {
						assert.Equal(t, [][]float32{{0.25, 0.5}}, vectors)
					} else {
						assert.Equal(t, "proxied response", content)
						if isAnthropic {
							assert.True(t, strings.Contains(rawLog.String(), "proxied response"), "streaming callback did not log the response")
						}
					}
				}
				if requestErr != nil {
					assert.False(t, strings.Contains(requestErr.Error(), "proxy-user"))
					assert.False(t, strings.Contains(requestErr.Error(), "p:a/ss%word"))
				}

				assert.NoErr(t, <-done, "mock SOCKS5 proxy failed")
				assert.Equal(t, directRequests.Load(), 0)
				assert.False(t, strings.Contains(rawLog.String(), "proxy-user"))
				assert.False(t, strings.Contains(rawLog.String(), "p:a/ss%word"))
			})
		}
	}
}

func TestLLMConnectorsRejectInvalidSOCKS5Config(t *testing.T) {
	const operation = "ANNOTATE"
	const secret = "socks5-test-secret"

	for _, provider := range []string{"OPENAI", "GENERIC", "ANTHROPIC"} {
		t.Run(provider, func(t *testing.T) {
			prefix := provider + "98238"
			t.Setenv("LLM_PROVIDER_OP_"+operation, prefix)
			t.Setenv(prefix+"_AUTH", "origin-test-token")
			t.Setenv(prefix+"_MODEL_OP_"+operation, "test-model")
			t.Setenv(prefix+"_BASE_URL", "https://example.invalid/v1")
			if provider == "ANTHROPIC" {
				t.Setenv(prefix+"_MAX_TOKENS_OP_"+operation, "64")
			}
			t.Setenv(prefix+"_SOCKS5_ADDR", "")
			t.Setenv(prefix+"_SOCKS5_AUTH", "proxy-user:"+secret)

			_, err := NewLLMConnector(operation, "system prompt", "ack", nil, nil)
			assert.True(t, strings.Contains(err.Error(), prefix+"_SOCKS5_ADDR"))
			assert.True(t, strings.Contains(err.Error(), "address is required"))
			assert.False(t, strings.Contains(err.Error(), secret))
		})
	}
}

type llmSOCKS5TestFailure int

const (
	llmSOCKS5TestNoFailure llmSOCKS5TestFailure = iota
	llmSOCKS5TestRejectMethods
	llmSOCKS5TestRejectCredentials
)

func startLLMSOCKS5TestProxy(t *testing.T, provider, target, auth string, embedding, stream bool, failure llmSOCKS5TestFailure) (string, <-chan error) {
	t.Helper()

	if failure == llmSOCKS5TestRejectCredentials && auth == "" {
		t.Fatal("rejecting SOCKS5 credentials requires username/password authentication")
	}

	const timeout = 5 * time.Second
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	assert.NoErr(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	assert.NoErr(t, listener.SetDeadline(time.Now().Add(timeout)))

	done := make(chan error, 1)
	go func() {
		conn, err := listener.AcceptTCP()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()

		if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
			done <- err
			return
		}
		done <- serveLLMSOCKS5TestRequest(conn, provider, target, auth, embedding, stream, failure)
	}()

	return listener.Addr().String(), done
}

func serveLLMSOCKS5TestRequest(conn net.Conn, provider, target, auth string, embedding, stream bool, failure llmSOCKS5TestFailure) error {
	reader := bufio.NewReader(conn)
	var greeting [2]byte
	if _, err := io.ReadFull(reader, greeting[:]); err != nil {
		return fmt.Errorf("read SOCKS5 greeting: %w", err)
	}
	if greeting[0] != 5 {
		return fmt.Errorf("unexpected SOCKS version: %d", greeting[0])
	}
	methods := make([]byte, greeting[1])
	if _, err := io.ReadFull(reader, methods); err != nil {
		return fmt.Errorf("read SOCKS5 authentication methods: %w", err)
	}

	var method byte
	if auth != "" {
		method = 2
	}
	if !slices.Contains(methods, method) {
		return fmt.Errorf("client did not offer SOCKS5 authentication method %d", method)
	}
	if failure == llmSOCKS5TestRejectMethods {
		_, err := conn.Write([]byte{5, 0xff}) // No acceptable authentication method.
		return err
	}
	if _, err := conn.Write([]byte{5, method}); err != nil {
		return err
	}

	if method == 2 {
		login, password, _ := strings.Cut(auth, ":")
		want := append([]byte{1, byte(len(login))}, login...)
		want = append(want, byte(len(password)))
		want = append(want, password...)
		got := make([]byte, len(want))
		if _, err := io.ReadFull(reader, got); err != nil {
			return fmt.Errorf("read SOCKS5 credentials: %w", err)
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("incorrect SOCKS5 credentials")
		}
		if failure == llmSOCKS5TestRejectCredentials {
			// Reject after reading the complete authentication request so the
			// client receives an authentication failure rather than an EOF.
			_, err := conn.Write([]byte{1, 1})
			return err
		}
		if _, err := conn.Write([]byte{1, 0}); err != nil {
			return err
		}
	}

	var header [4]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return fmt.Errorf("read SOCKS5 CONNECT header: %w", err)
	}
	if header != [4]byte{5, 1, 0, 1} {
		return fmt.Errorf("expected SOCKS5 CONNECT with an IPv4 address, got %v", header)
	}
	var destination [6]byte // IPv4 address followed by the port.
	if _, err := io.ReadFull(reader, destination[:]); err != nil {
		return fmt.Errorf("read SOCKS5 CONNECT destination: %w", err)
	}
	if got := fmt.Sprintf("%s:%d", net.IP(destination[:4]), binary.BigEndian.Uint16(destination[4:])); got != target {
		return fmt.Errorf("SOCKS5 CONNECT destination = %s, want %s", got, target)
	}
	if _, err := conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); err != nil {
		return err
	}

	req, err := http.ReadRequest(reader)
	if err != nil {
		return fmt.Errorf("read tunneled HTTP request: %w", err)
	}
	defer req.Body.Close()

	isAnthropic := provider == "ANTHROPIC"
	path := "/v1/chat/completions"
	switch {
	case isAnthropic:
		path = "/v1/messages"
	case embedding:
		path = "/v1/embeddings"
	}
	if req.Method != http.MethodPost || req.Host != target || req.URL.Path != path {
		return fmt.Errorf("unexpected tunneled HTTP request method, host, or path")
	}
	if len(req.Header.Values("Proxy-Authorization")) != 0 {
		return fmt.Errorf("proxy authorization leaked into HTTP headers")
	}
	if isAnthropic {
		if req.Header.Get("X-API-Key") != "origin-test-token" || len(req.Header.Values("Authorization")) != 0 {
			return fmt.Errorf("unexpected authorization headers in tunneled Anthropic request")
		}
	} else if req.Header.Get("Authorization") != "Bearer origin-test-token" {
		return fmt.Errorf("origin authorization changed")
	}

	var payload struct {
		Model  string   `json:"model"`
		Stream bool     `json:"stream"`
		Input  []string `json:"input"`
	}
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		return fmt.Errorf("decode tunneled request: %w", err)
	}
	if payload.Model != "test-model" || payload.Stream != stream {
		return fmt.Errorf("unexpected model or streaming setting in tunneled request")
	}
	if embedding && !slices.Equal(payload.Input, []string{"embed this"}) {
		return fmt.Errorf("unexpected input in tunneled embedding request")
	}

	contentType := "application/json"
	var body string
	switch {
	case isAnthropic:
		contentType = "text/event-stream"
		body = `event: message_start
data: {"type":"message_start","message":{"id":"msg-test","type":"message","role":"assistant","model":"test-model","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":3,"output_tokens":0}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"proxied response"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":2}}

event: message_stop
data: {"type":"message_stop"}

`
	case embedding:
		body = `{"object":"list","model":"test-model","data":[{"object":"embedding","index":0,"embedding":[0.25,0.5]}],"usage":{"prompt_tokens":2,"total_tokens":2}}`
	case stream:
		contentType = "text/event-stream"
		body = "data: " + `{"id":"chat-test","object":"chat.completion.chunk","model":"test-model","choices":[{"index":0,"delta":{"role":"assistant","content":"proxied response"},"finish_reason":null}]}` + "\n\n" +
			"data: " + `{"id":"chat-test","object":"chat.completion.chunk","model":"test-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
			"data: [DONE]\n\n"
	default:
		body = `{"id":"chat-test","object":"chat.completion","model":"test-model","choices":[{"index":0,"message":{"role":"assistant","content":"proxied response"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`
	}

	_, err = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", contentType, len(body), body)
	return err
}
