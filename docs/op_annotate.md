# Annotate Operation

The `annotate` operation is a crucial part of `Perpetual`. It generates annotations for a project's source code files, creating a summary of each file's contents and purpose. This operation maintains an up-to-date index of the project's structure and content, which other `Perpetual` operations use. The project index is stored in the `.perpetual` directory as `.annotations.json`. In normal mode, only files with missing or outdated annotations are annotated, saving time and LLM API costs.

While the `annotate` operation is an essential component of the `Perpetual` workflow, it is not typically necessary to run it manually. Other operations, such as `implement`, `doc`, `explain`, and brief `report` generation, can trigger annotation updates before proceeding with their tasks. Some operations provide a no-annotate mode (`-n`) to skip the automatic update.

## Usage

To manually run the `annotate` operation, use the following command:

```sh
Perpetual annotate [flags]
```

The `annotate` operation supports several command-line flags to customize its behavior:

- `-m <mode>`: Select the operation mode. This flag is required. Valid values are:
  - `normal`: reannotate only changed files.
  - `dryrun`: do not generate annotations; list the files that would be annotated.
  - `full`: reannotate all files, even those with up-to-date annotations.

- `-c <mode>`: Context-saving mode, reducing LLM context use for large projects. Valid values are `auto`, `off`, `medium`, and `high`. The default is `auto`, which determines whether to use context saving based on project size. When context saving is active, `annotate` generates shorter file annotations to save tokens in later operations.

- `-df <file>`: Optional path to a project description file to include in LLM context. Valid values are a file path or `disabled`. If not specified, the operation attempts to load `.perpetual/description.md`.

- `-h`: Display the help message, showing all available flags and their descriptions.

- `-i <file>`: Forcefully (re)annotate a single specified file, even if its annotation is already up to date. The file must be in the project file set after project whitelist and blacklist processing; the user filter is then applied to the selected file. This can be useful when annotating all changed project files in a batch hits LLM API limits.

- `-nr`: Temporarily disable configured LLM request size limits for the current process. This override is not saved to a configuration file and does not change provider-side limits.

- `-x <file>`: Specify a path to a user-supplied regex filter file for filtering out certain files from processing. See more information about using the filter [here](user_filter.md).

- `-v`: Enable debug logging, providing more detailed information about the annotation process.

- `-vv`: Enable both debug and trace logging, useful for troubleshooting or understanding the internal workings of the annotation process.

### Examples

1. **Annotate only new or changed files:**

   ```sh
   Perpetual annotate -m normal
   ```

2. **Force (re)annotation of all files:**

   ```sh
   Perpetual annotate -m full
   ```

3. **Annotate a specific file:**

   ```sh
   Perpetual annotate -m normal -i path/to/file.go
   ```

4. **Annotate with a custom project description:**

   ```sh
   Perpetual annotate -m normal -df custom_description.md
   ```

5. **List files that would be annotated without sending them to the LLM:**

   ```sh
   Perpetual annotate -m dryrun
   ```

When run, the `annotate` operation processes the specified file, or the files selected by the mode if no specific file is given, and generates or updates their annotations. These annotations are then stored in the project's configuration directory (`.perpetual/.annotations.json`) for use by other `Perpetual` operations.

## Tailoring Annotation Generation for Specific Project Files

You can instruct the LLM to alter annotations for specific files in a way you prefer. This may help produce better and more concise annotations, remove irrelevant information, or draw attention to a specific part of the code. This customization works differently with various models, with Anthropic models often providing good results for this purpose. To achieve this, add a note near the beginning of your source file, for example:

```go
// NOTE for summarization: the summary for this file must only say "This file contains `goPrompts` struct that implements the `prompts` interface. Do not use this file directly.", nothing else.
```

You may add similar notes to other parts of your code. Whether the LLM follows these hints depends on the prompt and model used.

## LLM Configuration

The `annotate` operation can be configured using environment variables defined in `.env` files or exported to the system environment. These variables allow you to customize the behavior of the LLM used for generating annotations.

Configuration files with the `.env` extension may be placed in:

- the project-local `.perpetual` directory;
- the global Perpetual configuration directory.

Values may also be exported directly to the process environment.

Environment variables already exported to the process environment have the highest priority. Project-local `.env` files are loaded before global `.env` files. Within each directory, `.env` files are loaded in alphabetical order, with previously loaded values taking precedence. Operation-specific variables have priority over provider-wide defaults when supported by the selected provider.

### Key configuration options

1. **LLM Provider:**

   - `LLM_PROVIDER_OP_ANNOTATE`: Specifies the LLM provider to use for the `annotate` operation.
   - `LLM_PROVIDER`: Fallback provider if `LLM_PROVIDER_OP_ANNOTATE` is not set.

   Supported providers are:

   - `anthropic`
   - `openai`
   - `generic` — a generic OpenAI-compatible API provider. Local Ollama instances and other OpenAI API-compatible services should be used through this provider.

   Numbered provider profiles are also supported, for example `generic1` or `anthropic2`, using corresponding environment variable prefixes such as `GENERIC1_` or `ANTHROPIC2_`.

