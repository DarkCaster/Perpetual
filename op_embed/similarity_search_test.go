package op_embed

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/utils"
)

func TestCosineSearch(t *testing.T) {
	tests := []struct {
		name     string
		x        []float32
		y        []float32
		want     float32
		wantBool bool
	}{
		{
			name:     "identical vectors",
			x:        []float32{1.0, 2.0, 3.0},
			y:        []float32{1.0, 2.0, 3.0},
			want:     1.0,
			wantBool: true,
		},
		{
			name:     "orthogonal vectors",
			x:        []float32{1.0, 0.0, 0.0},
			y:        []float32{0.0, 1.0, 0.0},
			want:     0.0,
			wantBool: true,
		},
		{
			name:     "opposite vectors",
			x:        []float32{1.0, 2.0, 3.0},
			y:        []float32{-1.0, -2.0, -3.0},
			want:     -1.0,
			wantBool: true,
		},
		{
			name:     "different length vectors",
			x:        []float32{1.0, 2.0, 3.0},
			y:        []float32{1.0, 2.0},
			want:     -math.MaxFloat32,
			wantBool: false,
		},
		{
			// Preserve the existing behavior for zero-magnitude vectors:
			// cosine similarity is undefined and the score is NaN.
			name:     "zero vector",
			x:        []float32{0.0, 0.0, 0.0},
			y:        []float32{1.0, 2.0, 3.0},
			want:     float32(math.NaN()),
			wantBool: true,
		},
		{
			name:     "both zero vectors",
			x:        []float32{0.0, 0.0, 0.0},
			y:        []float32{0.0, 0.0, 0.0},
			want:     float32(math.NaN()),
			wantBool: true,
		},
		{
			name:     "similar vectors",
			x:        []float32{1.0, 2.0, 3.0},
			y:        []float32{2.0, 3.0, 4.0},
			want:     0.99258333,
			wantBool: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotBool := cosineSearch(tt.x, tt.y)
			if gotBool != tt.wantBool {
				t.Errorf("cosineSearch() bool = %v, want %v", gotBool, tt.wantBool)
			}
			if math.IsNaN(float64(tt.want)) {
				if !math.IsNaN(float64(got)) {
					t.Errorf("cosineSearch() = %v, want NaN", got)
				}
				return
			}
			if math.IsNaN(float64(got)) || math.Abs(float64(got-tt.want)) > 1e-6 {
				t.Errorf("cosineSearch() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSimilaritySearch(t *testing.T) {
	searchVectors := [][]float32{
		{1.0, 0.0, 0.0},
		{0.0, 1.0, 0.0},
	}

	filesSourceVectors := map[string][][]float32{
		"file1.txt": {
			{1.0, 0.0, 0.0},
			{0.5, 0.5, 0.0},
		},
		"file2.txt": {
			{0.0, 1.0, 0.0},
			{0.0, 0.5, 0.5},
		},
		"file3.txt": {
			{0.0, 0.0, 1.0},
			{0.3, 0.3, 0.3},
		},
	}

	expected := []map[string]float32{
		{
			"file1.txt": 1.0,
			"file2.txt": 0,
			"file3.txt": 0.57735,
		},
		{
			"file1.txt": 0.70710677,
			"file2.txt": 1.0,
			"file3.txt": 0.57735,
		},
	}

	result := similaritySearch(searchVectors, filesSourceVectors)

	if len(result) != len(expected) {
		t.Fatalf("similaritySearch() returned %d results, want %d", len(result), len(expected))
	}

	for i, outer := range expected {
		if len(result[i]) != len(outer) {
			t.Errorf("result %d contains %d files, want %d", i, len(result[i]), len(outer))
		}
		for file, score := range outer {
			if resultScore, ok := result[i][file]; !ok {
				t.Errorf("similaritySearch() missing result for %s", file)
			} else if math.IsNaN(float64(resultScore)) || math.Abs(float64(resultScore-score)) > 1e-5 {
				t.Errorf("similaritySearch() for %s = %v, want %v", file, resultScore, score)
			}
		}
	}
}

// Test using this example, but with cosine similarity instead of dot product:
// https://github.com/qdrant/qdrant/blob/master/docs/QUICK_START.md
func TestSimilaritySearchFromQdrantExample(t *testing.T) {
	searchVectors := [][]float32{
		{0.2, 0.1, 0.9, 0.7},
	}

	filesSourceVectors := map[string][][]float32{
		"id1": {
			{0.05, 0.61, 0.76, 0.74},
		},
		"id2": {
			{0.19, 0.81, 0.75, 0.11},
		},
		"id3": {
			{0.36, 0.55, 0.47, 0.94},
		},
		"id4": {
			{0.18, 0.01, 0.85, 0.80},
		},
		"id5": {
			{0.24, 0.18, 0.22, 0.44},
		},
		"id6": {
			{0.35, 0.08, 0.11, 0.44},
		},
	}

	expected := []map[string]float32{{
		"id4": 0.99248314,
		"id1": 0.89463294,
		"id5": 0.8543979,
		"id3": 0.83872515,
		"id6": 0.7216256,
		"id2": 0.66603535,
	}}

	result := similaritySearch(searchVectors, filesSourceVectors)

	if len(result) != len(expected) {
		t.Fatalf("similaritySearch() returned %d results, want %d", len(result), len(expected))
	}

	for i, outer := range expected {
		if len(result[i]) != len(outer) {
			t.Errorf("result %d contains %d files, want %d", i, len(result[i]), len(outer))
		}
		for file, score := range outer {
			if resultScore, ok := result[i][file]; !ok {
				t.Errorf("similaritySearch() missing result for %s", file)
			} else if math.IsNaN(float64(resultScore)) || math.Abs(float64(resultScore-score)) > 1e-5 {
				t.Errorf("similaritySearch() for %s = %v, want %v", file, resultScore, score)
			}
		}
	}
}

func TestIsEmptyEmbeddingSource(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{name: "empty", want: true},
		{name: "spaces", content: "    ", want: true},
		{name: "tabs", content: "\t\t", want: true},
		{name: "line-breaks", content: "\r\n\n\r", want: true},
		{name: "ASCII-whitespace", content: " \t\r\n\v\f ", want: true},
		{
			name: "Unicode-whitespace",
			content: "\u0085\u00a0\u1680\u2000\u2001\u2002\u2003" +
				"\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
				"\u2028\u2029\u202f\u205f\u3000",
			want: true,
		},
		{name: "source-code", content: "package example\n"},
		{name: "surrounded-text", content: " \t\u2003text\u00a0\n"},
		{name: "comment", content: "// placeholder\n"},
		{name: "zero-width-space", content: "\u200b"},
		{name: "word-joiner", content: "\u2060"},
		{name: "NUL", content: "\x00"},
		{
			// LoadTextFile removes an encoding BOM before classification.
			// A BOM character remaining inside decoded text is not whitespace.
			name:    "embedded-BOM",
			content: " \ufeff ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isEmptyEmbeddingSource(tt.content); got != tt.want {
				t.Errorf("isEmptyEmbeddingSource(%q) = %v, want %v", tt.content, got, tt.want)
			}
		})
	}
}

func TestSimilaritySearchExcludesFilesWithoutVectors(t *testing.T) {
	searchVectors := [][]float32{
		{1, 0},
		{0, 1},
	}

	for _, includeSearchableFile := range []bool{false, true} {
		t.Run(fmt.Sprintf("includeSearchableFile=%v", includeSearchableFile), func(t *testing.T) {
			files := map[string][][]float32{
				"nil-list.go":     nil,
				"empty-list.go":   {},
				"empty-vector.go": {{}},
			}
			if includeSearchableFile {
				files["searchable.go"] = [][]float32{{1, 0}, {0, 1}}
			}

			results := similaritySearch(searchVectors, files)
			if len(results) != len(searchVectors) {
				t.Fatalf("result count = %d, want %d", len(results), len(searchVectors))
			}

			wantCount := 0
			if includeSearchableFile {
				wantCount = 1
			}
			for i, scores := range results {
				if len(scores) != wantCount {
					t.Errorf("scores for query %d = %v, want %d files", i, scores, wantCount)
				}
				for _, name := range []string{"nil-list.go", "empty-list.go", "empty-vector.go"} {
					if _, exists := scores[name]; exists {
						t.Errorf("query %d includes file without searchable vectors: %s", i, name)
					}
				}
				if includeSearchableFile {
					score, exists := scores["searchable.go"]
					if !exists || math.IsNaN(float64(score)) || math.Abs(float64(score-1)) > 1e-6 {
						t.Errorf("query %d searchable file score = %v, present = %v, want 1", i, score, exists)
					}
				}
			}
		})
	}
}

// These stage tests remain serial because they isolate process-wide settings.
// Query generation would fail immediately on the deliberately missing project
// directory, so a successful empty result also verifies that generation was
// skipped entirely, rather than merely failing or avoiding an HTTP request.
func isolateSimilaritySearchStageTest(t *testing.T) logging.ILogger {
	t.Helper()

	t.Setenv("PERPETUAL_DIR", filepath.Join(t.TempDir(), "missing-project-settings"))
	t.Setenv("LLM_PROVIDER_OP_EMBED", "INVALID_SIMILARITY_SEARCH_TEST_PROVIDER")

	logger, err := logging.NewSimpleLogger(logging.ErrorLevel)
	if err != nil {
		t.Fatalf("create similarity search test logger: %v", err)
	}
	return logger
}

func writeSimilaritySearchTestIndex(t *testing.T, path string, embeddings map[string][][]float32) {
	t.Helper()

	checksums := make(map[string]string, len(embeddings))
	for name := range embeddings {
		checksums[name] = "similarity-search-test-checksum"
	}
	if err := utils.SaveEmbeddings(path, checksums, embeddings); err != nil {
		t.Fatalf("write similarity search test index: %v", err)
	}
}

func TestSimilaritySearchStageWithoutSearchableVectors(t *testing.T) {
	logger := isolateSimilaritySearchStageTest(t)

	tests := []struct {
		name       string
		missing    bool
		embeddings map[string][][]float32
	}{
		{
			name:    "missing-storage",
			missing: true,
		},
		{
			name:       "empty-index",
			embeddings: map[string][][]float32{},
		},
		{
			name: "nil-vector-list",
			embeddings: map[string][][]float32{
				"source.go": nil,
			},
		},
		{
			name: "empty-vector-list",
			embeddings: map[string][][]float32{
				"source.go": {},
			},
		},
		{
			name: "zero-dimensional-vector",
			embeddings: map[string][][]float32{
				"source.go": {{}},
			},
		},
		{
			name: "multiple-zero-dimensional-vectors",
			embeddings: map[string][][]float32{
				"source.go": {{}, {}},
			},
		},
		{
			name: "vectors-only-outside-selected-files",
			embeddings: map[string][][]float32{
				"excluded.go": {{1, 0}},
			},
		},
		{
			name: "selected-empty-record-and-unselected-vectors",
			embeddings: map[string][][]float32{
				"source.go":   nil,
				"excluded.go": {{1, 0, 0}},
			},
		},
	}

	for _, tt := range tests {
		for _, mode := range []SimilarFileSelectMode{SelectAggressive, SelectConservative} {
			t.Run(fmt.Sprintf("%s/mode=%d", tt.name, mode), func(t *testing.T) {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("search with no searchable vectors panicked: %v", r)
					}
				}()

				perpetualDir := t.TempDir()
				path := filepath.Join(perpetualDir, utils.EmbeddingsFileName)
				if !tt.missing {
					writeSimilaritySearchTestIndex(t, path, tt.embeddings)
				}

				before, err := os.ReadFile(path)
				if tt.missing {
					if !os.IsNotExist(err) {
						t.Fatalf("expected missing storage, got error %v", err)
					}
				} else if err != nil {
					t.Fatalf("read index before search: %v", err)
				}

				result := SimilaritySearchStage(
					mode,
					5,
					perpetualDir,
					[]string{"Find the implementation.", "Find related helpers."},
					[]string{"query", "helpers"},
					[]string{"source.go", "other.go"},
					[]string{"already-selected.go"},
					logger,
				)
				if len(result) != 0 {
					t.Fatalf("search results = %v, want no files", result)
				}

				after, err := os.ReadFile(path)
				if tt.missing {
					if !os.IsNotExist(err) {
						t.Fatalf("search created storage or returned an unexpected error: %v", err)
					}
				} else {
					if err != nil {
						t.Fatalf("read index after search: %v", err)
					}
					if !bytes.Equal(before, after) {
						t.Fatal("search modified the embeddings index")
					}
				}
			})
		}
	}
}

