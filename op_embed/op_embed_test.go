package op_embed_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/op_embed"
	"github.com/DarkCaster/Perpetual/op_project"
	"github.com/DarkCaster/Perpetual/utils"
)

const (
	embedTestProfile = "OPENAI98461"
	embedTestModel   = "embedding-test-model"
	embedTestToken   = "embedding-test-token"

	embedGoodContents   = "EMBED_TEST_GOOD_FILE"
	embedFailedContents = "EMBED_TEST_FAILED_FILE"
	embedNewContents    = "EMBED_TEST_NEW_FILE"
	embedTestQuestion   = "Find the good implementation."

	embedIncompleteMessage = "Not all files were successfully processed"
)

// Match the field names and serialization tags used by the existing
// MessagePack storage without depending on its unexported entry type.
type embedTestRecord struct {
	Filename string      `json:"filename"`
	Checksum string      `json:"checksum"`
	Vectors  [][]float32 `json:"vectors"`
}

type embedStorageSnapshot struct {
	exists bool
	data   []byte
}

type embedTestProject struct {
	root       string
	perpetual  string
	logger     logging.ILogger
	oldRecords map[string]embedTestRecord
}

// These tests intentionally do not use t.Parallel: the operation reads
// process-wide environment settings and resolves paths from the working directory.
func newEmbedTestProject(t *testing.T) *embedTestProject {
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

	p := &embedTestProject{
		root:       root,
		perpetual:  perpetual,
		logger:     logger,
		oldRecords: make(map[string]embedTestRecord),
	}

	p.updateConfig(t, func(values map[string]any) {
		values[config.K_ProjectFilesWhitelist] = []string{`\.go$`}
		values[config.K_ProjectFilesBlacklist] = []string{}
		values[config.K_ProjectTestFilesBlacklist] = []string{`_test\.go$`}
	})

	// Use an inner call so tests never load real user .env files. Supply the
	// lock normally created by the outer operation.
	if err := os.WriteFile(filepath.Join(perpetual, utils.LockFileName), nil, 0o644); err != nil {
		t.Fatalf("create project lock: %v", err)
	}

	op_embed.ClearCache()
	t.Cleanup(op_embed.ClearCache)

	return p
}

func (p *embedTestProject) storagePath() string {
	return filepath.Join(p.perpetual, utils.EmbeddingsFileName)
}

func (p *embedTestProject) updateConfig(t *testing.T, update func(map[string]any)) {
	t.Helper()

	path := filepath.Join(p.perpetual, config.ProjectConfigFile)
	var values map[string]any
	if err := utils.LoadJsonFile(path, &values); err != nil {
		t.Fatalf("load project config: %v", err)
	}
	update(values)
	if err := utils.SaveJsonFile(path, values); err != nil {
		t.Fatalf("save project config: %v", err)
	}
}

