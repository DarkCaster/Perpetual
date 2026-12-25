# Configuration

Perpetual employs a configuration system that allows you to tailor the application's behavior to suit your project's needs. The configuration is divided into two main types:

1. **Environment Configuration**  
   Machine- and instance-specific settings such as LLM provider details, API keys, and model parameters. These can be set directly in the system environment or defined in `*.env` files. They should **not** be committed to version control.

2. **Project Configuration**  
   Project-specific settings defined in JSON format. These control aspects such as file-selection filters, LLM prompts for different file types, response parsing tags, context-saving behavior, and operation-specific templates. These files reside in the `.perpetual` subdirectory by default and can usually be added to version control.

## LLM Configuration

Perpetual relies on Large Language Models (LLMs) for various operations. The LLM configuration includes provider selection, authentication, model parameters, embedding settings, and per-operation or per-stage overrides.

### Environment Variables and `.env` Files

LLM settings are read from environment variables and from `.env` files loaded by Perpetual. Loading occurs in this order:

1. **System Environment Variables**  
   Variables already set in your shell or operating system take highest priority.

2. **Project `*.env` Files**  
   All files ending in `.env` located in the project's configuration directory. They are loaded in alphabetical order; a variable already set by the system or by an earlier file is not overridden.

3. **Global `*.env` Files**  
   All files ending in `.env` in your global Perpetual config directory:
   - Unix/Linux: `$HOME/.config/Perpetual/`
   - Windows: `%AppData%\Roaming\Perpetual\`

Project-level settings take precedence over settings from the global config directory, and environment variables present in the shell at launch time take precedence over both.

You can use the `perpetual onboard` operation to validate the global environment configuration, or to create a system-wide global `.env` configuration for a supported provider with a single command (see `perpetual onboard -m install -p <provider>`). The `install` mode also accepts `-km` (`Bearer` or `Basic`) to write the auth method and `-k` to write the API key or `login:password` value. The `-m check` mode prints active variables, reports missing or invalid settings, and lists the provider and model selected for each operation and stage. It loads global configuration but does not load project `.env` files. Note that `install` mode first removes **all non-directory files** in the global config directory, so keep copies of any global settings you want to preserve.

By default, `perpetual project -m init -l <lang>` does **not** create `*.env.example` files. Use the `-ex` flag (`perpetual project -m init -l <lang> -ex`) to generate example files named `*.env.example` in `.perpetual` as a reference. **`*.env.example` files are not loaded** by Perpetual.

### Key Environment Variables

Use the generated `*.env.example` files as templates. Common settings include:

- **Directory Override**
  - `PERPETUAL_DIR`: Overrides the default `.perpetual` directory location. If not set, Perpetual searches for a `.perpetual` directory in the current directory and then parent directories. If `PERPETUAL_DIR` is set, the current working directory is treated as the project root. Set this variable in the environment before launching Perpetual, as the directory is located before its `.env` files are loaded.

- **Text Encoding**
  - `FALLBACK_TEXT_ENCODING`: Fallback encoding for files that cannot be read as UTF-8/16/32, for example `"windows-1252"`. If unset, `windows-1252` is used. Encoding names are resolved through `golang.org/x/text/encoding/ianaindex`.

- **Provider Selection**
  - `LLM_PROVIDER`: Default provider profile. Supported values are `anthropic`, `openai`, and `generic`. Local Ollama instances, Azure OpenAI, and other OpenAI-compatible services should use the `generic` provider.
  - `LLM_PROVIDER_OP_<OPERATION>`: Operation- or stage-specific provider override.

  Operation names are uppercased internally. Examples:
  - `LLM_PROVIDER_OP_ANNOTATE`
  - `LLM_PROVIDER_OP_EMBED`
  - `LLM_PROVIDER_OP_IMPLEMENT_STAGE1`
  - `LLM_PROVIDER_OP_IMPLEMENT_STAGE2`
  - `LLM_PROVIDER_OP_IMPLEMENT_STAGE3`
  - `LLM_PROVIDER_OP_IMPLEMENT_STAGE4`
  - `LLM_PROVIDER_OP_DOC_STAGE1`
  - `LLM_PROVIDER_OP_DOC_STAGE2`
  - `LLM_PROVIDER_OP_EXPLAIN_STAGE1`
  - `LLM_PROVIDER_OP_EXPLAIN_STAGE2`

  You can append a numeric profile suffix to a provider name, for example `generic2` or `openai1`. This makes Perpetual read settings from prefixes such as `GENERIC2_` or `OPENAI1_`.

- **Authentication**
  - `<PROFILE>_AUTH`: Preferred name for the credential — an API key, a bearer token, or `login:password`.
  - `<PROFILE>_API_KEY`: Accepted alternative (checked after `<PROFILE>_AUTH`). Deprecated for the generic profile, but still supported.
  - `<PROFILE>_AUTH_TYPE`: Only used by the `generic` profile: `"Bearer"` (default) or `"Basic"`.
  - `GENERIC_BASE_URL`: Base URL of the OpenAI-compatible endpoint. It is **required** for the generic profile; `OPENAI_BASE_URL` and `ANTHROPIC_BASE_URL` are optional overrides.
  - Authentication is mandatory for the `anthropic` and `openai` profiles, but optional for the generic one (some local servers require no credentials).

- **SOCKS5 Proxy**
  - `<PROFILE>_SOCKS5_ADDR`: Optional SOCKS5 proxy address, such as `proxy.example.com:1080`. Leave unset to disable the proxy.
  - `<PROFILE>_SOCKS5_AUTH`: Optional proxy credentials in `login:password` format.

  The proxy applies to requests using that provider profile. If the configured proxy fails, requests do not fall back to a direct connection.

- **Model Selection**
  - `<PROFILE>_MODEL`: Default model name.
  - `<PROFILE>_MODEL_OP_<OPERATION>`: Model override for a specific operation or stage.
  - Embedding operations require an explicit `<PROFILE>_MODEL_OP_EMBED` value; the `<PROFILE>_MODEL` fallback is not used for them. Anthropic does not provide embedding support in Perpetual.

- **Common Generation Parameters**
  - `<PROFILE>_MAX_TOKENS`: Default maximum output tokens.
  - `<PROFILE>_MAX_TOKENS_OP_<OPERATION>`: Operation-specific maximum output tokens. For the Anthropic profile, an operation-specific or default value is required; the OpenAI and generic profiles omit the field when it is unset.
  - `<PROFILE>_MAX_REQUEST_SIZE`: Maximum text-generation request size in characters, counted as UTF-8 runes across rendered message text. Unset or `0` disables the safeguard; negative values are rejected.
  - `<PROFILE>_MAX_REQUEST_SIZE_OP_<OPERATION>`: Operation-specific request size limit.
  - `<PROFILE>_MAX_TOKENS_SEGMENTS`: Maximum number of continuation segments when an operation supports continuing after the token limit (default `3`).
  - `<PROFILE>_ON_FAIL_RETRIES`: Default retry count for failed LLM calls (default `3`).
  - `<PROFILE>_ON_FAIL_RETRIES_OP_<OPERATION>`: Operation-specific retry count.
  - `<PROFILE>_TEMPERATURE`: Default sampling temperature.
  - `<PROFILE>_TEMPERATURE_OP_<OPERATION>`: Operation-specific sampling temperature.
  - `<PROFILE>_TOP_P`, `<PROFILE>_TOP_K`, `<PROFILE>_SEED`, `<PROFILE>_REPEAT_PENALTY`, `<PROFILE>_FREQ_PENALTY`, `<PROFILE>_PRESENCE_PENALTY`: Provider-dependent tuning options where supported.

  If a text-generation request reaches or exceeds the configured request size limit, Perpetual aborts the operation instead of retrying, because resending the same request cannot fix the problem. The count is a rough safeguard, not a token count, and may not include text added by later request transformations.

  The `-nr` flag temporarily disables configured request size limits for the current run. It is available for `annotate`, `embed`, `implement`, `doc`, `explain`, and `report`; the override is process-wide and is not saved to configuration. The size check applies to text-generation queries, not embedding requests.

- **Streaming**
  - `<PROFILE>_ENABLE_STREAMING`
  - `<PROFILE>_ENABLE_STREAMING_OP_<OPERATION>`

  Streaming support is provider- and model-dependent. For the generic profile, `0` (default) disables streaming and a positive value enables it. For the OpenAI profile, `0` disables streaming; otherwise, the connector uses streaming where its model-specific handling permits it.

- **Incremental File-Change Mode**
  - `<PROFILE>_INCRMODE_SUPPORT`: Enables or disables incremental search-and-replace file modification mode (on by default).
  - `<PROFILE>_INCRMODE_SUPPORT_OP_<OPERATION>`: Operation-specific override.
  - `<PROFILE>_INCRMODE_RETRIES`: Number of retries for applying incremental changes before falling back to full-file generation.

- **Reasoning / Thinking Options**
  - Anthropic: `<PROFILE>_THINK_TOKENS` and `<PROFILE>_THINK_TOKENS_OP_<OPERATION>`. The value can be a numeric token budget (`> 0` enables thinking with that budget), a string effort level (for example `low`, `medium`, `high`, `xhigh`, `max`) for models that support adaptive thinking, or the special value `disabled` to explicitly turn thinking off. A numeric value below `1` removes the `thinking` parameter from the request.
  - OpenAI/Generic: `<PROFILE>_REASONING_EFFORT` and `<PROFILE>_REASONING_EFFORT_OP_<OPERATION>` where supported by the provider and model.
  - Generic response filtering: `<PROFILE>_THINK_RX_L`, `<PROFILE>_THINK_RX_R`, `<PROFILE>_OUT_RX_L`, and `<PROFILE>_OUT_RX_R`, with operation-specific variants, can be used to remove or extract parts of responses from models that include reasoning markup in plain text.

- **System Prompt Role**
  - `<PROFILE>_SYSPROMPT_ROLE`: Only read by the generic profile. Supported values are `system` (default), `developer`, and `user`. When `user` is selected, the system prompt is converted into a user query plus an assistant acknowledgment message pair.
  - The OpenAI profile does not expose this setting; the connector converts the system prompt automatically depending on the detected model family.

- **Prompt Prefixes and Suffixes**
  - `<PROFILE>_SYSTEM_PFX`, `<PROFILE>_SYSTEM_SFX`
  - `<PROFILE>_USER_PFX`, `<PROFILE>_USER_SFX`
  - Only implemented for the generic profile. Operation-specific variants are also supported with `_OP_<OPERATION>`.

- **Embedding Settings**
  - `<PROFILE>_EMBED_DOC_CHUNK_SIZE`
  - `<PROFILE>_EMBED_DOC_CHUNK_OVERLAP`
  - `<PROFILE>_EMBED_SEARCH_CHUNK_SIZE`
  - `<PROFILE>_EMBED_SEARCH_CHUNK_OVERLAP`
  - `<PROFILE>_EMBED_DIMENSIONS`
  - `<PROFILE>_EMBED_SCORE_THRESHOLD`
  - `<PROFILE>_EMBED_DOC_PREFIX`
  - `<PROFILE>_EMBED_SEARCH_PREFIX`

  Chunk sizes are measured in characters, not tokens, and are highly model-dependent. The overlap values must be smaller than their corresponding chunk sizes. Chunk size, overlap, dimensions, and score threshold are supported by both the OpenAI and generic profiles; the query prefixes are supported by the generic profile only.

- **Prompt Caching**
  - `<PROFILE>_CACHE`
  - `<PROFILE>_CACHE_OP_<OPERATION>`
  - `<PROFILE>_CACHE_MINREPS`: Minimum number of equal message-history/prefix repetitions used to decide whether caching may be beneficial. Default is `2`.
  - `<PROFILE>_CACHE_MINREPS_OP_<OPERATION>`: Operation-specific override.

  Values of `<PROFILE>_CACHE`:
  - Anthropic: unset or `0` — do not modify API requests (caching is left at provider defaults); `1` — explicit caching with breakpoints and a 5-minute TTL; `2` — force implicit caching; any other value — explicit caching with that value used as the cache-control TTL (for example `1h`).
  - OpenAI/Generic: unset or `0` — do not modify API requests (implicit caching may still apply); `-1` — declare explicit caching without setting breakpoints, which effectively disables it; `1` — explicit caching with breakpoints; any other value — explicit caching with breakpoints and that value used as TTL.

  Perpetual uses the minimum repetition setting and the operation's expected request pattern to decide whether to allow explicit cache breakpoints. Actual caching also depends on the provider and model. For the last file in implementation stage 4, Perpetual omits the newest explicit breakpoint to avoid an unnecessary cache write; forced Anthropic implicit caching operates independently of these breakpoints.

- **Provider-Specific Request Options**
  - Generic provider:
    - `GENERIC_MAXTOKENS_FORMAT`: Selects old (`max_tokens`) or new (`max_completion_tokens`) max-token request field format.
    - `GENERIC_API_VERSION`: Adds an `api-version` URL query parameter where needed.
    - `GENERIC_ADD_JSON`: Injects an additional JSON object into outgoing requests.
  - OpenAI provider:
    - `OPENAI_SERVICE_TIER`
    - `OPENAI_SERVICE_TIER_FALLBACK`: Fallback service tier activated automatically after eligible failures (HTTP 429, 500, 501, 502, 503, 520, or an unexpected finish reason).
    - `OPENAI_SERVICE_TIER_FALLBACK_RETRIES`: Number of additional eligible failures before activating the fallback; defaults to `0`.
  - Anthropic provider:
    - `ANTHROPIC_THINK_TOKENS`, `ANTHROPIC_TOP_K`, `ANTHROPIC_TOP_P` and their operation-specific variants.

Refer to the comments within the generated `*.env.example` files for provider-specific defaults and additional options. You may create a single `.env` file or multiple `.env` files with settings for the providers you use.

**Security**: `.env` files may contain sensitive credentials. Do not commit them to version control. Raw LLM message logs may also contain source code, prompts, and responses.

## Project Configuration

Project configuration files allow you to customize Perpetual's behavior on a per-project basis. They are stored as JSON files under the `.perpetual` directory by default.

### Configuration Files

- **Global Project Settings**
  - `project.json`: Defines file-selection filters, Markdown code-block mappings, context-saving parameters, filename/code/delete tags, no-upload markers, and incremental mode parsing settings.
  - `description.md`: Optional project description file that provides additional context to the LLM.
  - `description.md.template`: Template written by `project -m init` when no nonempty description file is supplied. It is not loaded by any operation and is meant to be edited into `description.md`.

  Operations that accept `-df` can use another description file or `-df disabled` to disable it. For `report`, `-df` is forwarded to annotation rather than added directly to the report.

- **Operation-Specific Settings**
  - `op_annotate.json`: Prompts for source-file annotation and task annotation.
  - `op_implement.json`: Prompts and regexes for code implementation.
  - `op_doc.json`: Prompts for documentation generation and refinement.
  - `op_explain.json`: Prompts and output formatting for project explanation.
  - `op_report.json`: Prompts and filename formatting for report generation.

Perpetual validates these JSON files against built-in templates when loading them. Missing required keys or extra unknown keys cause configuration loading to fail. String and numeric values and several operation-specific structures are also checked, and relevant regular expressions are compiled during loading.

Running `project -m init` again replaces the generated project and operation configuration files. Back up customizations before reinitializing.

### Generated and Ignored Runtime Files

`perpetual project -m init` creates a `.gitignore` inside `.perpetual` that ignores runtime and sensitive files such as:

- `*.env`
- `.annotations.json`
- `.embeddings.msgpack`
- `.perpetual.lock` (lockfile used to prevent running multiple instances at the same time for a single project)
- `.message_log.txt*` (raw LLM message log and its rotated copies)
- `.stash`
- `.implement_state.json` (the `implement` operation's intermediate step-by-step state file, created by `implement -p start` and read by `implement -p finish`)

The saved implementation state is not removed by `-p finish`; a subsequent normal run or `-p start` removes any existing state before proceeding.

The operation JSON files and `project.json` are intended to be project configuration and are normally suitable for version control. Review `description.md` before committing it, because it may contain project-specific or sensitive context.

### `project.json` Parameters

`project.json` controls which files are included or excluded, how code is mapped to Markdown, and how context-saving behavior works.

File path regular expressions are matched against project-root-relative paths. For portability, default configs often use patterns that match both `/` and `\` separators.

- `project_files_whitelist`: Array of regex patterns for files to include.
- `project_files_blacklist`: Array of regex patterns for files to exclude.
- `project_test_files_blacklist`: Array of regex patterns for unit-test files. Test files are included by default and are excluded when an applicable operation is run with its `-u` (exclude tests) flag.
- `files_to_md_code_mappings`: A 2D array of `[pattern, language]` mappings for Markdown code blocks. If no mapping matches, Perpetual falls back to built-in extension-based mappings.
- `project_index_prompt`: Prompt used when presenting the project file index and annotations to the LLM.
- `project_index_response`: Simulated response paired with the project index prompt.
- `project_description_prompt`: Prompt used when adding `description.md` or another project description file to LLM context.
- `project_description_response`: Simulated response paired with the project description prompt.
- `filename_tags`: Opening and closing tags used when embedding filenames in prompts.
- `filename_tags_rx`: Regex pairs used to parse filenames from LLM responses.
- `delete_tags`: Opening and closing tags used when representing files selected for deletion.
- `delete_tags_rx`: Regex pairs used to parse deletion requests from LLM responses.
- `code_tags_rx`: Regex pairs used to parse code blocks from LLM responses.
- `noupload_comments_rx`: Regex patterns for comments that mark files as "no-upload".
- `medium_context_saving_file_count`: File count threshold for medium context-saving mode.
- `high_context_saving_file_count`: File count threshold for high context-saving mode.
- `medium_context_saving_select_percent`: Percentage of files to preselect in medium context-saving mode.
- `medium_context_saving_random_percent`: Percentage of randomized files in medium context-saving mode, calculated relative to the selected set.
- `high_context_saving_select_percent`: Percentage of files to preselect in high context-saving mode.
- `high_context_saving_random_percent`: Percentage of randomized files in high context-saving mode, calculated relative to the selected set.
- `files_incremental_mode_min_length`: 2D array of `[pattern, min_length]` records. Incremental file-change mode is only used for files that match a pattern and are at least that many bytes long after text decoding.
- `files_incremental_mode_rx`: Regex patterns for parsing incremental search-and-replace blocks. The default format uses `SEARCH>>>`, `<<<REPLACE>>>`, and `<<<DONE`.

The `delete_tags` and `delete_tags_rx` entries support the file deletion feature of the `implement` operation, which is useful for refactoring or cleanup tasks. During the planning stage, the LLM can request files to be deleted using the delete tags, and generated stashes record and apply deleted file states.

**No-upload markers are not a general confidentiality boundary.** Annotation and embedding process selected project files without applying the no-upload filter, and a full-code report includes selected source files. Other operation stages have their own filtering behavior. Use project or user blacklist filters to exclude files that must not be processed, and review files and reports before sharing them.

Partial example excerpt:

```json
{
  "project_files_whitelist": ["(?i)^.*\\.go$"],
  "project_files_blacklist": ["(?i)^vendor(\\\\|\\/).*"],
  "project_test_files_blacklist": ["(?i)^.*_test\\.go$"],
  "files_to_md_code_mappings": [
    [".*\\.go$", "go"],
    [".*\\.py$", "python"],
    [".*\\.md$", "markdown"]
  ],
  "medium_context_saving_file_count": 500,
  "high_context_saving_file_count": 1000,
  "medium_context_saving_select_percent": 60.0,
  "medium_context_saving_random_percent": 25.0,
  "high_context_saving_select_percent": 50.0,
  "high_context_saving_random_percent": 20.0,
  "files_incremental_mode_min_length": [
    [".*\\.go$", 1000],
    [".*\\.py$", 500]
  ],
  "files_incremental_mode_rx": [
    "(?m)(^|\\n)\\s*SEARCH>>>\\s*($|\\n)",
    "(?m)(^|\\n)\\s*<<<REPLACE>>>\\s*($|\\n)",
    "(?m)(^|\\n)\\s*<<<DONE\\s*($|\\n)"
  ]
}
```

This is only an excerpt. A real `project.json` must include all keys required by the template generated by `perpetual project -m init`.

### Context-Saving Modes

Several operations support a context-saving flag:

```text
-c auto|off|medium|high
```

The mode affects how many project files are considered before asking the LLM to choose or process relevant files.

- `off`: disables context-saving preselection.
- `medium`: uses medium percentages from `project.json`.
- `high`: uses high percentages from `project.json`.
- `auto` (default): chooses context-saving behavior based on project file count.

For documentation, explanation, and implementation operations, context saving relies on local similarity search when embeddings are available. If embeddings are not configured or local search returns no results, Perpetual falls back to using the full available file list.

For annotation generation, context saving selects the shorter prompt variant from `annotate_file_prompts` when enabled. In `auto` mode, annotation uses the shorter variant when the file count reaches the medium threshold; stage 1 preselection uses the configured thresholds when the file count exceeds them.

### `op_*.json` Parameters

Operation configuration files define prompts, parsing tags, and operation-specific behavior.

#### Common Prompt Fields

Many operation configs include:

- `system_prompt`: The system context for the LLM.
- `system_prompt_ack`: A simulated acknowledgment used when a provider/model requires the system prompt to be represented as a user/assistant exchange.
- `code_prompt`: Prompt used before providing relevant source files to the LLM.
- `code_response`: Simulated response paired with `code_prompt`.

#### `op_annotate.json`

Annotation configuration includes:

- `system_prompt`
- `system_prompt_ack`
- `annotate_task_prompt`: Prompt used to summarize tasks marked with implementation comments.
- `annotate_task_response`: Simulated response for task annotation.
- `annotate_file_prompts`: Array of `[file_pattern, full_prompt, short_prompt]` records. The first matching file pattern selects the prompt. The short prompt is used when context saving is enabled for annotation.
- `annotate_file_response`: Simulated response before file contents are sent.

#### `op_implement.json`

Implementation configuration includes prompts and parsing settings for the implementation workflow:

- `implement_comments_rx`: Regex patterns used to find `###IMPLEMENT###` task comments.
- `filename_embed_rx`: Regex used to substitute the target filename into stage 4 prompts.

