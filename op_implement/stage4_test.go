package op_implement

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/utils"
)

var stage4TestFilenameTags = utils.TagPair{Left: "<filename>", Right: "</filename>"}

const stage4FilenamePlaceholder = "###FILENAME###"
const stage4TestRequestTemplate = "Template prefix, Filename: \"" + stage4FilenamePlaceholder + "\", Template suffix"
const stage4TestFallbackRequestTemplate = "Template prefix, no Filename, Template suffix"

type stage4TestLogger struct{}

func (l *stage4TestLogger) Tracef(format string, v ...any)  {}
func (l *stage4TestLogger) Debugf(format string, v ...any)  {}
func (l *stage4TestLogger) Infof(format string, v ...any)   {}
func (l *stage4TestLogger) Notifyf(format string, v ...any) {}
func (l *stage4TestLogger) Warnf(format string, v ...any)   {}
func (l *stage4TestLogger) Errorf(format string, v ...any)  {}
func (l *stage4TestLogger) Panicf(format string, v ...any)  { panic(fmt.Sprintf(format, v...)) }

func (l *stage4TestLogger) Traceln(v ...any)  {}
func (l *stage4TestLogger) Debugln(v ...any)  {}
func (l *stage4TestLogger) Infoln(v ...any)   {}
func (l *stage4TestLogger) Notifyln(v ...any) {}
func (l *stage4TestLogger) Warnln(v ...any)   {}
func (l *stage4TestLogger) Errorln(v ...any)  {}
func (l *stage4TestLogger) Panicln(v ...any)  { panic(fmt.Sprintln(v...)) }

func (l *stage4TestLogger) EnableLevel(level logging.LogLevel)         {}
func (l *stage4TestLogger) DisableLevel(level logging.LogLevel)        {}
func (l *stage4TestLogger) Clone() logging.ILogger                     { return &stage4TestLogger{} }
func (l *stage4TestLogger) IsLevelEnabled(level logging.LogLevel) bool { return true }

type stage4TestConfig struct {
	values map[string]string
	tags   utils.TagPair
}

func newStage4TestConfig() *stage4TestConfig {
	return &stage4TestConfig{
		tags: stage4TestFilenameTags,
		values: map[string]string{
			"system_prompt":                "You are a highly skilled Go programming language software developer.",
			"system_prompt_ack":            "Understood. I will respond accordingly in my subsequent replies.",
			"stage4_changes_done_prompt":   stage4TestRequestTemplate,
			"filename_embed_rx":            stage4FilenamePlaceholder,
			"stage4_changes_done_response": "Roger Roger.",
		},
	}
}

func (c *stage4TestConfig) String(key string) string {
	if v, ok := c.values[key]; ok {
		return v
	}
	return ""
}

func (c *stage4TestConfig) Regexp(key string) *regexp.Regexp {
	rx, err := regexp.Compile(c.values[key])
	if err != nil {
		panic(fmt.Sprintf("failed to compile regexp for key %s: %v", key, err))
	}
	return rx
}

func (c *stage4TestConfig) Tags(key string) utils.TagPair {
	return c.tags
}

func (c *stage4TestConfig) Float(key string) float64 {
	panic(fmt.Sprintf("unexpected Float() call for key %s in stage4 test", key))
}

func (c *stage4TestConfig) Integer(key string) int {
	panic(fmt.Sprintf("unexpected Integer() call for key %s in stage4 test", key))
}

func (c *stage4TestConfig) RegexpArray(key string) []*regexp.Regexp {
	panic(fmt.Sprintf("unexpected RegexpArray() call for key %s in stage4 test", key))
}

func (c *stage4TestConfig) TextMatcherString(key string) utils.TextMatcher[string] {
	panic(fmt.Sprintf("unexpected TextMatcherString() call for key %s in stage4 test", key))
}