func (p *embedTestProject) write(t *testing.T, name, contents string) {
	t.Helper()

	path := filepath.Join(p.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", name, err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func (p *embedTestProject) currentRecord(t *testing.T, name string, vectors [][]float32) embedTestRecord {
	t.Helper()

	checksums, err := utils.CalculateFilesChecksums(p.root, []string{name})
	if err != nil {
		t.Fatalf("calculate checksum for %s: %v", name, err)
	}

	return embedTestRecord{
		Filename: name,
		Checksum: checksums[name],
		Vectors:  vectors,
	}
}

func (p *embedTestProject) seed(t *testing.T, contents map[string]string) {
	t.Helper()

	names := make([]string, 0, len(contents))
	for name := range contents {
		names = append(names, name)
	}
	slices.Sort(names)

	checksums := make(map[string]string, len(names))
	embeddings := make(map[string][][]float32, len(names))
	for i, name := range names {
		p.write(t, name, contents[name])

		// Use distinct, deterministic old vectors so assertions also detect
		// accidental replacement of vectors belonging to another file.
		vectors := [][]float32{{float32(i+1) / 10, float32(i+2) / 10}}
		record := p.currentRecord(t, name, vectors)
		p.oldRecords[name] = record
		checksums[name] = record.Checksum
		embeddings[name] = record.Vectors
	}
	if err := utils.SaveEmbeddings(p.storagePath(), checksums, embeddings); err != nil {
		t.Fatalf("seed embeddings: %v", err)
	}
}

func (p *embedTestProject) filter(t *testing.T, patterns ...string) string {
	t.Helper()

	path := filepath.Join(p.perpetual, "embed-test-filter.json")
	if err := utils.SaveJsonFile(path, patterns); err != nil {
		t.Fatalf("write user filter: %v", err)
	}
	return path
}

func cloneEmbedTestRecords(source map[string]embedTestRecord) map[string]embedTestRecord {
	result := make(map[string]embedTestRecord, len(source))
	for name, record := range source {
		result[name] = record
	}
	return result
}

func (p *embedTestProject) invoke(args ...string) (panicValue any) {
	defer func() {
		panicValue = recover()
	}()
	op_embed.Run(args, true, p.logger)
	return nil
}

func (p *embedTestProject) run(t *testing.T, wantIncomplete bool, args ...string) {
	t.Helper()

	panicValue := p.invoke(args...)
	if !wantIncomplete {
		if panicValue != nil {
			t.Fatalf("embed unexpectedly panicked: %v", panicValue)
		}
		return
	}

	if panicValue == nil {
		t.Fatal("expected embed to report incomplete processing")
	}
	if !strings.Contains(fmt.Sprint(panicValue), embedIncompleteMessage) {
		t.Fatalf("unexpected panic instead of incomplete-processing report: %v", panicValue)
	}
}

func (p *embedTestProject) assertStored(t *testing.T, want map[string]embedTestRecord) {
	t.Helper()

	var entries []embedTestRecord
	if err := utils.LoadMsgPackFile(p.storagePath(), &entries); err != nil {
		t.Fatalf("read stored embeddings: %v", err)
	}

	got := make(map[string]embedTestRecord, len(entries))
	for _, entry := range entries {
		if _, duplicate := got[entry.Filename]; duplicate {
			t.Fatalf("duplicate embedding entry for %s", entry.Filename)
		}
		got[entry.Filename] = entry
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected stored embeddings:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func (p *embedTestProject) snapshot(t *testing.T) embedStorageSnapshot {
	t.Helper()

	data, err := os.ReadFile(p.storagePath())
	if os.IsNotExist(err) {
		return embedStorageSnapshot{}
	}
	if err != nil {
		t.Fatalf("read storage snapshot: %v", err)
	}
	return embedStorageSnapshot{exists: true, data: data}
}

func (p *embedTestProject) assertStorageUnchanged(t *testing.T, before embedStorageSnapshot) {
	t.Helper()

	after := p.snapshot(t)
	if before.exists != after.exists || !bytes.Equal(before.data, after.data) {
		t.Fatal("embedding storage was created, removed, or modified unexpectedly")
	}
}

func (p *embedTestProject) assertStorageMissing(t *testing.T) {
	t.Helper()

	if snapshot := p.snapshot(t); snapshot.exists {
		t.Fatal("expected embedding storage not to exist")
	}
}

func (p *embedTestProject) assertChanged(t *testing.T, want ...string) {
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

	currentChecksums, err := utils.CalculateFilesChecksums(p.root, names)
	if err != nil {
		t.Fatalf("calculate current checksums: %v", err)
	}
	_, storedChecksums, _, err := utils.GetEmbeddings(p.storagePath(), names)
	if err != nil {
		t.Fatalf("load checksums from embeddings: %v", err)
	}

	got := utils.GetChangedFiles(storedChecksums, currentChecksums)
	if !slices.Equal(got, want) {
		t.Fatalf("files requiring embeddings: got %v, want %v", got, want)
	}
}

func (p *embedTestProject) assertDimensions(t *testing.T, want int, names ...string) {
	t.Helper()

	_, _, dimensions, err := utils.GetEmbeddings(p.storagePath(), names)
	if err != nil {
		t.Fatalf("load embedding dimensions: %v", err)
	}
	if dimensions != want {
		t.Fatalf("stored embedding dimensions = %d, want %d", dimensions, want)
	}
}

type embedMockReply struct {
	Vectors [][]float32
	Failure string
}

type embedMock struct {
	mu      sync.Mutex
	calls   map[string]int
	replies map[string][]embedMockReply
}

func (m *embedMock) count(input string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[input]
}

func (m *embedMock) total() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	total := 0
	for _, count := range m.calls {
		total += count
	}
	return total
}

func (m *embedMock) assertCount(t *testing.T, input string, want int) {
	t.Helper()

	if got := m.count(input); got != want {
		t.Fatalf("requests for %q = %d, want %d", input, got, want)
	}
}

func (m *embedMock) assertTotal(t *testing.T, want int) {
	t.Helper()

	if got := m.total(); got != want {
		t.Fatalf("embedding requests = %d, want %d", got, want)
	}
}

func (p *embedTestProject) configureMock(
	t *testing.T,
	replies map[string][]embedMockReply,
	requestChecks ...func(),
) *embedMock {
	t.Helper()

	mock := &embedMock{
		calls:   make(map[string]int),
		replies: replies,
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()

		if r.Method != http.MethodPost || r.URL.Path != "/v1/embeddings" {
			t.Errorf("unexpected embedding request: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected endpoint", http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+embedTestToken {
			t.Error("unexpected embedding authorization")
			http.Error(w, "unexpected authorization", http.StatusBadRequest)
			return
		}

		var request struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode embedding request: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if request.Model != embedTestModel || len(request.Input) != 1 {
			t.Errorf("unexpected embedding request payload: %+v", request)
			http.Error(w, "unexpected payload", http.StatusBadRequest)
			return
		}

		// Checks run while generation is in progress, before the operation
		// receives this response and can save its completed results.
		for _, check := range requestChecks {
			check()
		}

		input := request.Input[0]
		mock.mu.Lock()
		mock.calls[input]++
		attempt := mock.calls[input]
		sequence := mock.replies[input]
		var reply embedMockReply
		if len(sequence) > 0 {
			reply = sequence[min(attempt-1, len(sequence)-1)]
		}
		mock.mu.Unlock()

		if len(sequence) == 0 {
			t.Errorf("unexpected embedding input: %q", input)
			http.Error(w, "unexpected input", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if reply.Failure == "query" {
			// OpenAI's connector does not apply rate-limit backoff to status
			// 400, keeping exhausted-retry tests deterministic and fast.
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"type":    "invalid_request_error",
					"message": "deliberate embedding test failure",
				},
			})
			return
		}

		vectors := reply.Vectors
		switch reply.Failure {
		case "empty":
			vectors = nil
		case "empty-vector":
			vectors = [][]float32{{}}
		case "":
		default:
			t.Errorf("unknown mock failure: %q", reply.Failure)
			http.Error(w, "unknown mock failure", http.StatusBadRequest)
			return
		}

		data := make([]map[string]any, 0, len(vectors))
		for i, vector := range vectors {
			data = append(data, map[string]any{
				"object":    "embedding",
				"index":     i,
				"embedding": vector,
			})
		}

		if err := json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"model":  embedTestModel,
			"data":   data,
			"usage": map[string]any{
				"prompt_tokens": 2,
				"total_tokens":  2,
			},
		}); err != nil {
			t.Errorf("write embedding response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	// Isolate the numbered profile and any defaults the underlying OpenAI
	// client may read directly. An explicitly empty SOCKS5 address is invalid,
	// so inherited settings must be unset rather than merely set to "".
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if strings.HasPrefix(key, embedTestProfile+"_") || strings.HasPrefix(key, "OPENAI_") {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("unset inherited %s: %v", key, err)
			}
		}
	}

	t.Setenv("LLM_PROVIDER_OP_EMBED", embedTestProfile)
	t.Setenv(embedTestProfile+"_API_KEY", embedTestToken)
	t.Setenv(embedTestProfile+"_MODEL_OP_EMBED", embedTestModel)
	t.Setenv(embedTestProfile+"_BASE_URL", server.URL+"/v1")
	t.Setenv(embedTestProfile+"_ON_FAIL_RETRIES_OP_EMBED", "1")
	t.Setenv(embedTestProfile+"_EMBED_DOC_CHUNK_SIZE", "4096")
	t.Setenv(embedTestProfile+"_EMBED_DOC_CHUNK_OVERLAP", "64")
	t.Setenv(embedTestProfile+"_EMBED_SEARCH_CHUNK_SIZE", "4096")
	t.Setenv(embedTestProfile+"_EMBED_SEARCH_CHUNK_OVERLAP", "64")
	t.Setenv(embedTestProfile+"_EMBED_SCORE_THRESHOLD", "0")

	return mock
}

func newPartialEmbedTestProject(t *testing.T) *embedTestProject {
	t.Helper()

	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"good.go":   "original good contents",
		"failed.go": "original failed contents",
	})
	p.write(t, "good.go", embedGoodContents)
	p.write(t, "failed.go", embedFailedContents)
	p.write(t, "new.go", embedNewContents)
	return p
}

func assertPartialEmbedTestState(t *testing.T, p *embedTestProject, vectors [][]float32) {
	t.Helper()

	want := cloneEmbedTestRecords(p.oldRecords)
	want["good.go"] = p.currentRecord(t, "good.go", vectors)
	p.assertStored(t, want)
	p.assertChanged(t, "failed.go", "new.go")
}

func embedTestModeArgs(t *testing.T, p *embedTestProject, mode string) []string {
	t.Helper()

	args := []string{"-m", mode}
	if mode == "query" {
		p.write(t, "question.md", embedTestQuestion)
		args = append(args, "-i", "question.md", "-s", "1")
	}
	return args
}

