# Document Operation

The `doc` operation creates or reworks documentation files in Markdown or plain-text format. It streamlines the generation and maintenance of project documentation by producing context-aware documents based on your project's source code and any existing materials.

**Note:** Results may vary depending on the model used. The `doc` operation can use a large amount of tokens and context, especially for Stage 2 document generation. Use a capable model for best consistency and style. Reasoning models can improve style but may incur higher costs, and they are often better at creating initial documents with `-m write` rather than refining existing documents with `-m refine`. The `doc` operation is somewhat experimental for now.

## Usage

```sh
Perpetual doc [flags]
```

Available flags:

- `-i <file>`  
  Input documentation file for processing. If empty or `-`, reads from stdin. Not valid with `draft` mode.
- `-o <file>`  
  Output documentation file to write the result to. If empty or `-`, writes to stdout.
- `-e <file>`  
  Example/reference document for style, structure, and format (not content).
- `-m <mode>`  
  Operation mode to perform (required):  
  - `draft`  Create an initial draft template.  
  - `write`  Write or complete an existing document.  
  - `refine` Refine and update an existing document.
- `-df <file>`  
  Optional path to project description file for adding into LLM context (valid values: file-path|disabled). If omitted, uses `.perpetual/description.md` if available.
- `-c <mode>`  
  Context saving mode: `auto` (default), `off`, `medium`, or `high`. Controls how aggressively LLM context usage is reduced on large projects.
- `-s <limit>`  
  Limit number of files for local similarity search via embeddings (default: 7; 0 disables post-Stage 1 local similarity expansion).
- `-sp <count>`  
  Set number of passes for related files selection at Stage 1 (default: 1). Higher pass-count values can select more files, compensating for possible LLM errors when finding relevant files, but they cost more tokens and context.
- `-f`  
  Disable the `no-upload` file filter and include such files for review if requested.
- `-n`  
  No-annotate mode: skip re-annotating changed files and skip updating embeddings; use current annotations and embeddings if available.
- `-u`  
  Exclude unit-test source files from processing (unit-test files are included by default).
- `-x <file>`  
  Path to a user-supplied regex filter file to exclude certain files. See more information about using the filter [here](user_filter.md).
- `-v`  
  Enable debug logging.
- `-vv`  
  Enable debug and trace logging.
- `-h`  
  Show help and exit.

### Examples

1. **Draft a new document template:**

   ```sh
   Perpetual doc -o docs/new_feature.md -m draft
   ```

   Then, edit the `docs/new_feature.md` draft by adding the most basic structure of the future document, your instructions, and notes about any aspect of the document starting with the words `Notes on implementation:`.

2. **Write or complete a draft:**

   ```sh
   Perpetual doc -i docs/new_feature.md -o docs/new_feature.md -m write
   ```

3. **As an alternative, write using an example for style:**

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

6. **Exclude files via custom regex filter:**

   ```sh
   Perpetual doc -i docs/overview.md -o docs/overview.md -m refine -x ../exclude_regexes.json
   ```

7. **Use custom project description file:**

   ```sh
   Perpetual doc -i docs/api_reference.md -o docs/api_reference.md -df custom_description.md -m write
   ```

8. **Disable project description:**

   ```sh
   Perpetual doc -i docs/quick_start.md -o docs/quick_start.md -df disabled -m write
   ```

## How It Works

When executed, the `doc` operation analyzes your project's structure, relevant source code, and existing documentation style (if provided) to generate or update the specified document. The operation uses a two-stage LLM process for `write` and `refine` modes:

1. **Stage 1:** Analyzes the project index (file annotations), target document content, optional project description, optional example document, and any embedded instructions. It determines which project files are relevant for the documentation task. Requested filenames are normalized, validated against the project file list (case-insensitively), and, when needed, recovered by matching the base filename of the path.
2. **Stage 2:** Generates or refines the document content based on the selected source files, project annotations, the specified mode, the target document, and any provided example document.

