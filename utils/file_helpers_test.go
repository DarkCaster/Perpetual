package utils

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

func TestLoadMsgPackFileNilRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nil.msgpack")
	// Use a raw MessagePack nil root to cover existing empty embedding
	// indexes independently of the current encoder's behavior.
	if err := os.WriteFile(path, []byte{0xc0}, 0o644); err != nil {
		t.Fatalf("write nil fixture: %v", err)
	}

	tests := []struct {
		name    string
		initial embeddingEntries
	}{
		{name: "nil-slice"},
		{name: "empty-slice", initial: embeddingEntries{}},
		{
			name: "populated-slice",
			initial: embeddingEntries{
				{
					Filename: "old.go",
					Checksum: "old-checksum",
					Vectors:  [][]float32{{0.25, 0.5}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.initial
			if err := LoadMsgPackFile(path, &got); err != nil {
				t.Fatalf("LoadMsgPackFile returned an error: %v", err)
			}
			if got != nil {
				t.Fatalf("nil root did not clear destination: got %+v", got)
			}
		})
	}
}

func TestMsgPackFileRoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		entries embeddingEntries
	}{
		{name: "nil-slice"},
		{name: "empty-array", entries: embeddingEntries{}},
		{
			name: "nonempty-array",
			entries: embeddingEntries{
				{
					Filename: "first.go",
					Checksum: "first-checksum",
					Vectors:  [][]float32{{0.25, 0.5}, {0.75, 1}},
				},
				{
					Filename: "second.go",
					Checksum: "second-checksum",
					Vectors:  [][]float32{{1, 0}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "round-trip.msgpack")
			if err := SaveMsgPackFile(path, tt.entries); err != nil {
				t.Fatalf("SaveMsgPackFile returned an error: %v", err)
			}

			// Repeated loads exercise decoder pooling and reset behavior.
			// Alternate between nil and populated destinations to check
			// allocation as well as replacement of existing contents.
			for attempt := 0; attempt < 4; attempt++ {
				var got embeddingEntries
				if attempt%2 != 0 {
					got = embeddingEntries{
						{
							Filename: "stale.go",
							Checksum: "stale-checksum",
							Vectors:  [][]float32{{9, 9}},
						},
					}
				}

				if err := LoadMsgPackFile(path, &got); err != nil {
					t.Fatalf("load attempt %d returned an error: %v", attempt, err)
				}
				if !reflect.DeepEqual(got, tt.entries) {
					t.Fatalf("load attempt %d:\ngot:  %+v\nwant: %+v", attempt, got, tt.entries)
				}
			}
		})
	}
}

func TestLoadMsgPackFileErrors(t *testing.T) {
	tests := []struct {
		name    string
		missing bool
		data    []byte
	}{
		{name: "missing-file", missing: true},
		// 0xc1 is reserved and cannot start a valid MessagePack value.
		{name: "malformed-data", data: []byte{0xc1}},
		// A one-element array header without its required element.
		{name: "truncated-array", data: []byte{0x91}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "invalid.msgpack")
			if !tt.missing {
				if err := os.WriteFile(path, tt.data, 0o644); err != nil {
					t.Fatalf("write invalid fixture: %v", err)
				}
			}

			var got embeddingEntries
			err := LoadMsgPackFile(path, &got)
			if err == nil {
				t.Fatal("LoadMsgPackFile unexpectedly succeeded")
			}
			if tt.missing && !os.IsNotExist(err) {
				t.Fatalf("expected a missing-file error, got: %v", err)
			}

			// A failed decode must not leave pooled decoder state that
			// interferes with a subsequent successful load.
			validPath := filepath.Join(dir, "valid.msgpack")
			want := embeddingEntries{
				{
					Filename: "recovered.go",
					Checksum: "recovered-checksum",
					Vectors:  [][]float32{{0.25, 0.5}},
				},
			}
			if err := SaveMsgPackFile(validPath, want); err != nil {
				t.Fatalf("write valid fixture: %v", err)
			}
			if err := LoadMsgPackFile(validPath, &got); err != nil {
				t.Fatalf("load after failure returned an error: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("load after failure:\ngot:  %+v\nwant: %+v", got, want)
			}
		})
	}
}

