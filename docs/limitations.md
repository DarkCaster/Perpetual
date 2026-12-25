# Current Technical Limitations

This document outlines the current technical limitations. These limitations may be addressed in future updates.

## File Operations

Given `Perpetual`'s focus on direct codebase interaction and maintaining simplicity, it has some limitations on file operations:

- Cannot run external tools or commands on the user's behalf
- Cannot directly interact with version control systems (e.g., Git, SVN)
- Cannot install packages (e.g., npm, NuGet)
- Cannot automatically format, lint, build, or test generated code

Generated changes should therefore be reviewed and tested separately.

`Perpetual` can create, modify, and delete project files during implementation, but generated changes are applied through the stash mechanism. The stash records both original and modified file states, including whether each file exists. Applying a stash can therefore create, modify, or delete files. Rolling back a stash restores backed-up original files, restores files that were deleted by the generated changes, and removes files that were newly created by the stash. Empty directories created for new files may remain after rollback, because stash rollback operates on files.

Applying or rolling back a stash does not check for subsequent user edits before overwriting or deleting files. Review the affected files and preserve any changes you need before using these operations.

File deletion is requested by the LLM during the planning stage (stage 3) of the `implement` operation using dedicated delete tags, and is only available when planning is active. If a file is both modified and deleted, deletion takes precedence.

## Supported Source File Encoding

`Perpetual` supports the following text encodings for source files:

- UTF-8, with or without BOM
- UTF-16 LE and BE, with BOM
- UTF-32 LE and BE, with BOM

Additionally, if a file cannot be decoded as one of the above UTF encodings, `Perpetual` will attempt to use a fallback encoding. The fallback encoding can be set via the `FALLBACK_TEXT_ENCODING` environment variable. If it is not set, the default is `windows-1252`. The fallback encoding must be supported by the `golang.org/x/text/encoding/ianaindex` package.

When reading files, `Perpetual` performs the following operations:

1. Detects the file encoding by checking for BOMs and, if none is found, assumes UTF-8 without BOM
2. Converts the content to UTF-8 for internal processing
3. Validates the UTF-8 encoding
4. If UTF decoding or validation fails and a fallback encoding is available, converts using the fallback encoding

When writing files, `Perpetual` attempts to use the same encoding that was used when reading the file:

- If the file was originally read as one of the supported UTF encodings, it will be written back in that same encoding, including BOM if originally present
- If the file was read using the fallback encoding, it will be written back using the currently configured fallback encoding
- New files, or files that were not previously loaded by `Perpetual` during the current run, are written as plain UTF-8

For direct read-then-write operations, encoding preservation is best-effort and depends on `Perpetual` having read the file during the current process invocation. Changes applied through the stash mechanism (as used by the `implement` operation) are an exception: the detected encoding parameters for each file are recorded inside the stash itself, so applying or rolling back a stash later, even in a separate invocation, can preserve the original encoding if the parameters were captured correctly. For fallback-encoded files, the same fallback encoding must also be configured when the stash is applied or rolled back.

If conversion back to the recorded encoding fails, `Perpetual` warns and writes plain UTF-8 instead. This behavior minimizes unnecessary encoding changes in typical edit workflows, but does not guarantee byte-for-byte restoration.

## Line Endings (CRLF)

`Perpetual` handles line endings in the following manner:

- **Reading**: Converts CRLF to LF during file loading for internal processing
- **Writing**:
  - On Windows: Uses CRLF
  - On Linux and other non-Windows platforms: Uses LF
  - On macOS: Uses LF if compiled and run there, although macOS is not officially supported

This behavior is broadly similar to Git's `core.autocrlf = true` setting.

**Important**: Mixed line endings within a file are not preserved during modifications. Content loaded from files is normalized to LF, and writing typically uses the platform's line-ending style. This applies both to full-file generation and to incremental search-and-replace modifications. Generated content that already contains CRLF is not independently normalized before writing.

## Symlinks

`Perpetual` has specific limitations regarding symlinks:

- Symlinked files and symlinked directories inside the project are not followed or processed by project file scanning
- The project root directory cannot be a symlink
- Parent directories of the project root can be symlinks

These limitations simplify project scanning, but should not be treated as a complete security boundary for explicitly supplied paths. Future versions may improve symlink handling.

## Filename Casing and Path Names

`Perpetual` enforces strict rules for filename casing to ensure consistency and prevent conflicts:

- Project files processed by `Perpetual` must not have the same file paths with different casing
  - This is particularly important for case-sensitive file systems, such as typical Linux file systems
  - On typical Windows file systems, such conflicts are usually prevented by the OS

When handling filenames, `Perpetual` attempts to:

