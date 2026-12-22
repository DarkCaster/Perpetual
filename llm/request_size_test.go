package llm

import (
	"strings"
	"testing"

	"github.com/DarkCaster/Perpetual/langchaingo/llms"
	"github.com/DarkCaster/Perpetual/utils"
)

func TestCalculateRequestSize(t *testing.T) {
	testCases := []struct {
		name     string
		messages []llms.MessageContent
		expected int
	}{
		{
			name:     "empty message list",
			messages: nil,
			expected: 0,
		},
		{
			name: "ASCII text",
			messages: []llms.MessageContent{
				{
					Role: llms.ChatMessageTypeHuman,
					Parts: []llms.ContentPart{
						llms.TextContent{Text: "hello"},
					},
				},
			},
			expected: 5,
		},
		{
			name: "multibyte UTF-8 text is counted as runes",
			messages: []llms.MessageContent{
				{
					Role: llms.ChatMessageTypeHuman,
					Parts: []llms.ContentPart{
						llms.TextContent{Text: "hé🙂世界"},
					},
				},
			},
			expected: 5,
		},
		{
			name: "system and conversation text is aggregated",
			messages: []llms.MessageContent{
				{
					Role: llms.ChatMessageTypeSystem,
					Parts: []llms.ContentPart{
						llms.TextContent{Text: "system"},
					},
				},
				{
					Role: llms.ChatMessageTypeHuman,
					Parts: []llms.ContentPart{
						llms.TextContent{Text: "user"},
						llms.TextContent{Text: "🙂"},
					},
				},
				{
					Role: llms.ChatMessageTypeAI,
					Parts: []llms.ContentPart{
						llms.TextContent{Text: "answer"},
					},
				},
			},
			expected: 17,
		},
		{
			name: "non-text content is excluded",
			messages: []llms.MessageContent{
				{
					Role: llms.ChatMessageTypeHuman,
					Parts: []llms.ContentPart{
						llms.TextContent{Text: "text"},
						llms.ImageURLContent{URL: "https://example.invalid/image.png"},
						llms.BinaryContent{},
					},
				},
			},
			expected: 4,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := calculateRequestSize(tc.messages)
			if actual != tc.expected {
				t.Fatalf("calculateRequestSize() = %d, want %d", actual, tc.expected)
			}
		})
	}
}

func TestCalculateRequestSizeFromRenderedMessages(t *testing.T) {
	sourceMessages := []Message{
		AddPlainTextFragment(NewMessage(UserRequest), "hé🙂"),
		SetRawResponse(NewMessage(SimulatedAIResponse), "答"),
	}

	rendered, _, err := renderMessagesToGenericAILangChainFormat(
		nil,
		sourceMessages,
		"",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("renderMessagesToGenericAILangChainFormat() returned error: %v", err)
	}

	messages := append(
		[]llms.MessageContent{
			{
				Role: llms.ChatMessageTypeSystem,
				Parts: []llms.ContentPart{
					llms.TextContent{Text: "sys"},
				},
			},
		},
		rendered...,
	)

	// "sys" = 3, rendered "hé🙂\n" = 4, raw "答" = 1.
	const expected = 8
	if actual := calculateRequestSize(messages); actual != expected {
		t.Fatalf("calculateRequestSize() = %d, want %d", actual, expected)
	}
}

// Trimming the last cache breakpoint must not alter the outgoing text content, so the
// calculated request size stays the same with and without trimming.
func TestCacheBreakpointTrimmingDoesNotAffectRequestSize(t *testing.T) {
	sourceMessages := []Message{
		AddPlainTextFragment(NewMessage(UserRequest), "description"),
		func() Message {
			message := AddPlainTextFragment(NewMessage(SimulatedAIResponse), "description acknowledged")
			message.CacheBreakpoint = true
			return message
		}(),
		AddFileFragment(NewMessage(UserRequest), "main.go", "package main\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
	}

	untrimmed, untrimmedIndices, err := renderMessagesToGenericAILangChainFormat(nil, sourceMessages, "", "", false)
	if err != nil {
		t.Fatalf("renderMessagesToGenericAILangChainFormat() returned error: %v", err)
	}
	trimmed, trimmedIndices, err := renderMessagesToGenericAILangChainFormat(nil, sourceMessages, "", "", true)
	if err != nil {
		t.Fatalf("renderMessagesToGenericAILangChainFormat() returned error: %v", err)
	}

	if len(untrimmedIndices) != 1 {
		t.Fatalf("untrimmed cache breakpoint indices = %v, want 1 element", untrimmedIndices)
	}
	if len(trimmedIndices) != 0 {
		t.Fatalf("trimmed cache breakpoint indices = %v, want empty list", trimmedIndices)
	}

	untrimmedSize := calculateRequestSize(untrimmed)
	trimmedSize := calculateRequestSize(trimmed)
	if untrimmedSize != trimmedSize {
		t.Fatalf("request size differs after trimming: untrimmed = %d, trimmed = %d", untrimmedSize, trimmedSize)
	}
	if !equalMessageContents(untrimmed, trimmed) {
		t.Fatal("rendered message contents differ after trimming the last cache breakpoint")
	}
}

// TestValidateRequestSize covers the configured request size limit handling. The process-wide
// override state must be explicitly cleared before running the cases, so the assertions always
// describe the default behaviour of the validation.
func TestValidateRequestSize(t *testing.T) {
	// Do not leak the global override state from other test cases
	defer ClearMaxRequestSizeLimitOverride()
	ClearMaxRequestSizeLimitOverride()

	testCases := []struct {
		name        string
		requestSize int
		limit       int
		wantError   bool
	}{
		{
			name:        "disabled limit",
			requestSize: 1000,
			limit:       0,
			wantError:   false,
		},
		{
			name:        "negative limit disables validation",
			requestSize: 1000,
			limit:       -1,
			wantError:   false,
		},
		{
			name:        "below limit",
			requestSize: 4,
			limit:       5,
			wantError:   false,
		},
		{
			name:        "exact limit is rejected",
			requestSize: 5,
			limit:       5,
			wantError:   true,
		},
		{
			name:        "over limit is rejected",
			requestSize: 6,
			limit:       5,
			wantError:   true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRequestSize(tc.requestSize, tc.limit)

			if tc.wantError && err == nil {
				t.Fatalf(
					"validateRequestSize(%d, %d) returned nil, want error",
					tc.requestSize,
					tc.limit,
				)
			}
			if !tc.wantError && err != nil {
				t.Fatalf(
					"validateRequestSize(%d, %d) returned error %v, want nil",
					tc.requestSize,
					tc.limit,
					err,
				)
			}
		})
	}
}

