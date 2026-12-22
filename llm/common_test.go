package llm

import (
	"encoding/json"
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/DarkCaster/Perpetual/langchaingo/llms"
	"github.com/DarkCaster/Perpetual/utils"
)

// Tests for renderMessagesToLangChainFormat
func TestRenderMessagesToGenericLangChainFormat(t *testing.T) {
	testCases := []struct {
		name     string
		prefix   string
		suffix   string
		messages []Message
		expected []llms.MessageContent
		err      error
	}{
		{
			name:     "Empty messages",
			prefix:   "",
			suffix:   "",
			messages: []Message{},
			expected: []llms.MessageContent{},
			err:      errors.New("no messages was generated"),
		},
		{
			name:     "Empty messages with prefix and suffix",
			prefix:   "a",
			suffix:   "b",
			messages: []Message{},
			expected: []llms.MessageContent{},
			err:      errors.New("no messages was generated"),
		},
		{
			name:   "User request message",
			prefix: "",
			suffix: "",
			messages: []Message{
				NewMessage(UserRequest),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: ""}}},
			},
			err: nil,
		},
		{
			name:   "User request message with prefix and suffix",
			prefix: "a",
			suffix: "b",
			messages: []Message{
				NewMessage(UserRequest),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "ab"}}},
			},
			err: nil,
		},
		{
			name:   "AI response message",
			prefix: "",
			suffix: "",
			messages: []Message{
				NewMessage(SimulatedAIResponse),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: ""}}},
			},
			err: nil,
		},
		{
			name:   "AI response message with prefix and suffix",
			prefix: "a",
			suffix: "b",
			messages: []Message{
				NewMessage(SimulatedAIResponse),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "ab"}}},
			},
			err: nil,
		},
		{
			name:   "Real AI response with raw response",
			prefix: "",
			suffix: "",
			messages: []Message{
				SetRawResponse(NewMessage(RealAIResponse), "This is a raw response."),
			},
			expected: []llms.MessageContent{},
			err:      errors.New("cannot process real ai response, sending such message types are not supported for now"),
		},
		{
			name:   "Real AI response with raw response with prefix and suffix",
			prefix: "a",
			suffix: "b",
			messages: []Message{
				SetRawResponse(NewMessage(RealAIResponse), "This is a raw response."),
			},
			expected: []llms.MessageContent{},
			err:      errors.New("cannot process real ai response, sending such message types are not supported for now"),
		},
		{
			name:   "Multiple messages with different fragment types, prefix and suffix",
			prefix: "a",
			suffix: "b",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Hello"),
				AddPlainTextFragment(AddPlainTextFragment(NewMessage(UserRequest), "Hello"), "World"),
				AddIndexFragment(AddPlainTextFragment(NewMessage(SimulatedAIResponse), "World"), "main.go", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(AddPlainTextFragment(NewMessage(SimulatedAIResponse), "This is a file content."), "file.go", "package main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(AddPlainTextFragment(NewMessage(SimulatedAIResponse), "This is a file content."), "file.go", "package main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.go", "file", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.go", "\nfile\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.go", "\n\nfile\n\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.go", "", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddTaggedFragment(NewMessage(UserRequest), "Tagged text", utils.TagPair{Left: "[", Right: "]"}),
				AddTaggedFragment(AddTaggedFragment(AddPlainTextFragment(NewMessage(UserRequest), "Hello"), "Tagged text", utils.TagPair{Left: "[", Right: "]"}), "Tagged text", utils.TagPair{Left: "<tag>", Right: "</tag>"}),
				SetRawResponse(NewMessage(SimulatedAIResponse), "this is raw response"),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "Hello", utils.TagPair{Left: "[", Right: "]"}),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "\n\nHello\n", utils.TagPair{Left: "[", Right: "]"}),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "", utils.TagPair{Left: "[", Right: "]"}),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "\n", utils.TagPair{Left: "[", Right: "]"}),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "\n\n", utils.TagPair{Left: "[", Right: "]"}),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "\n\n", utils.TagPair{Left: "[", Right: "]"}),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "Hello\n"}}},
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "Hello\n\nWorld\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "World\n\n<filename>main.go</filename>\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "This is a file content.\n\n<filename>file.go</filename>\n```go\npackage main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "This is a file content.\n\n<filename>file.go</filename>\n```go\npackage main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.go</filename>\n```go\nfile\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.go</filename>\n```go\n\nfile\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.go</filename>\n```go\n\n\nfile\n\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.go</filename>\n```go\n```\n"}}},
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "[Tagged text]\n"}}},
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "Hello\n\n[Tagged text]\n\n<tag>Tagged text</tag>\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "this is raw response"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "[\nHello\n]\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "[\n\n\nHello\n]\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "[\n]\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "[\n\n]\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "[\n\n\n]\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "a[\n\n\n]\nb"}}},
			},
			err: nil,
		},

		{
			name:   "Typical message queue with prefix and suffix",
			prefix: "a",
			suffix: "b",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Hello"),
				AddMultilineTaggedFragment(NewMessage(SimulatedAIResponse), "Hello", utils.TagPair{Left: "[", Right: "]"}),
				AddPlainTextFragment(NewMessage(UserRequest), "Test"),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "Hello\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "[\nHello\n]\n"}}},
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: "aTest\nb"}}},
			},
			err: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, _, err := renderMessagesToGenericAILangChainFormat(nil, tc.messages, tc.prefix, tc.suffix, false)
			if err != nil && tc.err == nil || err == nil && tc.err != nil || (err != nil && tc.err != nil && err.Error() != tc.err.Error()) {
				t.Errorf("Unexpected error: got %v, want %v", err, tc.err)
			}
			if !equalMessageContents(result, tc.expected) {
				t.Errorf("Unexpected result: got %v, want %v", result, tc.expected)
			}
		})
	}
}

