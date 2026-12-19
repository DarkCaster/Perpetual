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

// stage4FilenamePlaceholder duplicates the placeholder used inside the stage4
// "changes done" prompt template. The production constant lives in the operation
// configuration (config.K_ImplementFilenameEmbedRx), so it cannot be referenced
// directly from this package without a real configuration file.
const stage4FilenamePlaceholder = "###FILENAME###"

var stage4TestFilenameTags = utils.TagPair{Left: "<filename>", Right: "</filename>"}

// stage4TestRequestTemplate is the default stage4 changes-done prompt template.
const stage4TestRequestTemplate = "Apply the planned changes to the file \"" + stage4FilenamePlaceholder +
	"\". Return the filename enclosed in filename tags, followed by the complete updated file in a single Markdown code block. Include nothing else."

// stage4TestResponseTemplate is the default stage4 changes-done response template.
const stage4TestResponseTemplate = stage4FilePlaceholder

// stage4TestLogger is a no-op logging.ILogger used by the stage4 tests. Panic-level
// methods panic so unexpected internal errors surface as test failures.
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

// stage4TestConfig is a minimal config.Config implementation returning canned values.
type stage4TestConfig struct {
	values map[string]string
	tags   utils.TagPair
}

func newStage4TestConfigs() (*stage4TestConfig, *stage4TestConfig) {
	projectCfg := &stage4TestConfig{
		tags:   stage4TestFilenameTags,
		values: map[string]string{},
	}
	opCfg := &stage4TestConfig{
		tags: stage4TestFilenameTags,
		values: map[string]string{
			"system_prompt":                "You are a highly skilled Go programming language software developer.",
			"system_prompt_ack":            "Understood. I will respond accordingly in my subsequent replies.",
			"stage4_changes_done_prompt":   stage4TestRequestTemplate,
			"stage4_changes_done_response": stage4TestResponseTemplate,
			"filename_embed_rx":            stage4FilenamePlaceholder,
		},
	}
	return projectCfg, opCfg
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

// renderStage4Messages renders each message separately, so a stable rendered prefix can be
// compared between message-history revisions.
func renderStage4Messages(t *testing.T, messages []llm.Message) []string {
	t.Helper()
	if len(messages) < 1 {
		t.Fatalf("cannot render empty message history")
	}
	rendered, err := llm.RenderMessagesToAIStrings(nil, messages)
	if err != nil {
		t.Fatalf("failed to render messages: %v", err)
	}
	if len(rendered) != len(messages) {
		t.Fatalf("rendered messages count mismatch: got %d, want %d", len(rendered), len(messages))
	}
	return rendered
}

func findFileFragment(message llm.Message) (llm.Fragment, bool) {
	for _, fragment := range message.Fragments {
		if fragment.Type == llm.FileFragment {
			return fragment, true
		}
	}
	return llm.Fragment{}, false
}

func TestCreateStage4ChangesDoneMessages(t *testing.T) {
	const fileName = "main.go"
	const fileContents = "package main\n\nfunc main() {\n\tprintln(\"Hello\")\n}\n"

	testCases := []struct {
		name             string
		requestTemplate  string
		responseTemplate string
	}{
		{
			name:             "default templates",
			requestTemplate:  stage4TestRequestTemplate,
			responseTemplate: stage4TestResponseTemplate,
		},
		{
			name:             "response template with surrounding text",
			requestTemplate:  stage4TestRequestTemplate,
			responseTemplate: "Changes applied.\n" + stage4FilePlaceholder + "\nFile is ready.",
		},
		{
			name:             "legacy request template without filename placeholder",
			requestTemplate:  "Apply the planned changes to the file. Return the filename enclosed in filename tags, followed by the complete updated file in a single Markdown code block. Include nothing else.",
			responseTemplate: stage4TestResponseTemplate,
		},
		{
			name:             "legacy response template without file placeholder",
			requestTemplate:  stage4TestRequestTemplate,
			responseTemplate: "Changes applied.",
		},
		{
			name:             "legacy templates without any placeholder",
			requestTemplate:  "Apply the planned changes.",
			responseTemplate: "Done.",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			projectCfg, opCfg := newStage4TestConfigs()
			opCfg.values["stage4_changes_done_prompt"] = tc.requestTemplate
			opCfg.values["stage4_changes_done_response"] = tc.responseTemplate
			logger := &stage4TestLogger{}

			request, response := createStage4ChangesDoneMessages(projectCfg, opCfg, fileName, fileContents, logger)

			// Message types
			if request.Type != llm.UserRequest {
				t.Errorf("request message type = %d, want %d (UserRequest)", request.Type, llm.UserRequest)
			}
			if response.Type != llm.SimulatedAIResponse {
				t.Errorf("response message type = %d, want %d (SimulatedAIResponse)", response.Type, llm.SimulatedAIResponse)
			}

			// Only the assistant response is a cache breakpoint
			if request.CacheBreakpoint {
				t.Errorf("request message must not be marked as a cache breakpoint")
			}
			if !response.CacheBreakpoint {
				t.Errorf("response message must be marked as a cache breakpoint")
			}

			// Request fragments
			wantSubstitution := strings.Contains(tc.requestTemplate, stage4FilenamePlaceholder)
			if wantSubstitution {
				if len(request.Fragments) != 1 {
					t.Fatalf("request must contain exactly 1 fragment, got %d", len(request.Fragments))
				}
				if request.Fragments[0].Type != llm.PlainTextFragment {
					t.Fatalf("request fragment type = %d, want %d (PlainTextFragment)", request.Fragments[0].Type, llm.PlainTextFragment)
				}
				if strings.Contains(request.Fragments[0].Contents, stage4FilenamePlaceholder) {
					t.Errorf("request text still contains the filename placeholder: %q", request.Fragments[0].Contents)
				}
				if !strings.Contains(request.Fragments[0].Contents, fileName) {
					t.Errorf("request text does not contain the substituted filename: %q", request.Fragments[0].Contents)
				}
			} else {
				if len(request.Fragments) != 2 {
					t.Fatalf("request must contain exactly 2 fragments, got %d", len(request.Fragments))
				}
				if request.Fragments[0].Type != llm.PlainTextFragment || request.Fragments[0].Contents != tc.requestTemplate {
					t.Errorf("unexpected first request fragment: type=%d text=%q", request.Fragments[0].Type, request.Fragments[0].Contents)
				}
				indexFragment := request.Fragments[1]
				if indexFragment.Type != llm.IndexFragment {
					t.Fatalf("fallback request fragment type = %d, want %d (IndexFragment)", indexFragment.Type, llm.IndexFragment)
				}
				if indexFragment.FileName != fileName {
					t.Errorf("fallback index fragment filename = %q, want %q", indexFragment.FileName, fileName)
				}
				if indexFragment.FileNameTags != stage4TestFilenameTags {
					t.Errorf("fallback index fragment tags = %+v, want %+v", indexFragment.FileNameTags, stage4TestFilenameTags)
				}
			}

			// Response fragments
			fileFragment, found := findFileFragment(response)
			if !found {
				t.Fatalf("response message does not contain a file fragment")
			}
			if fileFragment.FileName != fileName {
				t.Errorf("file fragment filename = %q, want %q", fileFragment.FileName, fileName)
			}
			if fileFragment.Contents != fileContents {
				t.Errorf("file fragment contents mismatch.\nGot:\n%q\nWant:\n%q", fileFragment.Contents, fileContents)
			}
			if fileFragment.FileNameTags != stage4TestFilenameTags {
				t.Errorf("file fragment tags = %+v, want %+v", fileFragment.FileNameTags, stage4TestFilenameTags)
			}

			// Text around the placeholder
			wantTexts := []string{}
			if textBefore, _, ok := strings.Cut(tc.responseTemplate, stage4FilePlaceholder); ok && textBefore != "" {
				wantTexts = append(wantTexts, textBefore)
			} else if !ok && tc.responseTemplate != "" {
				wantTexts = append(wantTexts, tc.responseTemplate)
			}
			if _, textAfter, ok := strings.Cut(tc.responseTemplate, stage4FilePlaceholder); ok && textAfter != "" {
				wantTexts = append(wantTexts, textAfter)
			}
			var gotTexts []string
			for _, fragment := range response.Fragments {
				if fragment.Type == llm.PlainTextFragment {
					gotTexts = append(gotTexts, fragment.Contents)
				}
			}
			if len(gotTexts) != len(wantTexts) {
				t.Fatalf("response plain-text fragments count = %d, want %d (got %v, want %v)", len(gotTexts), len(wantTexts), gotTexts, wantTexts)
			}
			for i := range wantTexts {
				if gotTexts[i] != wantTexts[i] {
					t.Errorf("response plain-text fragment #%d = %q, want %q", i, gotTexts[i], wantTexts[i])
				}
			}

			// Rendering: tagged filename plus a complete markdown code block
			rendered, err := llm.RenderMessagesToAIStrings(nil, []llm.Message{request, response})
			if err != nil {
				t.Fatalf("failed to render messages: %v", err)
			}
			responseText := rendered[1]
			if !strings.Contains(responseText, stage4TestFilenameTags.Left+fileName+stage4TestFilenameTags.Right) {
				t.Errorf("rendered response does not contain tagged filename:\n%s", responseText)
			}
			if !strings.Contains(responseText, "```go\n") {
				t.Errorf("rendered response does not contain a go code block:\n%s", responseText)
			}
			if !strings.Contains(responseText, fileContents) {
				t.Errorf("rendered response does not contain the complete file contents:\n%s", responseText)
			}
		})
	}
}