func TestEmbedSingleFilePreservesOtherChecksums(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		for _, selectedChanged := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/selectedChanged=%v", mode, selectedChanged), func(t *testing.T) {
				p := newEmbedTestProject(t)
				p.seed(t, map[string]string{
					"selected.go":  "EMBED_TEST_SELECTED_FILE",
					"other.go":     "original other contents",
					"unchanged.go": "unchanged contents",
				})

				selectedContents := "EMBED_TEST_SELECTED_FILE"
				if selectedChanged {
					selectedContents += " changed"
					p.write(t, "selected.go", selectedContents)
				}
				p.write(t, "other.go", "changed other contents")
				p.write(t, "unembedded.go", "new unembedded contents")

				vectors := [][]float32{{0.8, 0.6}}
				mock := p.configureMock(t, map[string][]embedMockReply{
					selectedContents: {{Vectors: vectors}},
				})

				p.run(t, false, "-m", mode, "-i", "selected.go")

				want := cloneEmbedTestRecords(p.oldRecords)
				want["selected.go"] = p.currentRecord(t, "selected.go", vectors)
				p.assertStored(t, want)
				p.assertChanged(t, "other.go", "unembedded.go")
				mock.assertCount(t, selectedContents, 1)
				mock.assertTotal(t, 1)
			})
		}
	}
}

func TestEmbedFilteredSingleFilePreservesAllChecksums(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		t.Run(mode, func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.seed(t, map[string]string{
				"selected.go": "original selected contents",
				"other.go":    "original other contents",
			})
			p.write(t, "selected.go", "changed selected contents")
			p.write(t, "other.go", "changed other contents")
			p.write(t, "unembedded.go", "new contents")

			filter := p.filter(t, `^selected\.go$`)
			mock := p.configureMock(t, nil)
			before := p.snapshot(t)

			p.run(t, false, "-m", mode, "-i", "selected.go", "-x", filter)

			p.assertStorageUnchanged(t, before)
			p.assertStored(t, p.oldRecords)
			p.assertChanged(t, "other.go", "selected.go", "unembedded.go")
			mock.assertTotal(t, 0)
		})
	}
}

func TestEmbedUserFilterPreservesUnprocessedEntries(t *testing.T) {
	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"good.go":    "original good contents",
		"blocked.go": "original blocked contents",
	})
	p.write(t, "good.go", embedGoodContents)
	p.write(t, "blocked.go", "changed blocked contents")
	p.write(t, "newblocked.go", "new blocked contents")

	filter := p.filter(t, `^(blocked|newblocked)\.go$`)
	vectors := [][]float32{{0.8, 0.6}}
	mock := p.configureMock(t, map[string][]embedMockReply{
		embedGoodContents: {{Vectors: vectors}},
	})

	p.run(t, false, "-m", "normal", "-x", filter)

	want := cloneEmbedTestRecords(p.oldRecords)
	want["good.go"] = p.currentRecord(t, "good.go", vectors)
	p.assertStored(t, want)
	p.assertChanged(t, "blocked.go", "newblocked.go")
	mock.assertTotal(t, 1)
}

func TestEmbedTextReadFailurePreservesPartialResults(t *testing.T) {
	for _, mode := range []string{"normal", "query"} {
		t.Run(mode, func(t *testing.T) {
			p := newPartialEmbedTestProject(t)
			p.write(t, "failed.go", string([]byte{0xff}))
			p.write(t, "new.go", string([]byte{0xff}))

			vectors := [][]float32{{0.8, 0.6}}
			mock := p.configureMock(t, map[string][]embedMockReply{
				embedGoodContents: {{Vectors: vectors}},
			})
			args := embedTestModeArgs(t, p, mode)

			// Raw bytes remain readable for checksumming, but text loading
			// cannot decode them with an unavailable fallback encoding.
			t.Setenv("FALLBACK_TEXT_ENCODING", "embed-test-invalid-encoding")

			p.run(t, true, args...)

			assertPartialEmbedTestState(t, p, vectors)
			mock.assertCount(t, embedGoodContents, 1)
			mock.assertCount(t, embedTestQuestion, 0)
			mock.assertTotal(t, 1)
		})
	}
}

func TestEmbedLLMFailurePreservesPartialResults(t *testing.T) {
	for _, mode := range []string{"normal", "query"} {
		for _, failure := range []string{"query", "empty", "empty-vector"} {
			t.Run(mode+"/"+failure, func(t *testing.T) {
				p := newPartialEmbedTestProject(t)
				vectors := [][]float32{{0.8, 0.6}}
				mock := p.configureMock(t, map[string][]embedMockReply{
					embedGoodContents:   {{Vectors: vectors}},
					embedFailedContents: {{Failure: failure}},
					embedNewContents:    {{Failure: failure}},
				})

				p.run(t, true, embedTestModeArgs(t, p, mode)...)

				assertPartialEmbedTestState(t, p, vectors)
				mock.assertCount(t, embedGoodContents, 1)
				for _, input := range []string{embedFailedContents, embedNewContents} {
					if got := mock.count(input); got < 2 {
						t.Errorf("requests for %q = %d, want exhausted retries", input, got)
					}
				}
				// Query mode must report the update failure before attempting
				// similarity search with an incompletely refreshed index.
				mock.assertCount(t, embedTestQuestion, 0)
			})
		}
	}
}

// Removing the last indexed record writes an empty MessagePack index.
// Keep this lifecycle covered: loading that index must not panic, repeated
// empty-source processing must leave it unchanged, and later nonempty content
// must be indexed normally.
func TestEmbedEmptySourcesAreNotIndexed(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{name: "zero-bytes"},
		{name: "spaces", contents: "    "},
		{name: "tabs", contents: "\t\t"},
		{name: "line-breaks", contents: "\r\n\n\r"},
		{name: "mixed-ASCII-whitespace", contents: " \t\r\n\v\f "},
		{
			name: "Unicode-whitespace",
			contents: "\u0085\u00a0\u1680\u2000\u2001\u2002\u2003" +
				"\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
				"\u2028\u2029\u202f\u205f\u3000",
		},
		{
			name:     "decoded-UTF8-BOM-and-whitespace",
			contents: "\ufeff \t\r\n",
		},
	}

	for _, tc := range cases {
		for _, indexed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/indexed=%v", tc.name, indexed), func(t *testing.T) {
				p := newEmbedTestProject(t)
				if indexed {
					p.seed(t, map[string]string{
						"empty.go": "previously nonempty source contents",
					})
				}
				p.write(t, "empty.go", tc.contents)

				const filledContents = "EMBED_TEST_FILLED_AFTER_EMPTY_FILE"
				vectors := [][]float32{{0.8, 0.6}}
				mock := p.configureMock(t, map[string][]embedMockReply{
					filledContents: {{Vectors: vectors}},
				})

				// Empty sources are successfully handled without a request,
				// including when removing the last record in the index.
				p.run(t, false, "-m", "normal")

				if indexed {
					p.assertStored(t, map[string]embedTestRecord{})
					p.assertDimensions(t, 0, "empty.go")
				} else {
					p.assertStorageMissing(t)
				}
				mock.assertTotal(t, 0)

				// No checksum-only or empty-vector marker is stored. The file
				// may be reconsidered, but another run must remain successful
				// and must not modify storage or contact the provider.
				p.assertChanged(t, "empty.go")
				before := p.snapshot(t)
				p.run(t, false, "-m", "normal")
				p.assertStorageUnchanged(t, before)
				mock.assertTotal(t, 0)

				// Once real content appears, normal change detection must
				// generate and store vectors with the current checksum.
				p.write(t, "empty.go", filledContents)
				p.run(t, false, "-m", "normal")
				p.assertStored(t, map[string]embedTestRecord{
					"empty.go": p.currentRecord(t, "empty.go", vectors),
				})
				p.assertChanged(t)
				mock.assertCount(t, filledContents, 1)
				mock.assertTotal(t, 1)
			})
		}
	}
}