func TestGetFileParamsReturnsDefaultForUnknownFile(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "non-existent.txt")

	params := GetFileParams(filePath)

	expected := FileParams{
		ModernEncoding:        UTF8,
		UsingFallbackEncoding: false,
	}
	if params != expected {
		t.Fatalf("GetFileParams(%q) = %+v, expected %+v", filePath, params, expected)
	}
}

func TestSetFileParams(t *testing.T) {
	tempDir := t.TempDir()
	firstFile := filepath.Join(tempDir, "first.txt")
	secondFile := filepath.Join(tempDir, "second.txt")

	expected := FileParams{
		ModernEncoding:        UTF16LE,
		UsingFallbackEncoding: true,
	}
	SetFileParams(firstFile, expected)

	if actual := GetFileParams(firstFile); actual != expected {
		t.Fatalf("GetFileParams(%q) = %+v, expected %+v", firstFile, actual, expected)
	}

	defaultParams := FileParams{
		ModernEncoding:        UTF8,
		UsingFallbackEncoding: false,
	}
	if actual := GetFileParams(secondFile); actual != defaultParams {
		t.Fatalf("parameters for %q affected unrelated file: got %+v, expected %+v", secondFile, actual, defaultParams)
	}
}

func TestLoadTextFileRecordsDetectedEncoding(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "utf8-bom.txt")
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte("contents\n")...)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	text, wrn, err := LoadTextFile(filePath)
	if err != nil {
		t.Fatalf("LoadTextFile returned an error: %v", err)
	}
	if wrn != "" {
		t.Fatalf("LoadTextFile returned an unexpected warning: %s", wrn)
	}
	if text != "contents\n" {
		t.Fatalf("LoadTextFile returned %q, expected %q", text, "contents\n")
	}

	expected := FileParams{
		ModernEncoding:        UTF8BOM,
		UsingFallbackEncoding: false,
	}
	if actual := GetFileParams(filePath); actual != expected {
		t.Fatalf("GetFileParams(%q) = %+v, expected %+v", filePath, actual, expected)
	}
}

func TestSetFileParamsControlsSavedEncoding(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "utf16be.txt")
	SetFileParams(filePath, FileParams{
		ModernEncoding:        UTF16BE,
		UsingFallbackEncoding: false,
	})

	if _, err := SaveTextFile(filePath, "test"); err != nil {
		t.Fatalf("SaveTextFile returned an error: %v", err)
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read saved test file: %v", err)
	}

	expected := []byte{0xFE, 0xFF, 0x00, 0x74, 0x00, 0x65, 0x00, 0x73, 0x00, 0x74}
	if string(data) != string(expected) {
		t.Fatalf("unexpected saved bytes:\nexpected: %v\nactual:   %v", expected, data)
	}
}