The `draft` mode does not call the LLM. It writes a built-in Markdown draft template to the output file or stdout, and it does not read an input document.

If embeddings are configured, the operation can also use local similarity search:

- Before Stage 1, context saving can preselect a subset of project files for large projects.
- After Stage 1, similarity search can add more relevant files based on the document content, up to the `-s` limit (and no more than the number of files already selected in the current pass).

If embeddings are not configured or fail, the operation falls back to using the normal project file list and LLM-selected files.

The operation also requires a non-empty document: if the input document or stdin content is empty, the operation stops with an error asking for at least a minimal draft. A trailing newline is added to the result if it is missing.

## LLM Configuration

The `doc` operation can be configured using environment variables defined in `.env` files. Project-local `.env` files are loaded from `.perpetual`, and global `.env` files are loaded from the Perpetual configuration directory. Environment variables already exported in the system have priority over `.env` files. The `.env` files are loaded in alphabetical order, with earlier loaded values taking precedence.

These variables allow you to customize the behavior of the LLM used for generating documentation. Here are the key configuration options that affect the `doc` operation:

1. **LLM Provider:**
   - `LLM_PROVIDER_OP_DOC_STAGE1`: Specifies the LLM provider to use for the first stage of the `doc` operation.
   - `LLM_PROVIDER_OP_DOC_STAGE2`: Specifies the LLM provider to use for the second stage of the `doc` operation.
   - If not set, both stages fall back to the general `LLM_PROVIDER`.
   - Supported provider names are `anthropic`, `openai`, and `generic`. You can also define several profiles of the same provider by appending a number to the name (for example `LLM_PROVIDER_OP_DOC_STAGE2="generic1"`), in which case that profile's settings are read from variables prefixed with `GENERIC1_`, `OPENAI1_`, or `ANTHROPIC1_`.

2. **Model Selection:**
   - `ANTHROPIC_MODEL_OP_DOC_STAGE1`, `ANTHROPIC_MODEL_OP_DOC_STAGE2`: Specify the Anthropic models to use for each documentation stage.
   - `OPENAI_MODEL_OP_DOC_STAGE1`, `OPENAI_MODEL_OP_DOC_STAGE2`: Specify the OpenAI models to use for each documentation stage.
   - `GENERIC_MODEL_OP_DOC_STAGE1`, `GENERIC_MODEL_OP_DOC_STAGE2`: Specify the models to use for each stage when using the Generic provider (any OpenAI-compatible API, including local Ollama instances or other self-hosted services).

3. **Token Limits:**
   - `<PROVIDER>_MAX_TOKENS_OP_DOC_STAGE1`, `<PROVIDER>_MAX_TOKENS_OP_DOC_STAGE2`: Set the maximum number of output tokens for each documentation stage (replace `<PROVIDER>` with `ANTHROPIC`, `OPENAI`, or `GENERIC`).
   - `<PROVIDER>_MAX_TOKENS_SEGMENTS`: Specify the maximum number of continuation segments allowed when the LLM token limit is reached.
   - `<PROVIDER>_MAX_REQUEST_SIZE_OP_DOC_STAGE1`, `<PROVIDER>_MAX_REQUEST_SIZE_OP_DOC_STAGE2`, `<PROVIDER>_MAX_REQUEST_SIZE`: Optional safeguard that limits the request size, counted as the number of UTF-8 characters in all text content sent to the LLM. Unset or `0` disables the check; when the limit is reached, the request is not sent and the operation stops.

   For comprehensive documentation, consider using higher token limits for Stage 2 to allow for detailed content generation. `Perpetual` will try to continue document generation if token limits are hit, but results may be suboptimal. If generating a smaller document, it is generally better to set a larger token limit and limit document size with embedded instructions starting with `Notes on implementation:` inside the document.