func TestEmbedEmptyFilesAreRemovedDuringPartialUpdate(t *testing.T) {
	p := newPartialEmbedTestProject(t)
	p.write(t, "failed.go", "")
	p.write(t, "new.go", " \t\r\n\u2003\u00a0")

	vectors := [][]float32{{0.8, 0.6}}
	mock := p.configureMock(t, map[string][]embedMockReply{
		embedGoodContents: {{Vectors: vectors}},
	})

	p.run(t, false, "-m", "normal")

	// Neither the previously indexed empty file nor the new whitespace-only
	// file may retain a record alongside the successfully generated vectors.
	p.assertStored(t, map[string]embedTestRecord{
		"good.go": p.currentRecord(t, "good.go", vectors),
	})
	p.assertChanged(t, "failed.go", "new.go")
	mock.assertCount(t, embedGoodContents, 1)
	mock.assertTotal(t, 1)
}

func TestEmbedNonemptySourcesAreIndexed(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{
			name:     "surrounded-by-ASCII-whitespace",
			contents: " \t\n" + embedGoodContents + "\n\t ",
		},
		{
			name:     "surrounded-by-Unicode-whitespace",
			contents: "\u00a0\u2003" + embedGoodContents + "\u2028\u3000",
		},
		{
			// A zero-width space is not Unicode whitespace according to
			// strings.TrimSpace and must not be discarded as an empty source.
			name:     "non-whitespace-zero-width-character",
			contents: "\u200b",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.write(t, "source.go", tc.contents)

			vectors := [][]float32{{0.8, 0.6}}
			replies := map[string][]embedMockReply{
				tc.contents: {{Vectors: vectors}},
			}
			// This test checks source classification, not whether the
			// connector's chunking preserves surrounding whitespace.
			replies[strings.TrimSpace(tc.contents)] = []embedMockReply{{Vectors: vectors}}
			mock := p.configureMock(t, replies)

			p.run(t, false, "-m", "normal")

			p.assertStored(t, map[string]embedTestRecord{
				"source.go": p.currentRecord(t, "source.go", vectors),
			})
			p.assertChanged(t)
			mock.assertTotal(t, 1)
		})
	}
}

func TestEmbedEmptySingleFileRespectsSelectionAndFilters(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		for _, filtered := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/filtered=%v", mode, filtered), func(t *testing.T) {
				p := newEmbedTestProject(t)
				p.seed(t, map[string]string{
					"selected.go":  "original selected contents",
					"other.go":     "original other contents",
					"unchanged.go": "unchanged contents",
				})
				p.write(t, "selected.go", " \t\n\u2003")
				p.write(t, "other.go", "changed other contents")
				p.write(t, "unembedded.go", "")

				mock := p.configureMock(t, nil)
				before := p.snapshot(t)
				args := []string{"-m", mode, "-i", "selected.go"}
				if filtered {
					args = append(args, "-x", p.filter(t, `^selected\.go$`))
				}

				p.run(t, false, args...)

				want := cloneEmbedTestRecords(p.oldRecords)
				if filtered {
					// Filtering takes precedence over empty-source handling.
					p.assertStorageUnchanged(t, before)
				} else {
					delete(want, "selected.go")
				}
				p.assertStored(t, want)
				p.assertChanged(t, "other.go", "selected.go", "unembedded.go")
				mock.assertTotal(t, 0)
			})
		}
	}
}

func TestEmbedAllFilesFailDoesNotAdvanceChecksums(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		for _, existingStorage := range []bool{false, true} {
			for _, failure := range []string{"query", "read", "empty", "empty-vector"} {
				name := fmt.Sprintf("%s/existingStorage=%v/%s", mode, existingStorage, failure)
				t.Run(name, func(t *testing.T) {
					p := newEmbedTestProject(t)
					if existingStorage {
						p.seed(t, map[string]string{
							"failed.go": "original failed contents",
						})
					}

					p.write(t, "failed.go", embedFailedContents)
					p.write(t, "new.go", embedNewContents)

					var replies map[string][]embedMockReply
					if failure == "read" {
						p.write(t, "failed.go", string([]byte{0xff}))
						p.write(t, "new.go", string([]byte{0xff}))
					} else {
						replies = map[string][]embedMockReply{
							embedFailedContents: {{Failure: failure}},
							embedNewContents:    {{Failure: failure}},
						}
					}

					mock := p.configureMock(t, replies)
					if failure == "read" {
						t.Setenv("FALLBACK_TEXT_ENCODING", "embed-test-invalid-encoding")
					}
					before := p.snapshot(t)

					p.run(t, true, "-m", mode)

					// Even a full rebuild must preserve the previous on-disk
					// index if every attempted file failed. An absent index
					// must remain absent rather than becoming an empty one.
					p.assertStorageUnchanged(t, before)
					if existingStorage {
						p.assertStored(t, p.oldRecords)
					} else {
						p.assertStorageMissing(t)
					}
					p.assertChanged(t, "failed.go", "new.go")

					if failure == "read" {
						mock.assertTotal(t, 0)
					} else {
						for _, input := range []string{embedFailedContents, embedNewContents} {
							if got := mock.count(input); got < 2 {
								t.Errorf("requests for %q = %d, want exhausted retries", input, got)
							}
						}
					}
				})
			}
		}
	}
}

func TestEmbedRetrySuccessUpdatesVectorsAndChecksumTogether(t *testing.T) {
	for _, failure := range []string{"query", "empty", "empty-vector"} {
		t.Run(failure, func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.seed(t, map[string]string{
				"selected.go": "original selected contents",
			})
			p.write(t, "selected.go", embedGoodContents)

			vectors := [][]float32{{0.8, 0.6}}
			mock := p.configureMock(t, map[string][]embedMockReply{
				embedGoodContents: {
					{Failure: failure},
					{Vectors: vectors},
				},
			})

			p.run(t, false, "-m", "normal")

			p.assertStored(t, map[string]embedTestRecord{
				"selected.go": p.currentRecord(t, "selected.go", vectors),
			})
			p.assertChanged(t)
			mock.assertCount(t, embedGoodContents, 2)

			before := p.snapshot(t)
			p.run(t, false, "-m", "normal")
			p.assertStorageUnchanged(t, before)
			mock.assertTotal(t, 2)
		})
	}
}

