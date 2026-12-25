# User Supplied Exclude Filter

This filter allows users to specify optional custom regular expression (regex) patterns to exclude files from processing by the `annotate`, `doc`, `embed`, `explain`, `implement`, `report`, and `project` operations.

## Filter Structure

The exclude filter is defined in a JSON file containing an array of strings, where each entry is a regex pattern that matches file paths to be excluded from processing. This structure allows users to manage multiple exclusion rules in one file.

If the filter file cannot be read, cannot be decoded as a JSON string array, or contains an invalid regex pattern, the operation stops with an error. For an invalid regex, the error message includes the zero-based position of the offending entry (`... at pos [%d] ...` for filter loading in operations, or `... at index [%d] ...` for `project -m init`).

## Example

```json
[
    "(?i)^vendor(\\\\|\\/).*",
    "^other(\\\\|\\/).*\\.go$"
]
```

## Key Points

- **Regex Patterns**: Use Go regex syntax to define patterns. Patterns are compiled with Go's `regexp` package and use substring matching, so use anchors when you need precise path matching.
- **Case Sensitivity**: Regex matching is case-sensitive by default. To make a regex case-insensitive, add `(?i)` to the beginning of the regex.
- **Directory Separator**: Directory separators are platform-specific. To make a filter work on any platform, include both path separators in the regex.
- **Special Character Escaping**: The `\` character has a special meaning in regexes. The `/` character does not need to be escaped in Go, but may be escaped for compatibility with other regex engines. To write a `\` character in a JSON string, escape it with another `\`. For example, to pass `\\` to a Go regex, specify it as `\\\\` inside a JSON string. A regex group that matches either path separator can therefore be written in JSON as `(\\\\|\\/)`.
- **Relative Path**: Patterns are matched against paths relative to the project root, using the platform's path separator.
- **Anchors**: Use `^` and `$` to denote the start and end of a path for precise matching.
- **Usage**: The `-x` flag specifies the path to the JSON filter file. The filter works with the project-specific whitelist and blacklist: it can only exclude files, not add files omitted by the whitelist. Depending on the operation, the user filter is either appended to the project blacklist before the project file list is built or applied later to a list of files to process. A matching blacklist pattern excludes the file.
- **Operation Behavior**: In `doc`, `explain`, `implement`, and `report`, the filter is added to the project blacklist before the project file list is built. In `project`, it is applied after the project file list is collected for file-oriented modes (`-m list`, `-m check-read`, `-m check-ascii`, and `-m save-utf`); it has no effect on config test mode (`-m test`). In `annotate` and `embed`, it filters the files selected for annotation or embedding, after project files have been collected and checksummed. Skipped files normally keep their previous stored checksum state so they can be processed again if the filter is removed. In `embed -m query`, the filter is also applied to the file list used for similarity search.
- **Full Re-embedding**: With `embed -m full`, when no single input file is specified, the existing embeddings storage is removed before the user filter is applied. Previously stored vectors for filtered-out files are therefore not preserved; those files can be embedded again after the filter is removed.
- **Managed Implementation**: `implement -p finish` resumes previously saved changes rather than repeating file selection. Do not rely on a filter supplied at finish to revise the files already scheduled during `-p start`.
- **Persisting the Filter**: When `project` is run with `-m init -x`, the patterns are validated and appended to the `project_files_blacklist` array in the generated project configuration. They then behave as part of the project-wide blacklist, so `-x` is no longer required for those patterns.
- **Unit-Test Exclusion**: The `-u` flag provides separate unit-test exclusion in operations that support it; a user filter can also exclude test files. For `embed`, `-u` applies to query mode. When an operation invokes annotation or embedding internally, its `-u` flag is not forwarded to those operations.
- **Diagnostics**: Some operations log the number of files dropped by filters and, at debug level, their names. Logging varies by operation and filtering stage.