4. **Embeddings and Local Similarity Search:**
   The `doc` operation may call the `embed` operation internally to update annotations and embeddings unless `-n` is used. Embeddings are used for local similarity search and context-saving preselection.

   Relevant variables include:

   - `LLM_PROVIDER_OP_EMBED`: Provider used for embeddings.
   - `<PROVIDER>_MODEL_OP_EMBED`: Embedding model for the selected provider.
   - `<PROVIDER>_EMBED_DOC_CHUNK_SIZE`, `<PROVIDER>_EMBED_DOC_CHUNK_OVERLAP`: Chunking settings for project files.
   - `<PROVIDER>_EMBED_SEARCH_CHUNK_SIZE`, `<PROVIDER>_EMBED_SEARCH_CHUNK_OVERLAP`: Chunking settings for search queries.
   - `<PROVIDER>_EMBED_DIMENSIONS`: Optional embedding vector dimension count, if supported.
   - `<PROVIDER>_EMBED_SCORE_THRESHOLD`: Minimum cosine similarity score accepted by local search.
   - `<PROVIDER>_EMBED_DOC_PREFIX`, `<PROVIDER>_EMBED_SEARCH_PREFIX`: Optional model-specific text prefixes for embedding generation (Generic provider only).

   Anthropic does not provide embedding support in Perpetual, so embeddings are always disabled for it. OpenAI and Generic providers may support embeddings depending on the configured model and API. If no embedding model is configured, the operation continues normally with local similarity search disabled.

5. **Authentication and API Settings:**
   - For the Generic provider:
     - `GENERIC_BASE_URL`: Required. Base URL for the API endpoint.
     - `GENERIC_AUTH_TYPE`: Authentication type (`bearer` — the default — or `basic`).
     - `GENERIC_AUTH`: Authentication credentials (an API key or token for bearer auth, or `login:password` for basic auth). `GENERIC_API_KEY` is also accepted as a deprecated alternative.
     - `GENERIC_MAXTOKENS_FORMAT`: Format for the max tokens parameter (`old` or `new`).
     - `GENERIC_ENABLE_STREAMING`: Enable streaming mode (`0` or `1`).
     - `GENERIC_SYSPROMPT_ROLE`: System prompt role (`system`, `developer`, or `user`).
     - `GENERIC_API_VERSION`: Optional API version parameter, if required by your provider.
     - `GENERIC_ADD_JSON`: Optional JSON object injected into the outgoing request.

   Because Ollama and other OpenAI-compatible services are used through the Generic provider, the same authentication options apply to them, including public instances wrapped with an HTTPS reverse proxy. The OpenAI provider additionally supports service tier configuration through `OPENAI_SERVICE_TIER_OP_DOC_STAGE1`, `OPENAI_SERVICE_TIER_OP_DOC_STAGE2`, and the automatic fallback option `OPENAI_SERVICE_TIER_FALLBACK`, which is activated after eligible failures (HTTP 429, 500, 501, 502, 503, 520, or an invalid finish reason).

