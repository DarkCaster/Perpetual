# Embed Operation

The `embed` operation generates vector embeddings for your project's source files, enabling local semantic search and similarity queries. By converting file contents into numerical vectors, `embed` allows Perpetual to find files related by meaning rather than just name or pattern, improving search relevance for other operations.

Generated embeddings are stored in `.perpetual/.embeddings.msgpack`.

## Usage

The `embed` operation is optional and requires an embedding model configured through environment variables. It is supported by the OpenAI and Generic providers, depending on the specific provider and model capabilities. Local Ollama instances and other OpenAI API-compatible services are used through the `generic` provider. Anthropic does not support embeddings.

```sh
Perpetual embed -m <mode> [flags]
```

The operation mode is selected with the required `-m` flag, which accepts one of the following values:

- `normal` — re-embed only changed files.
- `dryrun` — do not generate embeddings; list files that would be processed.
- `full` — re-embed all files, even those with up-to-date embeddings.
- `query` — read a question from a file or stdin and find relevant files using embeddings.

These modes correspond to two primary behaviors:

1. **Embedding Generation Mode (`normal`, `dryrun`, `full`):** Processes project files, detects changes, and regenerates embeddings as needed.

2. **Question/Search Mode (`query`):** Updates embeddings as needed and then performs semantic search to find files relevant to a question or query.

The operation is also called internally by operations such as `doc`, `explain`, and `implement` to keep embeddings updated and complement LLM-driven file selection with local similarity search. Skipping annotation updates also skips the associated internal embedding update, although existing embeddings may still be used for search.

When properly set up, you generally do not need to run `embed` manually except to force a rebuild, test configuration, or run a standalone semantic search.

Available flags:

- `-m <mode>`  
  Select the operation mode: `normal`, `dryrun`, `full`, or `query` (required).

- `-i <file>`  
  Input file. For `normal`/`dryrun`/`full` modes, select a single project file for processing even if its embedding already exists. The path must point to a file inside the project and must pass the project whitelist/blacklist filters. If a user filter is supplied with `-x`, the requested file is still subject to that filter. In `dryrun` mode, no embedding is generated. For `query` mode, provide a path to a text or Markdown file containing the question, or `-` to read it from stdin.

- `-s <limit>`  
  Set the target number of relevant files returned in `query` mode (default: 5). A value of `0` disables similarity search output. A question split into multiple search vectors can result in more files than the specified limit.

- `-u`  
  In `query` mode, exclude files matching the project test-file blacklist from embedding updates and search results. Test files are included by default. This flag has no effect in `normal`/`dryrun`/`full` modes.

- `-x <file>`  
  Path to a JSON file containing an array of regex filters used to exclude files. In embedding generation modes, matching files are skipped. In `query` mode, matching files are excluded from both embedding updates and search results.

- `-nr`  
  Temporarily disable configured LLM text-request size limits for the process. The size check applies to text-generation queries, not embedding requests.

- `-v`  
  Enable debug logging.

- `-vv`  
  Enable both debug and trace logging.

- `-h`  
  Show the help message. Supply a valid `-m` value when requesting help.

## Examples

1. **Dry run to see which files would be embedded:**

   ```sh
   Perpetual embed -m dryrun
   ```

2. **Force regeneration of embeddings for the entire project:**

   ```sh
   Perpetual embed -m full
   ```

3. **Embed only a single file:**

   ```sh
   Perpetual embed -m normal -i cmd/main.go
   ```

4. **Search for files related to a question from stdin:**

   ```sh
   echo "How does authentication work?" | Perpetual embed -m query
   ```

5. **Search for files related to a question in a file:**

   ```sh
   Perpetual embed -m query -i question.txt -s 3
   ```

6. **Exclude files via a user-supplied filter:**

   ```sh
   Perpetual embed -m normal -x filters/skip_patterns.json
   ```

## LLM Configuration

To enable embeddings, set the appropriate model and parameters in a project-local or global `.env` file, or export them in the environment. Embedding is supported for the OpenAI and Generic providers, depending on the selected model and API endpoint. Local Ollama instances and other OpenAI API-compatible services are configured through the `generic` provider. Anthropic does not support embeddings.

Standalone `embed` runs, including `dryrun`, fail if the embedding connector cannot be configured. A successfully configured connector does not guarantee that the endpoint or model supports embeddings; errors may occur when a request is made. Internal calls from other operations skip embedding updates when the connector cannot be configured.