- Match the case of existing project files using case-insensitive search
- Create necessary directories with correct casing when applying changes
- Detect case collisions in the project file list and abort with an error instead of processing conflicting paths

In addition, file and directory names must not contain path separator characters as literal characters. In practice, `Perpetual` rejects project file path components containing `/` or `\`. This avoids ambiguous path handling across different operating systems.

## Project Root Detection

`Perpetual` uses a specific method to detect the project root:

- Searches for a `.perpetual` directory starting from the current working directory
- Moves up the directory tree until it finds the `.perpetual` directory or reaches the file system root
- The project root directory cannot be a symlink
- Can be overridden using the `PERPETUAL_DIR` environment variable

When `PERPETUAL_DIR` is used, it defines the Perpetual configuration directory, and the current working directory is treated as the project root.

Because project root detection happens before `.env` files are loaded, `PERPETUAL_DIR` must be set in the process environment before running `perpetual`; placing it only inside a project `.env` file is not sufficient for root discovery.

## Concurrent Execution

For top-level operations that locate an existing project, `Perpetual` creates a lock file (`.perpetual.lock`) inside the project configuration directory. This prevents multiple such instances from operating on the same configuration directory at the same time:

- If the lock file already exists when a new top-level invocation starts, `Perpetual` stops with an error, assuming another instance may be running.
- The lock file is normally removed during cleanup when the operation completes.
- Internally invoked sub-operations (for example, `annotate` triggered by `report`, `doc`, `explain`, and `implement`, and `embed` triggered alongside them) reuse the existing lock instead of creating a new one.
- Project initialization does not use this project-discovery lock.

If a previous run terminated abnormally and left a stale lock file behind, you may need to remove `.perpetual/.perpetual.lock` manually before running `Perpetual` again. If `PERPETUAL_DIR` is set, look for the lock file in that directory instead.

## Project Size Limitations

`Perpetual` must balance comprehensive code analysis with the context window limitations of modern LLMs. To accomplish this, it uses a staged approach for handling projects of various sizes.

### How Project Indexing Works

For operations such as `implement`, `doc`, and `explain`, `Perpetual` generally does not attempt to feed all source code into the LLM at once, which could be impractical, exceed token limits, or be unnecessarily expensive.

Instead, `Perpetual` uses a staged workflow:

1. **Annotation Phase**: The `annotate` operation generates concise summaries for source files, capturing their purpose and functionality.
2. **Project Index**: These annotations form a project index that serves as a map of your codebase.
3. **File Selection**: For operations such as `implement`, `doc`, and `explain`, the LLM reviews this index to identify files relevant to the current task.
4. **Optional Local Similarity Search**: If embeddings are configured, local semantic search can pre-select files before stage 1 or add related files that the LLM may have missed.
5. **Focused Analysis**: Only then does the LLM examine the content of selected files in detail.

This approach allows `Perpetual` to work with significantly larger projects than would otherwise be possible. Some operations, such as a full code report, can still include all selected source files.

### Practical Limitations

Despite these optimizations, there are still practical constraints:

- **No fixed hard file-count limit**: The maximum workable project size depends on model context size, annotation quality, file count, file sizes, prompt configuration, and provider limits.
- **Default context-saving thresholds**: Newly generated default project configuration uses medium pre-selection settings for projects with more than 400 files and high settings for projects with more than 1200 files. The related selection percentages (60% selected with 25% of that selection randomized for medium, 30% selected with 20% randomized for high) and the thresholds are configurable in the project config. In automatic mode, `annotate` starts generating shorter annotations at 400 files.
- **Output token limits**: For document and answer generation and full-file implementation, `Perpetual` can ask the LLM to continue a response that reaches the configured output token limit, up to the `<PROVIDER>_MAX_TOKENS_SEGMENTS` limit (3 by default). Other stages may retry or fail instead. Very large files or documents that cannot be produced within the segment budget may end up incomplete, or the operation may fail and have to be retried.
- **Provider rate limits**: For selected rate-limit and server-overload responses, `Perpetual` retries after an increasing delay. The delay normally starts at 65 seconds for rate limits and 15 seconds for server overloads, doubles after subsequent failures, and is capped at 300 seconds. Exact handling depends on the provider and status code; OpenAI service-tier fallback can also alter this behavior. Retries are limited by `<PROVIDER>_ON_FAIL_RETRIES` and its per-operation override, so affected stages can take considerable time before failing.
- **Very large projects can still degrade**:
  - The project index itself can approach or exceed the context window size
  - LLM responses become less reliable as complexity increases
  - You may hit rate limits with your LLM provider more frequently
  - Costs increase substantially

### LLM Request Size Limit

Each provider supports an optional maximum text-generation request size safeguard, configured with `<PROVIDER>_MAX_REQUEST_SIZE` and its per-operation override `<PROVIDER>_MAX_REQUEST_SIZE_OP_<OPERATION>`:

- The size is measured as the total number of UTF-8 runes in the rendered text messages; non-text content does not contribute. This is a rough check before provider-specific request transformations, not a token count or an exact measurement of the final API request.
- An unset variable or a value of `0` disables the check. Negative values are rejected at configuration time.
- When a request reaches or exceeds the configured limit, `Perpetual` terminates the operation with an error instead of sending the request. Such failures are not retried, because repeating the same request cannot resolve them.
- The check applies to text-generation queries, not embedding requests.

The generated default configuration does not enable this limit. The `-nr` flag temporarily disables configured request-size limits for the current process, including internally invoked operations; it does not save the override to a configuration file.

### Performance Degradation Signs

When working with larger projects, you might notice:

- LLM hallucinations about non-existent files
- Incorrect file selection for tasks
- Relevant files being missed during file selection
- Incomplete or inconsistent responses
- Higher error rates during processing
- More frequent token-limit or context-limit failures

### Mitigating Size Limitations

For larger projects, `Perpetual` offers several features to improve performance.

#### 1. Context Saving Modes (`-c` flag)

Most high-level operations support the `-c` flag to control context usage:

- `auto` (default): Applies context saving automatically based on file-count thresholds defined in project configuration. Recommended.
- `off`: Disables context saving regardless of project size.
- `medium`: Uses medium context saving measures. This is generally suitable for larger projects but is not recommended for small projects.
- `high`: Uses stronger context saving measures. This may reduce result quality and is recommended only for large projects.

Each operation or sub-operation may have its own context saving behavior. Currently:

- `annotate` generates shorter annotations when context saving is active.
- `implement`, `doc`, and `explain` can use project-file pre-selection with local similarity search to reduce the annotation count sent to the LLM during stage 1.
- Additional local similarity search can also add relevant files after LLM file selection.

**Important**: If manually changing context saving mode, it is recommended to reannotate your project with the `-m full` flag to regenerate all annotations with the selected verbosity level. It is also recommended to reannotate project files if the project reaches thresholds where automatic context saving changes from regular annotations to shorter annotations.

Currently, the context saving mode used for existing annotations is not saved. If you want to set it manually, you need to use `-c` on each invocation of the `perpetual` utility.

#### 2. Local Similarity Search

Operations like `implement`, `doc`, and `explain` may use additional local search with embeddings to add files to review that the LLM may have missed, or to locally reduce the annotation count sent to the LLM when context saving is enabled.

Local similarity search:

- Uses embeddings to find files semantically related to the current task
- Supports both aggressive and conservative file selection strategies
- Helps reduce the number of files the LLM needs to process
- Is particularly useful for projects with many files where only a subset is relevant

To use similarity search, you need to enable embeddings support for your provider. You can use embeddings generated by one provider with tasks processed by another provider, because searching with embeddings is performed locally. Rebuild embeddings if you change the embeddings model or its settings. If the new model produces vectors of a different dimension, `Perpetual` detects the inconsistency and requires you to rebuild all embeddings with `-m full`; changes that retain the same dimension may not be detected. See the [`embed`](op_embed.md) operation documentation for more information.

If embeddings are disabled or not configured, local similarity search features are disabled. This affects context saving for `implement`, `doc`, and `explain`, and can also worsen results because `Perpetual` cannot locally add semantically related files that the LLM may have missed. Some providers, such as Anthropic, do not support embedding models, so a configuration that relies only on them will leave semantic search disabled.

#### 3. Multi-pass File Selection

Operations like `implement`, `doc`, and `explain` support multi-pass file selection to select relevant files in multiple passes and improve the quality of the final result.

Use multi-pass selection with the `-sp` flag. This results in more API calls and token usage, but may improve quality for complex tasks. When context saving is active, multiple passes can also include different randomized subsets of files during pre-selection.

#### 4. Selective File Processing

Consider these additional approaches for very large projects:

- Work with logical subsets of your project rather than the entire codebase
- Unit-test files are included in processing by default; use the `-u` flag to exclude them where supported, if they are not needed for the task
- Apply custom filters with the `-x` flag to focus on specific parts of your codebase
- Use project whitelist and blacklist configuration to exclude generated files, vendored dependencies, build artifacts, and other low-value files

### Future Improvements

As LLM technology advances, these limitations are expected to become less restrictive. Future versions of `Perpetual` may leverage larger context windows, better local search, improved file selection, and more efficient processing techniques to improve performance with larger codebases.