func TestEmbedFirstRunSavesOnlySuccessfulResults(t *testing.T) {
	for _, secondFails := range []bool{false, true} {
		t.Run(fmt.Sprintf("secondFails=%v", secondFails), func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.write(t, "good.go", embedGoodContents)
			p.write(t, "new.go", embedNewContents)
			p.assertStorageMissing(t)

			goodVectors := [][]float32{{0.8, 0.6}}
			newVectors := [][]float32{{0.6, 0.8}}
			newReply := embedMockReply{Vectors: newVectors}
			if secondFails {
				newReply = embedMockReply{Failure: "query"}
			}
			mock := p.configureMock(t, map[string][]embedMockReply{
				embedGoodContents: {{Vectors: goodVectors}},
				embedNewContents:  {newReply},
			})

			p.run(t, secondFails, "-m", "normal")

			want := map[string]embedTestRecord{
				"good.go": p.currentRecord(t, "good.go", goodVectors),
			}
			if secondFails {
				p.assertChanged(t, "new.go")
			} else {
				want["new.go"] = p.currentRecord(t, "new.go", newVectors)
				p.assertChanged(t)
			}
			p.assertStored(t, want)
			p.assertDimensions(t, 2, "good.go", "new.go")
			mock.assertCount(t, embedGoodContents, 1)
			if secondFails {
				if got := mock.count(embedNewContents); got < 2 {
					t.Fatalf("failed new file requests = %d, want exhausted retries", got)
				}
			} else {
				mock.assertTotal(t, 2)
			}
		})
	}
}

func TestEmbedSuccessfulModesUpdateAndPruneEntries(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		t.Run(mode, func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.seed(t, map[string]string{
				"changed.go":   "original changed contents",
				"unchanged.go": "EMBED_TEST_UNCHANGED_FILE",
				"deleted.go":   "deleted contents",
				"excluded.go":  "excluded contents",
			})
			p.write(t, "changed.go", "EMBED_TEST_CHANGED_FILE")
			p.write(t, "new.go", embedNewContents)
			if err := os.Remove(filepath.Join(p.root, "deleted.go")); err != nil {
				t.Fatalf("remove project file: %v", err)
			}
			p.updateConfig(t, func(values map[string]any) {
				values[config.K_ProjectFilesBlacklist] = []string{`^excluded\.go$`}
			})

			changedVectors := [][]float32{{0.8, 0.6}}
			unchangedVectors := [][]float32{{0.6, 0.8}}
			newVectors := [][]float32{{0.9, 0.1}}
			mock := p.configureMock(t, map[string][]embedMockReply{
				"EMBED_TEST_CHANGED_FILE":   {{Vectors: changedVectors}},
				"EMBED_TEST_UNCHANGED_FILE": {{Vectors: unchangedVectors}},
				embedNewContents:            {{Vectors: newVectors}},
			})

			p.run(t, false, "-m", mode)

			want := map[string]embedTestRecord{
				"changed.go":   p.currentRecord(t, "changed.go", changedVectors),
				"new.go":       p.currentRecord(t, "new.go", newVectors),
				"unchanged.go": p.oldRecords["unchanged.go"],
			}
			wantRequests := 2
			if mode == "full" {
				want["unchanged.go"] = p.currentRecord(t, "unchanged.go", unchangedVectors)
				wantRequests = 3
			}
			p.assertStored(t, want)
			p.assertChanged(t)
			mock.assertTotal(t, wantRequests)
		})
	}
}

func TestEmbedNormalWithoutChangesPreservesEntries(t *testing.T) {
	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"first.go":  "first contents",
		"second.go": "second contents",
	})
	mock := p.configureMock(t, nil)
	before := p.snapshot(t)

	p.run(t, false, "-m", "normal")

	p.assertStorageUnchanged(t, before)
	p.assertStored(t, p.oldRecords)
	p.assertChanged(t)
	mock.assertTotal(t, 0)
}

var embedCorruptIndexFixtures = []struct {
	name string
	data []byte
}{
	// 0xc1 is reserved in MessagePack.
	{name: "malformed", data: []byte{0xc1}},
	// A one-element array header without its required element.
	{name: "truncated", data: []byte{0x91}},
}

func TestEmbedFullRebuildWithCorruptStorage(t *testing.T) {
	outcomes := []struct {
		name       string
		failGood   bool
		failSecond bool
	}{
		{name: "success"},
		{name: "partial-failure", failSecond: true},
		{name: "all-failed", failGood: true, failSecond: true},
	}

	for _, fixture := range embedCorruptIndexFixtures {
		for _, outcome := range outcomes {
			t.Run(fixture.name+"/"+outcome.name, func(t *testing.T) {
				p := newEmbedTestProject(t)
				p.seed(t, map[string]string{
					"good.go":     "original good contents",
					"second.go":   "original second contents",
					"filtered.go": "filtered contents",
				})
				p.assertDimensions(t, 2, "good.go", "second.go", "filtered.go")
				p.write(t, "good.go", embedGoodContents)
				p.write(t, "second.go", embedNewContents)
				filter := p.filter(t, `^filtered\.go$`)

				if err := os.WriteFile(p.storagePath(), fixture.data, 0o644); err != nil {
					t.Fatalf("write corrupt index: %v", err)
				}
				before := p.snapshot(t)

				// A rebuild must determine dimensionality from its own results,
				// independently of the previous index and its readability.
				goodVectors := [][]float32{{0.2, 0.3, 0.4}}
				secondVectors := [][]float32{{0.5, 0.6, 0.7}}
				goodReply := embedMockReply{Vectors: goodVectors}
				secondReply := embedMockReply{Vectors: secondVectors}
				if outcome.failGood {
					goodReply = embedMockReply{Failure: "query"}
				}
				if outcome.failSecond {
					secondReply = embedMockReply{Failure: "query"}
				}

				mock := p.configureMock(t, map[string][]embedMockReply{
					embedGoodContents: {goodReply},
					embedNewContents:  {secondReply},
				}, func() {
					// Check during generation, before the operation can save
					// replacement data. Do not call Fatalf in the HTTP handler.
					data, err := os.ReadFile(p.storagePath())
					if err != nil {
						t.Errorf("old index unavailable during rebuild: %v", err)
						return
					}
					if !bytes.Equal(data, before.data) {
						t.Error("corrupt index changed before rebuild processing finished")
					}
				})

				p.run(t, outcome.failGood || outcome.failSecond,
					"-m", "full", "-x", filter)

				if outcome.failGood && outcome.failSecond {
					// Failing to regenerate anything must preserve even an
					// unreadable index byte-for-byte.
					p.assertStorageUnchanged(t, before)
				} else {
					want := make(map[string]embedTestRecord)
					wantChanged := []string{"filtered.go"}
					if outcome.failGood {
						wantChanged = append(wantChanged, "good.go")
					} else {
						want["good.go"] = p.currentRecord(t, "good.go", goodVectors)
					}
					if outcome.failSecond {
						wantChanged = append(wantChanged, "second.go")
					} else {
						want["second.go"] = p.currentRecord(t, "second.go", secondVectors)
					}
					slices.Sort(wantChanged)

					p.assertStored(t, want)
					p.assertDimensions(t, 3, "good.go", "second.go", "filtered.go")
					p.assertChanged(t, wantChanged...)
				}

				wantGoodRequests := 1
				if outcome.failGood {
					wantGoodRequests = 2
				}
				wantSecondRequests := 1
				if outcome.failSecond {
					wantSecondRequests = 2
				}
				mock.assertCount(t, embedGoodContents, wantGoodRequests)
				mock.assertCount(t, embedNewContents, wantSecondRequests)
				mock.assertCount(t, "filtered contents", 0)
				mock.assertTotal(t, wantGoodRequests+wantSecondRequests)
			})
		}
	}
}