func TestSimilaritySearchStageDisabledDoesNotLoadIndex(t *testing.T) {
	logger := isolateSimilaritySearchStageTest(t)

	tests := []struct {
		name        string
		limit       int
		queries     []string
		sourceFiles []string
	}{
		{
			name:        "zero-limit",
			limit:       0,
			queries:     []string{"query"},
			sourceFiles: []string{"source.go"},
		},
		{
			name:        "negative-limit",
			limit:       -1,
			queries:     []string{"query"},
			sourceFiles: []string{"source.go"},
		},
		{
			name:        "no-queries",
			limit:       5,
			sourceFiles: []string{"source.go"},
		},
		{
			name:    "no-source-files",
			limit:   5,
			queries: []string{"query"},
		},
	}

	for _, tt := range tests {
		for _, mode := range []SimilarFileSelectMode{SelectAggressive, SelectConservative} {
			t.Run(fmt.Sprintf("%s/mode=%d", tt.name, mode), func(t *testing.T) {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("disabled similarity search panicked: %v", r)
					}
				}()

				perpetualDir := t.TempDir()
				path := filepath.Join(perpetualDir, utils.EmbeddingsFileName)

				// 0xc1 is reserved in MessagePack. Reading this index would
				// fail, but a disabled search must return before loading it.
				malformed := []byte{0xc1}
				if err := os.WriteFile(path, malformed, 0o644); err != nil {
					t.Fatalf("write malformed index: %v", err)
				}

				result := SimilaritySearchStage(
					mode,
					tt.limit,
					perpetualDir,
					tt.queries,
					[]string{"query"},
					tt.sourceFiles,
					nil,
					logger,
				)
				if len(result) != 0 {
					t.Fatalf("disabled search results = %v, want no files", result)
				}

				after, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read index after disabled search: %v", err)
				}
				if !bytes.Equal(after, malformed) {
					t.Fatal("disabled search modified the embeddings index")
				}
			})
		}
	}
}

