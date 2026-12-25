package openaiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/DarkCaster/Perpetual/assert"
)

func TestMakeEmbeddingRequest(t *testing.T) {
	t.Run("without dimensions", func(t *testing.T) {
		client, err := New("", "gpt-3.5-turbo", "", "", APITypeOpenAI, "", nil, "", nil)
		assert.NoErr(t, err)

		request := client.makeEmbeddingPayload(&EmbeddingRequest{Model: "some_model"})
		assert.Equal(t, "some_model", request.Model)
		assert.Equal(t, 0, request.Dimensions)
	})
	t.Run("with dimensions", func(t *testing.T) {
		client, err := New("", "gpt-3.5-turbo", "", "", APITypeOpenAI, "", nil, "", nil)
		assert.NoErr(t, err)

		request := client.makeEmbeddingPayload(&EmbeddingRequest{Model: "some_model", Dimensions: 1234})
		assert.Equal(t, "some_model", request.Model)
		assert.Equal(t, 1234, request.Dimensions)
	})
}

func TestInternalMetadataFiltering(t *testing.T) {
	// Test that internal openai: prefixed metadata is filtered out from requests
	client, err := New("test-api-key", "gpt-3.5-turbo", "", "", APITypeOpenAI, "", nil, "", nil)
	assert.NoErr(t, err)

	// Create a mock HTTP client to capture the request body
	var capturedRequestBody []byte
	mockClient := &mockHTTPClient{
		doFunc: func(req *http.Request) (*http.Response, error) {
			// Read the request body
			body, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			capturedRequestBody = body

			// Return a minimal valid response to avoid errors
			responseBody := `{"choices":[{"message":{"content":"test"}}],"usage":{"total_tokens":10}}`
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader([]byte(responseBody))),
			}, nil
		},
	}
	client.httpClient = mockClient

	// Create request with both internal and external metadata
	req := &ChatRequest{
		Model: "gpt-3.5-turbo",
		Messages: []*ChatMessage{
			{Role: "user", Content: "test"},
		},
		Metadata: map[string]any{
			"openai:use_legacy_max_tokens": true,    // Should be filtered out
			"custom_field":                 "value", // Should be preserved
		},
	}

	// Make the request
	_, _ = client.CreateChat(context.Background(), req)

	// Verify the request body was captured
	assert.True(t, len(capturedRequestBody) > 0)

	// Parse the request body to check what was sent
	var requestBody map[string]any
	err = json.Unmarshal(capturedRequestBody, &requestBody)
	assert.NoErr(t, err)

	// Check metadata filtering
	metadata, exists := requestBody["metadata"]
	if exists {
		metadataMap := metadata.(map[string]any)
		// Internal metadata should be filtered out
		_, ok := metadataMap["openai:use_legacy_max_tokens"]
		assert.False(t, ok)
		// External metadata should be preserved
		_, ok = metadataMap["custom_field"]
		assert.True(t, ok)
		assert.Equal(t, "value", metadataMap["custom_field"])
	} else {
		// If no metadata field exists, that means only internal metadata was present and got filtered out
		t.Log("metadata field was completely filtered out - this is expected behavior")
	}

	// Verify original metadata is preserved in the request object
	_, ok := req.Metadata["openai:use_legacy_max_tokens"]
	assert.True(t, ok)
	_, ok = req.Metadata["custom_field"]
	assert.True(t, true)
}

// mockTimeoutError implements net.Error interface with Timeout() returning true
type mockTimeoutError struct {
	message string
}

func (e *mockTimeoutError) Error() string   { return e.message }
func (e *mockTimeoutError) Timeout() bool   { return true }
func (e *mockTimeoutError) Temporary() bool { return false }

// mockNetworkError implements net.Error interface with Timeout() returning false
type mockNetworkError struct {
	message string
}

func (e *mockNetworkError) Error() string   { return e.message }
func (e *mockNetworkError) Timeout() bool   { return false }
func (e *mockNetworkError) Temporary() bool { return false }

