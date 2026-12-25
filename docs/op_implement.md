# Implement Operation

The `implement` operation is a core feature of the Perpetual tool designed to automate code implementation based on user-provided instructions. It uses Large Language Models (LLMs) to analyze your project, understand its context, and generate, modify, or delete code files according to your specifications.

## Understanding the Implement Operation

The `implement` operation runs in one of three modes selected with the required `-m` flag: `task`, `comment`, or `comment-fast`.

In `task` mode (`-m task`), you provide implementation instructions via standard input or from a file using the `-i` flag, bypassing the search for `###IMPLEMENT###` comments. Task mode uses planning and can modify, create, or delete project files that pass the applicable filters. This is the **recommended** mode for most use cases, as it lets you describe requirements without modifying source files and supports broader, coordinated changes.

In `comment` mode (`-m comment`), the operation identifies and processes files marked with `###IMPLEMENT###` comments. These comments indicate where new code should be generated or existing code modified. Comment mode uses planning, so it can also modify other files, create new files, or delete files if needed.

In `comment-fast` mode (`-m comment-fast`), the operation also processes `###IMPLEMENT###` comments but **skips planning**. It only modifies the files containing those comments and does not create or delete files. This mode saves API calls and tokens for simple, localized edits.

The operation follows a multi-stage process:

1. **Project Analysis**  
   The operation uses the project configuration, file list, and available annotations to understand the codebase.

2. **Target File Identification**  
   In task mode, Perpetual does not search for `###IMPLEMENT###` comments; relevant files are selected according to the task and project index. In comment and comment-fast modes, files containing matching comments are identified as initial targets.

3. **Context Gathering**  
   The operation collects target files and related project files to provide context to the LLM.

4. **Planning and Code Generation**  
   In task and comment modes, the LLM generates a work plan and selects files to modify, create, or delete. It then generates code for each selected file. In comment-fast mode, it skips the work plan and file-selection request and generates changes only for the initial target files.

5. **Integration**  
   Generated changes and requested deletions are saved as a *stash* and then automatically applied. You can use the `stash` operation to roll changes back or re-apply them. Alternatively, use managed step-by-step execution with `-p` to review the work plan and scheduled file changes before code generation and application.

## Workflow and Usage Guide

To use the `implement` operation, follow this typical workflow:

1. **Project Setup**
   - Create the basic structure of your project, including main files and directories.
   - Initialize the project for Perpetual using the `project` operation, for example: `Perpetual project -m init -l <language>`. Add `-ex` to generate example environment files in `.perpetual`.
   - Create local `.env` configuration files at `<project_root>/.perpetual/*.env` and/or global configuration files at `~/.config/Perpetual/*.env` on Linux or `<User profile dir>\AppData\Roaming\Perpetual\*.env` on Windows. Existing process environment variables take precedence, followed by project-local files and then global files. Within each directory, files are loaded alphabetically, with earlier values taking precedence. Use the generated `*.env.example` files as references.

2. **Describing the Implementation**
   - In task mode, prepare a plain-text or Markdown description of the desired changes. Provide it through standard input or a file using `-i`.
   - In comment or comment-fast mode, use `###IMPLEMENT###` comments in source files to indicate where code should be generated or modified. Use task or comment mode if files need to be created or deleted.
   - Example of a comment-mode marker:

     ```go
     //###IMPLEMENT###
     //Create a function to check user input
     ```

3. **Running the Implement Operation**
   - Execute the operation using:

     ```sh
     Perpetual implement -m <mode> [flags]
     ```

   - Select `task`, `comment`, or `comment-fast` with the required `-m` flag.
   - For a two-phase workflow, use `-p start` and `-p finish` to review the generated plan before code is generated and applied.

4. **Reviewing and Iterating**
   - Review generated code and any created or deleted files for accuracy and consistency.
   - If necessary, use the `stash` operation to revert changes:

     ```sh
     Perpetual stash -m rollback
     ```

   - Refine your task instructions or `###IMPLEMENT###` comments and re-run the operation if needed.

