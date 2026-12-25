# Onboard Operation

The `onboard` operation helps you set up and verify the **global LLM provider configuration** used by Perpetual. It checks your current environment configuration, reports the active settings, and can generate a default set of global environment files for a selected provider. This makes it easier to configure an LLM before running operations that interact with a language model.

Unlike the `init` mode of the `project` operation, `onboard` works with the **global configuration directory** rather than a project-local `.perpetual` directory. It does not require a project to be initialized and can be run from anywhere.

## Usage

To run the onboard operation, use the following command:

```sh
Perpetual onboard [flags]
```

The `onboard` operation supports several command-line flags to customize its behavior:

- `-m <mode>`: **Select the operation mode**. Valid values are `check` and `install`. In `check` mode, the operation detects the active environment, prints it, and validates it. In `install` mode, the operation recreates the global env configuration for a provider and then performs the same detection and validation. Running the operation without a mode displays the usage message.
- `-p <provider>`: **Provider to install with `install` mode**. Valid values are `anthropic`, `openai`, and `generic`. This is mandatory for `install` mode unless the `LLM_PROVIDER` environment variable is already set to a valid value.
- `-km <method>`: **Auth method to write in `install` mode**, when applicable. Valid values are `Bearer` and `Basic` (case-insensitive). This flag can only be used together with `install` mode.
- `-k <value>`: **API key or `login:password` auth value to write in `install` mode**. This flag can only be used together with `install` mode.
- `-h`: **Display the help message**, showing all available flags and their descriptions. Supply a valid mode as well, for example `-m check -h`.
- `-v`: **Enable debug logging**.
- `-vv`: **Enable both debug and trace logging**.

You must select either `check` mode (to verify the current configuration) or `install` mode (to recreate the configuration for a provider). The `-p`, `-km`, and `-k` flags are only valid in `install` mode; using any of them with `check` mode causes the usage message to be printed.

### Example Usage

Check the current global environment configuration:

```sh
Perpetual onboard -m check
```

Recreate the global configuration for OpenAI and write the API key directly:

```sh
Perpetual onboard -m install -p openai -k "sk-..."
```

Recreate the global configuration for a generic OpenAI-compatible provider using Bearer authentication:

```sh
Perpetual onboard -m install -p generic -km Bearer -k "my-secret-token"
```

Passing credentials with `-k` may expose them through shell history or process listings. Trace logging (`-vv`) also logs the operation arguments, including `-k`. Consider using an environment variable or editing the generated configuration instead.

In all cases, after performing any requested configuration changes, the operation prints the detected active environment and validates it.

## Supported Providers

The `onboard` operation can generate configuration for the following LLM providers:

1. **Anthropic (`anthropic`)** – Uses an API key for authentication.
2. **OpenAI (`openai`)** – Uses an API key for authentication.
3. **Generic (`generic`)** – OpenAI-compatible endpoints, including local Ollama instances, llama.cpp servers, Azure AI Foundry, and other services; supports an optional authentication method and auth value, and requires a base URL.

Provider names must be specified in lowercase when passed with `-p`; the value taken from the `LLM_PROVIDER` environment variable is matched the same way for installation. Detection and validation also support numbered profiles, such as `generic1`, but installation accepts only the three base provider names.

## Details

The `onboard` operation performs two main tasks, depending on the selected mode: recreating the global environment configuration (in `install` mode), and detecting and validating the active environment (always performed).

### Recreating the Global Configuration

When run in `install` mode, the operation rolls out a fresh set of global environment files for the resolved provider (taken from `-p`, or from the `LLM_PROVIDER` environment variable when `-p` is omitted):

1. **Validates the provider name** against the list of supported providers (`anthropic`, `openai`, `generic`).
2. **Validates the auth method** passed with `-km`, if any. Only `Bearer` and `Basic` are accepted, case-insensitively; the value is trimmed and normalized to `Bearer` or `Basic`.
3. **Creates the global configuration directory** if it doesn't exist.
4. **Removes existing files** from the global configuration directory. A warning is printed once before files are removed; subdirectories are left untouched.
5. **Writes example files** (`*.env.example`) for providers other than the selected provider, so they remain available for reference. Each example file is prefixed with a `# Example .env config, version: <version>` comment.
6. **Generates a base env file** (`.env`) with the `LLM_PROVIDER` variable set to the selected provider.
7. **Generates a provider-specific env file** (for example, `openai.env`) with authentication details filled in based on `-km` and `-k`.

The generated base and provider-specific env files are prefixed with the comment `# This file was generated by \`perpetual onboard\`.`, while the example files are prefixed with the version comment described above.

For the authentication value, the operation uses the value passed via `-k`. If `-k` is not provided, it attempts to detect a value from existing process environment variables (`<PROVIDER>_AUTH` or `<PROVIDER>_API_KEY`, in that order). This detection occurs before global env files are loaded, so it does not recover a key from the files being removed. If no value can be determined, a warning is printed, instructing you to edit the global env config manually or rerun `onboard` with `-k`.

How authentication is written depends on the provider:

- For **Anthropic** and **OpenAI**, the auth value is written to `<PROVIDER>_API_KEY`. The `-km` value is not used.
- For **Generic**, the auth method (if provided) is written to `GENERIC_AUTH_TYPE`, and the auth value (if available) is written to `GENERIC_AUTH`.

The generated provider file contains example settings; review the model, endpoint, and other options for your provider. In particular, the generic example's base URL and models may need to be changed for your service.