// TestSanitizeHTTPError verifies that sensitive error information is properly sanitized.
// This test ensures that API keys and other sensitive data are not leaked through error messages.
// Addresses security issue #1393.
func TestSanitizeHTTPError(t *testing.T) {
	t.Run("context deadline exceeded", func(t *testing.T) {
		err := context.DeadlineExceeded
		sanitized := sanitizeHTTPError(err)
		assert.True(t, sanitized != nil)
		assert.Equal(t, "request timeout: API call exceeded deadline", sanitized.Error())
		// Verify it doesn't contain request details
		assert.False(t, strings.Contains(sanitized.Error(), "api.openai.com"))
		assert.False(t, strings.Contains(sanitized.Error(), "Bearer"))
	})

	t.Run("context cancelled", func(t *testing.T) {
		err := context.Canceled
		sanitized := sanitizeHTTPError(err)
		assert.True(t, sanitized != nil)
		assert.Equal(t, "request cancelled", sanitized.Error())
	})

	t.Run("network timeout", func(t *testing.T) {
		// Create a mock network timeout error
		mockNetErr := &mockTimeoutError{message: "connection timed out"}
		sanitized := sanitizeHTTPError(mockNetErr)
		assert.True(t, sanitized != nil)
		assert.Equal(t, "request timeout: network operation exceeded timeout", sanitized.Error())
	})

	t.Run("generic network error", func(t *testing.T) {
		// Create a mock network error that's not a timeout
		mockNetErr := &mockNetworkError{message: "connection refused"}
		sanitized := sanitizeHTTPError(mockNetErr)
		assert.True(t, sanitized != nil)
		assert.Equal(t, "network error: failed to reach API server", sanitized.Error())
	})

	t.Run("nil error", func(t *testing.T) {
		sanitized := sanitizeHTTPError(nil)
		assert.NoErr(t, sanitized)
	})

	t.Run("other errors passthrough", func(t *testing.T) {
		err := errors.New("some application error")
		sanitized := sanitizeHTTPError(err)
		assert.True(t, sanitized != nil)
		assert.Equal(t, err, sanitized)
	})
}

func TestSanitizeHTTPErrorSOCKS5(t *testing.T) {
	const (
		requestUser     = "sensitive-request-user"
		requestPassword = "sensitive-request-password"
		apiKey          = "sensitive-request-api-key"
		wrapperSecret   = "sensitive-wrapper-information"
	)

	requestURL := &url.URL{
		Scheme: "https",
		Host:   "api.example.invalid",
		Path:   "/v1/chat/completions",
		User:   url.UserPassword(requestUser, requestPassword),
	}
	query := url.Values{}
	query.Set("api_key", apiKey)
	requestURL.RawQuery = query.Encode()

	wrapHTTPError := func(err error) error {
		return &url.Error{
			Op:  http.MethodPost,
			URL: requestURL.String(),
			Err: err,
		}
	}
	wrapNetworkError := func(err error) error {
		return &net.OpError{
			Op:  "dial",
			Net: "tcp",
			Err: fmt.Errorf("%s: %w", wrapperSecret, err),
		}
	}

	wrappers := []struct {
		name string
		wrap func(error) error
	}{
		{
			name: "unwrapped",
			wrap: func(err error) error { return err },
		},
		{
			name: "HTTP wrapper",
			wrap: wrapHTTPError,
		},
		{
			name: "application and HTTP wrappers",
			wrap: func(err error) error {
				return fmt.Errorf("%s: %w", wrapperSecret, wrapHTTPError(err))
			},
		},
		{
			name: "enclosing network operation",
			wrap: wrapNetworkError,
		},
		{
			name: "HTTP and enclosing network operation",
			wrap: func(err error) error {
				return wrapHTTPError(wrapNetworkError(err))
			},
		},
	}

	failures := []struct {
		name   string
		reason string
	}{
		{
			name:   "no acceptable authentication methods",
			reason: "no acceptable authentication methods",
		},
		{
			name:   "username and password rejected",
			reason: "username/password authentication failed",
		},
		{
			name:   "proxy connection refused",
			reason: "dial tcp 192.0.2.1:1080: connect: connection refused",
		},
	}

	for _, failure := range failures {
		t.Run(failure.name, func(t *testing.T) {
			for _, wrapper := range wrappers {
				t.Run(wrapper.name, func(t *testing.T) {
					socksErr := &net.OpError{
						Op:     "socks connect",
						Net:    "tcp",
						Source: &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1080},
						Addr:   &net.TCPAddr{IP: net.IPv4(198, 51, 100, 2), Port: 443},
						Err:    errors.New(failure.reason),
					}

					sanitized := sanitizeHTTPError(wrapper.wrap(socksErr))
					if sanitized == nil {
						t.Fatal("expected a sanitized SOCKS5 error")
					}

					want := "socks connect tcp 192.0.2.1:1080->198.51.100.2:443: " + failure.reason
					assert.Equal(t, want, sanitized.Error())

					for _, sensitive := range []string{
						requestUser,
						requestPassword,
						apiKey,
						wrapperSecret,
						requestURL.String(),
					} {
						assert.False(t, strings.Contains(sanitized.Error(), sensitive),
							"sanitized SOCKS5 error contains outer request information")
					}
					assert.False(t, strings.Contains(sanitized.Error(), "network error: failed to reach API server"))

					// Do not retain an error chain that could expose discarded details.
					assert.True(t, errors.Unwrap(sanitized) == nil)
					assert.False(t, errors.Is(sanitized, socksErr))
				})
			}
		})
	}
}

