# Explain Operation

The `explain` operation provides answers to questions about your project based on analysis of its source code. It uses the project's structure, annotations, selected source files, and optional project description to help developers understand codebases, identify potential issues, and plan changes.

## Usage

To use the `explain` operation, execute:

```sh
Perpetual explain [flags]
```

The following flags control its behavior:

- `-m <mode>`: Select the operation mode (valid values: `normal`, `list`, `full`). This flag is required.
  - `normal`: Generate the final answer to the question.
  - `list`: List relevant files without generating a final answer. The output is one filename per line, with no formatting. The list can include files found by local similarity search as well as files requested by the LLM. This mode stops before stage 2 and its no-upload filtering.
  - `full`: Include the question and list of relevant files in the generated answer. Files excluded from stage 2 are marked using the configured filtered filename tags.
- `-i <file>`: Specify the input file containing the question (plain text or Markdown). If empty or `-`, read from standard input (stdin).
- `-o <file>`: Specify the output file. If empty or `-`, write to standard output (stdout).
- `-df <file>`: Specify an optional project description file for the LLM context, or use `disabled` to disable description loading. If omitted, the operation attempts to load `.perpetual/description.md`.
- `-e <file>`: Read separate instructions from a text or Markdown file for selecting relevant files in stage 1. These instructions are also used for similarity searches. The final answer is still generated for the original question from `-i` or stdin.
- `-c <mode>`: Set the context-saving mode for large projects. Valid values are `auto`, `off`, `medium`, and `high` (default: `auto`).
- `-a`: Add project annotations to the stage 2 context in addition to the selected source files. This can improve answer quality but increases context usage.
- `-n`: Enable "No Annotate" mode, skipping the automatic refresh of annotations and embeddings. Existing annotations and embeddings are used if available.
- `-f`: Disable the stage 2 `no-upload` file filter so marked files can be included for review. Use with caution.
- `-u`: Exclude unit-test source files from the explain operation's project file list using the project test-file blacklist. Unit tests are included by default. This flag is not passed to the internal annotation and embedding refresh.
- `-x <file>`: Specify a user-supplied regex filter file to exclude files from processing. See [user filters](user_filter.md).
- `-s <n>`: Set the local similarity search limit for additional files after stage 1. Valid values are integers ≥ 0; the default is `5`. A value of `0` disables this additional search, but not the separate similarity search used for context-saving preselection.
- `-sp <n>`: Set the number of stage 1 file-selection passes (default: `1`; minimum: `1`). Additional passes can select more files but require more LLM requests.
- `-nr`: Temporarily disable configured LLM request-size limits for this process, including internal annotation calls. The override is not saved to a configuration file.
- `-h`: Display help.
- `-v`: Enable debug logging.
- `-vv`: Enable debug and trace logging.

### Examples

1. **Ask a question and receive an explanation:**

   ```sh
   echo "How does the authentication system work?" | Perpetual explain -m normal -o explanations/auth_system.md
   ```

   This reads the question from stdin and writes the explanation to `explanations/auth_system.md`.

2. **List relevant files without generating an explanation:**

   ```sh
   echo "What modules handle data processing?" | Perpetual explain -m list
   ```

3. **Generate an explanation with additional annotations and debug logging:**

   ```sh
   Perpetual explain -m normal -i questions/query.txt -o explanations/data_flow.md -a -v
   ```

4. **Exclude unit-test files from the explanation's project file list:**

   ```sh
   Perpetual explain -m normal -i questions/query.txt -o explanations/test_data_flow.md -u
   ```

5. **Override the stage 2 `no-upload` filter:**

   ```sh
   Perpetual explain -m normal -i questions/query.txt -o explanations/full_data_flow.md -f
   ```

6. **Include the question and relevant file list in the answer:**

   ```sh
   Perpetual explain -m full -i questions/query.txt -o explanations/detailed_answer.md
   ```

7. **Use separate instructions for relevant file selection:**

   ```sh
   Perpetual explain -m normal -i questions/query.txt -e instructions/file_selection.txt -o explanations/targeted_answer.md
   ```

8. **Disable project description loading:**

   ```sh
   Perpetual explain -m normal -i questions/query.txt -o explanations/answer.md -df disabled
   ```

## LLM Configuration

Environment variables configure the LLM providers and models used during explanation. Perpetual loads `.env` files from the project `.perpetual` directory and then from the global Perpetual config directory. Files within each directory are loaded alphabetically; existing environment variables and values from previously loaded files take precedence.

