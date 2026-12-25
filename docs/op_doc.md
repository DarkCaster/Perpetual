# Document Operation

The `doc` operation creates or reworks documentation files in Markdown or plain-text format. It streamlines the generation and maintenance of project documentation by producing context-aware documents based on your project's source code and any existing materials.

**Note:** Results may vary depending on the model used. The `doc` operation can use many tokens, especially for Stage 2 document generation. Use a capable model for best consistency and style. Reasoning models can improve style but may incur higher costs, and they are often better at creating initial documents with `-m write` rather than refining existing documents with `-m refine`. The `doc` operation is somewhat experimental.

## Usage

```sh
Perpetual doc [flags]
```

Available flags:

- `-i <file>`  
  Input documentation file for processing. If empty or `-`, reads from stdin. An input file is not valid with `draft` mode.
- `-o <file>`  
  Output documentation file to write the result to. If empty or `-`, writes to stdout.
- `-e <file>`  
  Example/reference document for style, structure, and format, not content.
- `-m <mode>`  
  Operation mode to perform (required):
  - `draft`: Create an initial draft template.
  - `write`: Write or complete an existing document.
  - `refine`: Refine and update an existing document.
- `-df <file>`  
  Optional path to a project description file for adding to LLM context, or `disabled` to skip it. If omitted, uses `.perpetual/description.md` if available.
- `-c <mode>`  
  Context saving mode: `auto` (default), `off`, `medium`, or `high`. Controls how aggressively LLM context usage is reduced on large projects.
- `-s <limit>`  
  Limit for files selected by post-Stage 1 local similarity search (default: `7`; `0` disables this search). Context-saving preselection before Stage 1 is separate.
- `-sp <count>`  
  Number of passes for related-file selection at Stage 1 (default: `1`; minimum: `1`). More passes may select more relevant files but cost more tokens.
- `-f`  
  Disable the `no-upload` filter for files selected for source-code review.
- `-n`  
  No-annotate mode: skip re-annotating changed files and updating embeddings; use current annotations and embeddings if available.
- `-u`  
  Exclude unit-test source files from documentation file selection (unit-test files are included by default).
- `-x <file>`  
  Path to a user-supplied JSON file containing regex filters for excluding files. See more information about using the filter [here](user_filter.md).
- `-nr`  
  Temporarily disable configured LLM request-size limits for the current process, including internal operations. This does not change configuration files or provider-side limits.
- `-v`  
  Enable debug logging.
- `-vv`  
  Enable debug and trace logging.
- `-h`  
  Show help and exit.

**Data exposure:** The `no-upload` filter applies to source files selected for Stage 2 review; it does not prevent the automatic annotation or embedding updates from sending file contents to a provider. Likewise, `-u` filters documentation file selection but is not forwarded to those internal updates. Use project filters or `-x` to exclude sensitive files from processing, and review provider settings and logs before running the operation.

### Examples

1. **Draft a new document template:**

   ```sh
   Perpetual doc -o docs/new_feature.md -m draft
   ```

   Then, edit `docs/new_feature.md` by adding the basic structure of the future document and instructions or notes about it starting with `Notes on implementation:`.

2. **Write or complete a draft:**

   ```sh
   Perpetual doc -i docs/new_feature.md -o docs/new_feature.md -m write
   ```

3. **Write using an example for style:**

   ```sh
   Perpetual doc -i docs/new_feature.md -o docs/new_feature.md -e docs/old_feature.md -m write
   ```

4. **Refine an existing document:**

   ```sh
   Perpetual doc -i docs/installation_guide.md -o docs/installation_guide.md -e docs/user_guide.md -m refine
   ```

5. **Read from stdin, write to stdout:**

   ```sh
   cat draft.md | Perpetual doc -m write -e docs/user_guide.md > final_doc.md
   ```

6. **Exclude files via a custom regex filter:**

   ```sh
   Perpetual doc -i docs/overview.md -o docs/overview.md -m refine -x ../exclude_regexes.json
   ```

7. **Use a custom project description file:**

   ```sh
   Perpetual doc -i docs/api_reference.md -o docs/api_reference.md -df custom_description.md -m write
   ```