func (c *stage4TestConfig) TextMatcherInteger(key string) utils.TextMatcher[int] {
	panic(fmt.Sprintf("unexpected TextMatcherInteger() call for key %s in stage4 test", key))
}

func renderStage4Messages(t *testing.T, messages []llm.Message) []string {
	t.Helper()
	if len(messages) < 1 {
		t.Fatalf("cannot render empty message history")
	}
	rendered, err := llm.RenderMessagesToAIStrings(nil, messages, "", "")
	if err != nil {
		t.Fatalf("failed to render messages: %v", err)
	}
	if len(rendered) != len(messages) {
		t.Fatalf("rendered messages count mismatch: got %d, want %d", len(rendered), len(messages))
	}
	return rendered
}

func findFileCodeBlockFragment(message llm.Message) (llm.Fragment, bool) {
	for _, fragment := range message.Fragments {
		if fragment.Type == llm.FileCodeBlockFragment {
			return fragment, true
		}
	}
	return llm.Fragment{}, false
}

func assertNoFilenameTags(t *testing.T, message llm.Message, rendered string, where string) {
	t.Helper()
	for _, fragment := range message.Fragments {
		if fragment.FileNameTags != (utils.TagPair{}) {
			t.Errorf("%s: fragment of type %d carries filename tags: %+v", where, fragment.Type, fragment.FileNameTags)
		}
	}
	if strings.Contains(rendered, stage4TestFilenameTags.Left) || strings.Contains(rendered, stage4TestFilenameTags.Right) {
		t.Errorf("%s: rendered message must not contain filename tags:\n%s", where, rendered)
	}
}