1. **LLM Provider:**
   - `LLM_PROVIDER_OP_EXPLAIN_STAGE1`: Provider for file selection.
   - `LLM_PROVIDER_OP_EXPLAIN_STAGE2`: Provider for answer generation.
   - If an operation-specific variable is not set, the corresponding stage uses `LLM_PROVIDER`.

   Supported provider families are `anthropic`, `openai`, and `generic`. Use `generic` for other OpenAI-compatible services, including local Ollama instances, Azure OpenAI, and llama.cpp servers. Provider names can include a numeric profile suffix, such as `generic1`; provider-specific variables must then use the corresponding prefix, such as `GENERIC1_BASE_URL`.

2. **Model Selection:**
   - `ANTHROPIC_MODEL_OP_EXPLAIN_STAGE1`, `ANTHROPIC_MODEL_OP_EXPLAIN_STAGE2`
   - `OPENAI_MODEL_OP_EXPLAIN_STAGE1`, `OPENAI_MODEL_OP_EXPLAIN_STAGE2`
   - `GENERIC_MODEL_OP_EXPLAIN_STAGE1`, `GENERIC_MODEL_OP_EXPLAIN_STAGE2`

   If a stage-specific model is not set, its provider's general `*_MODEL` is used.

3. **Embeddings and Local Similarity Search:**
   - Local similarity search uses embeddings generated by the `embed` operation.
   - Configure the embedding provider with `LLM_PROVIDER_OP_EMBED`, or use the general `LLM_PROVIDER`, and configure its model with a provider-specific `*_MODEL_OP_EMBED` variable, such as `OPENAI_MODEL_OP_EMBED` or `GENERIC_MODEL_OP_EMBED`.
   - Anthropic does not support embeddings in this project. If using Anthropic for `explain`, configure another embedding provider to use local similarity search. Without embeddings, `explain` can still work, but local similarity search and embedding-based preselection are unavailable.
   - Embedding behavior can be tuned with provider-specific variables such as:
     - `*_EMBED_DOC_CHUNK_SIZE`
     - `*_EMBED_DOC_CHUNK_OVERLAP`
     - `*_EMBED_SEARCH_CHUNK_SIZE`
     - `*_EMBED_SEARCH_CHUNK_OVERLAP`
     - `*_EMBED_DIMENSIONS`
     - `*_EMBED_SCORE_THRESHOLD` (cosine score threshold)
     - `*_EMBED_DOC_PREFIX` and `*_EMBED_SEARCH_PREFIX` (generic provider only)

4. **Token Limits:**
   - `ANTHROPIC_MAX_TOKENS_OP_EXPLAIN_STAGE1`, `ANTHROPIC_MAX_TOKENS_OP_EXPLAIN_STAGE2`: Output token limits for Anthropic.
   - `OPENAI_MAX_TOKENS_OP_EXPLAIN_STAGE1`, `OPENAI_MAX_TOKENS_OP_EXPLAIN_STAGE2`: Output token limits for OpenAI.
   - `GENERIC_MAX_TOKENS_OP_EXPLAIN_STAGE1`, `GENERIC_MAX_TOKENS_OP_EXPLAIN_STAGE2`: Output token limits for the generic provider.
   - `ANTHROPIC_MAX_TOKENS_SEGMENTS`, `OPENAI_MAX_TOKENS_SEGMENTS`, `GENERIC_MAX_TOKENS_SEGMENTS`: Limit continuation segments when an answer reaches the output token limit.

   Stage 1 usually needs a smaller limit because it returns a file list. Stage 2 often needs a larger limit for the final answer. Reasoning models may require additional output tokens.

5. **Request Size Limit:**
   - `ANTHROPIC_MAX_REQUEST_SIZE_OP_EXPLAIN_STAGE1`, `ANTHROPIC_MAX_REQUEST_SIZE_OP_EXPLAIN_STAGE2`, and their `OPENAI` and `GENERIC` equivalents limit request size.
   - The check counts UTF-8 runes in the rendered text messages, including the system prompt. It is an approximate safeguard, not a token count; provider-specific request transformations can add or change content afterward.
   - If the limit is unset or `0`, the safeguard is disabled. Otherwise, a request that reaches or exceeds the limit is stopped without being sent or retried. A provider's general `*_MAX_REQUEST_SIZE` serves as a fallback for its stage-specific values.
   - Use `-nr` to disable the safeguard temporarily for the current process. Alternatively, reduce the amount of context or adjust the configured limit.