8. **Disable the project description:**

   ```sh
   Perpetual doc -i docs/quick_start.md -o docs/quick_start.md -df disabled -m write
   ```

## How It Works

The `doc` operation analyzes your project's structure, relevant source code, and an example document if provided. The operation uses a two-stage LLM process for `write` and `refine` modes:

1. **Stage 1:** Analyzes the project index (file annotations), target document, optional project description, optional example document, and any embedded instructions. It determines which project files are relevant. Requested filenames are normalized and validated against the project file list case-insensitively; unmatched paths can be recovered when their base filename uniquely matches a project file.
2. **Stage 2:** Generates or refines the document based on selected source files, project annotations, the selected mode, the target document, and any provided example document.

The `draft` mode does not call the LLM. It writes a built-in Markdown draft template to the output file or stdout and does not read an input document. It still locates the project, loads environment files, and checks the requested project description.

If embeddings are configured, the operation can also use local similarity search:

- Before Stage 1, context saving can preselect a subset of project files for large projects.
- After Stage 1, similarity search can add relevant files based on the document content. The selection limit is the smaller of `-s` and the number of files selected in that pass. If the document produces multiple search vectors, the total selected can exceed that limit.

If embeddings are unavailable or a similarity search fails, preselection can fall back to the full project file list and post-Stage 1 search can return no additional files. Inconsistent vector dimensions instead stop the operation with an error.

For `write` and `refine`, the input document must not be empty. A trailing newline is added to the result if it is missing.

## LLM Configuration

The `doc` operation can be configured using environment variables defined in `.env` files. Project-local `.env` files are loaded from `.perpetual` before global `.env` files are loaded from the Perpetual configuration directory. Variables already exported in the environment have priority. Files within each directory are loaded in alphabetical order, with earlier loaded values taking precedence.

Key configuration options affecting the `doc` operation include:

1. **LLM Provider:**
   - `LLM_PROVIDER_OP_DOC_STAGE1`: Provider for the first stage.
   - `LLM_PROVIDER_OP_DOC_STAGE2`: Provider for the second stage.
   - If not set, both stages fall back to `LLM_PROVIDER`.
   - Supported provider names are `anthropic`, `openai`, and `generic`. Multiple profiles can be defined by appending a number to the name, for example `LLM_PROVIDER_OP_DOC_STAGE2="generic1"`. That profile's settings use the `GENERIC1_` prefix.

2. **Model Selection:**
   - `ANTHROPIC_MODEL_OP_DOC_STAGE1`, `ANTHROPIC_MODEL_OP_DOC_STAGE2`: Anthropic models for each documentation stage.
   - `OPENAI_MODEL_OP_DOC_STAGE1`, `OPENAI_MODEL_OP_DOC_STAGE2`: OpenAI models for each documentation stage.
   - `GENERIC_MODEL_OP_DOC_STAGE1`, `GENERIC_MODEL_OP_DOC_STAGE2`: Models for each stage when using the Generic provider, including compatible local or self-hosted services.
   - Each stage falls back to its provider profile's general `<PROVIDER>_MODEL` setting when its stage-specific setting is absent.

3. **Token and Request-Size Limits:**
   - `<PROVIDER>_MAX_TOKENS_OP_DOC_STAGE1`, `<PROVIDER>_MAX_TOKENS_OP_DOC_STAGE2`: Maximum output tokens for each stage. Anthropic requires a stage-specific or general maximum-token setting.
   - `<PROVIDER>_MAX_TOKENS_SEGMENTS`: Maximum number of output segments, including the initial response, when continuation is supported.
   - `<PROVIDER>_MAX_REQUEST_SIZE_OP_DOC_STAGE1`, `<PROVIDER>_MAX_REQUEST_SIZE_OP_DOC_STAGE2`, `<PROVIDER>_MAX_REQUEST_SIZE`: Optional request-size safeguard. The stage-specific value takes precedence over the general value. Unset or `0` disables the check; a negative value is invalid.

   Request size is estimated by counting UTF-8 runes in the rendered text messages, including the system prompt. It is not a token count and may not include text added by later API transformations. A request that reaches or exceeds the limit is not sent, and the operation stops without retrying it. Use `-nr` to disable this safeguard temporarily for the current run; provider-side limits still apply.

   For comprehensive documentation, consider a higher Stage 2 output-token limit. Perpetual will try to continue document generation if the token limit is hit, but results may be suboptimal. For a smaller document, it is generally better to set a larger token limit and constrain the document size with `Notes on implementation:` instructions.