func createFileToMdMappings(data [][]string) utils.TextMatcher[string] {
	byteData, _ := json.Marshal(data)
	var decodedData any
	json.Unmarshal(byteData, &decodedData)
	result, _ := utils.NewRxMatcher[string](1, decodedData)
	return result
}

func TestRenderMessagesWithMappings(t *testing.T) {
	testCases := []struct {
		name     string
		mappings utils.TextMatcher[string]
		messages []Message
		expected []llms.MessageContent
		err      error
	}{
		{
			name:     "Empty messages",
			mappings: createFileToMdMappings([][]string{{"(?i)^.*\\.(frm|cls|bas)$", "vb"}}),
			messages: []Message{},
			expected: []llms.MessageContent{},
			err:      errors.New("no messages was generated"),
		},
		{
			name:     "User request message",
			mappings: createFileToMdMappings([][]string{{"(?i)^.*\\.(frm|cls|bas)$", "vb"}}),
			messages: []Message{
				NewMessage(UserRequest),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeHuman, Parts: []llms.ContentPart{llms.TextContent{Text: ""}}},
			},
			err: nil,
		},
		{
			name:     "AI response message",
			mappings: createFileToMdMappings([][]string{{"(?i)^.*\\.(frm|cls|bas)$", "vb"}}),
			messages: []Message{
				NewMessage(SimulatedAIResponse),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: ""}}},
			},
			err: nil,
		},
		{
			name:     "Real AI response with raw response",
			mappings: createFileToMdMappings([][]string{{"(?i)^.*\\.(frm|cls|bas)$", "vb"}}),
			messages: []Message{
				SetRawResponse(NewMessage(RealAIResponse), "This is a raw response."),
			},
			expected: []llms.MessageContent{},
			err:      errors.New("cannot process real ai response, sending such message types are not supported for now"),
		},
		{
			name:     "Multiple messages with different fragments",
			mappings: createFileToMdMappings([][]string{{"(?i)^.*\\.(frm|cls|bas)$", "vb"}}),
			messages: []Message{
				AddFileFragment(AddPlainTextFragment(NewMessage(SimulatedAIResponse), "This is a file content."), "file.bas", "package main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(AddPlainTextFragment(NewMessage(SimulatedAIResponse), "This is a file content."), "File.BAS", "package main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.clS", "file", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.FRM", "\nfile\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.bAs", "\n\nfile\n\n", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
				AddFileFragment(NewMessage(SimulatedAIResponse), "file.xxx", "", utils.TagPair{Left: "<filename>", Right: "</filename>"}),
			},
			expected: []llms.MessageContent{
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "This is a file content.\n\n<filename>file.bas</filename>\n```vb\npackage main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "This is a file content.\n\n<filename>File.BAS</filename>\n```vb\npackage main\n\nfunc main() {\n\tprintln(\"Hello, World!\")\n}\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.clS</filename>\n```vb\nfile\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.FRM</filename>\n```vb\n\nfile\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.bAs</filename>\n```vb\n\n\nfile\n\n```\n"}}},
				{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{llms.TextContent{Text: "<filename>file.xxx</filename>\n```text\n```\n"}}},
			},
			err: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, _, err := renderMessagesToGenericAILangChainFormat(tc.mappings, tc.messages, "", "", false)
			if err != nil && tc.err == nil || err == nil && tc.err != nil || (err != nil && tc.err != nil && err.Error() != tc.err.Error()) {
				t.Errorf("Unexpected error: got %v, want %v", err, tc.err)
			}
			if !equalMessageContents(result, tc.expected) {
				t.Errorf("Unexpected result: got %v, want %v", result, tc.expected)
			}
		})
	}
}

// TestRenderMessagesFileCodeBlockFragment covers the tag-free file fragment type. It is rendered as
// a plain fenced Markdown code block without any xml-like filename tags, which is required to keep
// the generated message history consistent with real edit requests that only ask for the complete
// updated file inside a code block.
func TestRenderMessagesFileCodeBlockFragment(t *testing.T) {
	testCases := []struct {
		name      string
		mappings  utils.TextMatcher[string]
		prefix    string
		suffix    string
		messages  []Message
		expected  []string
		wantError bool
	}{
		{
			name:     "single code block fragment, contents with trailing newline",
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "main.go", "package main\n")},
			expected: []string{"```go\npackage main\n```\n"},
		},
		{
			name:     "single code block fragment, contents without trailing newline",
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "main.go", "package main")},
			expected: []string{"```go\npackage main\n```\n"},
		},
		{
			name:     "single code block fragment with empty contents",
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "main.go", "")},
			expected: []string{"```go\n```\n"},
		},
		{
			name:     "no filename tags are emitted around the filename",
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "some_file.go", "package main\n\nfunc main() {}\n")},
			expected: []string{"```go\npackage main\n\nfunc main() {}\n```\n"},
		},
		{
			name:     "plain text followed by code block fragment",
			messages: []Message{AddFileCodeBlockFragment(AddPlainTextFragment(NewMessage(SimulatedAIResponse), "Hello"), "b.go", "int x\n")},
			expected: []string{"Hello\n\n```go\nint x\n```\n"},
		},
		{
			name:     "code block fragment followed by plain text fragment",
			messages: []Message{AddPlainTextFragment(AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "a.go", "package a\n"), "Trailing")},
			expected: []string{"```go\npackage a\n```\n\nTrailing\n"},
		},
		{
			name:     "two code block fragments in the same message are separated by a blank line",
			messages: []Message{AddFileCodeBlockFragment(AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "a.go", "package a\n"), "b.go", "package b\n")},
			expected: []string{"```go\npackage a\n```\n\n```go\npackage b\n```\n"},
		},
		{
			name:     "code block fragment is wrapped with prefix and suffix on the last message",
			prefix:   "P",
			suffix:   "S",
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "main.go", "package main\n")},
			expected: []string{"P```go\npackage main\n```\nS"},
		},
		{
			name:   "prefix and suffix are applied only to the last message",
			prefix: "P",
			suffix: "S",
			messages: []Message{
				AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "a.go", "package a\n"),
				AddPlainTextFragment(NewMessage(UserRequest), "Next"),
			},
			// Prefix and suffix wrap only the last message and are placed directly around its body,
			// which keeps the trailing newline of the last fragment inside the wrapped text
			expected: []string{"```go\npackage a\n```\n", "PNext\nS"},
		},
		{
			name:     "language is taken from file-to-md mappings",
			mappings: createFileToMdMappings([][]string{{"(?i)^.*\\.(frm|cls|bas)$", "vb"}}),
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "Form1.BAS", "Sub A()\nEnd Sub\n")},
			expected: []string{"```vb\nSub A()\nEnd Sub\n```\n"},
		},
		{
			name:     "unknown extension falls back to the text language",
			messages: []Message{AddFileCodeBlockFragment(NewMessage(SimulatedAIResponse), "file.xyz", "some data\n")},
			expected: []string{"```text\nsome data\n```\n"},
		},
		{
			name:      "empty message list still reports an error",
			messages:  []Message{},
			expected:  []string{},
			wantError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := RenderMessagesToAIStrings(tc.mappings, tc.messages, tc.prefix, tc.suffix)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Prefix and suffix must wrap only the last rendered message body, and tag-free file
			// code block fragments must never produce filename tags
			if !slices.Equal(result, tc.expected) {
				t.Errorf("unexpected result:\ngot:\n%q\nwant:\n%q", result, tc.expected)
			}
			for _, text := range result {
				if strings.Contains(text, "<filename>") || strings.Contains(text, "</filename>") {
					t.Errorf("rendered message must not contain filename tags: %q", text)
				}
			}
		})
	}
}

// newCacheBreakpointMessage creates a message with plain text fragment and cache breakpoint marker set
func newCacheBreakpointMessage(messageType MessageType, text string) Message {
	message := AddPlainTextFragment(NewMessage(messageType), text)
	message.CacheBreakpoint = true
	return message
}

// Tests for cache breakpoint index collection and the trimLastCacheBreakpoint option
func TestRenderMessagesCacheBreakpoints(t *testing.T) {
	testCases := []struct {
		name                  string
		messages              []Message
		trimLastCacheBreakpnt bool
		expectedIndices       []int
		err                   error
	}{
		{
			name:                  "no messages",
			messages:              []Message{},
			trimLastCacheBreakpnt: false,
			expectedIndices:       nil,
			err:                   errors.New("no messages was generated"),
		},
		{
			name: "no cache breakpoints, trimming enabled",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Hello"),
				AddPlainTextFragment(NewMessage(SimulatedAIResponse), "World"),
			},
			trimLastCacheBreakpnt: true,
			expectedIndices:       nil,
			err:                   nil,
		},
		{
			name: "cache breakpoints present, trimming disabled",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Hello"),
				newCacheBreakpointMessage(SimulatedAIResponse, "acknowledged"),
				AddPlainTextFragment(NewMessage(UserRequest), "File list"),
				newCacheBreakpointMessage(SimulatedAIResponse, "file list"),
				AddPlainTextFragment(NewMessage(UserRequest), "Implement"),
			},
			trimLastCacheBreakpnt: false,
			expectedIndices:       []int{1, 3},
			err:                   nil,
		},
		{
			name: "cache breakpoints present, last one trimmed",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Hello"),
				newCacheBreakpointMessage(SimulatedAIResponse, "acknowledged"),
				AddPlainTextFragment(NewMessage(UserRequest), "File list"),
				newCacheBreakpointMessage(SimulatedAIResponse, "file list"),
				AddPlainTextFragment(NewMessage(UserRequest), "Implement"),
			},
			trimLastCacheBreakpnt: true,
			expectedIndices:       []int{1},
			err:                   nil,
		},
		{
			name: "single cache breakpoint trimmed away",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Hello"),
				newCacheBreakpointMessage(SimulatedAIResponse, "file contents"),
			},
			trimLastCacheBreakpnt: true,
			expectedIndices:       []int{},
			err:                   nil,
		},
		{
			name: "cache breakpoints on raw text response messages",
			messages: []Message{
				{Type: UserRequest, Fragments: []Fragment{{Type: PlainTextFragment, Contents: "desc"}}},
				SetRawResponse(newCacheBreakpointMessage(SimulatedAIResponse, ""), "desc acknowledged"),
				newCacheBreakpointMessage(UserRequest, "index"),
				newCacheBreakpointMessage(UserRequest, "file"),
			},
			trimLastCacheBreakpnt: false,
			expectedIndices:       []int{1, 2, 3},
			err:                   nil,
		},
		{
			name: "cache breakpoints on raw text response messages with trimming",
			messages: []Message{
				{Type: UserRequest, Fragments: []Fragment{{Type: PlainTextFragment, Contents: "desc"}}},
				SetRawResponse(newCacheBreakpointMessage(SimulatedAIResponse, ""), "desc acknowledged"),
				newCacheBreakpointMessage(UserRequest, "index"),
				newCacheBreakpointMessage(UserRequest, "file"),
			},
			trimLastCacheBreakpnt: true,
			expectedIndices:       []int{1, 2},
			err:                   nil,
		},
		{
			name: "cache breakpoints on tag-free file code block response messages",
			messages: []Message{
				AddPlainTextFragment(NewMessage(UserRequest), "Implement"),
				AddFileCodeBlockFragment(newCacheBreakpointMessage(SimulatedAIResponse, ""), "a.go", "package a\n"),
				AddPlainTextFragment(NewMessage(UserRequest), "Next file"),
				AddFileCodeBlockFragment(newCacheBreakpointMessage(SimulatedAIResponse, ""), "b.go", "package b\n"),
			},
			trimLastCacheBreakpnt: false,
			expectedIndices:       []int{1, 3},
			err:                   nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Keep a snapshot of the source messages, so we can assert that trimming never
			// mutates the caller's message history
			snapshot := utils.NewSlice(tc.messages...)

			result, indices, err := renderMessagesToGenericAILangChainFormat(nil, tc.messages, "", "", tc.trimLastCacheBreakpnt)
			if err != nil && tc.err == nil || err == nil && tc.err != nil || (err != nil && tc.err != nil && err.Error() != tc.err.Error()) {
				t.Errorf("Unexpected error: got %v, want %v", err, tc.err)
			}
			if !slices.Equal(indices, tc.expectedIndices) {
				t.Errorf("Unexpected cache breakpoint indices: got %v, want %v", indices, tc.expectedIndices)
			}
			if err == nil && len(result) != len(tc.messages) {
				t.Errorf("Unexpected messages count: got %d, want %d", len(result), len(tc.messages))
			}
			// Message history must stay untouched by the trimming logic
			for i := range snapshot {
				if snapshot[i].CacheBreakpoint != tc.messages[i].CacheBreakpoint {
					t.Errorf("Cache breakpoint marker of source message #%d was modified: got %v, want %v",
						i, tc.messages[i].CacheBreakpoint, snapshot[i].CacheBreakpoint)
				}
			}
		})
	}
}

func equalMessageContents(a, b []llms.MessageContent) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Role != b[i].Role || len(a[i].Parts) != len(b[i].Parts) {
			return false
		}
		for j := range a[i].Parts {
			aPart := a[i].Parts[j].(llms.TextContent)
			bPart := b[i].Parts[j].(llms.TextContent)
			if aPart.Text != bPart.Text {
				return false
			}
		}
	}
	return true
}

func TestProviderMaxRequestSizeConfiguration(t *testing.T) {
	const operation = "REQUEST_SIZE_TEST"

	type providerTest struct {
		name       string
		prefix     string
		subprofile string
		setup      func(t *testing.T, prefix string)
		create     func(subprofile string) (int, error)
	}

	providers := []providerTest{
		{
			name:       "Anthropic",
			prefix:     "ANTHROPIC99101",
			subprofile: "99101",
			setup: func(t *testing.T, prefix string) {
				t.Helper()
				t.Setenv(prefix+"_API_KEY", "test-key")
				t.Setenv(prefix+"_MODEL", "test-model")
				t.Setenv(prefix+"_MAX_TOKENS", "1024")
			},
			create: func(subprofile string) (int, error) {
				connector, err := NewAnthropicLLMConnectorFromEnv(
					subprofile,
					operation,
					"system prompt",
					nil,
					nil,
				)
				if err != nil {
					return 0, err
				}
				return connector.MaxRequestSize, nil
			},
		},
		{
			name:       "OpenAI",
			prefix:     "OPENAI99102",
			subprofile: "99102",
			setup: func(t *testing.T, prefix string) {
				t.Helper()
				t.Setenv(prefix+"_API_KEY", "test-key")
				t.Setenv(prefix+"_MODEL", "test-model")
			},
			create: func(subprofile string) (int, error) {
				connector, err := NewOpenAILLMConnectorFromEnv(
					subprofile,
					operation,
					"system prompt",
					"acknowledgement",
					nil,
					nil,
				)
				if err != nil {
					return 0, err
				}
				return connector.MaxRequestSize, nil
			},
		},
		{
			name:       "Generic",
			prefix:     "GENERIC99104",
			subprofile: "99104",
			setup: func(t *testing.T, prefix string) {
				t.Helper()
				t.Setenv(prefix+"_MODEL", "test-model")
				t.Setenv(prefix+"_BASE_URL", "https://example.invalid/v1")
			},
			create: func(subprofile string) (int, error) {
				connector, err := NewGenericLLMConnectorFromEnv(
					subprofile,
					operation,
					"system prompt",
					"acknowledgement",
					nil,
					nil,
				)
				if err != nil {
					return 0, err
				}
				return connector.MaxRequestSize, nil
			},
		},
	}

	testCases := []struct {
		name           string
		providerValue  string
		operationValue string
		setProvider    bool
		setOperation   bool
		expected       int
		wantError      bool
	}{
		{
			name:           "operation-specific value takes precedence",
			providerValue:  "1000",
			operationValue: "500",
			setProvider:    true,
			setOperation:   true,
			expected:       500,
		},
		{
			name:          "provider-wide value is used as fallback",
			providerValue: "1000",
			setProvider:   true,
			expected:      1000,
		},
		{
			name:           "operation-specific zero disables provider-wide limit",
			providerValue:  "1000",
			operationValue: "0",
			setProvider:    true,
			setOperation:   true,
			expected:       0,
		},
		{
			name:     "unset limit is disabled",
			expected: 0,
		},
		{
			name:           "invalid operation-specific value disables unset limit",
			operationValue: "invalid",
			setOperation:   true,
			expected:       0,
		},
		{
			name:           "invalid operation-specific value falls back to provider-wide value",
			providerValue:  "1000",
			operationValue: "invalid",
			setProvider:    true,
			setOperation:   true,
			expected:       1000,
		},
		{
			name:          "invalid provider-wide value disables limit",
			providerValue: "invalid",
			setProvider:   true,
			expected:      0,
		},
		{
			name:           "negative operation-specific value is rejected",
			operationValue: "-1",
			setOperation:   true,
			wantError:      true,
		},
		{
			name:          "negative provider-wide value is rejected",
			providerValue: "-1",
			setProvider:   true,
			wantError:     true,
		},
	}

	for _, provider := range providers {
		for _, tc := range testCases {
			t.Run(provider.name+"/"+tc.name, func(t *testing.T) {
				provider.setup(t, provider.prefix)

				if tc.setProvider {
					t.Setenv(provider.prefix+"_MAX_REQUEST_SIZE", tc.providerValue)
				}
				if tc.setOperation {
					t.Setenv(
						provider.prefix+"_MAX_REQUEST_SIZE_OP_"+operation,
						tc.operationValue,
					)
				}

				actual, err := provider.create(provider.subprofile)
				if tc.wantError {
					if err == nil {
						t.Fatalf("connector creation returned nil error, want error")
					}
					return
				}
				if err != nil {
					t.Fatalf("connector creation returned error: %v", err)
				}
				if actual != tc.expected {
					t.Fatalf("MaxRequestSize = %d, want %d", actual, tc.expected)
				}
			})
		}
	}
}

// TestMaxRequestSizeLimitOverrideState covers the process-wide request size override state helpers.
func TestMaxRequestSizeLimitOverrideState(t *testing.T) {
	// Make sure the state does not leak from previously executed tests
	defer ClearMaxRequestSizeLimitOverride()

	ClearMaxRequestSizeLimitOverride()
	if IsMaxRequestSizeLimitDisabled() {
		t.Fatal("request size override is enabled by default, want disabled")
	}

	SetMaxRequestSizeLimitDisabled(true)
	if !IsMaxRequestSizeLimitDisabled() {
		t.Fatal("request size override was not enabled by SetMaxRequestSizeLimitDisabled(true)")
	}

	// Setting the same value again must keep the override active
	SetMaxRequestSizeLimitDisabled(true)
	if !IsMaxRequestSizeLimitDisabled() {
		t.Fatal("request size override was reset by repeated enable call")
	}

	SetMaxRequestSizeLimitDisabled(false)
	if IsMaxRequestSizeLimitDisabled() {
		t.Fatal("request size override was not disabled by SetMaxRequestSizeLimitDisabled(false)")
	}

	SetMaxRequestSizeLimitDisabled(true)
	ClearMaxRequestSizeLimitOverride()
	if IsMaxRequestSizeLimitDisabled() {
		t.Fatal("ClearMaxRequestSizeLimitOverride() did not restore default behaviour")
	}
}

// TestMaxRequestSizeLimitOverrideSuppressesValidation verifies that the override fully suppresses the
// request size validation, and that validation resumes after the override is switched off.
func TestMaxRequestSizeLimitOverrideSuppressesValidation(t *testing.T) {
	defer ClearMaxRequestSizeLimitOverride()

	// Baseline: the configured limit is enforced
	if err := validateRequestSize(12, 10); err == nil {
		t.Fatal("validateRequestSize() returned nil for over-limit request, want error")
	}

	SetMaxRequestSizeLimitDisabled(true)
	if !IsMaxRequestSizeLimitDisabled() {
		t.Fatal("request size override was not enabled")
	}

	// With the override active, no request can be rejected, even the ones over the limit
	if err := validateRequestSize(12, 10); err != nil {
		t.Fatalf("validateRequestSize() returned error %v while override is active, want nil", err)
	}
	// Exact limit and zero limit cases must behave the same way under the override
	if err := validateRequestSize(10, 10); err != nil {
		t.Fatalf("validateRequestSize() returned error %v at exact limit while override is active, want nil", err)
	}
	if err := validateRequestSize(1, 0); err != nil {
		t.Fatalf("validateRequestSize() returned error %v for disabled limit while override is active, want nil", err)
	}

	ClearMaxRequestSizeLimitOverride()
	if err := validateRequestSize(12, 10); err == nil {
		t.Fatal("validateRequestSize() returned nil after override was cleared, want error")
	}
}

// TestMaxRequestSizeFlagNameIsShort covers the flag name requirements: it must be one or two
// characters long and must not be shared with any other operation flag.
func TestMaxRequestSizeFlagNameIsShort(t *testing.T) {
	name := MaxRequestSizeFlagName
	if len(name) < 1 || len(name) > 2 {
		t.Fatalf("request size flag name %q must be 1-2 characters long", name)
	}
	if strings.ToLower(name) != name {
		t.Fatalf("request size flag name %q must be lowercase", name)
	}

	// Flags already used by other operations. The request size flag must not collide with any of them.
	otherFlags := []string{
		// annotate
		"c", "df", "h", "i", "m", "x", "v", "vv",
		// doc
		"n", "o", "e", "f", "s", "sp", "u",
		// embed
		// explain
		"a",
		// implement
		"p", "ni",
		// onboard
		"km", "k",
		// project
		"l", "ex",
		// report
		// stash
		"t",
	}
	for _, other := range otherFlags {
		if name == other {
			t.Fatalf("request size flag name %q collides with the flag used by another operation", name)
		}
	}
}

// TestRegisterMaxRequestSizeFlag verifies that operations register the flag through the shared
// helper with a consistent name and help text.
func TestRegisterMaxRequestSizeFlag(t *testing.T) {
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	var noRequestSizeLimit bool
	RegisterMaxRequestSizeFlag(flags, &noRequestSizeLimit)

	registered := flags.Lookup(MaxRequestSizeFlagName)
	if registered == nil {
		t.Fatalf("flag %q was not registered by RegisterMaxRequestSizeFlag()", MaxRequestSizeFlagName)
	}
	if registered.Usage != MaxRequestSizeFlagHelp {
		t.Errorf("registered flag usage = %q, want %q", registered.Usage, MaxRequestSizeFlagHelp)
	}
	if noRequestSizeLimit {
		t.Error("request size override must be disabled by default")
	}

	// Default value, flag not passed
	if err := flags.Parse([]string{}); err != nil {
		t.Fatalf("Parse() returned error: %v", err)
	}
	if noRequestSizeLimit {
		t.Error("request size override must stay disabled when the flag is not passed")
	}

	// Flag passed explicitly
	flags = flag.NewFlagSet("test", flag.ContinueOnError)
	noRequestSizeLimit = false
	RegisterMaxRequestSizeFlag(flags, &noRequestSizeLimit)
	if err := flags.Parse([]string{"-" + MaxRequestSizeFlagName}); err != nil {
		t.Fatalf("Parse() returned error: %v", err)
	}
	if !noRequestSizeLimit {
		t.Fatalf("request size override must be enabled when the %q flag is passed", MaxRequestSizeFlagName)
	}

	// The help text must be present in the usage output of every operation
	var usage strings.Builder
	flags.SetOutput(&usage)
	flags.Usage()
	if !strings.Contains(usage.String(), MaxRequestSizeFlagHelp) {
		t.Errorf("usage output does not contain the flag help text: %q", usage.String())
	}
}

// TestRegisterMaxRequestSizeFlagNilSafety verifies that the helper does not panic when called with
// nil arguments, so operations may call it unconditionally.
func TestRegisterMaxRequestSizeFlagNilSafety(t *testing.T) {
	RegisterMaxRequestSizeFlag(nil, nil)

	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	RegisterMaxRequestSizeFlag(flags, nil)
	if flags.Lookup(MaxRequestSizeFlagName) != nil {
		t.Error("flag must not be registered when the target pointer is nil")
	}

	var target bool
	RegisterMaxRequestSizeFlag(nil, &target)
	if target {
		t.Error("target must not be modified when the flag set is nil")
	}
}