5. **Finalizing**
   - Once satisfied, commit the changes to your version control system.
   - Repeat from step 2 for further implementations.

### Special Comments

- `###IMPLEMENT###`: Marks files for code implementation in comment and comment-fast modes. The configured `implement_comments_rx` patterns determine which comment lines are recognized.
- `###NOUPLOAD###`: Marks files that should generally be excluded as related/review files during the `implement`, `doc`, and `explain` workflows unless `-f` is used.

  **`###NOUPLOAD###` is not a complete data-protection mechanism.** Explicit implementation targets can still be sent to the LLM, and files may also be processed by `annotate` or sent to an embedding provider. During planning, Perpetual may add the contents of an unexpectedly selected existing file to the LLM message history—even if it is marked `###NOUPLOAD###`—to reduce the risk of overwriting it incorrectly.

  The marker also does not prevent all file operations: for example, a marked file may still be selected for deletion. To exclude sensitive files from processing, modification, and deletion, use the project whitelist/blacklist or a user filter file rather than relying on the marker.

## Examining Logs

Perpetual records LLM interactions in `<project_root>/.perpetual/.message_log.txt`. The log can help you inspect prompts, source contents, and responses, but it is not necessarily an exact record of the final HTTP request after provider-specific transformations. Treat it as sensitive.

For a normal implementation run, the log is rotated during preparation; up to five rotated copies are kept alongside the current log. A managed `-p finish` run resumes from the saved state without performing that preparation-stage rotation.

## Command-Line Usage

```sh
Perpetual implement -m <mode> [flags]
```

**Supported flags:**

- `-h`: Display help information about the `implement` operation.
- `-m <mode>`: Select the required operation mode: `task`, `comment`, or `comment-fast`.
  - `task`: Implement a task read from a file or stdin. Uses planning.
  - `comment`: Process `###IMPLEMENT###` comments with planning.
  - `comment-fast`: Process marked files without a work plan or Stage 3 file-selection request.
- `-p <mode>`: Managed step-by-step execution: `start` or `finish`.
  - `start`: Run preparation, save intermediate state, and output a work-plan and file-change report.
  - `finish`: Load saved state and run Stage 4.
  
  The CLI help describes this option as unavailable in `comment-fast` mode. The current implementation does not enforce that restriction, but no work plan is generated in that mode. If `-p` is omitted, pending state is removed before a normal run.
- `-o <file>`: Write the `-p start` report to a file. If empty or `-`, write it to stdout.
- `-c <mode>`: Context saving mode: `auto`, `off`, `medium`, or `high` (default: `auto`).
- `-df <file>`: Optional project description file, or `disabled` to omit it. By default, Perpetual loads `.perpetual/description.md` if present.
- `-f`: Disable the `no-upload` filter for files requested for review and processing.
- `-i <file>`: Task file for `-m task`. If empty or `-`, read the task from stdin. Only valid in task mode.
- `-n`: Skip updating annotations and embeddings; use existing data if available.
- `-ni`: Disable incremental search-and-replace mode.
- `-nf`: Process files intended for creation before other files in the Stage 4 list. By default, files are processed in the order suggested by the LLM.
- `-nr`: Temporarily disable configured LLM request size limits for the current process, including nested annotation calls. This override is not saved to a configuration file.
- `-s <n>`: Limit the number of related files returned by the local search following Stage 1 (default: 5). Set to `0` to disable that search. Context-saving pre-selection can still use embeddings independently.
- `-sp <n>`: Number of Stage 1 related-file selection passes (default: 1). More passes can select additional files but cost more API calls and tokens.
- `-u`: Exclude unit-test source files from processing. Tests are included by default.
- `-x <file>`: Path to a user-supplied regex filter file. See [user filters](user_filter.md).
- `-v`: Enable debug logging.
- `-vv`: Enable debug and trace logging.