func TestEmbedFullRebuildReplacesCorruptStorageWithEmptyIndex(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		filters []string
	}{
		{
			name: "only-empty-sources",
			files: map[string]string{
				"empty.go":      "",
				"whitespace.go": " \t\r\n\u00a0\u2003",
			},
		},
		{
			name: "no-project-files",
		},
		{
			name: "all-project-files-filtered",
			files: map[string]string{
				"filtered.go": "contents excluded from the rebuild",
			},
			filters: []string{`^filtered\.go$`},
		},
	}

	for _, fixture := range embedCorruptIndexFixtures {
		for _, tc := range cases {
			t.Run(fixture.name+"/"+tc.name, func(t *testing.T) {
				p := newEmbedTestProject(t)
				names := make([]string, 0, len(tc.files))
				for name, contents := range tc.files {
					p.write(t, name, contents)
					names = append(names, name)
				}
				slices.Sort(names)

				if err := os.WriteFile(p.storagePath(), fixture.data, 0o644); err != nil {
					t.Fatalf("write corrupt index: %v", err)
				}
				mock := p.configureMock(t, nil)

				args := []string{"-m", "full"}
				if len(tc.filters) > 0 {
					args = append(args, "-x", p.filter(t, tc.filters...))
				}
				p.run(t, false, args...)

				// Preserve the existing empty-rebuild policy: successfully
				// handling empty sources or having no selected work may
				// replace the previous index with a valid empty index.
				p.assertStored(t, map[string]embedTestRecord{})
				p.assertDimensions(t, 0, names...)
				p.assertChanged(t, names...)
				mock.assertTotal(t, 0)
			})
		}
	}
}

func TestEmbedCorruptStorageRequiresFullRebuild(t *testing.T) {
	modes := []struct {
		name   string
		mode   string
		single bool
	}{
		{name: "normal", mode: "normal"},
		{name: "normal-single-file", mode: "normal", single: true},
		{name: "dryrun", mode: "dryrun"},
		{name: "dryrun-single-file", mode: "dryrun", single: true},
		{name: "query", mode: "query"},
		{name: "full-single-file", mode: "full", single: true},
	}

	for _, fixture := range embedCorruptIndexFixtures {
		for _, tc := range modes {
			t.Run(fixture.name+"/"+tc.name, func(t *testing.T) {
				p := newEmbedTestProject(t)
				p.write(t, "selected.go", embedGoodContents)
				args := embedTestModeArgs(t, p, tc.mode)
				if tc.single {
					args = append(args, "-i", "selected.go")
				}

				if err := os.WriteFile(p.storagePath(), fixture.data, 0o644); err != nil {
					t.Fatalf("write corrupt index: %v", err)
				}
				before := p.snapshot(t)
				mock := p.configureMock(t, nil)

				var panicValue any
				output := captureEmbedTestStdout(t, func() {
					panicValue = p.invoke(args...)
				})

				if panicValue == nil ||
					!strings.Contains(fmt.Sprint(panicValue), "Failed to load embeddings:") {
					t.Fatalf("expected index-loading failure, got %v", panicValue)
				}
				if output != "" {
					t.Fatalf("index-loading failure produced stdout: %q", output)
				}
				p.assertStorageUnchanged(t, before)
				mock.assertTotal(t, 0)
			})
		}
	}
}

func TestEmbedFullRebuildAllowsDimensionChange(t *testing.T) {
	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"changed.go":   "original changed contents",
		"unchanged.go": "EMBED_TEST_UNCHANGED_FILE",
	})
	p.write(t, "changed.go", embedGoodContents)
	p.assertDimensions(t, 2, "changed.go", "unchanged.go")

	changedVectors := [][]float32{{0.2, 0.3, 0.4}}
	unchangedVectors := [][]float32{{0.5, 0.6, 0.7}}
	mock := p.configureMock(t, map[string][]embedMockReply{
		embedGoodContents:           {{Vectors: changedVectors}},
		"EMBED_TEST_UNCHANGED_FILE": {{Vectors: unchangedVectors}},
	})

	p.run(t, false, "-m", "full")

	p.assertStored(t, map[string]embedTestRecord{
		"changed.go":   p.currentRecord(t, "changed.go", changedVectors),
		"unchanged.go": p.currentRecord(t, "unchanged.go", unchangedVectors),
	})
	p.assertDimensions(t, 3, "changed.go", "unchanged.go")
	p.assertChanged(t)
	mock.assertTotal(t, 2)
}

func TestEmbedFullRebuildDoesNotRetainFailedOrFilteredEntries(t *testing.T) {
	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"good.go":     embedGoodContents,
		"failed.go":   embedFailedContents,
		"filtered.go": "filtered contents",
	})

	vectors := [][]float32{{0.2, 0.3, 0.4}}
	mock := p.configureMock(t, map[string][]embedMockReply{
		embedGoodContents:   {{Vectors: vectors}},
		embedFailedContents: {{Failure: "query"}},
	})
	filter := p.filter(t, `^filtered\.go$`)

	p.run(t, true, "-m", "full", "-x", filter)

	// Full rebuilds must not preserve incompatible old vectors merely to
	// retain failed or filtered records.
	p.assertStored(t, map[string]embedTestRecord{
		"good.go": p.currentRecord(t, "good.go", vectors),
	})
	p.assertDimensions(t, 3, "good.go", "failed.go", "filtered.go")
	p.assertChanged(t, "failed.go", "filtered.go")
	mock.assertCount(t, embedGoodContents, 1)
	mock.assertCount(t, "filtered contents", 0)
	if got := mock.count(embedFailedContents); got < 2 {
		t.Fatalf("failed file requests = %d, want exhausted retries", got)
	}
}

func TestEmbedFullRebuildKeepsStorageUntilReplacement(t *testing.T) {
	for _, partialFailure := range []bool{false, true} {
		t.Run(fmt.Sprintf("partialFailure=%v", partialFailure), func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.seed(t, map[string]string{
				"good.go":   "original good contents",
				"second.go": "original second contents",
			})
			p.write(t, "good.go", embedGoodContents)
			p.write(t, "second.go", embedNewContents)
			before := p.snapshot(t)

			goodVectors := [][]float32{{0.2, 0.3, 0.4}}
			secondVectors := [][]float32{{0.5, 0.6, 0.7}}
			secondReply := embedMockReply{Vectors: secondVectors}
			if partialFailure {
				secondReply = embedMockReply{Failure: "query"}
			}
			mock := p.configureMock(t, map[string][]embedMockReply{
				embedGoodContents: {{Vectors: goodVectors}},
				embedNewContents:  {secondReply},
			}, func() {
				// This callback runs in the HTTP handler: use Errorf rather
				// than Fatalf so a failure cannot terminate its goroutine.
				data, err := os.ReadFile(p.storagePath())
				if err != nil {
					t.Errorf("old storage unavailable during full rebuild: %v", err)
					return
				}
				if !bytes.Equal(data, before.data) {
					t.Error("old storage changed before full rebuild processing finished")
				}
			})

			p.run(t, partialFailure, "-m", "full")

			// Replacement must contain only this rebuild's results, even
			// when a failed file still had valid old vectors on disk.
			want := map[string]embedTestRecord{
				"good.go": p.currentRecord(t, "good.go", goodVectors),
			}
			if partialFailure {
				p.assertChanged(t, "second.go")
				mock.assertCount(t, embedNewContents, 2)
			} else {
				want["second.go"] = p.currentRecord(t, "second.go", secondVectors)
				p.assertChanged(t)
				mock.assertCount(t, embedNewContents, 1)
			}
			p.assertStored(t, want)
			p.assertDimensions(t, 3, "good.go", "second.go")
			mock.assertCount(t, embedGoodContents, 1)
		})
	}
}