Stage 1 file-selection prompts:

- `stage1_analysis_prompt`
- `stage1_task_analysis_prompt`

Stage 2 review/planning prompts:

- `code_prompt`
- `code_response`
- `stage2_noplanning_prompt`
- `stage2_noplanning_response`
- `stage2_reasonings_prompt`
- `stage2_reasonings_prompt_final`
- `stage2_task_reasonings_prompt`
- `stage2_task_reasonings_prompt_final`

Stage 3 file-modification list prompts:

- `stage3_planning_prompt`
- `stage3_extra_files_prompt`

Stage 4 code generation prompts:

- `stage4_changes_done_prompt`
- `stage4_changes_done_response`
- `stage4_process_prompt`
- `stage4_continue_prompt`
- `stage4_process_incremental_prompt`

The `implement` operation selects its operation mode with the `-m` flag:

- `-m task`: Provide task instructions from a text file or stdin using the `-i` flag. This mode uses planning and can affect project files, including new files. It uses the `stage1_task_analysis_prompt` and the `stage2_task_reasonings_*` prompts.
- `-m comment`: Generate code marked with `###IMPLEMENT###` comments in the source code. This mode uses planning and can affect project files beyond those containing the comments, using the `stage1_analysis_prompt` and `stage2_reasonings_*` prompts.
- `-m comment-fast`: Generate code marked with `###IMPLEMENT###` comments, but only modify files that contain those comments. It skips work-plan and file-list generation, using the `stage2_noplanning_*` prompts to prepare context for stage 4.