func TestFindInFile(t *testing.T) {
	t.Run("File does not exist", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "missing.txt")
		found, wrn, err := FindInFile(filePath, []*regexp.Regexp{regexp.MustCompile("anything")})
		if err == nil {
			t.Fatalf("expected an error for missing file, got nil")
		}
		if !os.IsNotExist(err) {
			t.Fatalf("expected os.IsNotExist error, got: %v", err)
		}
		if found {
			t.Fatalf("expected found=false for missing file, got true")
		}
		if wrn != "" {
			t.Fatalf("expected empty warning, got: %q", wrn)
		}
	})

	t.Run("Warning propagation from LoadTextFile", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "utf8-bom.txt")
		data := append([]byte{0xEF, 0xBB, 0xBF}, []byte("hello world\n")...)
		if err := os.WriteFile(filePath, data, 0644); err != nil {
			t.Fatalf("failed to create test file: %v", err)
		}
		found, wrn, err := FindInFile(filePath, []*regexp.Regexp{regexp.MustCompile("hello")})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if wrn != "" {
			t.Fatalf("expected empty warning for valid UTF8 BOM file, got: %q", wrn)
		}
		if !found {
			t.Fatalf("expected match to be found")
		}
	})

	testCases := []struct {
		name          string
		content       string
		regexps       []*regexp.Regexp
		expectedFound bool
	}{
		{
			name:          "No match",
			content:       "line one\nline two\nline three\n",
			regexps:       []*regexp.Regexp{regexp.MustCompile("nomatch")},
			expectedFound: false,
		},
		{
			name:          "Match on first line",
			content:       "hello world\nline two\nline three\n",
			regexps:       []*regexp.Regexp{regexp.MustCompile("^hello")},
			expectedFound: true,
		},
		{
			name:          "Match on middle line",
			content:       "line one\nhello world\nline three\n",
			regexps:       []*regexp.Regexp{regexp.MustCompile("^hello")},
			expectedFound: true,
		},
		{
			name:          "Match on last line without trailing newline",
			content:       "line one\nline two\nhello world",
			regexps:       []*regexp.Regexp{regexp.MustCompile("^hello")},
			expectedFound: true,
		},
		{
			name:          "Match one-liner partially",
			content:       "hello world",
			regexps:       []*regexp.Regexp{regexp.MustCompile("^hello")},
			expectedFound: true,
		},
		{
			name:          "Match one-liner fully",
			content:       "world",
			regexps:       []*regexp.Regexp{regexp.MustCompile("world")},
			expectedFound: true,
		},
		{
			name:    "Multiple regexps, match on non-first regexp",
			content: "line one\nline two\nhello world\n",
			regexps: []*regexp.Regexp{
				regexp.MustCompile("nomatch1"),
				regexp.MustCompile("nomatch2"),
				regexp.MustCompile("^hello"),
			},
			expectedFound: true,
		},
		{
			name:          "Empty file",
			content:       "",
			regexps:       []*regexp.Regexp{regexp.MustCompile(".*")},
			expectedFound: false,
		},
		{
			name:          "Empty regexps slice",
			content:       "hello world\n",
			regexps:       []*regexp.Regexp{},
			expectedFound: false,
		},
		{
			name:          "Windows line endings normalized",
			content:       "line one\r\nhello world\r\nline three\r\n",
			regexps:       []*regexp.Regexp{regexp.MustCompile("^hello world$")},
			expectedFound: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			filePath := filepath.Join(t.TempDir(), "test.txt")
			if err := os.WriteFile(filePath, []byte(tc.content), 0644); err != nil {
				t.Fatalf("failed to create test file: %v", err)
			}
			found, wrn, err := FindInFile(filePath, tc.regexps)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if wrn != "" {
				t.Fatalf("unexpected warning: %q", wrn)
			}
			if found != tc.expectedFound {
				t.Fatalf("FindInFile(%q, ...) found = %v, expected %v", tc.content, found, tc.expectedFound)
			}
		})
	}
}

func TestCaseInsensitiveFileSearch(t *testing.T) {
	testCases := []struct {
		name          string
		targetFile    string
		fileNames     []string
		expectedFile  string
		expectedFound bool
	}{
		{
			name:          "Target file found",
			targetFile:    "file.go",
			fileNames:     []string{"file.go", "other.go", "dir/file.go"},
			expectedFile:  "file.go",
			expectedFound: true,
		},
		{
			name:          "Target file found in directory",
			targetFile:    "dir/file.go",
			fileNames:     []string{"file.go", "other.go", "dir/file.go"},
			expectedFile:  "dir/file.go",
			expectedFound: true,
		},
		{
			name:          "Target file found different case",
			targetFile:    "file.go",
			fileNames:     []string{"FILE.go", "other.go", "dir/file.go"},
			expectedFile:  "FILE.go",
			expectedFound: true,
		},
		{
			name:          "Target file found different case in directory",
			targetFile:    "DIR/file.go",
			fileNames:     []string{"FILE.go", "other.go", "dIr/file.go"},
			expectedFile:  "dIr/file.go",
			expectedFound: true,
		},
		{
			name:          "Target file not found",
			targetFile:    "missing.go",
			fileNames:     []string{"file.go", "other.go", "dir/file.go"},
			expectedFile:  "missing.go",
			expectedFound: false,
		},
		{
			name:          "Empty file names",
			targetFile:    "file.go",
			fileNames:     []string{},
			expectedFile:  "file.go",
			expectedFound: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			file, found := CaseInsensitiveFileSearch(tc.targetFile, tc.fileNames)
			if file != tc.expectedFile || found != tc.expectedFound {
				t.Errorf("CaseInsensitiveFileSearch(%q, %v) = (%q, %v), expected (%q, %v)", tc.targetFile, tc.fileNames, file, found, tc.expectedFile, tc.expectedFound)
			}
		})
	}
}