func TestCreateStage4ChangesDoneMessages(t *testing.T) {
	const goFileContents = "package main\n\nfunc main() {\n\tprintln(\"Hello\")\n}\n"

	testCases := []struct {
		name            string
		fileName        string
		fileContents    string
		expectedLang    string
		requestTemplate string
	}{
		{
			name:            "default template with filename placeholder",
			fileName:        "main.go",
			fileContents:    goFileContents,
			expectedLang:    "go",
			requestTemplate: stage4TestRequestTemplate,
		},
		{
			name:            "template without filename placeholder falls back to plain text filename",
			fileName:        "main.go",
			fileContents:    goFileContents,
			expectedLang:    "go",
			requestTemplate: stage4TestFallbackRequestTemplate,
		},
		{
			name:            "mapped extension selects the code block language",
			fileName:        "script.py",
			fileContents:    "def hello():\n    return 1\n",
			expectedLang:    "python",
			requestTemplate: stage4TestRequestTemplate,
		},
		{
			name:            "unknown extension falls back to the plain text code block language",
			fileName:        "data.xyz",
			fileContents:    "some data\n",
			expectedLang:    "text",
			requestTemplate: stage4TestRequestTemplate,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opCfg := newStage4TestConfig()
			opCfg.values["stage4_changes_done_prompt"] = tc.requestTemplate
			logger := &stage4TestLogger{}

			request, response := createStage4ChangesDoneMessages(opCfg, tc.fileName, tc.fileContents, logger)

			if request.Type != llm.UserRequest {
				t.Errorf("request message type = %d, want %d (UserRequest)", request.Type, llm.UserRequest)
			}
			if response.Type != llm.SimulatedAIResponse {
				t.Errorf("response message type = %d, want %d (SimulatedAIResponse)", response.Type, llm.SimulatedAIResponse)
			}

			if request.CacheBreakpoint {
				t.Errorf("request message must not be marked as a cache breakpoint")
			}
			if !response.CacheBreakpoint {
				t.Errorf("response message must be marked as a cache breakpoint")
			}

			wantSubstitution := strings.Contains(tc.requestTemplate, stage4FilenamePlaceholder)
			if wantSubstitution {
				if len(request.Fragments) != 2 {
					t.Fatalf("request must contain exactly 2 fragments, got %d", len(request.Fragments))
				}
				if request.Fragments[0].Type != llm.PlainTextFragment {
					t.Fatalf("request fragment type = %d, want %d (PlainTextFragment)", request.Fragments[0].Type, llm.PlainTextFragment)
				}
				if strings.Contains(request.Fragments[0].Contents, stage4FilenamePlaceholder) {
					t.Errorf("request text still contains the filename placeholder: %q", request.Fragments[0].Contents)
				}
				if !strings.Contains(request.Fragments[0].Contents, tc.fileName) {
					t.Errorf("request text does not contain the substituted filename: %q", request.Fragments[0].Contents)
				}
			} else {
				if len(request.Fragments) != 3 {
					t.Fatalf("request must contain exactly 3 fragments, got %d", len(request.Fragments))
				}
				if request.Fragments[0].Type != llm.PlainTextFragment || request.Fragments[0].Contents != tc.requestTemplate {
					t.Errorf("unexpected first request fragment: type=%d text=%q", request.Fragments[0].Type, request.Fragments[0].Contents)
				}
				fallbackFragment := request.Fragments[1]
				if fallbackFragment.Type != llm.PlainTextFragment {
					t.Fatalf("fallback request fragment type = %d, want %d (PlainTextFragment)", fallbackFragment.Type, llm.PlainTextFragment)
				}
				if !strings.Contains(fallbackFragment.Contents, tc.fileName) {
					t.Errorf("fallback request fragment does not contain the filename: %q", fallbackFragment.Contents)
				}
				if fallbackFragment.FileName != "" {
					t.Errorf("fallback request fragment must not carry a filename field: %q", fallbackFragment.FileName)
				}
			}
			for _, fragment := range request.Fragments {
				if fragment.Type == llm.TaggedFragment || fragment.Type == llm.IndexFragment || fragment.Type == llm.FileFragment {
					t.Errorf("request must not contain tagged fragments, got fragment type %d", fragment.Type)
				}
			}

			if len(response.Fragments) != 1 {
				t.Fatalf("response must contain exactly 1 fragment, got %d", len(response.Fragments))
			}
			_, found := findFileCodeBlockFragment(response)
			if found {
				t.Fatalf("response message must not contain a file code block fragment")
			}
			for _, fragment := range response.Fragments {
				if fragment.Type != llm.PlainTextFragment {
					t.Errorf("response must contain only plain-text fragments, got: %q", fragment.Contents)
				}
			}

			rendered, err := llm.RenderMessagesToAIStrings(nil, []llm.Message{request, response}, "", "")
			if err != nil {
				t.Fatalf("failed to render messages: %v", err)
			}
			assertNoFilenameTags(t, request, rendered[0], "request message")
			assertNoFilenameTags(t, response, rendered[1], "response message")
		})
	}
}

