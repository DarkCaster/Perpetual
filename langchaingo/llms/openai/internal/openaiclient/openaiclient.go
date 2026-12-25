package openaiclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

const (
	defaultBaseURL              = "https://api.openai.com/v1"
	defaultFunctionCallBehavior = "auto"
)

// ErrEmptyResponse is returned when the OpenAI API returns an empty response.
var ErrEmptyResponse = errors.New("empty response")

type APIType string

const (
	APITypeOpenAI  APIType = "OPEN_AI"
	APITypeAzure   APIType = "AZURE"
	APITypeAzureAD APIType = "AZURE_AD"
)

// Client is a client for the OpenAI API.
type Client struct {
	token        string
	Model        string
	baseURL      string
	organization string
	apiType      APIType
	httpClient   Doer

	EmbeddingModel      string
	EmbeddingDimensions int
	// required when APIType is APITypeAzure or APITypeAzureAD
	apiVersion string

	ResponseFormat *ResponseFormat
}

// Option is an option for the OpenAI client.
type Option func(*Client) error

// WithEmbeddingDimensions allows to setup specific dimensions for embedding's vector
func WithEmbeddingDimensions(dimensions int) Option {
	return func(c *Client) error {
		c.EmbeddingDimensions = dimensions
		return nil
	}
}

// Doer performs a HTTP request.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// New returns a new OpenAI client.
func New(token string, model string, baseURL string, organization string,
	apiType APIType, apiVersion string, httpClient Doer, embeddingModel string,
	responseFormat *ResponseFormat,
	opts ...Option,
) (*Client, error) {
	c := &Client{
		token:          token,
		Model:          model,
		EmbeddingModel: embeddingModel,
		baseURL:        strings.TrimSuffix(baseURL, "/"),
		organization:   organization,
		apiType:        apiType,
		apiVersion:     apiVersion,
		httpClient:     httpClient,
		ResponseFormat: responseFormat,
	}
	if c.baseURL == "" {
		c.baseURL = defaultBaseURL
	}

	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}

	return c, nil
}

// EmbeddingRequest is a request to create an embedding.
type EmbeddingRequest struct {
	Model      string   `json:"model"`
	Input      []string `json:"input"`
	Dimensions int      `json:"dimensions"`
}

func (c *Client) makeEmbeddingPayload(r *EmbeddingRequest) *embeddingPayload {
	payload := &embeddingPayload{
		Model:      c.EmbeddingModel,
		Dimensions: c.EmbeddingDimensions,
		Input:      r.Input,
	}
	if r.Model != "" {
		payload.Model = r.Model
	}
	if payload.Model == "" {
		payload.Model = defaultEmbeddingModel
	}
	if r.Dimensions > 0 {
		payload.Dimensions = r.Dimensions
	}
	return payload
}

// CreateEmbedding creates embeddings.
func (c *Client) CreateEmbedding(ctx context.Context, r *EmbeddingRequest) ([][]float32, error) {
	if r.Model == "" {
		r.Model = defaultEmbeddingModel
	}

	resp, err := c.createEmbedding(ctx, c.makeEmbeddingPayload(r))
	if err != nil {
		return nil, err
	}

	if len(resp.Data) == 0 {
		return nil, ErrEmptyResponse
	}

	embeddings := make([][]float32, 0)
	for i := 0; i < len(resp.Data); i++ {
		embeddings = append(embeddings, resp.Data[i].Embedding)
	}

	return embeddings, nil
}

// CreateChat creates chat request.
func (c *Client) CreateChat(ctx context.Context, r *ChatRequest) (*ChatCompletionResponse, error) {
	if r.Model == "" {
		if c.Model == "" {
			return nil, errors.New("no model selected")
		} else {
			r.Model = c.Model
		}
	}
	resp, err := c.createChat(ctx, r)
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, ErrEmptyResponse
	}
	return resp, nil
}

func IsAzure(apiType APIType) bool {
	return apiType == APITypeAzure || apiType == APITypeAzureAD
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	if c.apiType == APITypeOpenAI || c.apiType == APITypeAzureAD {
		req.Header.Set("Authorization", "Bearer "+c.token)
	} else {
		req.Header.Set("api-key", c.token)
	}
	if c.organization != "" {
		req.Header.Set("OpenAI-Organization", c.organization)
	}
}

func (c *Client) buildURL(suffix string, model string) string {
	if IsAzure(c.apiType) {
		return c.buildAzureURL(suffix, model)
	}

	// open ai implement:
	return fmt.Sprintf("%s%s", c.baseURL, suffix)
}

func (c *Client) buildAzureURL(suffix string, model string) string {
	baseURL := c.baseURL
	baseURL = strings.TrimRight(baseURL, "/")

	// azure example url:
	// /openai/deployments/{model}/chat/completions?api-version={api_version}
	return fmt.Sprintf("%s/openai/deployments/%s%s?api-version=%s",
		baseURL, model, suffix, c.apiVersion,
	)
}

// sanitizeHTTPError sanitizes HTTP client errors to prevent leaking sensitive information.
// Context cancellation, deadlines, and network timeouts receive generic messages.
// SOCKS5 connection errors retain their diagnostic details without the surrounding
// HTTP error, which may contain sensitive request URL information.
func sanitizeHTTPError(err error) error {
	if err == nil {
		return nil
	}

	// Check for context deadline exceeded
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("request timeout: API call exceeded deadline")
	}

	// Check for context cancellation
	if errors.Is(err, context.Canceled) {
		return errors.New("request cancelled")
	}

	// Check for network timeout errors
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return errors.New("request timeout: network operation exceeded timeout")
	}

	// The standard library's SOCKS5 dialer reports failures using a
	// net.OpError with Op "socks connect". Search through wrappers, including
	// url.Error and any enclosing net.OpError, to preserve the actual proxy
	// failure rather than replacing it with a generic network error.
	for cause := err; cause != nil; {
		var opErr *net.OpError
		if !errors.As(cause, &opErr) || opErr == nil {
			break
		}
		if opErr.Op == "socks connect" {
			// Keep only the SOCKS5 diagnostic, not the outer HTTP request URL
			// or error chain. Standard SOCKS5 authentication errors describe
			// the failure without including the supplied credentials.
			return errors.New(opErr.Error())
		}
		cause = opErr.Err
	}

	// For other network errors, provide generic message without exposing details
	if _, ok := err.(net.Error); ok {
		return errors.New("network error: failed to reach API server")
	}

	// Return original error if it's not a sensitive type
	return err
}