func TestCaseInsensitiveLeadingDirectoriesSearch(t *testing.T) {
	testCases := []struct {
		name             string
		targetFile       string
		projectFileNames []string
		expectedDirNames []string
	}{
		{
			name:             "Simple case",
			targetFile:       "path/to/file.txt",
			projectFileNames: []string{"path/to/file1.txt", "path/to/dir/file2.txt"},
			expectedDirNames: []string{"path", "to"},
		},
		{
			name:             "Simple case where first file in root dir",
			targetFile:       "path/to/file.txt",
			projectFileNames: []string{"file1.txt", "path/to/ile2.txt"},
			expectedDirNames: []string{"path", "to"},
		},
		{
			name:             "Simple case where one of the file is empty",
			targetFile:       "path/to/file.txt",
			projectFileNames: []string{"", "path/to/ile2.txt"},
			expectedDirNames: []string{"path", "to"},
		},
		{
			name:             "Simple case where second file in root dir",
			targetFile:       "path/to/file.txt",
			projectFileNames: []string{"path/to/file1.txt", "file2.txt"},
			expectedDirNames: []string{"path", "to"},
		},
		{
			name:             "Case insensitive",
			targetFile:       "PATH/TO/FILE.TXT",
			projectFileNames: []string{"path/tO/file1.txt", "path/to/dir/file2.txt"},
			expectedDirNames: []string{"path", "tO"},
		},
		{
			name:             "Case insensitive match to second file",
			targetFile:       "PATH/TO/FILE.TXT",
			projectFileNames: []string{"path/tO/dir/file1.txt", "path/To/file2.txt"},
			expectedDirNames: []string{"path", "To"},
		},
		{
			name:             "Case insensitive where first file is empty",
			targetFile:       "PATH/TO/FILE.TXT",
			projectFileNames: []string{"", "path/To/file2.txt"},
			expectedDirNames: []string{"path", "To"},
		},
		{
			name:             "Different case in project files",
			targetFile:       "path/to/file.txt",
			projectFileNames: []string{"PATH/to/file1.txt", "path/TO/dir/file2.txt"},
			expectedDirNames: []string{"PATH", "to"},
		},
		{
			name:             "Empty target file",
			targetFile:       "",
			projectFileNames: []string{"path/to/file1.txt", "path/to/dir/file2.txt"},
			expectedDirNames: []string{},
		},
		{
			name:             "No matching directories",
			targetFile:       "oTher/pAth/file.txt",
			projectFileNames: []string{"path/to/file1.txt", "path/to/dir/file2.txt"},
			expectedDirNames: []string{"oTher", "pAth"},
		},
		{
			name:             "Simple case with all files in root dir",
			targetFile:       "file.txt",
			projectFileNames: []string{"file1.txt", "file2.txt"},
			expectedDirNames: []string{},
		},
		{
			name:             "Simple case with all files in root dir and one file is empty",
			targetFile:       "file.txt",
			projectFileNames: []string{"file1.txt", ""},
			expectedDirNames: []string{},
		},
		{
			name:             "Simple case with all files in root dir and files match",
			targetFile:       "file.txt",
			projectFileNames: []string{"file.txt", "file2.txt"},
			expectedDirNames: []string{},
		},
		{
			name:             "Simple case with all files in root dir and files match with different case",
			targetFile:       "file.txt",
			projectFileNames: []string{"File.txt", "file2.txt"},
			expectedDirNames: []string{},
		},
		{
			name:             "Simple case with project files in root dir and search file in subdir",
			targetFile:       "suBDir/file.txt",
			projectFileNames: []string{"file1.txt", "file2.txt"},
			expectedDirNames: []string{"suBDir"},
		},
		{
			name:             "Empty target file with all files in root dir",
			targetFile:       "",
			projectFileNames: []string{"file1.txt", "file2.txt"},
			expectedDirNames: []string{},
		},
		{
			name:             "Empty target file with one of the file also empty",
			targetFile:       "",
			projectFileNames: []string{"file1.txt", ""},
			expectedDirNames: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dirNames := CaseInsensitiveLeadingDirectoriesSearch(tc.targetFile, tc.projectFileNames)
			if !equalStringSlices(dirNames, tc.expectedDirNames) {
				t.Errorf("Expected %v, got %v", tc.expectedDirNames, dirNames)
			}
		})
	}
}