## Managed Step-by-Step Execution

The `-p` flag splits preparation from code generation, allowing you to review the work plan and scheduled file changes before Stage 4.

- **`-p start`**: Runs the preparation stages, saves message history and file lists to `<project_root>/.perpetual/.implement_state.json`, and outputs a Markdown report. Use `-o` to write the report to a file instead of stdout. It does not generate or apply implementation changes, although preparation can update annotations, embeddings, logs, and the state file.
- **`-p finish`**: Loads the saved state, re-reads and caches referenced source files on a best-effort basis, and runs Stage 4. The resulting changes are saved and applied through the stash mechanism.

For example:

```sh
Perpetual implement -m task -p start -i task.md -o plan.md
# Review plan.md
Perpetual implement -m task -p finish
```

The `-m` flag is required on both invocations. Use the same mode when finishing. The saved state contains the prepared messages and file lists, not a snapshot validation mechanism: avoid changing the planned files between the two invocations, since the saved context may no longer match their current contents. The state file is not removed automatically after `-p finish`; starting a new preparation or running without `-p` removes the previous state.

The CLI help describes managed execution as unavailable in `comment-fast` mode, although the current implementation accepts the flags. That mode still skips planning, so its start report has no generated work plan.

## Implementation Details

The `implement` operation has four main stages.

### Stage 1: Context Gathering

1. **Update annotations and embeddings** using `annotate` and `embed`, unless `-n` is used or all project files are already selected as targets.
2. **Prepare a project index** containing filenames and available annotations.
3. **Select relevant files** using the task or target files. The LLM identifies files to review; local vector search may add related files if embeddings are configured and search is enabled.
4. **Return the file list** for review. Stage 1 can be skipped when it is unnecessary, such as when all project files are already targets.

### Stage 2: Context Preparation and Optional Work Plan

1. **Gather Source Code**: Collect source code from files identified for review.
2. **Planning Mode**: In task and comment modes, the LLM produces reasoning and a work plan for the required codebase changes.
3. **No Planning Mode**: In comment-fast mode, Perpetual prepares the target files and related context for direct implementation without generating a work plan.

### Stage 3: Planning Changes

1. **Determine Files to Modify, Create, or Delete**: With planning enabled, query the LLM for the file list. In comment-fast mode, use the initial target files without a Stage 3 LLM request.
2. **Parse and Validate the Response**: Normalize filenames and separate target files, other files to modify or create, and files selected for deletion.
3. **Safety Handling**: Perpetual can add an unexpectedly selected existing file to the message history to reduce the risk of overwriting it incorrectly. It validates that files selected for deletion exist.
4. **Filtering and Deletion Rules**: Applicable whitelist, blacklist, user-filter, and `###NOUPLOAD###` checks are applied to additional files. Deletions must pass the project whitelist, blacklist, and user filters. If a file is selected for both modification and deletion, deletion takes precedence.

With `-p start`, processing stops after this stage and saves the state and report.

### Stage 4: Code Generation

1. **Use Gathered Context and Work Plan**: Use the selected files and any work plan as guidance.
2. **Process Each File**:
   - Query the LLM for each file to modify or create.
   - Prefer incremental search-and-replace mode when enabled, supported by the provider, and allowed by project configuration.
   - Fall back to full-file generation when incremental mode is disabled, not applicable, or fails.
   - Continue partial full-file responses when token limits are reached, up to the configured segment limit.
   - Record each completed file in the persistent message history so later requests can reuse the shared prefix. On the last file, the newest cache breakpoint is trimmed from outgoing requests to avoid an unnecessary cache write.
3. **Integrate via Stash**: Save and apply generated changes and requested deletions. Deleted files are recorded as deleted states rather than generated in Stage 4. Results outside the planned modification list are discarded.

## Working with Large Projects

Perpetual provides context-saving measures to help project annotations and source-code analysis fit within model context limits.