// TestValidateRequestSizeErrorIncludesSizeAndLimit checks that the produced error message carries
// both the actual request size and the configured limit, so users can adjust their configuration.
func TestValidateRequestSizeErrorIncludesSizeAndLimit(t *testing.T) {
	defer ClearMaxRequestSizeLimitOverride()
	ClearMaxRequestSizeLimitOverride()

	err := validateRequestSize(12, 10)
	if err == nil {
		t.Fatal("validateRequestSize() returned nil, want error")
	}

	message := err.Error()
	if !strings.Contains(message, "12") {
		t.Errorf("error %q does not contain request size", message)
	}
	if !strings.Contains(message, "10") {
		t.Errorf("error %q does not contain request size limit", message)
	}
}

// TestValidateRequestSizeWithOverrideDisabledLimits checks that the command line override
// temporarily disables the request size limits configured through the "*_MAX_REQUEST_SIZE"
// environment variables, and that the default validation resumes after the override is cleared.
func TestValidateRequestSizeWithOverrideDisabledLimits(t *testing.T) {
	// Restore the default behaviour even if the test fails midway
	defer ClearMaxRequestSizeLimitOverride()
	ClearMaxRequestSizeLimitOverride()

	testCases := []struct {
		name        string
		requestSize int
		limit       int
	}{
		{
			name:        "below limit",
			requestSize: 4,
			limit:       5,
		},
		{
			name:        "exact limit",
			requestSize: 5,
			limit:       5,
		},
		{
			name:        "over limit",
			requestSize: 6,
			limit:       5,
		},
		{
			name:        "much larger request with a small limit",
			requestSize: 1000000,
			limit:       100,
		},
		{
			name:        "disabled limit stays disabled",
			requestSize: 1000000,
			limit:       0,
		},
		{
			name:        "negative limit stays disabled",
			requestSize: 1000000,
			limit:       -1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			SetMaxRequestSizeLimitDisabled(true)
			if !IsMaxRequestSizeLimitDisabled() {
				t.Fatal("request size override was not enabled")
			}

			if err := validateRequestSize(tc.requestSize, tc.limit); err != nil {
				t.Fatalf(
					"validateRequestSize(%d, %d) returned error %v while the override is active, want nil",
					tc.requestSize,
					tc.limit,
					err,
				)
			}
		})
	}

	// The override is cleared by the deferred call, so the default behaviour must be back
	ClearMaxRequestSizeLimitOverride()
	if err := validateRequestSize(1000000, 100); err == nil {
		t.Fatal("validateRequestSize() returned nil after the override was cleared, want error")
	}
	if err := validateRequestSize(4, 5); err != nil {
		t.Fatalf("validateRequestSize(4, 5) returned error %v after the override was cleared, want nil", err)
	}
}

// TestRequestSizeOverrideDoesNotAffectCalculatedSize verifies that the override only suppresses
// the validation and never changes the calculated request size of the rendered messages.
func TestRequestSizeOverrideDoesNotAffectCalculatedSize(t *testing.T) {
	defer ClearMaxRequestSizeLimitOverride()
	ClearMaxRequestSizeLimitOverride()

	sourceMessages := []Message{
		AddPlainTextFragment(NewMessage(UserRequest), "description"),
		AddFileFragment(NewMessage(SimulatedAIResponse), "main.go", "package main\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
	}

	rendered, _, err := renderMessagesToGenericAILangChainFormat(nil, sourceMessages, "", "", false)
	if err != nil {
		t.Fatalf("renderMessagesToGenericAILangChainFormat() returned error: %v", err)
	}

	sizeWithoutOverride := calculateRequestSize(rendered)

	SetMaxRequestSizeLimitDisabled(true)
	sizeWithOverride := calculateRequestSize(rendered)
	ClearMaxRequestSizeLimitOverride()

	if sizeWithoutOverride != sizeWithOverride {
		t.Fatalf("request size changed by the override: without = %d, with = %d", sizeWithoutOverride, sizeWithOverride)
	}
	if sizeWithoutOverride < 1 {
		t.Fatalf("calculated request size = %d, want a positive value", sizeWithoutOverride)
	}
}