func TestStage4CompletedFilesHistory(t *testing.T) {
	const processPrompt = "Implement the required code for the file: "
	const continuationPrompt = "Continue generating right from the point where it stopped."

	projectCfg, opCfg := newStage4TestConfigs()
	logger := &stage4TestLogger{}

	completedFiles := []struct {
		name     string
		contents string
	}{
		{name: "a.go", contents: "package a\n\nfunc A() {}\n"},
		{name: "b.go", contents: "package b\n\nfunc B() {}\n"},
		{name: "c.go", contents: "package c\n\nfunc C() {}\n"},
	}

	// Message history inherited from the previous stages, with a breakpoint on the last message
	baseHistory := []llm.Message{
		llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), "PREFIX"),
		llm.AddPlainTextFragment(llm.NewMessage(llm.SimulatedAIResponse), "prefix acknowledged"),
	}
	baseHistory[len(baseHistory)-1].CacheBreakpoint = true

	baseSnapshot := renderStage4Messages(t, baseHistory)

	history := utils.NewSlice(baseHistory...)
	previousRendered := baseSnapshot

	for _, file := range completedFiles {
		// Temporary per-attempt history: never affects the persistent history
		attempt := utils.NewSlice(history...)
		attempt = append(attempt, llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), processPrompt+file.name))
		attempt = append(attempt, llm.SetRawResponse(llm.NewMessage(llm.SimulatedAIResponse), "partial response"))
		attempt = append(attempt, llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), continuationPrompt))

		renderedBefore := renderStage4Messages(t, history)

		request, response := createStage4ChangesDoneMessages(projectCfg, opCfg, file.name, file.contents, logger)
		history = append(history, request, response)

		// Exactly two messages added per completed file
		if len(history) != len(renderedBefore)+2 {
			t.Fatalf("after processing %s: history length = %d, want %d", file.name, len(history), len(renderedBefore)+2)
		}

		// Previously accumulated messages stay unchanged
		renderedAfter := renderStage4Messages(t, history)
		for i, text := range renderedBefore {
			if renderedAfter[i] != text {
				t.Fatalf("after processing %s: prefix message #%d changed:\nGot:\n%s\nWant:\n%s", file.name, i, renderedAfter[i], text)
			}
		}
		previousRendered = renderedAfter

		// Completed-file pair structure and its own cache breakpoint
		pairRequest := history[len(history)-2]
		pairResponse := history[len(history)-1]
		if pairRequest.Type != llm.UserRequest {
			t.Errorf("after processing %s: request message type = %d, want %d", file.name, pairRequest.Type, llm.UserRequest)
		}
		if pairRequest.CacheBreakpoint {
			t.Errorf("after processing %s: request message must not be a cache breakpoint", file.name)
		}
		if pairResponse.Type != llm.SimulatedAIResponse {
			t.Errorf("after processing %s: response message type = %d, want %d", file.name, pairResponse.Type, llm.SimulatedAIResponse)
		}
		if !pairResponse.CacheBreakpoint {
			t.Errorf("after processing %s: response message must be a cache breakpoint", file.name)
		}
		fileFragment, found := findFileFragment(pairResponse)
		if !found {
			t.Fatalf("after processing %s: response message has no file fragment", file.name)
		}
		if fileFragment.FileName != file.name || fileFragment.Contents != file.contents {
			t.Errorf("after processing %s: file fragment mismatch: got %q/%q, want %q/%q",
				file.name, fileFragment.FileName, fileFragment.Contents, file.name, file.contents)
		}
		if fileFragment.FileNameTags != projectCfg.Tags("filename_tags") {
			t.Errorf("after processing %s: file fragment tags = %+v, want %+v", file.name, fileFragment.FileNameTags, stage4TestFilenameTags)
		}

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

	// Base prefix and breakpoints are preserved intact
	finalBase := renderStage4Messages(t, history[:len(baseHistory)])
	for i, text := range baseSnapshot {
		if finalBase[i] != text {
			t.Fatalf("inherited prefix message #%d changed:\nGot:\n%s\nWant:\n%s", i, finalBase[i], text)
		}
	}
	// The inherited prefix from the previous stages contributes exactly one breakpoint, on its
	// last message. This is accounted for separately so that the expected total breakpoint count
	// below is justified by two explicit assertions instead of a single implicit constant.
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

	// Total message count: inherited prefix plus two messages per completed file
	if len(history) != len(baseHistory)+2*len(completedFiles) {
		t.Fatalf("final history length = %d, want %d", len(history), len(baseHistory)+2*len(completedFiles))
	}

	// Completed files appear exactly once, in processing order. Only the appended completed-file
	// pairs carry file fragments, so this traversal is deliberately restricted to the suffix.
	var accumulated []string
	for _, message := range history[len(baseHistory):] {
		if fragment, found := findFileFragment(message); found {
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

	// Cache breakpoints must be counted over the whole accumulated history: the inherited prefix
	// from the previous stages carries its own breakpoint on its last message, and every completed
	// file adds exactly one breakpoint on its simulated assistant response.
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

	// Sanity check that the previous prefix snapshot matches the tail-agnostic rendered history
	if len(previousRendered) != len(history) {
		t.Fatalf("final rendered count = %d, want %d", len(previousRendered), len(history))
	}
}