### Context Saving Modes

The `-c` flag controls context saving:

- **`auto`** (default): Select measures based on project file count.
- **`off`**: Disable context-saving pre-selection.
- **`medium`**: Request moderate context saving.
- **`high`**: Request aggressive context saving.

### File Count Thresholds

For Stage 1 pre-selection in `auto` mode:

- **Medium Context Saving**: Used when the project exceeds 400 files by default, configurable via `medium_context_saving_file_count` in `project.json`.
- **High Context Saving**: Used when the project exceeds 1200 files by default, configurable via `high_context_saving_file_count` in `project.json`.

For annotation length, `auto` selects short annotations when the file count reaches or exceeds the medium threshold.

### Context Saving Measures

1. **Shorter Annotations**: When context saving is enabled for annotation, `annotate` generates more concise summaries. Changing the setting does not automatically regenerate unchanged annotations. To rebuild all annotations, run `Perpetual annotate -m full` with the desired `-c` setting.

2. **Project File Pre-selection**: Uses local similarity search with embeddings to pre-select relevant files:
   - **Medium**: Selects 60% of project files by default, with 25% of the selected count randomized.
   - **High**: Selects 30% by default, with 20% of the selected count randomized.

   If embeddings or usable search results are unavailable, or the selection is too small, pre-selection falls back to the available project file list.

3. **Multi-pass File Selection**: The `-sp` flag performs multiple Stage 1 selection passes. It works with or without context saving but increases API calls and may increase token usage.

### Requirements for Context Saving

- **Embeddings Support**: File pre-selection requires a configured embedding model. Anthropic currently does not provide embeddings through Perpetual. If embeddings are unavailable, pre-selection falls back to the available project files. Shorter annotation prompts can still be used without embeddings.
- **Annotation Updates**: Keep annotations current for the project index and file-selection prompts. To make existing annotations shorter after changing context-saving settings, rebuild them with `Perpetual annotate -m full`.

### Configuration

For details, see the `project.json` configuration section below.

## LLM Configuration

The `implement` operation can be fine-tuned using environment variables in `.env` files. Key options include:

1. **LLM Provider**
   - `LLM_PROVIDER_OP_IMPLEMENT_STAGE1`, `LLM_PROVIDER_OP_IMPLEMENT_STAGE2`, `LLM_PROVIDER_OP_IMPLEMENT_STAGE3`, `LLM_PROVIDER_OP_IMPLEMENT_STAGE4`: Provider for each stage.
   - `LLM_PROVIDER_OP_EMBED`: Provider for embeddings and local similarity search.
   - `LLM_PROVIDER`: Default fallback provider.
   - Supported providers are `anthropic`, `openai`, and `generic` for OpenAI-compatible services. Provider subprofiles are selected by appending a number, such as `generic1`, with corresponding variables such as `GENERIC1_BASE_URL`.

2. **Model Selection**
   - `ANTHROPIC_MODEL_OP_IMPLEMENT_STAGE1` through `ANTHROPIC_MODEL_OP_IMPLEMENT_STAGE4`: Anthropic models for each stage.
   - Similar variables exist for OpenAI and Generic providers.
   - `<PROVIDER>_MODEL`: Default provider model when no operation-specific model is set.

3. **Token Limits**
   - `<PROVIDER>_MAX_TOKENS_OP_IMPLEMENT_STAGE1` through `…_STAGE4`: Maximum output tokens for each stage.
   - `<PROVIDER>_MAX_TOKENS_SEGMENTS`: Maximum number of response segments for operations that support continuation after truncation.

4. **Retry Settings**
   - `<PROVIDER>_ON_FAIL_RETRIES_OP_IMPLEMENT_STAGE1` through `…_STAGE4`: Retry settings for each stage.
   - `<PROVIDER>_ON_FAIL_RETRIES`: Default provider retry setting.