4. **Embeddings and Local Similarity Search:**

   Unless `-n` is used, the `doc` operation calls `annotate` and `embed` internally to update annotations and embeddings. Embeddings are used for local similarity search and context-saving preselection. Even with `-n`, a search may generate embeddings for the document query.

   Relevant variables include:

   - `LLM_PROVIDER_OP_EMBED`: Provider used for embeddings.
   - `<PROVIDER>_MODEL_OP_EMBED`: Embedding model for the selected provider.
   - `<PROVIDER>_EMBED_DOC_CHUNK_SIZE`, `<PROVIDER>_EMBED_DOC_CHUNK_OVERLAP`: Chunking settings for project files.
   - `<PROVIDER>_EMBED_SEARCH_CHUNK_SIZE`, `<PROVIDER>_EMBED_SEARCH_CHUNK_OVERLAP`: Chunking settings for search queries.
   - `<PROVIDER>_EMBED_DIMENSIONS`: Optional embedding vector dimension count, if supported.
   - `<PROVIDER>_EMBED_SCORE_THRESHOLD`: Minimum cosine similarity score accepted by local search.
   - `GENERIC_EMBED_DOC_PREFIX`, `GENERIC_EMBED_SEARCH_PREFIX`: Optional model-specific text prefixes for embedding generation.

   Anthropic does not support embeddings in Perpetual. OpenAI and Generic providers may support them depending on the configured model and API. If no embedding model is configured, the operation continues with local similarity search disabled.

5. **Authentication and API Settings:**
   - Anthropic and OpenAI require an authentication value through their profile's `_AUTH` or `_API_KEY` variable.
   - For the Generic provider:
     - `GENERIC_BASE_URL`: Required API base URL.
     - `GENERIC_AUTH_TYPE`: Authentication type (`bearer`, the default, or `basic`).
     - `GENERIC_AUTH`: Authentication credentials: an API key or token for bearer auth, or `login:password` for basic auth. `GENERIC_API_KEY` is also accepted as an alternative.
     - `GENERIC_MAXTOKENS_FORMAT`: Format for the max-tokens parameter (`old` or `new`).
     - `GENERIC_ENABLE_STREAMING`: Enable streaming (`0` or `1`).
     - `GENERIC_SYSPROMPT_ROLE`: System prompt role (`system`, `developer`, or `user`).
     - `GENERIC_API_VERSION`: Optional API version parameter.
     - `GENERIC_ADD_JSON`: Optional JSON object injected into the outgoing request.

   Ollama and other OpenAI-compatible services use the Generic provider. The OpenAI provider also supports service-tier configuration through `OPENAI_SERVICE_TIER_OP_DOC_STAGE1`, `OPENAI_SERVICE_TIER_OP_DOC_STAGE2`, and `OPENAI_SERVICE_TIER_FALLBACK`. The fallback can be activated after eligible failures: HTTP 429, 500, 501, 502, 503, or 520, or an invalid finish reason. `OPENAI_SERVICE_TIER_FALLBACK_RETRIES` controls the number of eligible failures allowed before activation.

