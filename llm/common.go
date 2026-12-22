package llm

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/DarkCaster/Perpetual/langchaingo/llms"
	"github.com/DarkCaster/Perpetual/utils"
)

type llmDebug struct {
	Values [][2]any
}

func (p *llmDebug) Add(key, value any) {
	kv := [...]any{key, value}
	p.Values = append(p.Values, kv)
}

func (p *llmDebug) Format() string {
	var sb strings.Builder
	for i, kv := range p.Values {
		if i > 0 {
			sb.WriteString(" ") // Add space between pairs
		}
		sb.WriteString(fmt.Sprint("[", kv[0], ":", kv[1], "]"))
	}
	return sb.String()
}

func getMarkdownCodeBlockType(filesToMdLangMappings utils.TextMatcher[string], fileName string) string {
	if filesToMdLangMappings != nil {
		if matched, values, _ := filesToMdLangMappings.TryMatch(fileName); matched {
			return values[0]
		}
	}
	ext := filepath.Ext(fileName)
	switch strings.ToLower(ext) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".js", ".ts":
		return "javascript"
	case ".java":
		return "java"
	case ".bat", ".cmd":
		return "bat"
	case ".c", ".h":
		return "c"
	case ".cpp", ".hpp":
		return "cpp"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".pl":
		return "perl"
	case ".swift":
		return "swift"
	case ".rs":
		return "rust"
	case ".cs":
		return "csharp"
	case ".cshtml":
		return "cshtml"
	case ".html", ".htm":
		return "html"
	case ".css":
		return "css"
	case ".md", ".markdown":
		return "markdown"
	case ".json":
		return "json"
	case ".yml", ".yaml":
		return "yaml"
	case ".xml":
		return "xml"
	case ".xaml":
		return "xaml"
	case ".sh", ".bash", ".sh.in", ".bash.in":
		return "bash"
	case ".sql":
		return "sql"
	case ".toml":
		return "toml"
	case ".lua":
		return "lua"
	default:
		return "text"
	}
}

func incrementCacheBreakpointIndices(indices []int, increment int) {
	for i := range indices {
		indices[i] += increment
	}
}

// calculateRequestSize returns the number of UTF-8 runes in all text content
// that will be passed to an LLM. Non-text content does not contribute to the
// request size.
func calculateRequestSize(messages []llms.MessageContent) int {
	size := 0
	for _, message := range messages {
		for _, part := range message.Parts {
			if text, ok := part.(llms.TextContent); ok {
				size += utf8.RuneCountInString(text.Text)
			}
		}
	}
	return size
}

// validateRequestSize checks a calculated request size against the configured
// maximum. A non-positive limit disables validation. Reaching the configured
// limit is considered an error, so valid requests must be strictly smaller
// than the limit.
//
// When the process-wide override is active (see SetMaxRequestSizeLimitDisabled,
// which is driven by the request size override command line flag), the
// validation is skipped entirely, regardless of the configured limit. While the
// override is active, the QueryRequestTooLarge status can never be produced.
func validateRequestSize(requestSize, limit int) error {
	if IsMaxRequestSizeLimitDisabled() {
		return nil
	}
	if limit <= 0 {
		return nil
	}
	if requestSize >= limit {
		return fmt.Errorf(
			"LLM request size limit reached: request contains %d UTF-8 runes, configured limit is %d",
			requestSize,
			limit,
		)
	}
	return nil
}