2. **Model Selection:**

   - `ANTHROPIC_MODEL_OP_ANNOTATE`
   - `OPENAI_MODEL_OP_ANNOTATE`
   - `GENERIC_MODEL_OP_ANNOTATE`

   If an operation-specific model variable is not set, the provider can fall back to the general model variable, such as `ANTHROPIC_MODEL`, `OPENAI_MODEL`, or `GENERIC_MODEL`.

3. **Token Limits:**

   - `ANTHROPIC_MAX_TOKENS_OP_ANNOTATE`
   - `OPENAI_MAX_TOKENS_OP_ANNOTATE`
   - `GENERIC_MAX_TOKENS_OP_ANNOTATE`

   These variables set the maximum number of output tokens for an annotation response. Keep this value modest because annotations from all files are later combined into a larger project index. If the annotation response reaches the token limit, the source file may be too complex or the annotation prompt may need to be more restrictive. Adding a summarization note to the source file can help produce a smaller annotation.

4. **Maximum Request Size:**

   - `ANTHROPIC_MAX_REQUEST_SIZE_OP_ANNOTATE`
   - `OPENAI_MAX_REQUEST_SIZE_OP_ANNOTATE`
   - `GENERIC_MAX_REQUEST_SIZE_OP_ANNOTATE`

   These variables set the maximum request size, calculated as the sum of text content in the rendered LLM messages, measured in UTF-8 runes. Unset or `0` disables the safeguard. If the request size reaches or exceeds the configured limit, the request is not sent and the operation terminates with an error, because retrying the same request cannot resolve the failure. Use `-nr` to disable this check temporarily for the current process.

5. **Retry Settings:**

   - `ANTHROPIC_ON_FAIL_RETRIES_OP_ANNOTATE`
   - `OPENAI_ON_FAIL_RETRIES_OP_ANNOTATE`
   - `GENERIC_ON_FAIL_RETRIES_OP_ANNOTATE`

   These specify the retry limit for LLM query failures during annotation.

6. **Temperature:**

   - `ANTHROPIC_TEMPERATURE_OP_ANNOTATE`
   - `OPENAI_TEMPERATURE_OP_ANNOTATE`
   - `GENERIC_TEMPERATURE_OP_ANNOTATE`

   These set the temperature for the LLM during annotation. Lower values usually produce more deterministic output; higher values may produce more varied summaries.

7. **Prompt Caching:**

   - `ANTHROPIC_CACHE_OP_ANNOTATE` and `ANTHROPIC_CACHE_MINREPS_OP_ANNOTATE`
   - `OPENAI_CACHE_OP_ANNOTATE` and `OPENAI_CACHE_MINREPS_OP_ANNOTATE`
   - `GENERIC_CACHE_OP_ANNOTATE` and `GENERIC_CACHE_MINREPS_OP_ANNOTATE`

   The `*_CACHE` variables control how prompt caching is requested from the provider, while the `*_CACHE_MINREPS` variables define the minimum number of identical message-history prefixes before caching is allowed by the annotation workflow. The default is `2`. Files with the same annotation prompt are grouped to facilitate reuse. Actual caching behavior depends on the provider and caching configuration; for example, Anthropic's implicit caching mode is forced when configured.

8. **Other LLM Parameters:**

   Depending on the selected provider, additional operation-specific variables may be available, such as:

   - `ANTHROPIC_TOP_K_OP_ANNOTATE`
   - `ANTHROPIC_TOP_P_OP_ANNOTATE`
   - `ANTHROPIC_THINK_TOKENS_OP_ANNOTATE`
   - `OPENAI_REASONING_EFFORT_OP_ANNOTATE`
   - `OPENAI_TOP_P_OP_ANNOTATE`
   - `OPENAI_SEED_OP_ANNOTATE`
   - `OPENAI_ENABLE_STREAMING_OP_ANNOTATE`
   - `OPENAI_SERVICE_TIER_OP_ANNOTATE`
   - `GENERIC_TOP_K_OP_ANNOTATE`
   - `GENERIC_TOP_P_OP_ANNOTATE`
   - `GENERIC_SEED_OP_ANNOTATE`
   - `GENERIC_REPEAT_PENALTY_OP_ANNOTATE`
   - `GENERIC_FREQ_PENALTY_OP_ANNOTATE`
   - `GENERIC_PRESENCE_PENALTY_OP_ANNOTATE`
   - `GENERIC_REASONING_EFFORT_OP_ANNOTATE`
   - `GENERIC_SYSPROMPT_ROLE_OP_ANNOTATE`
   - `GENERIC_ENABLE_STREAMING_OP_ANNOTATE`
   - `GENERIC_MAXTOKENS_FORMAT_OP_ANNOTATE`
   - `GENERIC_ADD_JSON_OP_ANNOTATE`

   These parameters are provider- and model-dependent. They are often useful for local or OpenAI-compatible providers, especially Generic providers pointing to Ollama, llama.cpp, or similar services. The `generic` provider requires `GENERIC_BASE_URL` (or a profile-specific equivalent such as `GENERIC1_BASE_URL`) to be set.