func TestEmbedFullRebuildCanSaveEmptyIndex(t *testing.T) {
	cases := []struct {
		name           string
		files          map[string]string
		filters        []string
		wantIncomplete bool
	}{
		{
			name: "only-empty-sources",
			files: map[string]string{
				"empty.go":      "",
				"whitespace.go": " \t\r\n\u00a0\u2003",
			},
		},
		{
			name: "empty-source-and-failed-generation",
			files: map[string]string{
				"empty.go":  " \t\u3000",
				"failed.go": embedFailedContents,
			},
			wantIncomplete: true,
		},
		{
			name: "no-project-files",
		},
		{
			name: "all-project-files-filtered",
			files: map[string]string{
				"filtered.go": "contents excluded from the rebuild",
			},
			filters: []string{`^filtered\.go$`},
		},
	}

	for _, tc := range cases {
		for _, existingStorage := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/existingStorage=%v", tc.name, existingStorage), func(t *testing.T) {
				p := newEmbedTestProject(t)
				if existingStorage {
					p.seed(t, map[string]string{
						"obsolete.go": "previously indexed contents",
					})
					if err := os.Remove(filepath.Join(p.root, "obsolete.go")); err != nil {
						t.Fatalf("remove obsolete source file: %v", err)
					}
				}

				names := make([]string, 0, len(tc.files))
				for name, contents := range tc.files {
					p.write(t, name, contents)
					names = append(names, name)
				}
				slices.Sort(names)

				var replies map[string][]embedMockReply
				if tc.wantIncomplete {
					replies = map[string][]embedMockReply{
						embedFailedContents: {{Failure: "query"}},
					}
				}
				mock := p.configureMock(t, replies)

				args := []string{"-m", "full"}
				if len(tc.filters) > 0 {
					args = append(args, "-x", p.filter(t, tc.filters...))
				}
				p.run(t, tc.wantIncomplete, args...)

				// Handling an empty file is successful progress, not a
				// generation failure. A rebuild with no selected files is
				// also allowed to replace obsolete storage with an empty index.
				p.assertStored(t, map[string]embedTestRecord{})
				p.assertDimensions(t, 0, names...)
				p.assertChanged(t, names...)

				if tc.wantIncomplete {
					mock.assertCount(t, embedFailedContents, 2)
					mock.assertTotal(t, 2)
				} else {
					mock.assertTotal(t, 0)
				}
			})
		}
	}
}

func assertEmbedRebuildDiagnostic(t *testing.T, panicValue any, details ...string) {
	t.Helper()

	if panicValue == nil {
		t.Fatal("expected dimension validation to panic")
	}
	message := fmt.Sprint(panicValue)
	for _, fragment := range append([]string{"embed -m full"}, details...) {
		if !strings.Contains(message, fragment) {
			t.Errorf("diagnostic %q does not contain %q", message, fragment)
		}
	}
	if strings.Contains(message, "-f") {
		t.Errorf("diagnostic recommends the obsolete -f flag: %q", message)
	}
}

func TestEmbedRejectsInconsistentStoredDimensions(t *testing.T) {
	for _, mode := range []string{"normal", "dryrun", "query", "full"} {
		t.Run(mode, func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.seed(t, map[string]string{
				"selected.go": "original selected contents",
				"other.go":    "original other contents",
			})
			if err := utils.SaveEmbeddings(
				p.storagePath(),
				map[string]string{
					"selected.go": p.oldRecords["selected.go"].Checksum,
					"other.go":    p.oldRecords["other.go"].Checksum,
				},
				map[string][][]float32{
					"selected.go": {{0.2, 0.3, 0.4}},
					"other.go":    {{0.8, 0.6}},
				},
			); err != nil {
				t.Fatalf("write index with inconsistent dimensions: %v", err)
			}

			args := embedTestModeArgs(t, p, mode)
			if mode == "full" {
				// FULL with -i is not a full rebuild and must validate the
				// existing index rather than silently discarding it.
				args = append(args, "-i", "selected.go")
			}
			before := p.snapshot(t)
			mock := p.configureMock(t, nil)

			panicValue := p.invoke(args...)
			assertEmbedRebuildDiagnostic(t, panicValue, "Vectors dimensions inconsistency")
			p.assertStorageUnchanged(t, before)
			mock.assertTotal(t, 0)
		})
	}
}

func TestEmbedRejectsDimensionChangeOutsideFullRebuild(t *testing.T) {
	for _, mode := range []string{"normal", "full"} {
		t.Run(mode, func(t *testing.T) {
			p := newEmbedTestProject(t)
			p.seed(t, map[string]string{
				"selected.go": "original selected contents",
				"other.go":    "original other contents",
			})
			p.write(t, "selected.go", embedGoodContents)
			mock := p.configureMock(t, map[string][]embedMockReply{
				embedGoodContents: {{Vectors: [][]float32{{0.2, 0.3, 0.4}}}},
			})
			before := p.snapshot(t)

			// Even with "-m full", "-i" selects a single file rather than a
			// full rebuild, so the old index's dimensionality remains binding.
			panicValue := p.invoke("-m", mode, "-i", "selected.go")
			assertEmbedRebuildDiagnostic(t, panicValue,
				"Vector dimensions mismatch",
				"selected.go",
				"expected 2, got 3",
			)

			p.assertStorageUnchanged(t, before)
			p.assertStored(t, p.oldRecords)
			p.assertChanged(t, "selected.go")
			mock.assertTotal(t, 1)
		})
	}
}

func captureEmbedTestStdout(t *testing.T, fn func()) string {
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

	type captureResult struct {
		data []byte
		err  error
	}
	done := make(chan captureResult, 1)
	go func() {
		data, err := io.ReadAll(reader)
		done <- captureResult{data: data, err: err}
	}()

	fn()

	os.Stdout = oldStdout
	if err := writer.Close(); err != nil {
		t.Fatalf("close stdout writer: %v", err)
	}
	result := <-done
	if result.err != nil {
		t.Fatalf("read captured stdout: %v", result.err)
	}
	return string(result.data)
}