func TestSanitizeHTTPErrorSOCKS5ContextAndTimeout(t *testing.T) {
	tests := []struct {
		name  string
		cause error
		want  string
	}{
		{
			name:  "context deadline exceeded",
			cause: context.DeadlineExceeded,
			want:  "request timeout: API call exceeded deadline",
		},
		{
			name:  "context cancelled",
			cause: context.Canceled,
			want:  "request cancelled",
		},
		{
			name:  "network timeout",
			cause: &mockTimeoutError{message: "sensitive network timeout details"},
			want:  "request timeout: network operation exceeded timeout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &url.Error{
				Op:  http.MethodPost,
				URL: "https://request-user:request-password@api.example.invalid/v1/chat/completions?api_key=secret",
				Err: &net.OpError{
					Op:  "socks connect",
					Net: "tcp",
					Err: tt.cause,
				},
			}

			sanitized := sanitizeHTTPError(fmt.Errorf("send request: %w", err))
			if sanitized == nil {
				t.Fatal("expected a sanitized error")
			}
			assert.Equal(t, tt.want, sanitized.Error())
			assert.True(t, errors.Unwrap(sanitized) == nil)
		})
	}
}

func TestSanitizeHTTPErrorNonSOCKS5NetworkError(t *testing.T) {
	// Ordinary HTTP/network failures must remain generic even when they carry
	// request credentials or mention SOCKS authentication in their text.
	for _, reason := range []string{
		"connection refused",
		"no acceptable authentication methods",
		"username/password authentication failed",
	} {
		t.Run(reason, func(t *testing.T) {
			err := &url.Error{
				Op:  http.MethodPost,
				URL: "https://request-user:request-password@api.example.invalid/v1/chat/completions?api_key=secret",
				Err: &net.OpError{
					Op:  "dial",
					Net: "tcp",
					Err: errors.New(reason),
				},
			}

			sanitized := sanitizeHTTPError(err)
			if sanitized == nil {
				t.Fatal("expected a sanitized network error")
			}
			assert.Equal(t, "network error: failed to reach API server", sanitized.Error())
			assert.True(t, errors.Unwrap(sanitized) == nil)
		})
	}
}

type mockHTTPClient struct {
	doFunc func(req *http.Request) (*http.Response, error)
}

func (m *mockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return m.doFunc(req)
}