For `task` and `comment`, the `-p` flag (`start`/`finish`) controls managed step-by-step execution: `-p start` performs the preparation stages, saves an intermediate state, and writes a Markdown report of the planned changes to stdout or the file specified by `-o`. `-p finish` resumes from that saved state and performs the code-generation stage.

#### `op_doc.json`

Documentation configuration includes:

- `system_prompt`
- `system_prompt_ack`
- `example_doc_prompt`
- `example_doc_response`
- `stage1_refine_prompt`
- `stage1_write_prompt`
- `code_prompt`
- `code_response`
- `stage2_refine_prompt`
- `stage2_write_prompt`
- `stage2_continue_prompt`

#### `op_explain.json`

Explanation configuration includes:

- `system_prompt`
- `system_prompt_ack`
- `output_files_header`
- `output_filename_tags`
- `output_filtered_filename_tags`
- `output_answer_header`
- `output_question_header`
- `stage1_question_prompt`
- `code_prompt`
- `code_response`
- `stage2_question_prompt`
- `stage2_continue_prompt`

The output formatting fields are used when Perpetual includes the original question and relevant file list in the generated answer.

#### `op_report.json`

Report configuration includes:

- `brief_prompt`: Prompt/header used when generating a brief report from annotations.
- `code_prompt`: Prompt/header used when generating a full source-code report.
- `filename_tags`: Tags used to render filenames in reports.

## Version Control and Customization

- Commit `project.json` and `op_*.json` files so all contributors use the same prompts, filters, and parsing rules.
- Do not commit real `.env` files.
- Review `description.md` before committing it, especially if it contains sensitive project details.
- Use the generated `*.env.example` files (created with `perpetual project -m init -l <lang> -ex`) as references, but keep provider credentials and local model settings in `.env` files.
- You can customize prompts, regexes, and file filters to fit your project, but keep the required JSON keys intact because Perpetual rejects missing or extra keys during config loading.