func TestStage4CompletedFilesHistory(t *testing.T) {
	const processPrompt = "Implement the required code for the file: "
	const continuationPrompt = "Continue generating right from the point where it stopped."

	opCfg := newStage4TestConfig()
	logger := &stage4TestLogger{}

	completedFiles := []struct {
		name     string
		contents string
	}{
		{name: "a.go", contents: "package a\n\nfunc A() {}\n"},
		{name: "b.go", contents: "package b\n\nfunc B() {}\n"},
		{name: "c.go", contents: "package c\n\nfunc C() {}\n"},
	}

	baseHistory := []llm.Message{
		llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), "PREFIX"),
		llm.AddPlainTextFragment(llm.NewMessage(llm.SimulatedAIResponse), "prefix acknowledged"),
	}
	baseHistory[len(baseHistory)-1].CacheBreakpoint = true

	baseSnapshot := renderStage4Messages(t, baseHistory)

	history := utils.NewSlice(baseHistory...)
	previousRendered := baseSnapshot

	for _, file := range completedFiles {
		attempt := utils.NewSlice(history...)
		attempt = append(attempt, llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), processPrompt+file.name))
		attempt = append(attempt, llm.SetRawResponse(llm.NewMessage(llm.SimulatedAIResponse), "partial response"))
		attempt = append(attempt, llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), continuationPrompt))

		renderedBefore := renderStage4Messages(t, history)

		request, response := createStage4ChangesDoneMessages(opCfg, file.name, file.contents, logger)
		history = append(history, request, response)

		if len(history) != len(renderedBefore)+2 {
			t.Fatalf("after processing %s: history length = %d, want %d", file.name, len(history), len(renderedBefore)+2)
		}

		renderedAfter := renderStage4Messages(t, history)
		for i, text := range renderedBefore {
			if renderedAfter[i] != text {
				t.Fatalf("after processing %s: prefix message #%d changed:\nGot:\n%s\nWant:\n%s", file.name, i, renderedAfter[i], text)
			}
		}
		previousRendered = renderedAfter

		pairRequest := history[len(history)-2]
		pairResponse := history[len(history)-1]
		if pairRequest.Type != llm.UserRequest {
			t.Errorf("after processing %s: request message type = %d, want %d", file.name, pairRequest.Type, llm.UserRequest)
		}
		if pairRequest.CacheBreakpoint {
			t.Errorf("after processing %s: request message must not be a cache breakpoint", file.name)
		}
		codeBlockFragment, found := findFileCodeBlockFragment(pairRequest)
		if !found {
			t.Fatalf("after processing %s: request message has no file code block fragment", file.name)
		}
		if codeBlockFragment.FileName != file.name || codeBlockFragment.Contents != file.contents {
			t.Errorf("after processing %s: file code block fragment mismatch: got %q/%q, want %q/%q",
				file.name, codeBlockFragment.FileName, codeBlockFragment.Contents, file.name, file.contents)
		}
		if codeBlockFragment.FileNameTags != (utils.TagPair{}) {
			t.Errorf("after processing %s: file code block fragment carries filename tags: %+v", file.name, codeBlockFragment.FileNameTags)
		}

		if pairResponse.Type != llm.SimulatedAIResponse {
			t.Errorf("after processing %s: response message type = %d, want %d", file.name, pairResponse.Type, llm.SimulatedAIResponse)
		}
		if !pairResponse.CacheBreakpoint {
			t.Errorf("after processing %s: response message must be a cache breakpoint", file.name)
		}

		_, found = findFileCodeBlockFragment(pairResponse)
		if found {
			t.Fatalf("after processing %s: response message has file code block fragment", file.name)
		}

		assertNoFilenameTags(t, pairRequest, renderedAfter[len(history)-2], "completed pair request")
		assertNoFilenameTags(t, pairResponse, renderedAfter[len(history)-1], "completed pair response")

		// Temporary processing/continuation messages must not leak into the persistent history
		for _, text := range renderStage4Messages(t, attempt) {
			if strings.Contains(text, continuationPrompt) {
				for _, persistent := range renderedAfter {
					if persistent == text {
						t.Fatalf("after processing %s: continuation message leaked into the persistent history", file.name)
					}
				}
			}
		}
	}

	finalBase := renderStage4Messages(t, history[:len(baseHistory)])
	for i, text := range baseSnapshot {
		if finalBase[i] != text {
			t.Fatalf("inherited prefix message #%d changed:\nGot:\n%s\nWant:\n%s", i, finalBase[i], text)
		}
	}

	inheritedBreakpoints := 0
	for _, message := range history[:len(baseHistory)] {
		if message.CacheBreakpoint {
			inheritedBreakpoints++
		}
	}
	if inheritedBreakpoints != 1 {
		t.Errorf("inherited prefix cache breakpoint count = %d, want 1", inheritedBreakpoints)
	}
	if !history[len(baseHistory)-1].CacheBreakpoint {
		t.Errorf("inherited last message lost its cache breakpoint")
	}

	if len(history) != len(baseHistory)+2*len(completedFiles) {
		t.Fatalf("final history length = %d, want %d", len(history), len(baseHistory)+2*len(completedFiles))
	}

	var accumulated []string
	for _, message := range history[len(baseHistory):] {
		if fragment, found := findFileCodeBlockFragment(message); found {
			accumulated = append(accumulated, fragment.FileName)
		}
	}
	if len(accumulated) != len(completedFiles) {
		t.Fatalf("completed file fragments count = %d, want %d (got %v)", len(accumulated), len(completedFiles), accumulated)
	}
	for i, file := range completedFiles {
		if accumulated[i] != file.name {
			t.Errorf("completed file #%d = %q, want %q", i, accumulated[i], file.name)
		}
	}

	breakpoints := 0
	for _, message := range history {
		if message.CacheBreakpoint {
			breakpoints++
		}
	}
	wantBreakpoints := inheritedBreakpoints + len(completedFiles)
	if breakpoints != wantBreakpoints {
		t.Errorf("cache breakpoint count = %d, want %d (inherited prefix (%d) plus one per completed file (%d))",
			breakpoints, wantBreakpoints, inheritedBreakpoints, len(completedFiles))
	}

	if len(previousRendered) != len(history) {
		t.Fatalf("final rendered count = %d, want %d", len(previousRendered), len(history))
	}
}