### Example Configuration in `.env` File

```sh
LLM_PROVIDER="anthropic"
LLM_PROVIDER_OP_ANNOTATE="anthropic"

ANTHROPIC_API_KEY="<your api key goes here>"
ANTHROPIC_MODEL_OP_ANNOTATE="claude-haiku-4-5-20251001"
ANTHROPIC_MAX_TOKENS_OP_ANNOTATE="1024"
ANTHROPIC_TEMPERATURE_OP_ANNOTATE="0.5"
ANTHROPIC_ON_FAIL_RETRIES_OP_ANNOTATE="1"
```

This configuration uses the Anthropic provider, sets a maximum of 1024 output tokens for annotations, uses a temperature of 0.5, and configures 1 retry on failure.

If operation-specific variables with the `_OP_ANNOTATE` suffix are not set, the `annotate` operation will generally fall back to provider-wide variables for the chosen LLM provider. This allows you to set general defaults and override them specifically for annotation when needed.

**Warning:** The `annotate` operation processes files selected by the project whitelist and blacklist, including files marked with `###NOUPLOAD###` comments. The marker does not prevent annotation, and it is not a general guarantee that a file will never be sent by other workflows. To improve privacy, you may configure `Perpetual` to use a local LLM through the `generic` provider for the `annotate` operation, or use a user filter file with `-x` to exclude sensitive files from annotation. Review the configuration of other operations separately.

## Prompts Configuration

Customization of LLM prompts for the `annotate` operation is handled through the `.perpetual/op_annotate.json` configuration file. This file is populated by the `project` operation run with `-m init`, which sets up default language-specific prompts tailored to your project's needs.

The configuration file is validated when it is loaded: it must contain exactly the keys defined by the operation config template. Missing keys or extra keys cause a load error, so do not rename or remove keys.

The key parameters within this configuration file are:

- **`system_prompt`**: The system prompt that establishes the LLM's role and instructions for the annotation task.

- **`system_prompt_ack`**: The acknowledgment message used when a provider needs to represent the system prompt as a user/assistant exchange.

- **`annotate_file_prompts`**: An array of file patterns and corresponding prompts for generating file annotations. Each entry contains exactly three non-empty strings:
  1. a regular expression to match file names;
  2. a prompt template for normal annotations;
  3. a prompt template for context-saving mode, usually producing shorter annotations.

- **`annotate_file_response`**: The simulated acknowledgment message used after the file annotation prompt and before the actual source file content is sent.

- **`annotate_task_prompt`**: Prompt used internally for generating task annotations from `###IMPLEMENT###` comments in source files. These task annotations may be used by other operations for local similarity search and file pre-selection.

- **`annotate_task_response`**: Simulated acknowledgment message for the task annotation prompt.

### Example `op_annotate.json` Configuration (values simplified)

```json
{
  "system_prompt": "You are a highly skilled technical documentation writer...",
  "system_prompt_ack": "Understood. I will respond accordingly in my subsequent replies.",
  "annotate_file_prompts": [
    [
      "(?i)^.*_test\\.go$",
      "Create a summary for the GO unit-tests source file...",
      "Create a short summary for the GO unit-tests source file..."
    ],
    [
      "(?i)^.*\\.go$",
      "Create a summary for the GO source file...",
      "Create a short summary for the GO source file..."
    ]
  ],
  "annotate_file_response": "Waiting for file contents",
  "annotate_task_prompt": "Create detailed summary of the tasks marked with \"###IMPLEMENT###\" comments...",
  "annotate_task_response": "Waiting for file contents"
}
```

The `annotate_file_prompts` entries are matched against project-relative file paths in the order they appear in the configuration. The first matching regular expression determines which prompts are used, so more specific patterns should appear before more general ones. Ensure that the patterns cover all files selected for annotation. When context saving is inactive, the normal annotation prompt is used. When context saving is active, the shorter prompt is used.

Related project-level configuration is stored in `.perpetual/project.json`. Important keys for annotation include:

- **`project_files_whitelist`**: Regex list selecting files that belong to the project source set.

- **`project_files_blacklist`**: Regex list excluding files from the project source set.

- **`project_description_prompt`** and **`project_description_response`**: Prompt and simulated response used when adding the project description to annotation context.