### Key Environment Variables

- **Provider Selection:**  
  `LLM_PROVIDER_OP_EMBED` (fallback to `LLM_PROVIDER`)

  Numbered provider profiles are supported in the same way as other operations, for example `LLM_PROVIDER_OP_EMBED="generic1"` with variables using the `GENERIC1_` prefix.

- **Embedding Model:**  
  `<PROVIDER>_MODEL_OP_EMBED`

  For the `embed` operation, the operation-specific model variable must be set for the OpenAI and Generic providers. The generic `<PROVIDER>_MODEL` fallback is not used for embedding mode.

- **OpenAI Authentication:**  
  `OPENAI_AUTH` or `OPENAI_API_KEY`

  A nonempty authentication value is required for the OpenAI provider.

- **Generic Provider Configuration:**  
  `GENERIC_AUTH_TYPE` (`Bearer` by default, or `Basic`)  
  `GENERIC_AUTH` (API key/token, or `login:password` for Basic auth)  
  `GENERIC_BASE_URL` (required)

  Authentication is optional in the connector, although most remote providers require it. `GENERIC_API_KEY` is also accepted as a fallback for `GENERIC_AUTH`.

- **Document Chunking:**  
  `<PROVIDER>_EMBED_DOC_CHUNK_SIZE` (default: 1024)  
  `<PROVIDER>_EMBED_DOC_CHUNK_OVERLAP` (default: 64)

- **Search Chunking:**  
  `<PROVIDER>_EMBED_SEARCH_CHUNK_SIZE` (default: 4096)  
  `<PROVIDER>_EMBED_SEARCH_CHUNK_OVERLAP` (default: 128)

  Values are in characters, not tokens. Overlap values must be smaller than the corresponding chunk sizes, otherwise the connector fails to initialize. Unset, invalid, or nonpositive values use the defaults.

- **Score Threshold:**  
  `<PROVIDER>_EMBED_SCORE_THRESHOLD` (default: 0.0)

- **Embedding Dimensions:**  
  `OPENAI_EMBED_DIMENSIONS`  
  `GENERIC_EMBED_DIMENSIONS`

  Dimension overrides are model/provider dependent and may not be supported by all embedding models.

- **Retries:**  
  `<PROVIDER>_ON_FAIL_RETRIES_OP_EMBED` (fallback to `<PROVIDER>_ON_FAIL_RETRIES`, default: 3)

- **Generic Provider API Version:**  
  `GENERIC_API_VERSION_OP_EMBED` (fallback to `GENERIC_API_VERSION`)

  This is appended as the `api-version` URL query parameter and is useful for some OpenAI-compatible providers, such as Azure endpoints.

- **OpenAI Service Tier:**  
  `OPENAI_SERVICE_TIER_OP_EMBED` (fallback to `OPENAI_SERVICE_TIER`)  
  `OPENAI_SERVICE_TIER_FALLBACK`  
  `OPENAI_SERVICE_TIER_FALLBACK_RETRIES` (default: 0)

  If configured, service tier options are also applied to embedding requests. The fallback tier may be activated after eligible OpenAI rate-limit or server-side failures. The retries setting specifies additional eligible failures before activation.

- **Model-Specific Prefixes (generic provider):**  
  Set `GENERIC_EMBED_DOC_PREFIX` and `GENERIC_EMBED_SEARCH_PREFIX` to prepend custom text to each document or search query before it is split into chunks. Some embedding models expect a specific prefix. Refer to the model's documentation or Hugging Face model card for recommended prefixes. These variables apply to models served through the generic provider, including local Ollama models.

## Example Configurations in `.env` Files

```sh
# OpenAI embeddings
LLM_PROVIDER_OP_EMBED="openai"
OPENAI_API_KEY="<your api key goes here>"
OPENAI_BASE_URL="https://api.openai.com/v1"

OPENAI_MODEL_OP_EMBED="text-embedding-3-small"

# Document chunk size / overlap, in characters
OPENAI_EMBED_DOC_CHUNK_SIZE="1024"
OPENAI_EMBED_DOC_CHUNK_OVERLAP="64"

# Search query chunk size / overlap, in characters
OPENAI_EMBED_SEARCH_CHUNK_SIZE="4096"
OPENAI_EMBED_SEARCH_CHUNK_OVERLAP="128"

# Set dimension count of generated vectors, optional and model-dependent
OPENAI_EMBED_DIMENSIONS="1536"

# Cosine similarity threshold
OPENAI_EMBED_SCORE_THRESHOLD="0.0"
```