// renderMessagesToGenericAILangChainFormat converts internal messages into the
// langchaingo format and returns the list of cache breakpoint indices.
//
// When trimLastCacheBreakpoint is true, the last cache breakpoint index is
// removed from the returned list, so no cache breakpoint marker will be
// projected into the outgoing API request. This is used when the current
// request is known to be the last one: writing the newest stable prefix segment
// into the cache is paid for right now, but it can only be reused by a
// subsequent request, which will never happen, so the cache-write is a pure
// expense. The original messages are never modified, so the caller keeps its own
// persistent message history intact.
func renderMessagesToGenericAILangChainFormat(filesToMdLangMappings utils.TextMatcher[string], messages []Message, msgPrefix, msgSuffix string, trimLastCacheBreakpoint bool) ([]llms.MessageContent, []int, error) {
	var cacheBreakpointIndices []int
	var result []llms.MessageContent
	for i, message := range messages {
		if message.CacheBreakpoint {
			cacheBreakpointIndices = append(cacheBreakpointIndices, i)
		}
		lastMessage := (i >= len(messages)-1)
		var llmMessage llms.MessageContent
		// Convert message type
		switch message.Type {
		case UserRequest:
			llmMessage.Role = llms.ChatMessageTypeHuman
		case RealAIResponse:
			return result, cacheBreakpointIndices, errors.New("cannot process real ai response, sending such message types are not supported for now")
		case SimulatedAIResponse:
			llmMessage.Role = llms.ChatMessageTypeAI
		default:
			return result, cacheBreakpointIndices, fmt.Errorf("invalid message type: %d", message.Type)
		}
		if message.Type == SimulatedAIResponse && message.RawText != "" {
			llmMessage.Parts = []llms.ContentPart{llms.TextContent{Text: message.RawText}}
		} else {
			// Convert message content
			var builder strings.Builder
			if lastMessage {
				builder.WriteString(msgPrefix)
			}
			for index, fragment := range message.Fragments {
				switch fragment.Type {
				case PlainTextFragment:
					// Each additional plain text fragment should have a blank line between
					if index > 0 {
						builder.WriteString("\n")
					}
					builder.WriteString(fragment.Contents)
					// Add extra new line to the end of the fragment if missing
					if fragment.Contents != "" && fragment.Contents[len(fragment.Contents)-1] != '\n' {
						builder.WriteString("\n")
					}
				case IndexFragment:
					// Each index fragment should have a blank line between it and previous text
					if index > 0 {
						builder.WriteString("\n")
					}
					// Placing filenames in a such way between tags will serve as example for LLM how to deal with filenames in responses
					builder.WriteString(fragment.FileNameTags.Left)
					builder.WriteString(fragment.FileName)
					builder.WriteString(fragment.FileNameTags.Right)
					builder.WriteString("\n")
				case FileFragment:
					// Each file fragment must have a blank line between it and previous text
					if index > 0 {
						builder.WriteString("\n")
					}
					// Following formatting will also show LLM how to deal with filenames and file contens in responses
					builder.WriteString(fragment.FileNameTags.Left)
					builder.WriteString(fragment.FileName)
					builder.WriteString(fragment.FileNameTags.Right)
					builder.WriteString("\n")
					builder.WriteString("```")
					builder.WriteString(getMarkdownCodeBlockType(filesToMdLangMappings, fragment.FileName))
					builder.WriteString("\n")
					builder.WriteString(fragment.Contents)
					if fragment.Contents != "" && fragment.Contents[len(fragment.Contents)-1] != '\n' {
						builder.WriteString("\n")
					}
					builder.WriteString("```")
					builder.WriteString("\n")
				case FileCodeBlockFragment:
					// Each file code block fragment must have a blank line between it and previous text
					if index > 0 {
						builder.WriteString("\n")
					}
					builder.WriteString("```")
					builder.WriteString(getMarkdownCodeBlockType(filesToMdLangMappings, fragment.FileName))
					builder.WriteString("\n")
					builder.WriteString(fragment.Contents)
					if fragment.Contents != "" && fragment.Contents[len(fragment.Contents)-1] != '\n' {
						builder.WriteString("\n")
					}
					builder.WriteString("```")
					builder.WriteString("\n")
				case TaggedFragment:
					if index > 0 {
						builder.WriteString("\n")
					}
					builder.WriteString(fragment.FileNameTags.Left)
					builder.WriteString(fragment.Contents)
					builder.WriteString(fragment.FileNameTags.Right)
					builder.WriteString("\n")
				case MultilineTaggedFragment:
					if index > 0 {
						builder.WriteString("\n")
					}
					builder.WriteString(fragment.FileNameTags.Left)
					builder.WriteString("\n")
					builder.WriteString(fragment.Contents)
					if fragment.Contents != "" && fragment.Contents[len(fragment.Contents)-1] != '\n' {
						builder.WriteString("\n")
					}
					builder.WriteString(fragment.FileNameTags.Right)
					builder.WriteString("\n")
				default:
					return result, cacheBreakpointIndices, fmt.Errorf("invalid fragment type: %d, index: %d", fragment.Type, index)
				}
			}
			if lastMessage {
				builder.WriteString(msgSuffix)
			}
			llmMessage.Parts = []llms.ContentPart{llms.TextContent{Text: builder.String()}}
		}
		result = append(result, llmMessage)
	}
	if len(result) < 1 {
		return result, cacheBreakpointIndices, errors.New("no messages was generated")
	}
	// Drop the last cache breakpoint so it is not placed into the outgoing request
	if trimLastCacheBreakpoint && len(cacheBreakpointIndices) > 0 {
		cacheBreakpointIndices = cacheBreakpointIndices[:len(cacheBreakpointIndices)-1]
	}
	return result, cacheBreakpointIndices, nil
}

// RenderMessagesToAIStrings converts internal messages into plain text strings that can be sent to
// an LLM as-is (for example by providers without a native chat-message API).
//
// msgPrefix and msgSuffix are applied only to the last rendered message, so callers can wrap the
// final prompt with provider-specific instructions. The suffix is placed after the whole message
// body, which means after the trailing newline produced by the last fragment of that message.
//
// The last cache breakpoint is never trimmed here, because this helper is only used for inspecting
// and rendering message contents, not for producing outgoing API requests.
func RenderMessagesToAIStrings(filesToMdLangMappings utils.TextMatcher[string], messages []Message, msgPrefix, msgSuffix string) ([]string, error) {
	messageContents, _, err := renderMessagesToGenericAILangChainFormat(filesToMdLangMappings, messages, msgPrefix, msgSuffix, false)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, messageContent := range messageContents {
		var sb strings.Builder
		for _, part := range messageContent.Parts {
			text := ""
			switch pp := part.(type) {
			case llms.TextContent:
				text = pp.Text
			case llms.ImageURLContent:
				text = pp.URL
			case llms.BinaryContent:
				text = "<binary data>"
			case llms.ToolCall:
				text = "<tool call>"
			case llms.ToolCallResponse:
				text = "<tool call response>"
			default:
				text = "<unknown>"
			}
			sb.WriteString(text)
		}
		result = append(result, sb.String())
	}
	return result, nil
}