func TestStage4TrimsLastBreakpointOnlyAtRequestTime(t *testing.T) {
	opCfg := newStage4TestConfig()
	logger := &stage4TestLogger{}

	completedFiles := []struct {
		name     string
		contents string
	}{
		{name: "a.go", contents: "package a\n\nfunc A() {}\n"},
		{name: "b.go", contents: "package b\n\nfunc B() {}\n"},
		{name: "c.go", contents: "package c\n\nfunc C() {}\n"},
	}

	history := utils.NewSlice(
		llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), "PREFIX"),
	)
	history[len(history)-1].CacheBreakpoint = true

	remaining := utils.NewSlice(completedFiles...)
	var trimDecisions []bool
	for len(remaining) > 0 {
		pendingFile := remaining[0]
		remaining = remaining[1:]
		// The current request is the final one only when no pending files are left
		trimDecisions = append(trimDecisions, len(remaining) < 1)

		request, response := createStage4ChangesDoneMessages(
			opCfg,
			pendingFile.name,
			pendingFile.contents,
			logger,
		)
		history = append(history, request, response)
	}

	finalFileCount := 0
	for _, trimmed := range trimDecisions {
		if trimmed {
			finalFileCount++
		}
	}
	if finalFileCount != 1 {
		t.Fatalf("final file detection count = %d, want 1 (decisions: %v)", finalFileCount, trimDecisions)
	}
	if trimDecisions[len(trimDecisions)-1] != true {
		t.Errorf("last processed file was not detected as final one: %v", trimDecisions)
	}

	breakpoints := 0
	for _, message := range history {
		if message.CacheBreakpoint {
			breakpoints++
		}
	}
	wantBreakpoints := 1 + len(completedFiles)
	if breakpoints != wantBreakpoints {
		t.Errorf("persistent history cache breakpoint count = %d, want %d", breakpoints, wantBreakpoints)
	}

	// The final completed-file response must still carry its own breakpoint marker
	finalResponse := history[len(history)-1]
	if finalResponse.Type != llm.SimulatedAIResponse {
		t.Fatalf("final appended message type = %d, want %d (SimulatedAIResponse)", finalResponse.Type, llm.SimulatedAIResponse)
	}
	if !finalResponse.CacheBreakpoint {
		t.Errorf("cache breakpoint marker of the final completed-file response was removed from the persistent history")
	}
	if _, found := findFileCodeBlockFragment(finalResponse); found {
		t.Errorf("final completed-file fragment contains code block")
	}
}