func TestConvertFilePathToOSFormat(t *testing.T) {
	testCases := []struct {
		name           string
		targetFile     string
		invalidSep     string
		validSep       string
		expectedResult string
	}{
		{
			name:           "Windows path with forward slashes",
			targetFile:     "C:/Users/username/file.txt",
			invalidSep:     "/",
			validSep:       "\\",
			expectedResult: "C:\\Users\\username\\file.txt",
		},
		{
			name:           "Unix path with forward slashes",
			targetFile:     "/home/username/file.txt",
			invalidSep:     "\\",
			validSep:       "/",
			expectedResult: "/home/username/file.txt",
		},
		{
			name:           "Unix path with backslashes",
			targetFile:     "\\home\\username\\file.txt",
			invalidSep:     "\\",
			validSep:       "/",
			expectedResult: "/home/username/file.txt",
		},
		{
			name:           "Mixed path separators",
			targetFile:     "C:/Users\\username/file.txt",
			invalidSep:     "/",
			validSep:       "\\",
			expectedResult: "C:\\Users\\username\\file.txt",
		},
		{
			name:           "No separators",
			targetFile:     "file.txt",
			invalidSep:     "/",
			validSep:       "\\",
			expectedResult: "file.txt",
		},
		{
			name:           "Empty path",
			targetFile:     "",
			invalidSep:     "/",
			validSep:       "\\",
			expectedResult: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := convertFilePathToOSFormat(tc.targetFile, tc.invalidSep, tc.validSep)
			if result != tc.expectedResult {
				t.Errorf("Expected %q, but got %q", tc.expectedResult, result)
			}
		})
	}
}

func TestDetectUTFBOM(t *testing.T) {
	testCases := []struct {
		name           string
		input          []byte
		expectedOutput utfEncoding
		expectedLength int
	}{
		{
			name:           "UTF-8 BOM",
			input:          []byte{0xEF, 0xBB, 0xBF, 0x68, 0x65, 0x6C, 0x6C, 0x6F},
			expectedOutput: UTF8BOM,
			expectedLength: 3,
		},
		{
			name:           "UTF-16LE BOM",
			input:          []byte{0xFF, 0xFE, 0x68, 0x00, 0x65, 0x00, 0x6C, 0x00, 0x6C, 0x00, 0x6F, 0x00},
			expectedOutput: UTF16LE,
			expectedLength: 2,
		},
		{
			name:           "UTF-16BE BOM",
			input:          []byte{0xFE, 0xFF, 0x00, 0x68, 0x00, 0x65, 0x00, 0x6C, 0x00, 0x6C, 0x00, 0x6F},
			expectedOutput: UTF16BE,
			expectedLength: 2,
		},
		{
			name:           "UTF-32LE BOM",
			input:          []byte{0xFF, 0xFE, 0x00, 0x00, 0x68, 0x00, 0x00, 0x00, 0x65, 0x00, 0x00, 0x00},
			expectedOutput: UTF32LE,
			expectedLength: 4,
		},
		{
			name:           "UTF-32BE BOM",
			input:          []byte{0x00, 0x00, 0xFE, 0xFF, 0x00, 0x00, 0x00, 0x68, 0x00, 0x00, 0x00, 0x65},
			expectedOutput: UTF32BE,
			expectedLength: 4,
		},
		{
			name:           "No BOM",
			input:          []byte{0x68, 0x65, 0x6C, 0x6C, 0x6F},
			expectedOutput: UTF8,
			expectedLength: 0,
		},
		{
			name:           "Empty input",
			input:          []byte{},
			expectedOutput: UTF8,
			expectedLength: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, length := detectUTFEncoding(tc.input)
			if result != tc.expectedOutput || length != tc.expectedLength {
				t.Errorf("Expected (%v, %d), but got (%v, %d)", tc.expectedOutput, tc.expectedLength, result, length)
			}
		})
	}
}