5. **Incremental Mode Settings**
   - `<PROVIDER>_INCRMODE_SUPPORT_OP_IMPLEMENT_STAGE4`: Enable or disable incremental search-and-replace support for Stage 4.
   - `<PROVIDER>_INCRMODE_SUPPORT`: Default provider setting.
   - `<PROVIDER>_INCRMODE_RETRIES`: Additional incremental-mode attempts before falling back to full-file generation.

6. **Temperature**
   - `<PROVIDER>_TEMPERATURE_OP_IMPLEMENT_STAGE1` through `…_STAGE4`: Temperature for each stage, where supported by the model.

7. **Request Size Limit**
   - `<PROVIDER>_MAX_REQUEST_SIZE_OP_IMPLEMENT_STAGE1` through `…_STAGE4` and `<PROVIDER>_MAX_REQUEST_SIZE`: Limit the sum of rendered text content, measured in UTF-8 runes, for text-generation requests. If unset or `0`, the safeguard is disabled. A request reaching or exceeding the limit is rejected without being sent or retried.
   - `-nr` temporarily disables this safeguard for the current process. It does not change the configuration and does not control embedding request sizes.

8. **Prompt Caching**
   - `<PROVIDER>_CACHE_OP_IMPLEMENT_STAGE1` through `…_STAGE4` and `<PROVIDER>_CACHE`: Control request modifications for prompt caching. Behavior depends on the provider and model.
   - `<PROVIDER>_CACHE_MINREPS_OP_IMPLEMENT_STAGE1` through `…_STAGE4` and `<PROVIDER>_CACHE_MINREPS`: Minimum prefix repetitions considered for caching (default: 2).
   - Caching can reduce costs when requests reuse compatible provider, model, and message prefixes.

9. **Other LLM Parameters**
   - Provider-specific options include reasoning controls, `TOP_K`, `TOP_P`, `SEED`, penalties, system prompt roles, additional JSON, and prompt prefixes or suffixes. Consult the generated `*.env.example` files for supported settings.

**Example configuration in an `.env` file:**

```sh
LLM_PROVIDER_OP_IMPLEMENT_STAGE1="anthropic"
LLM_PROVIDER_OP_IMPLEMENT_STAGE2="anthropic"
LLM_PROVIDER_OP_IMPLEMENT_STAGE3="anthropic"
LLM_PROVIDER_OP_IMPLEMENT_STAGE4="anthropic"
ANTHROPIC_MODEL_OP_IMPLEMENT_STAGE1="claude-sonnet-4-5-20250929"
ANTHROPIC_MODEL_OP_IMPLEMENT_STAGE2="claude-sonnet-4-5-20250929"
ANTHROPIC_MODEL_OP_IMPLEMENT_STAGE3="claude-sonnet-4-5-20250929"
ANTHROPIC_MODEL_OP_IMPLEMENT_STAGE4="claude-sonnet-4-5-20250929"
ANTHROPIC_MAX_TOKENS_OP_IMPLEMENT_STAGE1="1024"
ANTHROPIC_MAX_TOKENS_OP_IMPLEMENT_STAGE2="4096"
ANTHROPIC_MAX_TOKENS_OP_IMPLEMENT_STAGE3="2048"
ANTHROPIC_MAX_TOKENS_OP_IMPLEMENT_STAGE4="16384"
ANTHROPIC_TEMPERATURE_OP_IMPLEMENT_STAGE1="0.2"
ANTHROPIC_TEMPERATURE_OP_IMPLEMENT_STAGE2="1"
ANTHROPIC_TEMPERATURE_OP_IMPLEMENT_STAGE3="0.2"
ANTHROPIC_TEMPERATURE_OP_IMPLEMENT_STAGE4="0.5"
ANTHROPIC_ON_FAIL_RETRIES_OP_IMPLEMENT_STAGE1="2"
ANTHROPIC_ON_FAIL_RETRIES_OP_IMPLEMENT_STAGE2="7"
ANTHROPIC_ON_FAIL_RETRIES_OP_IMPLEMENT_STAGE3="7"
ANTHROPIC_ON_FAIL_RETRIES_OP_IMPLEMENT_STAGE4="10"
```