**Note:** Recreating the configuration removes all existing files in the global configuration directory, not just env files. Back up any manual changes before running `onboard -m install`. If subsequent validation fails, the generated files remain in place.

### Detecting and Validating the Active Environment

After any configuration changes (or when run in `check` mode), the operation detects the currently active environment and validates it:

1. **Loads the global env files** from the global configuration directory. All files whose names end with the `.env` suffix are loaded in alphabetical order (example `*.env.example` files are ignored). Variables already present in the process environment keep their values, as do variables loaded from earlier files.
2. **Detects active provider selections** based on `LLM_PROVIDER` and per-operation `LLM_PROVIDER_OP_*` variables.
3. **Collects the active environment variables**, including provider-selection variables, the fallback text encoding (`FALLBACK_TEXT_ENCODING`), and provider-specific variables that belong to active providers, including numbered profiles such as `GENERIC1_*`.
4. **Prints the active environment** to standard output, listing provider-selection variables first and the remaining variables afterwards. Non-empty values whose names end with `_API_KEY`, `_AUTH`, or `_BASE_URL` are masked as `<hidden>`.
5. **Validates the configuration** for each supported operation and prints the results.

Only the named suffixes are masked; secrets placed in other variables may appear in the output. Existing process environment variables also take precedence over newly generated files, so the settings reported after installation may differ from those written to disk.

`onboard` checks the process environment and global env files, not project-local env files. Other operations can load project-local files as well, so their effective configuration may differ.

If validation fails, the operation reports an error and exits with a non-zero status.

### Validated Operations

The validation step checks the configuration for each of the following operations:

- `ANNOTATE`
- `EMBED`
- `IMPLEMENT_STAGE1`, `IMPLEMENT_STAGE2`, `IMPLEMENT_STAGE3`, `IMPLEMENT_STAGE4`
- `DOC_STAGE1`, `DOC_STAGE2`
- `EXPLAIN_STAGE1`, `EXPLAIN_STAGE2`

For each operation, the provider is resolved from the per-operation `LLM_PROVIDER_OP_<OPERATION>` variable, falling back to the global `LLM_PROVIDER` variable. The validation then checks for the presence of the required variables for the resolved provider:

- **Anthropic**: authentication (`<PROVIDER>_AUTH` or `<PROVIDER>_API_KEY`), model (`<PROVIDER>_MODEL_OP_<OPERATION>` or `<PROVIDER>_MODEL`), and output token limit (`<PROVIDER>_MAX_TOKENS_OP_<OPERATION>` or `<PROVIDER>_MAX_TOKENS`).
- **OpenAI**: authentication (`<PROVIDER>_AUTH` or `<PROVIDER>_API_KEY`) and model (`<PROVIDER>_MODEL_OP_<OPERATION>` or `<PROVIDER>_MODEL`).
- **Generic**: base URL (`<PROVIDER>_BASE_URL`) and model (`<PROVIDER>_MODEL_OP_<OPERATION>` or `<PROVIDER>_MODEL`). Authentication is optional.

The `EMBED` operation is treated as **optional**. Anthropic does not support embeddings. For OpenAI and Generic, embeddings require the operation-specific `<PROVIDER>_MODEL_OP_EMBED` setting; the default model is not used as a fallback. If no embedding provider or model is configured, or Anthropic is selected, validation does not fail. Instead, a notice is printed indicating that semantic search will be disabled. When an embedding model is configured, OpenAI also requires authentication and Generic requires a base URL.

Validation checks configuration presence and provider names; it does not contact the provider or verify credentials, model availability, endpoint compatibility, or numeric option values. A successful check does not guarantee that requests will work. Validation also treats empty values as missing, while connector settings can treat an explicitly set empty string as taking precedence over a fallback.

### Validation Output

The validation output is organized into the following sections:

- **Missing required env variables**: Lists required variables that are not set. Some alternative variable names are shown joined with `or`; for operation-specific settings with a default alternative, the default name may be shown alone.
- **Configuration errors**: Lists problems such as invalid or unsupported provider names.
- **Notices**: Informational messages, for example when embeddings are not configured and semantic search will be disabled.
- **Selected providers and models**: For each validated operation, shows the resolved provider and model.

Missing variables and configuration errors are reported in sorted order. If there are any missing variables or configuration errors, the operation reports a validation failure and exits with an error; in that case the notices and the list of selected providers and models are not printed.

## Global Configuration Location

The `onboard` operation works with the global configuration directory, which is the OS-specific user config directory with the `Perpetual` subdirectory appended, for example:

```text
~/.config/Perpetual/
├── .env                   # generated: LLM_PROVIDER="openai"
├── openai.env             # generated: OpenAI provider settings
├── anthropic.env.example  # example only, not loaded
└── generic.env.example    # example only, not loaded
```

on Linux, or:

```text
<User profile dir>\AppData\Roaming\Perpetual\
├── .env                   # generated: LLM_PROVIDER="openai"
├── openai.env             # generated: OpenAI provider settings
├── anthropic.env.example  # example only, not loaded
└── generic.env.example    # example only, not loaded
```

on Windows.

When recreating the configuration for a provider, the corresponding provider-specific env file (for example, `openai.env`) is generated alongside the base `.env` file, while both the example file for the active provider and the base `.env.example` file are omitted. The example files for the remaining providers are still written so they can be used as templates.