func TestSimilaritySearchStageRejectsInvalidIndexBeforeQueryGeneration(t *testing.T) {
	logger := isolateSimilaritySearchStageTest(t)

	tests := []struct {
		name       string
		malformed  bool
		embeddings map[string][][]float32
		wantPanic  string
	}{
		{
			name:      "malformed-storage",
			malformed: true,
			wantPanic: "Failed to load embeddings",
		},
		{
			name: "inconsistent-dimensions-within-file",
			embeddings: map[string][][]float32{
				"source.go": {{1, 0}, {1, 0, 0}},
			},
			wantPanic: "Vectors dimensions inconsistency",
		},
		{
			name: "inconsistent-dimensions-between-files",
			embeddings: map[string][][]float32{
				"source.go": {{1, 0}},
				"other.go":  {{1, 0, 0}},
			},
			wantPanic: "Vectors dimensions inconsistency",
		},
		{
			name: "empty-vector-after-valid-vector",
			embeddings: map[string][][]float32{
				"source.go": {{1, 0}, {}},
			},
			wantPanic: "Vectors dimensions inconsistency",
		},
	}

	for _, tt := range tests {
		for _, mode := range []SimilarFileSelectMode{SelectAggressive, SelectConservative} {
			t.Run(fmt.Sprintf("%s/mode=%d", tt.name, mode), func(t *testing.T) {
				perpetualDir := t.TempDir()
				path := filepath.Join(perpetualDir, utils.EmbeddingsFileName)
				if tt.malformed {
					if err := os.WriteFile(path, []byte{0xc1}, 0o644); err != nil {
						t.Fatalf("write malformed index: %v", err)
					}
				} else {
					writeSimilaritySearchTestIndex(t, path, tt.embeddings)
				}

				before, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read index before search: %v", err)
				}

				var panicValue any
				func() {
					defer func() {
						panicValue = recover()
					}()

					SimilaritySearchStage(
						mode,
						5,
						perpetualDir,
						[]string{"Find related code."},
						[]string{"query"},
						[]string{"source.go", "other.go"},
						nil,
						logger,
					)
				}()

				// A query-generation attempt would fail on the isolated
				// project directory instead. Require the index-specific
				// error to verify that validation happens first.
				if panicValue == nil || !strings.Contains(fmt.Sprint(panicValue), tt.wantPanic) {
					t.Fatalf("panic = %v, want an error containing %q", panicValue, tt.wantPanic)
				}

				after, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read index after failed search: %v", err)
				}
				if !bytes.Equal(before, after) {
					t.Fatal("failed search modified the embeddings index")
				}
			})
		}
	}
}