```sh
# Ollama embeddings, configured through the generic provider
LLM_PROVIDER_OP_EMBED="generic"

GENERIC_BASE_URL="http://127.0.0.1:11434/v1"

GENERIC_MODEL_OP_EMBED="nomic-embed-text-v1.5"

GENERIC_EMBED_DOC_CHUNK_SIZE="1024"
GENERIC_EMBED_DOC_CHUNK_OVERLAP="64"
GENERIC_EMBED_SEARCH_CHUNK_SIZE="1024"
GENERIC_EMBED_SEARCH_CHUNK_OVERLAP="64"

# Optional and model-dependent
GENERIC_EMBED_DIMENSIONS="1024"
GENERIC_EMBED_SCORE_THRESHOLD="0.0"

# Optional prefixes for models that require them
GENERIC_EMBED_DOC_PREFIX="search_document:\n"
GENERIC_EMBED_SEARCH_PREFIX="search_query:\n"
```

```sh
# Generic OpenAI-compatible provider embeddings
LLM_PROVIDER_OP_EMBED="generic"

GENERIC_BASE_URL="https://your-provider.example.com/v1"
GENERIC_AUTH_TYPE="Bearer"
GENERIC_AUTH="<your api key or token goes here>"

GENERIC_MODEL_OP_EMBED="<your embedding model>"

GENERIC_EMBED_DOC_CHUNK_SIZE="1024"
GENERIC_EMBED_DOC_CHUNK_OVERLAP="64"
GENERIC_EMBED_SEARCH_CHUNK_SIZE="4096"
GENERIC_EMBED_SEARCH_CHUNK_OVERLAP="128"

# Optional and provider/model-dependent
GENERIC_EMBED_DIMENSIONS="1024"

GENERIC_EMBED_SCORE_THRESHOLD="0.0"

# Optional model-specific prefixes
GENERIC_EMBED_DOC_PREFIX="Process following document:\n"
GENERIC_EMBED_SEARCH_PREFIX="Process following search query:\n"
```

## Workflow

### Embedding Generation Mode

1. **Project Discovery**  
   Locate the project root and Perpetual directory (`.perpetual`).

2. **Configuration Loading**  
   Load `.env` files and project configuration, then create the embedding connector. A standalone run fails if the connector cannot be configured.

3. **File Listing & Filtering**  
   Gather project files and apply project whitelist/blacklist rules from `project.json`.

4. **Checksum Calculation**  
   Compute SHA-256 checksums for files to detect content changes.

5. **Load Existing Embeddings**  
   Read stored embeddings and checksums from `.perpetual/.embeddings.msgpack`. A full rebuild without `-i` skips loading the old index, so it can recover from malformed storage or inconsistent dimensions. A `full` run with `-i` still loads the existing index.

6. **Determine Files to Embed**  
   - With `-i`, select the specified file.
   - With `-m full` and no `-i`, select all project files for a full rebuild.
   - Otherwise, select files whose checksums have changed or whose embeddings are missing.

7. **Apply User Filters**  
   Exclude files matching user-provided regex patterns from `-x`. In normal and single-file updates, existing vectors and checksums are retained for skipped files. A full rebuild starts with an empty index, so filtered-out files are not retained in the rebuilt index.

8. **Dry Run (optional)**  
   If `-m dryrun` is specified, output the list of files to be processed and exit.

9. **Generate Embeddings**  
   For each selected file:
   - Read the file content.
   - Skip generation for empty or whitespace-only files and remove any existing vectors for them.
   - Split other content into chunks with overlap based on configuration.
   - Call the configured embedding provider.
   - Retry failures according to provider retry settings.
   - Validate vector dimension consistency.

   No embedding record or checksum marker is stored for an empty file, so it may be reconsidered on later runs.

10. **Save Embeddings**  
    Update `.perpetual/.embeddings.msgpack` when vectors are generated or removed. A full rebuild leaves the old storage in place until results are ready. If every attempted file fails, the old storage is left unchanged; if some files succeed and others fail, the rebuilt index is saved with the successfully processed files and the operation reports an error.

### Question/Search Mode

When using `-m query`, Perpetual performs the embedding generation workflow first, so changed or missing embeddings are updated before searching.

1. **Read Question**  
   Load the question from a file with `-i`, or from stdin when `-i` is omitted or set to `-`. Excess line breaks are trimmed and an empty question stops the operation.