6. **Retry Settings:**
   - `ANTHROPIC_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE1`, `ANTHROPIC_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE2`
   - `OPENAI_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE1`, `OPENAI_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE2`
   - `GENERIC_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE1`, `GENERIC_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE2`

7. **Temperature:**
   - `ANTHROPIC_TEMPERATURE_OP_EXPLAIN_STAGE1`, `ANTHROPIC_TEMPERATURE_OP_EXPLAIN_STAGE2`
   - `OPENAI_TEMPERATURE_OP_EXPLAIN_STAGE1`, `OPENAI_TEMPERATURE_OP_EXPLAIN_STAGE2`
   - `GENERIC_TEMPERATURE_OP_EXPLAIN_STAGE1`, `GENERIC_TEMPERATURE_OP_EXPLAIN_STAGE2`

   Lower values can produce more focused and consistent results, while higher values can produce more varied outputs. If unset, the temperature parameter may be omitted and the provider default used. Support depends on the model.

8. **Reasoning and Thinking Features:**
   - `ANTHROPIC_THINK_TOKENS_OP_EXPLAIN_STAGE1`, `ANTHROPIC_THINK_TOKENS_OP_EXPLAIN_STAGE2`: Control Anthropic thinking. Positive numeric values set a thinking token budget; `0` removes the parameter; string effort values enable adaptive thinking; and `disabled` explicitly disables thinking.
   - `OPENAI_REASONING_EFFORT_OP_EXPLAIN_STAGE1`, `OPENAI_REASONING_EFFORT_OP_EXPLAIN_STAGE2`: Configure reasoning effort for supported OpenAI models.
   - `GENERIC_REASONING_EFFORT_OP_EXPLAIN_STAGE1`, `GENERIC_REASONING_EFFORT_OP_EXPLAIN_STAGE2`: Configure reasoning effort for compatible generic APIs.

9. **Other LLM Parameters:**

   Many provider-specific parameters can be customized per stage by appending `_OP_EXPLAIN_STAGE1` or `_OP_EXPLAIN_STAGE2` to their names. Examples include:
   - `*_TOP_P`
   - `*_TOP_K`, where supported
   - `*_SEED`, where supported
   - `*_REPEAT_PENALTY`, where supported
   - `*_FREQ_PENALTY` and `*_PRESENCE_PENALTY`, where supported
   - Prompt caching settings such as `*_CACHE_OP_EXPLAIN_STAGE1`, `*_CACHE_OP_EXPLAIN_STAGE2`, and `*_CACHE_MINREPS_OP_EXPLAIN_STAGE*`
   - OpenAI service tier settings such as `OPENAI_SERVICE_TIER_OP_EXPLAIN_STAGE1`, `OPENAI_SERVICE_TIER_OP_EXPLAIN_STAGE2`, `OPENAI_SERVICE_TIER_FALLBACK`, and `OPENAI_SERVICE_TIER_FALLBACK_RETRIES`
   - Generic-provider settings for prompt prefixes and suffixes, extra request JSON, system prompt roles, and response-filtering regexps

### Example Configuration in a `.env` File

```sh
LLM_PROVIDER="openai"

OPENAI_API_KEY="<your api key goes here>"
OPENAI_BASE_URL="https://api.openai.com/v1"

OPENAI_MODEL_OP_EXPLAIN_STAGE1="<model-for-file-selection>"
OPENAI_MODEL_OP_EXPLAIN_STAGE2="<model-for-answer-generation>"
OPENAI_MODEL_OP_EMBED="text-embedding-3-small"

OPENAI_MAX_TOKENS_OP_EXPLAIN_STAGE1="4096"
OPENAI_MAX_TOKENS_OP_EXPLAIN_STAGE2="32768"
OPENAI_MAX_TOKENS_SEGMENTS="3"

OPENAI_TEMPERATURE_OP_EXPLAIN_STAGE1="0.2"
OPENAI_TEMPERATURE_OP_EXPLAIN_STAGE2="0.7"

OPENAI_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE1="2"
OPENAI_ON_FAIL_RETRIES_OP_EXPLAIN_STAGE2="10"
```

This example uses separate OpenAI models for file selection and answer generation and configures an embedding model for local similarity search. Ensure the selected models support the configured options.

## Prompts Configuration

LLM prompts for `explain` are configured in `.perpetual/op_explain.json`. The `project` initialization operation creates default prompts tailored to the selected project language. Adjusting them can influence the quality and relevance of explanations.

**Key Parameters:**