6. **Common Parameters for Providers:**
   - `<PROVIDER>_ON_FAIL_RETRIES_OP_DOC_STAGE1`, `<PROVIDER>_ON_FAIL_RETRIES_OP_DOC_STAGE2`: Number of retries on failure.
   - `<PROVIDER>_TEMPERATURE_OP_DOC_STAGE1`, `<PROVIDER>_TEMPERATURE_OP_DOC_STAGE2`: Temperature setting.
   - `<PROVIDER>_TOP_K_OP_DOC_STAGE1`, `<PROVIDER>_TOP_K_OP_DOC_STAGE2`: Top-K sampling parameter, where supported.
   - `<PROVIDER>_TOP_P_OP_DOC_STAGE1`, `<PROVIDER>_TOP_P_OP_DOC_STAGE2`: Top-P sampling parameter, where supported.
   - `<PROVIDER>_SEED_OP_DOC_STAGE1`, `<PROVIDER>_SEED_OP_DOC_STAGE2`: Random seed for reproducibility, where supported.
   - `<PROVIDER>_REPEAT_PENALTY_OP_DOC_STAGE1`, `<PROVIDER>_REPEAT_PENALTY_OP_DOC_STAGE2`: Penalty for repeated tokens, where supported.
   - `<PROVIDER>_FREQ_PENALTY_OP_DOC_STAGE1`, `<PROVIDER>_FREQ_PENALTY_OP_DOC_STAGE2`: Frequency penalty, where supported.
   - `<PROVIDER>_PRESENCE_PENALTY_OP_DOC_STAGE1`, `<PROVIDER>_PRESENCE_PENALTY_OP_DOC_STAGE2`: Presence penalty, where supported.

   Provider-specific reasoning options include:

   - `OPENAI_REASONING_EFFORT_OP_DOC_STAGE1`, `OPENAI_REASONING_EFFORT_OP_DOC_STAGE2`
   - `GENERIC_REASONING_EFFORT_OP_DOC_STAGE1`, `GENERIC_REASONING_EFFORT_OP_DOC_STAGE2`
   - `ANTHROPIC_THINK_TOKENS_OP_DOC_STAGE1`, `ANTHROPIC_THINK_TOKENS_OP_DOC_STAGE2` (accepts a numeric thinking-token budget, an effort level such as `low`, `medium`, `high`, `xhigh`, or the special value `disabled`)

   Replace `<PROVIDER>` with `ANTHROPIC`, `OPENAI`, or `GENERIC`. Not all parameters are supported by all providers.

7. **Prompt Caching:**
   - `<PROVIDER>_CACHE_OP_DOC_STAGE1`, `<PROVIDER>_CACHE_OP_DOC_STAGE2`, `<PROVIDER>_CACHE`: Prompt caching options. Unset or `0` disables cache management, `1` enables explicit caching with breakpoints, `-1` enables explicit caching without breakpoints (Generic and OpenAI), and any other value enables explicit caching and is used as cache TTL.
   - `<PROVIDER>_CACHE_MINREPS_OP_DOC_STAGE1`, `<PROVIDER>_CACHE_MINREPS_OP_DOC_STAGE2`, `<PROVIDER>_CACHE_MINREPS`: Minimum number of identical message-history prefixes before caching becomes effective (default: 2). Since Stage 1 and Stage 2 use the same message prefix, setting this value to `1` for both stages lets Stage 2 reuse the cache created by Stage 1.

   The Generic provider also supports `GENERIC_THINK_RX_*` and `GENERIC_OUT_RX_*` regexps for stripping reasoning text and extracting the final output from models that do not do this automatically.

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

This configuration uses the Generic provider configured for DeepSeek LLM, sets token limits and continuation segments, uses slightly different temperatures, and allows retries on failure.

Note that if stage-specific variables are not set, the `doc` operation will fall back to the general variables for the chosen LLM provider. This flexible configuration allows you to set general defaults while overriding them specifically for each stage of the `doc` operation if needed.

## Prompts Configuration

Customization of LLM prompts for the `doc` operation is handled through the `.perpetual/op_doc.json` configuration file. This file is populated using the `init` operation, which sets up default language-specific prompts tailored to your project's needs. Since the `doc` operation is experimental and requires a robust and intelligent LLM model to work effectively, you may want to alter some of the prompts to better suit your process.

Important prompt keys in `.perpetual/op_doc.json` include:

- `system_prompt` and `system_prompt_ack`: System prompt and acknowledgment used to initialize the model conversation.
- `example_doc_prompt` and `example_doc_response`: Prompt and simulated response used when an example document is provided with `-e`.
- `stage1_write_prompt` and `stage1_refine_prompt`: Stage 1 prompts used to ask the model which project files are relevant.
- `code_prompt` and `code_response`: Prompt and simulated response used when providing selected source files to the model.
- `stage2_write_prompt` and `stage2_refine_prompt`: Stage 2 prompts used to generate or refine the final document.
- `stage2_continue_prompt`: Prompt used when Stage 2 hits the token limit and Perpetual attempts to continue generation.