2. **Apply Search Filters**  
   Apply user filters from `-x`. If `-u` is specified, also exclude files matching the project test-file blacklist from embedding updates and search results.

3. **Update Needed Embeddings**  
   Generate or refresh embeddings for changed files that are still eligible after filtering.

4. **Load Project Embeddings**  
   Read project file embeddings from `.perpetual/.embeddings.msgpack`. If no indexed vectors are available for the selected files, the search returns no results without generating question embeddings.

5. **Generate Question Embeddings**  
   Create embeddings for the input question using the configured embedding provider. Search query embeddings are cached in memory during the current process to avoid recomputation.

6. **Perform Similarity Search**  
   Calculate cosine similarity between the question vectors and stored project file embeddings. If a file has multiple vectors, the best score for that file is used for each search vector. Standalone `query` mode uses aggressive file selection, where each search vector claims a share of the result limit.

7. **Return Results**  
   Print selected matching files, one per line, subject to the configured similarity threshold. The `-s` value controls the target result count; multiple search vectors can produce more results than that value.

### Internal Use for Local Search

Other operations use embeddings for local similarity search in addition to LLM-based file selection. This can improve relevance and reduce context pressure, especially when context saving is enabled.

Internal searches may use more than a direct query. Depending on the operation, Perpetual can also compose search queries from task text, target-file annotations, or generated task summaries. These searches use the same embedding storage and provider configuration as the standalone `embed` operation.

If embeddings are unavailable or pre-selection returns no results, context-saving pre-selection falls back to the full project file list. Depending on the context saving mode, internal searches may use conservative selection, which promotes files across all search queries before dropping already selected ones.

## Best Practices

- **Preferred Models:**  
  - **Local models (via the `generic` provider, e.g. Ollama):**  
    `snowflake-arctic-embed2` is recommended for high-quality local embeddings.
  - **OpenAI:**  
    `text-embedding-3-small` is a practical minimum recommended model. Adjust `OPENAI_EMBED_DIMENSIONS` if RAM or disk usage is a concern.

- **Rebuilding After Configuration Changes:**  
  Run `embed -m full` after changing the embedding model, dimensions, document prefix, or chunking settings. File checksums track source content, not embedding configuration, so unchanged files are not automatically re-embedded when these settings change. Use a full rebuild without `-i` to replace an inconsistent or malformed index.

- **Chunk Settings:**  
  Default values are:

  ```sh
  <PROVIDER>_EMBED_DOC_CHUNK_SIZE=1024
  <PROVIDER>_EMBED_DOC_CHUNK_OVERLAP=64
  <PROVIDER>_EMBED_SEARCH_CHUNK_SIZE=4096
  <PROVIDER>_EMBED_SEARCH_CHUNK_OVERLAP=128
  ```

  Smaller overlaps reduce redundant vectors; larger overlaps can improve continuity at chunk boundaries. These defaults work well for general use with models such as `text-embedding-3-small` and `snowflake-arctic-embed2`. For some locally served models, you may need to lower the search chunk size to avoid context-window overflow or model errors.

- **Resource Optimization:**  
  For very large projects, consider increasing `DOC_CHUNK_SIZE` to reduce the number of generated vectors, trading off granularity for performance. You can also experiment with a higher `SEARCH_CHUNK_SIZE` for large queries if your provider supports it without errors.

- **Model-Specific Prefixes:**  
  Some embedding models require specific prefixes for optimal performance. Use `GENERIC_EMBED_DOC_PREFIX` and `GENERIC_EMBED_SEARCH_PREFIX` for models served through the generic provider. Check your model's documentation for recommended prefixes. Examples:

  - `nomic-embed-text-v1.5`: use `search_document:` and `search_query:` prefixes.
  - `mxbai-embed-large-v1`: no document prefix is usually needed, but search queries can use `Represent this sentence for searching relevant passages:\n`.
  - `qwen3-embedding-8b`: search queries can use `Instruct: retrieve code fragments relevant to the query\nQuery:\n`.
  - `embeddinggemma`: document text can use `title: code | text:\n` and search queries can use `task: code retrieval | query:\n`.

- **Sensitive Files:**  
  The `embed` operation sends file contents to the configured embedding provider. It does not use `no-upload` source comments as a filter. Use project whitelist/blacklist rules or the `-x` user filter file to exclude files that must not be embedded.