- **`system_prompt`**: Initial instruction setting the context for the explanation task.
- **`system_prompt_ack`**: Simulated acknowledgment used when the system prompt is converted to a regular user prompt.
- **`code_prompt`**: Stage 2 prompt introducing source files selected for review.
- **`code_response`**: Simulated acknowledgment after the source files are presented.
- **`stage1_question_prompt`**: Frames the question or separate instructions for file selection. It should instruct the LLM to use the project's configured filename tags.
- **`stage2_question_prompt`**: Frames the original question for answer generation.
- **`stage2_continue_prompt`**: Instructs the LLM to continue when an answer reaches the token limit.
- **`output_question_header`**, **`output_files_header`**, **`output_answer_header`**: Headers used in `full` mode.
- **`output_filename_tags`**, **`output_filtered_filename_tags`**: Tags used to format included and excluded filenames in `full` mode.

The filename, delete, and code-block tags used in LLM interactions are defined in `project.json` and shared by operations. The output tags above affect only `explain` output formatting.

## Workflow

The `explain` operation has a preparation phase and two main processing stages:

1. **Preparation:**
   - **Project Setup:** Finds the project root and `.perpetual` directory, loads configuration, and loads the optional project description.
   - **File List Preparation:** Builds the project file list using the project whitelist and blacklist, user-supplied filters, and, if `-u` is specified, the test-file blacklist.
   - **Question Loading:** Reads the question from `-i` or stdin. If `-e` is supplied, reads separate file-selection instructions.
   - **Annotation and Embedding Refresh:** Unless `-n` is specified, runs `annotate` and `embed` internally. The user filter is passed to these operations, but the `-u` test exclusion is not.
   - **Context-Saving Preselection:** When enabled and embeddings are available, may preselect a subset of project files for stage 1. If preselection is unavailable or produces no results, the operation falls back to the full file list.

2. **Stage 1: Relevant File Selection:**
   - **Project Index Request:** Sends the project index, available annotations for preselected files, optional project description, and the question or separate instructions to the LLM.
   - **Response Handling:** Extracts requested filenames, validates them against the project file list, removes duplicates, and normalizes filename case where possible.
   - **Local Similarity Search:** If enabled and embeddings are available, searches for additional relevant files using the question or the instructions supplied with `-e`.
   - **Multiple Passes:** If `-sp` is greater than 1, runs multiple selection passes and merges their file lists.

   In `list` mode, execution stops here and outputs the merged list. No-upload filtering has not yet been applied to that list.

3. **Stage 2: Detailed Explanation:**
   - **No-Upload Filtering:** Excludes selected files marked with `no-upload`, unless `-f` is used. Files that cannot be checked are also excluded.
   - **Optional Annotation Context:** If `-a` is enabled, adds project annotations to the context.
   - **Source Code Review:** Presents the remaining selected files to the LLM using `code_prompt`.
   - **Question Processing:** Sends the original question and generates an explanation using the available context.
   - **Response Handling:** Uses continuation segments when configured and needed. A request that reaches the configured request-size limit is stopped without retrying.
   - **Output Formatting:** In `full` mode, includes the original question, relevant file list, indicators for excluded files, and answer.

## Best Practices

1. **Craft Clear and Specific Questions:**
   - Formulate precise questions to guide the LLM. You can request a particular level of detail, such as a brief explanation or a detailed analysis.

2. **Use Separate File-Selection Instructions When Needed:**
   - If the question makes file selection difficult, use `-e` to describe the part of the codebase to inspect more directly.

3. **Protect Sensitive Information:**
   - The `no-upload` filter described above applies to selected source files before stage 2; it is **not a general privacy boundary**. Automatic annotation and embedding refreshes can send project file contents to providers before that filter is applied. Annotations, questions, instructions, and the project description can also be sent to providers.
   - Exclude sensitive files using the project whitelist/blacklist or a user filter, and review existing annotations and inputs before sending them. Use `-f` cautiously.

4. **Enable Verbose Logging During Development:**
   - Use debug or trace logging when troubleshooting. Review generated logs and handle them appropriately because LLM message logs can contain project content.

5. **Optimize Local Search:**
   - Use `-s` to control the additional similarity search after stage 1. Setting it to `0` disables that search, but context-saving preselection may still use embeddings.

6. **Use Context Saving Mode for Large Projects:**
   - Use `-c` to control context usage. `auto` uses file-count thresholds from `project.json`; `medium` or `high` request preselection, while `off` disables it. Preselection depends on available embeddings and can fall back to the full file list.

7. **Reuse a Validated Configuration:**
   - Run the `onboard` operation to validate global environment configuration and inspect the selected providers and models before running `explain` on a large project.
