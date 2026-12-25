package op_annotate_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/op_annotate"
	"github.com/DarkCaster/Perpetual/op_project"
	"github.com/DarkCaster/Perpetual/utils"
)

const (
	annotateTestModel = "claude-3-5-sonnet-20241022"

	goodFileMarker   = "ANNOTATE_TEST_GOOD_FILE"
	failedFileMarker = "ANNOTATE_TEST_FAILED_FILE"
	newFileMarker    = "ANNOTATE_TEST_NEW_FILE"

	goodAnnotation = "Updated annotation for the good file."
)

type annotationRecord struct {
	Filename   string `json:"filename"`
	Checksum   string `json:"checksum"`
	Annotation string `json:"annotation"`
}

type annotateProject struct {
	root       string
	perpetual  string
	logger     logging.ILogger
	oldRecords map[string]annotationRecord
}

// These tests deliberately do not use t.Parallel: Run resolves input paths
// relative to the process working directory and reads process-wide settings.
func newAnnotateProject(t *testing.T) *annotateProject {
	t.Helper()

	logger, err := logging.NewSimpleLogger(logging.ErrorLevel)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	root := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("change working directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	perpetual := filepath.Join(root, ".perpetual")
	t.Setenv("PERPETUAL_DIR", perpetual)
	t.Setenv("FALLBACK_TEXT_ENCODING", "windows-1252")

	if err := op_project.Init("test", "go", false, "disabled", "", logger); err != nil {
		t.Fatalf("initialize temporary project: %v", err)
	}

	p := &annotateProject{
		root:       root,
		perpetual:  perpetual,
		logger:     logger,
		oldRecords: make(map[string]annotationRecord),
	}

	p.updateConfig(t, config.ProjectConfigFile, func(values map[string]any) {
		values[config.K_ProjectFilesWhitelist] = []string{`\.go$`}
		values[config.K_ProjectFilesBlacklist] = []string{}
	})
	p.setPromptPattern(t, `^.*$`)

	// Run is invoked as an inner call to avoid loading real user .env files.
	// Supply the lock normally created by the outer operation.
	if err := os.WriteFile(filepath.Join(perpetual, utils.LockFileName), nil, 0644); err != nil {
		t.Fatalf("create project lock: %v", err)
	}

	return p
}

func (p *annotateProject) annotationsPath() string {
	return filepath.Join(p.perpetual, utils.AnnotationsFileName)
}

func (p *annotateProject) updateConfig(t *testing.T, name string, update func(map[string]any)) {
	t.Helper()

	path := filepath.Join(p.perpetual, name)
	var values map[string]any
	if err := utils.LoadJsonFile(path, &values); err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	update(values)
	if err := utils.SaveJsonFile(path, values); err != nil {
		t.Fatalf("save %s: %v", name, err)
	}
}

func (p *annotateProject) setPromptPattern(t *testing.T, pattern string) {
	t.Helper()

	p.updateConfig(t, config.OpAnnotateConfigFile, func(values map[string]any) {
		values[config.K_AnnotateFilePrompts] = [][]string{
			{pattern, "Describe the supplied file.", "Briefly describe the supplied file."},
		}
	})
}

func (p *annotateProject) write(t *testing.T, name, text string) {
	t.Helper()

	path := filepath.Join(p.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("create directory for %s: %v", name, err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func (p *annotateProject) currentRecord(t *testing.T, name, annotation string) annotationRecord {
	t.Helper()

	checksums, err := utils.CalculateFilesChecksums(p.root, []string{name})
	if err != nil {
		t.Fatalf("calculate checksum for %s: %v", name, err)
	}
	return annotationRecord{
		Filename:   name,
		Checksum:   checksums[name],
		Annotation: annotation,
	}
}

func (p *annotateProject) seed(t *testing.T, contents map[string]string) {
	t.Helper()

	checksums := make(map[string]string, len(contents))
	annotations := make(map[string]string, len(contents))
	for name, text := range contents {
		p.write(t, name, text)
		record := p.currentRecord(t, name, "Original annotation for "+name)
		p.oldRecords[name] = record
		checksums[name] = record.Checksum
		annotations[name] = record.Annotation
	}
	if err := utils.SaveAnnotations(p.annotationsPath(), checksums, annotations); err != nil {
		t.Fatalf("seed annotations: %v", err)
	}
}

func (p *annotateProject) run(t *testing.T, wantIncomplete bool, args ...string) {
	t.Helper()

	var panicValue any
	func() {
		defer func() {
			panicValue = recover()
		}()
		allArgs := append([]string{"-c", "off", "-df", "disabled"}, args...)
		op_annotate.Run(allArgs, true, p.logger)
	}()

	if !wantIncomplete {
		if panicValue != nil {
			t.Fatalf("annotate unexpectedly panicked: %v", panicValue)
		}
		return
	}

	if panicValue == nil {
		t.Fatal("expected annotate to report incomplete annotation")
	}
	if !strings.Contains(fmt.Sprint(panicValue), "Not all files were successfully annotated") {
		t.Fatalf("unexpected panic instead of incomplete-annotation report: %v", panicValue)
	}
}

func (p *annotateProject) assertStored(t *testing.T, want map[string]annotationRecord) {
	t.Helper()

	data, err := os.ReadFile(p.annotationsPath())
	if err != nil {
		t.Fatalf("read annotations: %v", err)
	}
	var entries []annotationRecord
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("decode saved annotations: %v", err)
	}

	got := make(map[string]annotationRecord, len(entries))
	for _, entry := range entries {
		if _, duplicate := got[entry.Filename]; duplicate {
			t.Fatalf("duplicate annotation for %s", entry.Filename)
		}
		got[entry.Filename] = entry
	}

	if len(got) != len(want) {
		t.Fatalf("unexpected stored entries:\ngot:  %+v\nwant: %+v", got, want)
	}
	for name, expected := range want {
		if actual, ok := got[name]; !ok || actual != expected {
			t.Errorf("stored entry for %s:\ngot:  %+v\nwant: %+v", name, actual, expected)
		}
	}
}

func (p *annotateProject) assertChanged(t *testing.T, want ...string) {
	t.Helper()

	projectConfig := config.LoadProjectConfig(p.perpetual, p.logger)
	names, _, err := utils.GetProjectFileList(
		p.root,
		p.perpetual,
		projectConfig.RegexpArray(config.K_ProjectFilesWhitelist),
		projectConfig.RegexpArray(config.K_ProjectFilesBlacklist))
	if err != nil {
		t.Fatalf("list project files: %v", err)
	}
	checksums, err := utils.CalculateFilesChecksums(p.root, names)
	if err != nil {
		t.Fatalf("calculate current checksums: %v", err)
	}
	got, err := utils.GetChangedAnnotations(p.annotationsPath(), checksums)
	if err != nil {
		t.Fatalf("find changed annotations: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("files requiring annotation: got %v, want %v", got, want)
	}
}

type annotateMockReply struct {
	Text    string
	Failure string
}

type annotateMock struct {
	mu      sync.Mutex
	calls   map[string]int
	replies map[string]annotateMockReply
}

func newAnnotateMock(t *testing.T, replies map[string]annotateMockReply) (*annotateMock, *httptest.Server) {
	t.Helper()

	mock := &annotateMock{
		calls:   make(map[string]int),
		replies: replies,
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read LLM request: %v", err)
			http.Error(w, "cannot read request", http.StatusBadRequest)
			return
		}

		var marker string
		var reply annotateMockReply
		for candidate, response := range mock.replies {
			if strings.Contains(string(body), candidate) {
				if marker != "" {
					t.Errorf("LLM request contains multiple file markers: %s", body)
					http.Error(w, "ambiguous request", http.StatusBadRequest)
					return
				}
				marker = candidate
				reply = response
			}
		}
		if marker == "" {
			t.Errorf("unexpected LLM request to %s: %s", r.URL.Path, body)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}

		mock.mu.Lock()
		mock.calls[marker]++
		mock.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if reply.Failure == "query" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type": "error",
				"error": map[string]any{
					"type":    "invalid_request_error",
					"message": "deliberate annotation test failure",
				},
			})
			return
		}

		text := reply.Text
		stopReason := "end_turn"
		switch reply.Failure {
		case "max-tokens":
			text = "Incomplete annotation"
			stopReason = "max_tokens"
		case "empty":
			// Nonempty at the API level, but empty after response trimming.
			text = " \n\t "
		}

		var request struct {
			Stream bool `json:"stream"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Errorf("decode LLM request: %v", err)
			http.Error(w, "invalid request JSON", http.StatusBadRequest)
			return
		}
		if request.Stream {
			writeAnnotateStream(w, text, stopReason)
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "msg_annotate_test",
			"type":  "message",
			"role":  "assistant",
			"model": annotateTestModel,
			"content": []map[string]any{
				{"type": "text", "text": text},
			},
			"stop_reason":   stopReason,
			"stop_sequence": nil,
			"usage": map[string]any{
				"input_tokens":                10,
				"output_tokens":               5,
				"cache_creation_input_tokens": 0,
				"cache_read_input_tokens":     0,
			},
		})
	}))
	t.Cleanup(server.Close)

	return mock, server
}

func writeAnnotateStream(w http.ResponseWriter, text, stopReason string) {
	w.Header().Set("Content-Type", "text/event-stream")

	events := []struct {
		name string
		data map[string]any
	}{
		{
			"message_start",
			map[string]any{
				"type": "message_start",
				"message": map[string]any{
					"id":            "msg_annotate_test",
					"type":          "message",
					"role":          "assistant",
					"model":         annotateTestModel,
					"content":       []any{},
					"stop_reason":   nil,
					"stop_sequence": nil,
					"usage": map[string]any{
						"input_tokens":                10,
						"output_tokens":               0,
						"cache_creation_input_tokens": 0,
						"cache_read_input_tokens":     0,
					},
				},
			},
		},
		{
			"content_block_start",
			map[string]any{
				"type":          "content_block_start",
				"index":         0,
				"content_block": map[string]any{"type": "text", "text": ""},
			},
		},
		{
			"content_block_delta",
			map[string]any{
				"type":  "content_block_delta",
				"index": 0,
				"delta": map[string]any{"type": "text_delta", "text": text},
			},
		},
		{
			"content_block_stop",
			map[string]any{"type": "content_block_stop", "index": 0},
		},
		{
			"message_delta",
			map[string]any{
				"type": "message_delta",
				"delta": map[string]any{
					"stop_reason":   stopReason,
					"stop_sequence": nil,
				},
				"usage": map[string]any{"output_tokens": 5},
			},
		},
		{
			"message_stop",
			map[string]any{"type": "message_stop"},
		},
	}

	for _, event := range events {
		data, _ := json.Marshal(event.data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.name, data)
	}
}

func (m *annotateMock) count(marker string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[marker]
}

func (m *annotateMock) total() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	total := 0
	for _, count := range m.calls {
		total += count
	}
	return total
}

type annotateEnvSetting struct {
	value    string
	optional bool
}

// Read setting names and defaults from the bundled examples instead of
// duplicating the provider's complete configuration schema in these tests.
func parseAnnotateEnvSettings(contents string) map[string]annotateEnvSetting {
	result := make(map[string]annotateEnvSetting)

	for line := range strings.SplitSeq(contents, "\n") {
		line = strings.TrimSpace(line)
		optional := strings.HasPrefix(line, "#")
		if optional {
			line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))

		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || !validAnnotateEnvName(key) {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) > 0 && (value[0] == '"' || value[0] == '\'') {
			if end := strings.LastIndexByte(value[1:], value[0]); end >= 0 {
				value = value[1 : end+1]
			}
		} else if comment := strings.Index(value, " #"); comment >= 0 {
			value = strings.TrimSpace(value[:comment])
		}

		setting := annotateEnvSetting{value: value, optional: optional}
		if previous, exists := result[key]; !exists || !setting.optional || previous.optional {
			result[key] = setting
		}
	}

	return result
}

func validAnnotateEnvName(key string) bool {
	if key == "" {
		return false
	}
	for i, c := range key {
		if c == '_' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

func relevantAnnotateEnvName(key string) bool {
	return strings.Contains(key, "ANTHROPIC") ||
		strings.HasPrefix(key, "ANNOTATE_") ||
		strings.HasPrefix(key, "LLM_")
}

func annotateBooleanValue(original string, enabled bool) (string, bool) {
	var value string
	switch strings.ToLower(original) {
	case "true", "false":
		value = strconv.FormatBool(enabled)
	case "0", "1":
		value = "0"
		if enabled {
			value = "1"
		}
	case "yes", "no":
		value = "no"
		if enabled {
			value = "yes"
		}
	case "on", "off":
		value = "off"
		if enabled {
			value = "on"
		}
	case "enabled", "disabled":
		value = "disabled"
		if enabled {
			value = "enabled"
		}
	default:
		return "", false
	}
	if original == strings.ToUpper(original) {
		value = strings.ToUpper(value)
	}
	return value, true
}

func annotateCacheToggle(key string) bool {
	if !strings.Contains(key, "CACHE") && !strings.Contains(key, "CACHING") {
		return false
	}
	for _, numericPart := range []string{
		"MIN_", "MAX_", "_COUNT", "_REPS", "_TTL", "_TOKENS",
		"_SIZE", "_LIMIT", "_THRESHOLD", "_RATIO", "_RETENTION", "_DURATION",
	} {
		if strings.Contains(key, numericPart) {
			return false
		}
	}
	return true
}

func (p *annotateProject) configureMock(
	t *testing.T,
	caching bool,
	replies map[string]annotateMockReply,
) *annotateMock {
	t.Helper()

	mock, server := newAnnotateMock(t, replies)

	settings := make(map[string]annotateEnvSetting)
	for _, example := range op_project.GetEnvExampleCatalogWithVersion("test") {
		for key, setting := range parseAnnotateEnvSettings(example.Content) {
			if !relevantAnnotateEnvName(key) {
				continue
			}
			if previous, exists := settings[key]; !exists || !setting.optional || previous.optional {
				settings[key] = setting
			}
		}
	}

	// Remove inherited provider and per-operation overrides, including overrides
	// that are not present in the example files.
	keys := make(map[string]bool)
	for key := range settings {
		keys[key] = true
	}
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if relevantAnnotateEnvName(key) {
			keys[key] = true
		}
	}
	for key := range keys {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset inherited %s: %v", key, err)
		}
	}

	values := make(map[string]string)
	for key, setting := range settings {
		value := setting.value
		override := false

		switch {
		case strings.Contains(key, "PROVIDER"):
			value, override = "ANTHROPIC", true
		case strings.Contains(key, "_URL"),
			strings.Contains(key, "_URI"),
			strings.Contains(key, "_ENDPOINT"):
			value, override = server.URL, true
		case strings.Contains(key, "API_KEY"),
			strings.Contains(key, "AUTH_TOKEN"),
			strings.Contains(key, "API_TOKEN"),
			strings.HasSuffix(key, "_KEY"):
			value, override = "annotation-test-key", true
		case strings.HasSuffix(key, "_MODEL"),
			strings.HasSuffix(key, "_MODEL_NAME"),
			strings.HasSuffix(key, "_MODEL_ANNOTATE"):
			value, override = annotateTestModel, true
		case strings.Contains(key, "_ON_FAIL"),
			strings.HasSuffix(key, "_RETRIES"),
			strings.HasSuffix(key, "_RETRY_LIMIT"):
			value, override = "1", true
		case annotateCacheToggle(key):
			value, override = annotateBooleanValue(value, caching)
		case strings.Contains(key, "STREAM"):
			value, override = annotateBooleanValue(value, false)
		}

		if !setting.optional || override {
			values[key] = value
		}
	}
	values["LLM_PROVIDER_OP_ANNOTATE"] = "ANTHROPIC"
	values["ANTHROPIC_API_KEY"] = "annotation-test-key"
	values["ANTHROPIC_MODEL"] = annotateTestModel

	// Use the documented annotation-specific cache modes explicitly, so
	// bundled global defaults or TTL values cannot change the requested state.
	values["ANTHROPIC_CACHE_OP_ANNOTATE"] = "0"
	if caching {
		values["ANTHROPIC_CACHE_OP_ANNOTATE"] = "1"
	}

	for key, value := range values {
		t.Setenv(key, value)
	}

	// Keep the default transport's concrete type for clients that clone it.
	// Every connection made through it goes to the local TLS server, even if a
	// client uses its built-in endpoint instead of a configurable base URL.
	oldTransport := http.DefaultTransport
	transport := server.Client().Transport.(*http.Transport).Clone()
	transport.Proxy = nil
	host, _, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("parse mock server address: %v", err)
	}
	transport.TLSClientConfig.ServerName = host
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	http.DefaultTransport = transport
	t.Cleanup(func() {
		http.DefaultTransport = oldTransport
		transport.CloseIdleConnections()
	})

	projectConfig := config.LoadProjectConfig(p.perpetual, p.logger)
	annotateConfig := config.LoadOpAnnotateConfig(p.perpetual, p.logger)
	connector, err := llm.NewLLMConnector(
		op_annotate.OpName,
		annotateConfig.String(config.K_SystemPrompt),
		annotateConfig.String(config.K_SystemPromptAck),
		projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
		llm.GetSimpleRawMessageLogger(p.perpetual))
	if err != nil {
		t.Fatalf("create mock-backed annotation connector: %v", err)
	}
	if actual := connector.GetCachingEnabled(); actual != caching {
		t.Fatalf("connector caching = %v, want %v; check annotation cache override", actual, caching)
	}

	return mock
}

func TestAnnotateSingleFilePreservesOtherChecksums(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		for _, targetChanged := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/targetChanged=%v", mode, targetChanged), func(t *testing.T) {
				p := newAnnotateProject(t)
				p.seed(t, map[string]string{
					"selected.go":  "ANNOTATE_TEST_SELECTED_FILE",
					"other.go":     "original other contents",
					"unchanged.go": "unchanged contents",
				})
				if targetChanged {
					p.write(t, "selected.go", "ANNOTATE_TEST_SELECTED_FILE changed")
				}
				p.write(t, "other.go", "changed other contents")
				p.write(t, "unannotated.go", "new unannotated contents")

				const annotation = "Updated annotation for the selected file."
				mock := p.configureMock(t, false, map[string]annotateMockReply{
					"ANNOTATE_TEST_SELECTED_FILE": {Text: annotation},
				})

				p.run(t, false, "-m", mode, "-i", "selected.go")

				want := maps.Clone(p.oldRecords)
				want["selected.go"] = p.currentRecord(t, "selected.go", annotation)
				p.assertStored(t, want)
				p.assertChanged(t, "other.go", "unannotated.go")
				if got := mock.total(); got != 1 {
					t.Fatalf("LLM requests = %d, want exactly one forced annotation", got)
				}
			})
		}
	}
}

func TestAnnotateFilteredSingleFilePreservesAllChecksums(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		t.Run(mode, func(t *testing.T) {
			p := newAnnotateProject(t)
			p.seed(t, map[string]string{
				"selected.go": "original selected contents",
				"other.go":    "original other contents",
			})
			p.write(t, "selected.go", "changed selected contents")
			p.write(t, "other.go", "changed other contents")
			p.write(t, "unannotated.go", "new contents")

			filter := filepath.Join(p.perpetual, "user-filter.json")
			if err := utils.SaveJsonFile(filter, []string{`^selected\.go$`}); err != nil {
				t.Fatalf("write user filter: %v", err)
			}
			mock := p.configureMock(t, false, nil)

			p.run(t, false, "-m", mode, "-i", "selected.go", "-x", filter)

			p.assertStored(t, p.oldRecords)
			p.assertChanged(t, "other.go", "selected.go", "unannotated.go")
			if got := mock.total(); got != 0 {
				t.Fatalf("LLM requests = %d, want none", got)
			}
		})
	}
}

func newPartialAnnotateProject(t *testing.T) *annotateProject {
	t.Helper()

	p := newAnnotateProject(t)
	p.seed(t, map[string]string{
		"good.go":   "original good contents",
		"failed.go": "original failed contents",
	})
	p.write(t, "good.go", goodFileMarker)
	p.write(t, "failed.go", failedFileMarker)
	p.write(t, "new.go", newFileMarker)
	return p
}

func assertPartialAnnotateState(t *testing.T, p *annotateProject, mock *annotateMock) {
	t.Helper()

	want := maps.Clone(p.oldRecords)
	want["good.go"] = p.currentRecord(t, "good.go", goodAnnotation)
	p.assertStored(t, want)
	p.assertChanged(t, "failed.go", "new.go")

	if got := mock.count(goodFileMarker); got != 1 {
		t.Fatalf("successful file requests = %d, want 1", got)
	}
}

func TestAnnotateMissingPromptPreservesPartialResults(t *testing.T) {
	for _, caching := range []bool{false, true} {
		t.Run(fmt.Sprintf("caching=%v", caching), func(t *testing.T) {
			p := newPartialAnnotateProject(t)
			p.setPromptPattern(t, `^good\.go$`)
			mock := p.configureMock(t, caching, map[string]annotateMockReply{
				goodFileMarker: {Text: goodAnnotation},
			})

			p.run(t, true, "-m", "normal")

			assertPartialAnnotateState(t, p, mock)
			if got := mock.total(); got != 1 {
				t.Fatalf("LLM requests = %d, want only the file with a matching prompt", got)
			}
		})
	}
}

func TestAnnotateTextReadFailurePreservesPartialResults(t *testing.T) {
	for _, caching := range []bool{false, true} {
		t.Run(fmt.Sprintf("caching=%v", caching), func(t *testing.T) {
			p := newPartialAnnotateProject(t)
			p.write(t, "failed.go", string([]byte{0xff}))
			p.write(t, "new.go", string([]byte{0xff}))
			mock := p.configureMock(t, caching, map[string]annotateMockReply{
				goodFileMarker: {Text: goodAnnotation},
			})

			// Raw bytes can be checksummed, but cannot be decoded as UTF-8.
			// An unavailable fallback makes the text-loading failure deterministic.
			t.Setenv("FALLBACK_TEXT_ENCODING", "annotate-test-invalid-encoding")

			p.run(t, true, "-m", "normal")

			assertPartialAnnotateState(t, p, mock)
			if got := mock.total(); got != 1 {
				t.Fatalf("LLM requests = %d, want only the readable file", got)
			}
		})
	}
}

func TestAnnotateLLMFailurePreservesPartialResults(t *testing.T) {
	for _, failure := range []string{"query", "max-tokens", "empty"} {
		t.Run(failure, func(t *testing.T) {
			p := newPartialAnnotateProject(t)
			mock := p.configureMock(t, false, map[string]annotateMockReply{
				goodFileMarker:   {Text: goodAnnotation},
				failedFileMarker: {Failure: failure},
				newFileMarker:    {Failure: failure},
			})

			p.run(t, true, "-m", "normal")

			assertPartialAnnotateState(t, p, mock)
			for _, marker := range []string{failedFileMarker, newFileMarker} {
				if got := mock.count(marker); got < 2 {
					t.Errorf("requests for %s = %d, want exhausted retries with at least two attempts", marker, got)
				}
			}
		})
	}
}

func TestAnnotateSuccessfulModesUpdateAndPruneEntries(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		t.Run(mode, func(t *testing.T) {
			p := newAnnotateProject(t)
			p.seed(t, map[string]string{
				"changed.go":   "original changed contents",
				"unchanged.go": "ANNOTATE_TEST_UNCHANGED_FILE",
				"deleted.go":   "deleted contents",
				"excluded.go":  "excluded contents",
			})
			p.write(t, "changed.go", "ANNOTATE_TEST_CHANGED_FILE")
			p.write(t, "new.go", newFileMarker)
			if err := os.Remove(filepath.Join(p.root, "deleted.go")); err != nil {
				t.Fatalf("remove project file: %v", err)
			}
			p.updateConfig(t, config.ProjectConfigFile, func(values map[string]any) {
				values[config.K_ProjectFilesBlacklist] = []string{`^excluded\.go$`}
			})

			mock := p.configureMock(t, false, map[string]annotateMockReply{
				"ANNOTATE_TEST_CHANGED_FILE":   {Text: "Updated changed annotation."},
				"ANNOTATE_TEST_UNCHANGED_FILE": {Text: "Updated unchanged annotation."},
				newFileMarker:                  {Text: "New file annotation."},
			})

			p.run(t, false, "-m", mode)

			want := map[string]annotationRecord{
				"changed.go":   p.currentRecord(t, "changed.go", "Updated changed annotation."),
				"new.go":       p.currentRecord(t, "new.go", "New file annotation."),
				"unchanged.go": p.oldRecords["unchanged.go"],
			}
			wantRequests := 2
			if mode == "full" {
				want["unchanged.go"] = p.currentRecord(t, "unchanged.go", "Updated unchanged annotation.")
				wantRequests = 3
			}
			p.assertStored(t, want)
			p.assertChanged(t)
			if got := mock.total(); got != wantRequests {
				t.Fatalf("LLM requests = %d, want %d", got, wantRequests)
			}
		})
	}
}

func TestAnnotateNormalWithoutChangesPreservesEntries(t *testing.T) {
	p := newAnnotateProject(t)
	p.seed(t, map[string]string{
		"first.go":  "first contents",
		"second.go": "second contents",
	})
	mock := p.configureMock(t, false, nil)

	p.run(t, false, "-m", "normal")

	p.assertStored(t, p.oldRecords)
	p.assertChanged(t)
	if got := mock.total(); got != 0 {
		t.Fatalf("LLM requests = %d, want none", got)
	}
}

func captureAnnotateStdout(t *testing.T, fn func()) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}
	oldStdout := os.Stdout
	os.Stdout = writer
	defer func() {
		os.Stdout = oldStdout
		_ = writer.Close()
		_ = reader.Close()
	}()

	// Each caller prints at most two filenames, well below pipe capacity.
	fn()

	os.Stdout = oldStdout
	if err := writer.Close(); err != nil {
		t.Fatalf("close stdout writer: %v", err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read captured stdout: %v", err)
	}
	return string(data)
}

func TestAnnotateDryRunDoesNotModifyStorage(t *testing.T) {
	cases := []struct {
		name   string
		single bool
		filter bool
		output string
	}{
		{
			name:   "all-changed",
			output: "other.go\nselected.go\n",
		},
		{
			name:   "single-file",
			single: true,
			output: "selected.go\n",
		},
		{
			name:   "user-filter",
			filter: true,
			output: "other.go\n",
		},
		{
			name:   "filtered-single-file",
			single: true,
			filter: true,
			output: "",
		},
	}

	for _, existingStorage := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("existingStorage=%v/%s", existingStorage, tc.name), func(t *testing.T) {
				p := newAnnotateProject(t)
				p.seed(t, map[string]string{
					"selected.go": "original selected contents",
					"other.go":    "original other contents",
				})
				p.write(t, "selected.go", "changed selected contents")
				p.write(t, "other.go", "changed other contents")

				var before []byte
				if existingStorage {
					var err error
					before, err = os.ReadFile(p.annotationsPath())
					if err != nil {
						t.Fatalf("read original annotation storage: %v", err)
					}
				} else if err := os.Remove(p.annotationsPath()); err != nil {
					t.Fatalf("remove annotation storage: %v", err)
				}

				args := []string{"-m", "dryrun"}
				if tc.single {
					args = append(args, "-i", "selected.go")
				}
				if tc.filter {
					filter := filepath.Join(p.perpetual, "user-filter.json")
					if err := utils.SaveJsonFile(filter, []string{`^selected\.go$`}); err != nil {
						t.Fatalf("write user filter: %v", err)
					}
					args = append(args, "-x", filter)
				}

				// Dry-run must return before even constructing an LLM connector.
				t.Setenv("LLM_PROVIDER_OP_ANNOTATE", "INVALID_DRYRUN_TEST_PROVIDER")
				output := captureAnnotateStdout(t, func() {
					p.run(t, false, args...)
				})
				if output != tc.output {
					t.Fatalf("dry-run output = %q, want %q", output, tc.output)
				}

				after, err := os.ReadFile(p.annotationsPath())
				if !existingStorage {
					if !os.IsNotExist(err) {
						t.Fatalf("dry-run created annotation storage or returned an unexpected error: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("read annotation storage after dry-run: %v", err)
				}
				if !bytes.Equal(before, after) {
					t.Fatal("dry-run modified annotation storage")
				}
			})
		}
	}
}