func TestEmbedDryRunDoesNotModifyStorage(t *testing.T) {
	cases := []struct {
		name   string
		single bool
		filter bool
		empty  bool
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
		{
			name:   "all-empty",
			empty:  true,
			output: "other.go\nselected.go\n",
		},
		{
			name:   "empty-single-file",
			single: true,
			empty:  true,
			output: "selected.go\n",
		},
		{
			name:   "empty-user-filter",
			filter: true,
			empty:  true,
			output: "other.go\n",
		},
		{
			name:   "filtered-empty-single-file",
			single: true,
			filter: true,
			empty:  true,
			output: "",
		},
	}

	for _, existingStorage := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("existingStorage=%v/%s", existingStorage, tc.name), func(t *testing.T) {
				p := newEmbedTestProject(t)
				p.seed(t, map[string]string{
					"selected.go": "original selected contents",
					"other.go":    "original other contents",
				})
				selectedContents := "changed selected contents"
				otherContents := "changed other contents"
				if tc.empty {
					selectedContents = ""
					otherContents = " \t\r\n\u2003"
				}
				p.write(t, "selected.go", selectedContents)
				p.write(t, "other.go", otherContents)
				if !existingStorage {
					if err := os.Remove(p.storagePath()); err != nil {
						t.Fatalf("remove embedding storage: %v", err)
					}
				}

				mock := p.configureMock(t, nil)
				before := p.snapshot(t)
				args := []string{"-m", "dryrun"}
				if tc.single {
					args = append(args, "-i", "selected.go")
				}
				if tc.filter {
					args = append(args, "-x", p.filter(t, `^selected\.go$`))
				}

				output := captureEmbedTestStdout(t, func() {
					p.run(t, false, args...)
				})

				if output != tc.output {
					t.Fatalf("dry-run output = %q, want %q", output, tc.output)
				}
				p.assertStorageUnchanged(t, before)
				mock.assertTotal(t, 0)
			})
		}
	}
}

func TestEmbedQueryUpdatesIndexAndPreservesFilteredChecksums(t *testing.T) {
	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"good.go":        "original good contents",
		"blocked.go":     "original blocked contents",
		"helper_test.go": "original test contents",
		"unchanged.go":   "unchanged contents",
	})
	p.write(t, "good.go", embedGoodContents)
	p.write(t, "blocked.go", "changed blocked contents")
	p.write(t, "helper_test.go", "changed test contents")
	p.write(t, "new.go", embedNewContents)
	p.write(t, "question.md", embedTestQuestion)

	goodVectors := [][]float32{{1, 0}}
	newVectors := [][]float32{{0, 1}}
	mock := p.configureMock(t, map[string][]embedMockReply{
		embedGoodContents: {{Vectors: goodVectors}},
		embedNewContents:  {{Vectors: newVectors}},
		embedTestQuestion: {{Vectors: goodVectors}},
	})
	filter := p.filter(t, `^blocked\.go$`)

	output := captureEmbedTestStdout(t, func() {
		p.run(t, false,
			"-m", "query",
			"-i", "question.md",
			"-s", "1",
			"-u",
			"-x", filter,
		)
	})

	if output != "good.go\n" {
		t.Fatalf("query output = %q, want %q", output, "good.go\n")
	}

	want := cloneEmbedTestRecords(p.oldRecords)
	want["good.go"] = p.currentRecord(t, "good.go", goodVectors)
	want["new.go"] = p.currentRecord(t, "new.go", newVectors)
	p.assertStored(t, want)
	p.assertChanged(t, "blocked.go", "helper_test.go")

	// In query mode "-i" names the question file, not a single project file
	// to embed. Both unfiltered changed source files must be updated.
	mock.assertCount(t, embedGoodContents, 1)
	mock.assertCount(t, embedNewContents, 1)
	mock.assertCount(t, embedTestQuestion, 1)
	mock.assertTotal(t, 3)
}

func TestEmbedQueryExcludesEmptySources(t *testing.T) {
	for _, indexedEmptyFile := range []bool{false, true} {
		for _, retainNonemptyFile := range []bool{false, true} {
			name := fmt.Sprintf("indexedEmptyFile=%v/retainNonemptyFile=%v",
				indexedEmptyFile, retainNonemptyFile)
			t.Run(name, func(t *testing.T) {
				p := newEmbedTestProject(t)
				seedContents := make(map[string]string)
				if indexedEmptyFile {
					seedContents["empty.go"] = "previously nonempty contents"
				}
				if retainNonemptyFile {
					seedContents["good.go"] = "unchanged searchable contents"
				}
				if len(seedContents) > 0 {
					p.seed(t, seedContents)
				}
				p.write(t, "empty.go", " \t\r\n\u2003")
				p.write(t, "question.md", embedTestQuestion)

				var replies map[string][]embedMockReply
				if retainNonemptyFile {
					replies = map[string][]embedMockReply{
						embedTestQuestion: {{Vectors: p.oldRecords["good.go"].Vectors}},
					}
				}
				mock := p.configureMock(t, replies)

				output := captureEmbedTestStdout(t, func() {
					p.run(t, false, "-m", "query", "-i", "question.md", "-s", "1")
				})

				want := make(map[string]embedTestRecord)
				wantOutput := ""
				wantRequests := 0
				if retainNonemptyFile {
					want["good.go"] = p.oldRecords["good.go"]
					wantOutput = "good.go\n"
					wantRequests = 1
				}
				if output != wantOutput {
					t.Fatalf("query output = %q, want %q", output, wantOutput)
				}

				if indexedEmptyFile || retainNonemptyFile {
					p.assertStored(t, want)
				} else {
					p.assertStorageMissing(t)
				}
				p.assertChanged(t, "empty.go")

				// Missing storage and deletion of the last indexed record
				// must both skip query embedding generation. With a retained
				// nonempty file, only the question needs an API request.
				mock.assertCount(t, embedTestQuestion, wantRequests)
				mock.assertTotal(t, wantRequests)
			})
		}
	}
}

func TestEmbedQuerySkipsSearchWhenOnlyExcludedFilesHaveVectors(t *testing.T) {
	p := newEmbedTestProject(t)
	p.seed(t, map[string]string{
		"allowed.go":     "original allowed contents",
		"blocked.go":     "original blocked contents",
		"helper_test.go": "original test contents",
	})
	p.write(t, "allowed.go", "")
	p.write(t, "blocked.go", " \t\n")
	p.write(t, "helper_test.go", "\u00a0\u2003")
	p.write(t, "question.md", embedTestQuestion)

	mock := p.configureMock(t, nil)
	filter := p.filter(t, `^blocked\.go$`)

	output := captureEmbedTestStdout(t, func() {
		p.run(t, false,
			"-m", "query",
			"-i", "question.md",
			"-s", "1",
			"-u",
			"-x", filter,
		)
	})
	if output != "" {
		t.Fatalf("query output = %q, want no results", output)
	}

	// Empty-source handling must not touch files excluded by either filter.
	// Their stored vectors remain, but none are searchable in this query.
	want := cloneEmbedTestRecords(p.oldRecords)
	delete(want, "allowed.go")
	p.assertStored(t, want)
	p.assertDimensions(t, 2, "blocked.go", "helper_test.go")
	p.assertChanged(t, "allowed.go", "blocked.go", "helper_test.go")
	mock.assertTotal(t, 0)
}