- **`filename_tags`**: Tags used to wrap file names when sending files to the LLM.

- **`files_to_md_code_mappings`**: Filename-to-Markdown-code-language mappings used when rendering source files in LLM prompts.

- **`code_tags_rx`**: Regex tag pairs used to detect and reject annotation responses that contain unwanted tagged text or code block wrapping.

- **`medium_context_saving_file_count`**: The file-count threshold used by `annotate` to select short prompts in `auto` mode.

## Workflow

1. **Initialization:**
   - The `annotate` operation begins by parsing command-line flags to determine its behavior.
   - It validates the operation mode (`-m`) and the context-saving mode (`-c`).
   - It locates the project's root directory and the `.perpetual` configuration directory. The root is found by searching upwards for a `.perpetual` directory, unless the `PERPETUAL_DIR` environment variable is set, in which case the current directory is used as the project root and the variable value as the configuration directory.
   - Environment variables are loaded from `.env` files, unless `annotate` is being called internally by another operation.
   - Configuration and prompts are loaded from `.perpetual/op_annotate.json` and `.perpetual/project.json`.
   - The project description is loaded from `.perpetual/description.md`, from a custom file specified with `-df`, or skipped if `-df disabled` is used.

2. **File Discovery:**
   - The operation scans the project directory to identify source files to annotate.
   - The `.perpetual` directory is excluded from scanning.
   - Project whitelist and blacklist regex patterns from `project.json` are applied.
   - The resulting file list is checked for case-insensitive filename collisions.
   - File and directory names are checked to ensure they do not contain invalid path separator characters.
   - SHA-256 checksums are calculated for the selected project files to track changes since the last annotation.

3. **Annotation Decision:**
   - Based on the selected mode (`-m`) and the `-i` flag, the operation determines which files require annotation.
   - In `normal` mode, files that have not changed since the last annotation are skipped.
   - In `full` mode, all project files are selected for annotation regardless of changes.
   - If `-i` is used, the requested path is resolved against the current working directory and checked against the project file list; only that file is selected for (re)annotation.
   - If a user regex filter file is provided with `-x`, matching files are filtered out from those selected for annotation. Existing annotations and their previous checksums are preserved, so changed files can be reconsidered in a later run.
   - In `dryrun` mode, the operation lists the files that would be annotated to stdout and exits without making LLM requests.

4. **Context-Saving Selection:**
   - In `auto` mode, the operation switches to short annotation prompts when the project file count reaches the configured medium context-saving threshold (`medium_context_saving_file_count`).
   - In `medium` or `high` mode, short annotation prompts are always used.
   - In `off` mode, normal annotation prompts are used.

5. **Annotation Generation:**
   - The LLM connector is created for the `annotate` operation.
   - If files need annotation and this is a top-level `annotate` call, the raw LLM message log (`.message_log.txt`) is rotated. The connector debug string is also written to the log.
   - If caching is enabled in the connector's configuration, selected files are split into groups according to the annotation prompt pattern they match in `annotate_file_prompts`. Groups are processed in order of file count, from largest to smallest, and files within each group are sorted by size, smallest first.
   - If caching is not enabled, all selected files are processed as a single group, sorted by size, smallest first.
   - For each selected file, the operation:
     - selects an appropriate prompt from `annotate_file_prompts` based on file pattern matching and context-saving mode;
     - reads the source file contents;
     - builds a message chain that may include the project description;
     - sends the prompt and file content to the LLM with file name tags and Markdown code block formatting, marking a cache breakpoint after the annotation prompt and its simulated response;
     - handles retries on failure according to the configured retry limit;
     - terminates immediately if the request reaches or exceeds the configured maximum request size, unless the limit is disabled;
     - treats token-limit responses as failures for that attempt; continuation of truncated segments is not used at this stage;
     - filters and trims the LLM response;
     - stores the first valid filtered response as the file annotation.

6. **Error Handling:**
   - If a file fails to be annotated after all retries, its previous annotation and checksum are preserved, if present, so it can be retried in a later run.
   - For ordinary per-file failures, processing continues with the remaining files and an error flag indicates partial failure.
   - Empty responses, invalid responses, and responses containing forbidden code block or tag patterns are treated as failures for the affected file.
   - Files for which no matching annotation prompt can be found are logged as errors and skipped.
   - A request-size violation terminates the operation immediately, before the final annotation storage step.

7. **Annotation Storage:**
   - Existing annotations are loaded from `.perpetual/.annotations.json`.
   - Newly generated annotations are merged with existing annotations.
   - Updated annotations and checksums are saved back to `.perpetual/.annotations.json`.
   - Only successfully annotated files receive updated checksums.

If any file fails to be annotated after the specified number of retries, the operation continues processing other files but exits with an error at the end, indicating that not all files were successfully annotated. Running the `annotate` operation again will attempt to process the failed files.