Project-wide behavior used by the `doc` operation is also affected by `.perpetual/project.json`, including project file whitelist/blacklist rules, test-file blacklist rules, filename and code-block tags, project description prompts, project index prompts, Markdown code-block mappings, `no-upload` comment regexes, and context-saving thresholds.

Note that, unlike the `implement` operation, the generated document is not filtered against code-block tags, so the model may legitimately produce fenced code blocks inside the document.

## Workflow

The `doc` operation follows a structured workflow to ensure efficient and accurate documentation generation:

1. **Initialization:**
   - The operation begins by parsing command-line flags to determine its behavior.
   - It locates the project's root directory and the `.perpetual` configuration directory, creating a lock file to prevent concurrent runs.
   - Environment variables are loaded from `.env` files to configure the core LLM parameters.
   - For `write` and `refine`, prompts and configuration are loaded from the `.perpetual/op_doc.json` and `.perpetual/project.json` files.

2. **File Discovery:**
   - The operation scans the project directory to locate source code files, applying whitelist and blacklist regular expressions.
   - Unit-test files are included by default; use `-u` to exclude them.
   - A user-supplied regex blacklist can be appended with `-x`.
   - It automatically reannotates changed files and refreshes embeddings unless the `-n` flag is used to skip this step.

3. **Documentation Generation or Refinement:**
   - **Preselection:** If context saving is enabled and embeddings are available, the operation may preselect a subset of project files before Stage 1. For `-sp` values greater than 1, each pass gets a different randomized subset.
   - **Stage 1:** Analyzes the project index, target document content, optional example document, and any provided project description to determine which files are relevant for the documentation task.
   - **Local Similarity Search:** If enabled, local similarity search may add files related to the target document; the results of all passes are merged and deduplicated.
   - **No-upload Filtering:** Unless `-f` is used, files marked with configured `no-upload` comments are excluded before their contents are sent to the LLM.
   - **Stage 2:** Generates or refines the document content based on the provided source files, annotations, analyzed information, and any example document provided.

Before any LLM request, the raw message log `.perpetual/.message_log.txt` is rotated, keeping the previous five generations for inspection.

## Best Practices

1. **Use Example Documents:** Use the `-e` flag to provide an example document. This helps maintain consistency in style and structure across your project's documentation. It is especially useful for `write` mode to copy the writing style and structure from the reference document.

2. **Iterative Refinement:** Start with the `draft` mode, then use `write` to complete the document, and finally `refine` to polish the content. This iterative approach often yields the best results. Include instructions about the document topic, format, structure, and style inside the document draft (or the document you are about to rewrite or refine) in free form starting with the words `Notes on implementation:`. The LLM will follow these instructions when working on the document.

3. **Regular Updates:** As your project evolves, regularly use the `refine` mode to keep your documentation up to date with the latest changes in your codebase.

4. **Review and Edit:** Always review and edit the generated documentation to ensure accuracy and add any project-specific nuances that the LLM might have missed.

5. **Version Control:** Keep your documentation files under version control along with your source code to precisely track changes made by the LLM.

6. **Use Filtering Options:** Utilize the `-u` flag to exclude unit test files from the documentation process when necessary. For more granular control, create a custom regex filter file and use it with the `-x` flag to exclude specific files or patterns from processing.

7. **Project Description:** Fill in the project description at `.perpetual/description.md` from the provided template, or use the `-df` flag to read it from a different file. This will populate LLM context with extra description about your project. It helps the LLM better understand the project's purpose and architecture, leading to more relevant and accurate documentation.

8. **Configure Embeddings for Large Projects:** For large projects, configure an embedding model and keep embeddings up to date. This improves local similarity search and context-saving preselection, reducing unnecessary context usage.

By leveraging the `doc` operation effectively, you can significantly streamline your documentation process, ensuring that your project's documentation remains comprehensive, up to date, and aligned with your codebase.