func TestConvertFromUTFEncoding(t *testing.T) {
	testCases := []struct {
		name           string
		input          []byte
		expectedOutput string
		expectError    bool
	}{
		{
			name:           "UTF-8 BOM",
			input:          []byte{0xEF, 0xBB, 0xBF, 0x68, 0x65, 0x6C, 0x6C, 0x6F},
			expectedOutput: "hello",
			expectError:    false,
		},
		{
			name:           "UTF-16LE BOM",
			input:          []byte{0xFF, 0xFE, 0x68, 0x00, 0x65, 0x00, 0x6C, 0x00, 0x6C, 0x00, 0x6F, 0x00},
			expectedOutput: "hello",
			expectError:    false,
		},
		{
			name:           "UTF-16BE BOM",
			input:          []byte{0xFE, 0xFF, 0x00, 0x68, 0x00, 0x65, 0x00, 0x6C, 0x00, 0x6C, 0x00, 0x6F},
			expectedOutput: "hello",
			expectError:    false,
		},
		{
			name:           "UTF-32LE BOM",
			input:          []byte{0xFF, 0xFE, 0x00, 0x00, 0x68, 0x00, 0x00, 0x00, 0x65, 0x00, 0x00, 0x00, 0x6C, 0x00, 0x00, 0x00, 0x6C, 0x00, 0x00, 0x00, 0x6F, 0x00, 0x00, 0x00},
			expectedOutput: "hello",
			expectError:    false,
		},
		{
			name:           "UTF-32BE BOM",
			input:          []byte{0x00, 0x00, 0xFE, 0xFF, 0x00, 0x00, 0x00, 0x68, 0x00, 0x00, 0x00, 0x65, 0x00, 0x00, 0x00, 0x6C, 0x00, 0x00, 0x00, 0x6C, 0x00, 0x00, 0x00, 0x6F},
			expectedOutput: "hello",
			expectError:    false,
		},
		{
			name:           "No BOM",
			input:          []byte{0x68, 0x65, 0x6C, 0x6C, 0x6F},
			expectedOutput: "hello",
			expectError:    false,
		},
		{
			name:           "Empty input",
			input:          []byte{},
			expectedOutput: "",
			expectError:    false,
		},
		{
			name:        "Malformed UTF-16LE",
			input:       []byte{0xFF, 0xFE, 0x00},
			expectError: true,
		},
		{
			name:        "Malformed UTF-16BE",
			input:       []byte{0xFE, 0xFF, 0x00},
			expectError: true,
		},
		{
			name:        "Malformed UTF-32LE",
			input:       []byte{0xFF, 0xFE, 0x00, 0x00, 0x00, 0x00, 0x00},
			expectError: true,
		},
		{
			name:        "Malformed UTF-32BE",
			input:       []byte{0x00, 0x00, 0xFE, 0xFF, 0x00, 0x00, 0x00},
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			encoding, bomLen := detectUTFEncoding(tc.input)
			output, err := convertFromUTFEncoding(tc.input, encoding, bomLen)

			if tc.expectError {
				if err == nil {
					t.Errorf("Expected an error, but got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if output != tc.expectedOutput {
					t.Errorf("Expected %q, but got %q", tc.expectedOutput, output)
				}
			}
		})
	}
}