6. **Common Parameters for Providers:**
   - `<PROVIDER>_ON_FAIL_RETRIES_OP_DOC_STAGE1`, `<PROVIDER>_ON_FAIL_RETRIES_OP_DOC_STAGE2`: Retry settings.
   - `<PROVIDER>_TEMPERATURE_OP_DOC_STAGE1`, `<PROVIDER>_TEMPERATURE_OP_DOC_STAGE2`: Temperature settings.
   - `<PROVIDER>_TOP_K_OP_DOC_STAGE1`, `<PROVIDER>_TOP_K_OP_DOC_STAGE2`: Top-K sampling, where supported.
   - `<PROVIDER>_TOP_P_OP_DOC_STAGE1`, `<PROVIDER>_TOP_P_OP_DOC_STAGE2`: Top-P sampling, where supported.
   - `<PROVIDER>_SEED_OP_DOC_STAGE1`, `<PROVIDER>_SEED_OP_DOC_STAGE2`: Random seed, where supported.
   - `<PROVIDER>_REPEAT_PENALTY_OP_DOC_STAGE1`, `<PROVIDER>_REPEAT_PENALTY_OP_DOC_STAGE2`: Repetition penalty, where supported.
   - `<PROVIDER>_FREQ_PENALTY_OP_DOC_STAGE1`, `<PROVIDER>_FREQ_PENALTY_OP_DOC_STAGE2`: Frequency penalty, where supported.
   - `<PROVIDER>_PRESENCE_PENALTY_OP_DOC_STAGE1`, `<PROVIDER>_PRESENCE_PENALTY_OP_DOC_STAGE2`: Presence penalty, where supported.

   Provider-specific reasoning options include:

   - `OPENAI_REASONING_EFFORT_OP_DOC_STAGE1`, `OPENAI_REASONING_EFFORT_OP_DOC_STAGE2`
   - `GENERIC_REASONING_EFFORT_OP_DOC_STAGE1`, `GENERIC_REASONING_EFFORT_OP_DOC_STAGE2`
   - `ANTHROPIC_THINK_TOKENS_OP_DOC_STAGE1`, `ANTHROPIC_THINK_TOKENS_OP_DOC_STAGE2` (a numeric thinking-token budget, an effort level such as `low`, `medium`, `high`, or `xhigh`, or the special value `disabled`)

   Replace `<PROVIDER>` with the selected provider profile prefix. Not all parameters are supported by all providers.

7. **Prompt Caching:**
   - `<PROVIDER>_CACHE_OP_DOC_STAGE1`, `<PROVIDER>_CACHE_OP_DOC_STAGE2`, `<PROVIDER>_CACHE`: Prompt caching options. Unset or `0` leaves cache management unchanged; the provider may still use its own implicit caching. For Generic and OpenAI, `1` enables explicit breakpoints, `-1` requests explicit caching without breakpoints, and other values specify a TTL. For Anthropic, `1` enables explicit breakpoints, `2` enables implicit caching, and other nonzero values are treated as explicit-cache TTLs.
   - `<PROVIDER>_CACHE_MINREPS_OP_DOC_STAGE1`, `<PROVIDER>_CACHE_MINREPS_OP_DOC_STAGE2`, `<PROVIDER>_CACHE_MINREPS`: Minimum expected repetitions of a message-history prefix before explicit caching is allowed (default: `2`).

   Cache reuse depends on the provider, model, and actual matching message prefix; it is not guaranteed between Stage 1 and Stage 2.

   The Generic provider also supports `GENERIC_THINK_RX_*` and `GENERIC_OUT_RX_*` regexes for stripping reasoning text and extracting final output from models that do not do this automatically.

### Example Configuration in `.env` File

```sh
LLM_PROVIDER="generic"
GENERIC_BASE_URL="https://api.deepseek.com/v1"
GENERIC_AUTH_TYPE="Bearer"
GENERIC_AUTH="<deep seek api key>"
GENERIC_MODEL_OP_DOC_STAGE1="deepseek-chat"
GENERIC_MODEL_OP_DOC_STAGE2="deepseek-chat"
GENERIC_MAX_TOKENS_OP_DOC_STAGE1="32768"
GENERIC_MAX_TOKENS_OP_DOC_STAGE2="65536"
GENERIC_MAX_TOKENS_SEGMENTS="3"
GENERIC_TEMPERATURE_OP_DOC_STAGE1="0.5"
GENERIC_TEMPERATURE_OP_DOC_STAGE2="0.7"
GENERIC_ON_FAIL_RETRIES_OP_DOC_STAGE1="3"
GENERIC_ON_FAIL_RETRIES_OP_DOC_STAGE2="10"
GENERIC_MAXTOKENS_FORMAT="old"
GENERIC_ENABLE_STREAMING="1"
GENERIC_SYSPROMPT_ROLE="system"
```

This configuration uses the Generic provider for DeepSeek, sets token limits and continuation segments, uses different temperatures for each stage, and allows retries on failure.