## Prompts Configuration

LLM prompts for the `implement` operation are configured in `.perpetual/op_implement.json`. The `project -m init` operation populates this file with language-specific defaults. You may modify it when adapting prompts for a project or troubleshooting, but normally the defaults are sufficient.

### Stage 1 Prompts

- **`stage1_task_analysis_prompt`**: Asks for relevant files based on task-mode instructions.
- **`stage1_analysis_prompt`**: Asks for relevant files based on marked target files in comment modes.

### Stage 2 Prompts

- **`code_prompt`**: Introduces source files selected for review.
- **`code_response`**: Simulated acknowledgment of the source files.
- **`stage2_task_reasonings_prompt`**: Requests a work plan for task mode.
- **`stage2_task_reasonings_prompt_final`**: Simplified task-mode prompt retained in later message history.
- **`stage2_reasonings_prompt`**: Requests a work plan for comment mode.
- **`stage2_reasonings_prompt_final`**: Simplified comment-mode prompt retained in later message history.
- **`stage2_noplanning_prompt`**: Prepares the target files for direct implementation in comment-fast mode.
- **`stage2_noplanning_response`**: Simulated acknowledgment for no-planning mode.

### Stage 3 Prompts

- **`stage3_planning_prompt`**: Requests files to modify, create, or delete.
- **`stage3_extra_files_prompt`**: Introduces additional existing files added to the context to reduce the risk of overwriting them incorrectly.

### Stage 4 Prompts

Files selected for deletion are recorded in the stash rather than generated in Stage 4.

- **`stage4_changes_done_prompt`**: Records the completed result for a file, with its filename substituted using `filename_embed_rx`.
- **`stage4_changes_done_response`**: Simulated acknowledgment of the completed file.
- **`stage4_continue_prompt`**: Requests continuation after an output token limit is reached.
- **`stage4_process_prompt`**: Requests the complete implementation of a file.
- **`stage4_process_incremental_prompt`**: Requests changes as incremental search-and-replace blocks.

### System-level Configuration Options

- **`system_prompt`**: Establishes the LLM's role and general behavior.
- **`system_prompt_ack`**: Acknowledgment used when the system prompt is sent as a regular user message.
- **`filename_embed_rx`**: Regular expression used to substitute filenames into file-specific prompts.
- **`implement_comments_rx`**: Regular expressions used to detect implementation comments.

## Project Configuration

Project configuration is stored in `.perpetual/project.json`. It defines which files Perpetual considers and controls other project-wide behavior. Adjust its paths and regex patterns to fit your project.

### File Selection Configuration

- **`project_files_whitelist`**: Regular expressions defining files eligible for processing.
- **`project_files_blacklist`**: Regular expressions excluding files, even when they match the whitelist.
- **`project_test_files_blacklist`**: Patterns identifying tests. The `-u` flag adds these patterns to the effective blacklist.
- **`files_to_md_code_mappings`**: A 2D array mapping filename regular expressions to Markdown code-block language identifiers. For example, `["(?i)\\.go$", "go"]` maps Go files to `go`.
- **`noupload_comments_rx`**: Regular expressions used to detect no-upload comments.

### Context Saving Configuration

- **`medium_context_saving_file_count`**: File-count threshold for medium context saving.
- **`high_context_saving_file_count`**: File-count threshold for high context saving.
- **`medium_context_saving_select_percent`**: Percentage of files selected in medium mode.
- **`medium_context_saving_random_percent`**: Percentage of the selected count chosen randomly in medium mode.
- **`high_context_saving_select_percent`**: Percentage of files selected in high mode.
- **`high_context_saving_random_percent`**: Percentage of the selected count chosen randomly in high mode.

### Incremental Mode Configuration