func TestCheckUTF8(t *testing.T) {
	testCases := []struct {
		name        string
		input       []byte
		expectError bool
	}{
		{
			name:        "Valid UTF-8",
			input:       []byte("Hello, 世界"),
			expectError: false,
		},
		{
			name:        "Empty input",
			input:       []byte{},
			expectError: false,
		},
		{
			name:        "Invalid UTF-8",
			input:       []byte{0xFF, 0xFE, 0x00},
			expectError: true,
		},
		{
			name:        "Malformed UTF-8 from TestConvertToBOMLessUTF8",
			input:       []byte{0xEF, 0xBF, 0xBD},
			expectError: true,
		},
		{
			name:        "Incomplete UTF-8 sequence",
			input:       []byte{0xE2, 0x82}, // Incomplete Euro sign
			expectError: true,
		},
		{
			name:        "Valid UTF-8 with multi-byte characters",
			input:       []byte("こんにちは"), // Japanese "Hello"
			expectError: false,
		},
		{
			name:        "Mixed valid and invalid UTF-8",
			input:       []byte("Hello\xFFWorld"),
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckUTF8(tc.input)
			if tc.expectError && err == nil {
				t.Errorf("Expected an error, but got nil")
			}
			if !tc.expectError && err != nil {
				t.Errorf("Expected no error, but got: %v", err)
			}
		})
	}
}

func TestGetEncodingByName(t *testing.T) {
	testCases := []struct {
		name        string
		encoding    string
		expectError bool
	}{
		{
			name:        "Windows-1252 (Western European)",
			encoding:    "windows-1252",
			expectError: false,
		},
		{
			name:        "ISO-8859-1 (Latin-1)",
			encoding:    "ISO-8859-1",
			expectError: false,
		},
		{
			name:        "Windows-1251 (Cyrillic)",
			encoding:    "windows-1251",
			expectError: false,
		},
		{
			name:        "Shift_JIS (Japanese)",
			encoding:    "Shift_JIS",
			expectError: false,
		},
		{
			name:        "EUC-KR (Korean)",
			encoding:    "EUC-KR",
			expectError: false,
		},
		{
			name:        "ISO-8859-2 (Central European)",
			encoding:    "ISO-8859-2",
			expectError: false,
		},
		{
			name:        "Windows-1250 (Central European)",
			encoding:    "windows-1250",
			expectError: false,
		},
		{
			name:        "Big5 (Traditional Chinese)",
			encoding:    "Big5",
			expectError: false,
		},
		{
			name:        "ISO-8859-15 (Latin-9)",
			encoding:    "ISO-8859-15",
			expectError: false,
		},
		{
			name:        "Windows-1256 (Arabic)",
			encoding:    "windows-1256",
			expectError: false,
		},
		{
			name:        "ISO-8859-7 (Greek)",
			encoding:    "ISO-8859-7",
			expectError: false,
		},
		{
			name:        "Windows-1253 (Greek)",
			encoding:    "windows-1253",
			expectError: false,
		},
		{
			name:        "ISO-8859-8 (Hebrew)",
			encoding:    "ISO-8859-8",
			expectError: false,
		},
		{
			name:        "Windows-1255 (Hebrew)",
			encoding:    "windows-1255",
			expectError: false,
		},
		{
			name:        "ISO-8859-9 (Turkish)",
			encoding:    "ISO-8859-9",
			expectError: false,
		},
		{
			name:        "Windows-1254 (Turkish)",
			encoding:    "windows-1254",
			expectError: false,
		},
		{
			name:        "EUC-JP (Japanese)",
			encoding:    "EUC-JP",
			expectError: false,
		},
		{
			name:        "ISO-2022-JP (Japanese)",
			encoding:    "ISO-2022-JP",
			expectError: false,
		},
		{
			name:        "KOI8-R (Russian)",
			encoding:    "KOI8-R",
			expectError: false,
		},
		{
			name:        "Invalid encoding",
			encoding:    "INVALID-ENCODING-XYZ",
			expectError: true,
		},
		{
			name:        "Empty encoding name",
			encoding:    "",
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			enc, err := GetEncodingByName(tc.encoding)
			if tc.expectError {
				if err == nil {
					t.Errorf("Expected an error for encoding %q, but got nil", tc.encoding)
				}
			} else {
				if err != nil {
					t.Errorf("Expected no error for encoding %q, but got: %v", tc.encoding, err)
				}
				if enc == nil {
					t.Errorf("Expected non-nil encoding for %q, but got nil", tc.encoding)
				}
			}
		})
	}
}