When stage-specific variables are not set, settings generally fall back to the corresponding general variables for the chosen provider profile.

## Prompts Configuration

LLM prompts for the `doc` operation are configured through `.perpetual/op_doc.json`. The `project` initialization operation populates this file with default language-specific prompts. Since the `doc` operation is experimental and requires a capable model, you may want to alter some prompts to better suit your process.

Important prompt keys in `.perpetual/op_doc.json` include:

- `system_prompt` and `system_prompt_ack`: System prompt and acknowledgment used to initialize the model conversation.
- `example_doc_prompt` and `example_doc_response`: Prompt and simulated response used when an example document is provided with `-e`.
- `stage1_write_prompt` and `stage1_refine_prompt`: Stage 1 prompts used to ask which project files are relevant.
- `code_prompt` and `code_response`: Prompt and simulated response used when providing selected source files.
- `stage2_write_prompt` and `stage2_refine_prompt`: Stage 2 prompts used to generate or refine the document.
- `stage2_continue_prompt`: Prompt used when Stage 2 hits the token limit and Perpetual attempts to continue generation.

Project-wide behavior is also affected by `.perpetual/project.json`, including file whitelist and blacklist rules, test-file blacklist rules, filename and code-block tags, project description and index prompts, Markdown code-block mappings, `no-upload` comment regexes, and context-saving thresholds.

Unlike filtered planning responses in the `implement` operation, the generated document is not filtered against code-block tags, so it may legitimately contain fenced code blocks.

## Workflow

The `doc` operation follows this workflow:

1. **Initialization:**
   - Parse command-line flags.
   - Locate the project root and `.perpetual` configuration directory, creating a lock file to prevent concurrent runs.
   - Load the optional project description and environment variables.
   - For `write` and `refine`, load `.perpetual/op_doc.json` and `.perpetual/project.json`.

2. **File Discovery:**
   - Scan the project directory, applying whitelist and blacklist regular expressions.
   - Include unit-test files by default; use `-u` to exclude them from documentation file selection.
   - Append a user-supplied regex blacklist with `-x`.
   - Reannotate changed files and refresh embeddings unless `-n` is used.

3. **Documentation Generation or Refinement:**
   - **Preselection:** If context saving is enabled and embeddings are available, the operation may preselect a subset of project files before Stage 1. Multiple passes may use different randomized subsets.
   - **Stage 1:** Analyze the project index, target document, optional example, and project description to select relevant files.
   - **Local Similarity Search:** If enabled, search for additional files related to the document, then merge and deduplicate the results of all passes.
   - **No-upload Filtering:** Unless `-f` is used, exclude files with configured `no-upload` comments from Stage 2 source-code review.
   - **Stage 2:** Generate or refine the document using the selected source files, annotations, and supplied materials.

For `write` and `refine`, the raw message log `.perpetual/.message_log.txt` is rotated before processing, keeping five previous rotated files. The log can contain prompts, source code, and model responses; protect it as sensitive project data.

## Best Practices

1. **Use Example Documents:** Use `-e` to provide an example document. This helps maintain consistency in style and structure across your project's documentation.

2. **Iterative Refinement:** Start with `draft`, use `write` to complete the document, and use `refine` to update or polish it. Include instructions about the topic, format, structure, and style in the document, starting with `Notes on implementation:`.

3. **Regular Updates:** As your project evolves, use `refine` to keep documentation aligned with the codebase.

4. **Review and Edit:** Always review generated documentation for accuracy and add project-specific details the model may have missed.

5. **Version Control:** Keep documentation under version control along with source code to track changes.

6. **Use Filtering Options:** Use `-u` to exclude tests from documentation file selection. For more granular control, use `-x` or the project whitelist and blacklist. Do not rely on `no-upload` comments alone to prevent annotation or embedding uploads.

7. **Project Description:** Fill in `.perpetual/description.md` from the provided template, or use `-df` to read a different file. This gives the model additional context about the project's purpose and architecture. Do not include secrets in the description.

8. **Configure Embeddings for Large Projects:** Configure an embedding model and keep embeddings up to date to improve local similarity search and context-saving preselection.

By leveraging the `doc` operation effectively, you can streamline documentation while keeping it aligned with your codebase.