- **`files_incremental_mode_min_length`**: A 2D array mapping filename regular expressions to minimum file sizes for incremental mode. Files smaller than the specified size, or with no matching entry, use full-file processing. The cached file size is measured in bytes.
- **`files_incremental_mode_rx`**: Regular expressions used to parse incremental search-and-replace blocks.

### Other Configuration

- **`project_index_prompt`**: Introduces the project file index and annotations.
- **`project_index_response`**: Simulated acknowledgment of the project index.
- **`project_description_prompt`**: Introduces the project description.
- **`project_description_response`**: Simulated acknowledgment of the project description.
- **`filename_tags`**: Tags used to denote filenames in messages.
- **`filename_tags_rx`**: Regular expressions used to parse filename tags.
- **`delete_tags`**: Tags used to mark files for deletion.
- **`delete_tags_rx`**: Regular expressions used to parse deletion tags.
- **`code_tags_rx`**: Regular expressions used to identify code blocks in responses.

## Best Practices

1. **Prefer Task Mode**: Use `-m task` for most implementations. Reserve comment mode for targeted changes that benefit from planning and comment-fast for simple, localized edits.
2. **Write Clear Instructions**: Provide detailed task descriptions or comments.
3. **Implement Incrementally**: Break complex features into smaller tasks.
4. **Request Deletions Explicitly**: Use task or comment mode when obsolete files should be deleted.
5. **Review Generated Changes**: Check code, creations, and deletions carefully.
6. **Use Version Control**: Use version control and the `stash` operation to manage and revert changes.
7. **Maintain Consistent Style**: Help the LLM match the existing codebase.
8. **Keep a Clear Architecture**: A modular project helps the LLM locate relevant code.
9. **Use Planning When Appropriate**: Task and comment modes support broader changes; comment-fast skips planning.
10. **Use `###NOUPLOAD###` with Awareness**: Exclude sensitive files through project configuration or user filters rather than relying on the marker.
11. **Iterate**: Refine instructions and re-run the operation as needed.
12. **Fine-tune LLM Settings**: Consult the generated `*.env.example` files.
13. **Review Before Applying**: For critical changes, use `-p start` followed by `-p finish` to review the plan and scheduled file list before code generation and application.

## Error Handling and Retries

1. **LLM Query Failures**: Perpetual retries according to the configured provider retry setting.
2. **Token Limits**: Stage 4 can continue full-file generation up to the configured segment limit. Stages requiring complete file lists or incremental blocks generally retry or fail instead.
3. **Invalid Responses**: Perpetual checks filename lists, deletion lists, code blocks, and incremental blocks, retrying where possible. Some final full-file parsing failures use best-effort recovery, so review generated changes carefully.
4. **Incremental Mode Fallback**: If incremental output cannot be parsed or applied, Perpetual may retry and then fall back to full-file generation.
5. **Request Size Limit**: An outgoing text-generation request that reaches or exceeds the configured limit is rejected without retrying. Reduce context or filter files where possible. Use `-nr` only when you deliberately want to disable the safeguard for the current run.
6. **Stash Safety**: Before applying output, Perpetual creates a stash with original and modified file states, allowing modifications, creations, and deletions to be rolled back.

## Performance Considerations

1. **Use Appropriate Models**: Balance capability and speed. For example, use a smaller model for Stages 1 and 3 and more capable models for Stages 2 and 4. A local model configured through `generic` can also be used for annotation.
2. **Consider Comment-fast Mode**: For changes confined to marked files, `-m comment-fast` skips planning and saves API calls and tokens.
3. **Implement in Smaller Tasks**: Avoid modifying an entire large codebase in one request.
4. **Exclude Irrelevant Tests**: Use `-u` when tests are not relevant to the task.
5. **Use Custom Filters**: Use `-x` to exclude unrelated files or file types.
6. **Use Incremental Mode**: Incremental search-and-replace can reduce output for large files. Use `-ni` to disable it when troubleshooting.
