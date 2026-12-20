# The Perpetual Project

LLM-driven software development assistant.

## Description

`Perpetual` is an LLM-driven software development assistant designed to enhance the productivity and efficiency of software developers. Its primary function is to streamline the coding process by automating the generation and modification of code based on textual descriptions provided by programmers. It achieves this by analyzing the project's codebase and interpreting programmer instructions embedded as special comments or by reading tasks directly from text files or standard input. `Perpetual` can generate new code or entities in existing or new files, make changes to existing code, write or refine documentation, explain the code and provide answers according to queries.

The program works from the command-line and does not require complex installation, frontend/backend or containerization. It focuses on direct interaction with the project's codebase, eliminating the need for additional tools, deployment, or server infrastructure (apart from LLM API access keys). This approach results in a simple and easily deployable tool that can be used directly by developers or integrated into larger AI software development ecosystems. Main operations of the program support reading input from stdin and writing easily-parsable output to stdout (log messages always go to stderr). So it can be easily used with multi-agent systems as a main tool for writing code and planning project architecture.

The program operates strictly inside the user's project directory and it is only allowed to modify source code files inside it, ensuring a controlled and safe environment for code manipulation.

**TL;DR: Go straight to Examples**:

- [Tetris](docs/example_2025_05/tetris.md)
- [Conway's Game of Life](docs/example_2025_03/game_of_life.md)
- [Fractal Visualizer](docs/example_2025_02/fractal_visualizer.md)

## Limitations

[See current technical limitations](docs/limitations.md)

### Warning

While `Perpetual` tries to minimize the risk of destructive operations on the user's computer, there is still a small risk involved. The main danger lies in the unintentional modification of source files based on the LLM's responses. To reduce this risk, it automatically backs up the files it attempts to change and creates a `stash` that can be (re)applied or reverted on command.

Since the LLM almost never provides a completely deterministic result, and the quality of generated code can vary from one run to the next, you may need to run `implement` operation multiple times to achieve a satisfactory result ([see below how to use it](#writing-code-with-perpetual)).

## Requirements

The key requirement for `Perpetual` is access to a Large Language Model (LLM) to perform the core tasks of code generation and project analysis. Access to LLM models requires API keys (or a login and password pair, depending on the provider) for the corresponding LLM provider.

Currently, the assistant supports three providers: `anthropic`, `openai`, and `generic`. The `generic` provider covers any OpenAI-compatible API, which includes local setups such as Ollama and llama.cpp servers, as well as hosted services like Azure AI Foundry or [deepseek](https://www.deepseek.com).

It also allows you to offload different operations and stages to different models and providers to balance costs and quality. The example configurations shipped with the project use affordable models for the auxiliary stages (annotations, file selection) and more capable models for the final code and documentation generation. For Anthropic, a Haiku-class model is usually enough for annotations and file selection, while Sonnet-class models are recommended for code generation. For OpenAI, mini-class models can be used for the selection stages, with the main models recommended for the final output.

Embeddings are optional. They are used by the local similarity search to pre-select the most relevant project files, which lowers LLM context usage for large projects. If no embedding model is configured, or if the Anthropic provider is used (it has no embedding models), `Perpetual` disables semantic search and continues to work normally.

## Getting Started

### Obtain API Keys

First you need to obtain the necessary API keys to access the LLM models.

### Download or Compile Perpetual

Download the latest `Perpetual` executable from GitHub Releases or GitHub Actions, or compile it yourself. Released packages contain binaries for several operating systems and CPU architectures together with launcher scripts (`Perpetual.sh` and `Perpetual.bat`) that run the binary matching your platform. You can extract them anywhere you like, but `Perpetual` must be run from inside the project you want to work with: the project root is located by walking up from the current directory until the `.perpetual` directory is found, or it is taken from the `PERPETUAL_DIR` environment variable if that variable is set.

### Configuration

In order to use the program, you need to configure it first. See [this doc](docs/configuration.md) for configuration overview. A default project configuration may be installed by running `Perpetual project -m init` (see below), and global LLM provider configuration (API keys, model selection, etc) can be created with the `onboard` operation, at minimum selecting the LLM provider to use and providing your API key.

`Perpetual` reads its settings from `*.env` files placed in the project's `.perpetual` directory and in the global configuration directory (on Linux: `~/.config/Perpetual`, on Windows: `<User profile dir>\AppData\Roaming\Perpetual`). Files are loaded in alphabetical order, and parameters from previously loaded files take precedence. Variables exported into the environment before starting the program always take precedence over the ones from configuration files.

### Command Line Usage

`Perpetual` is designed to be used from the command line. To see the available operations, you can simply run the `Perpetual` command without any parameters:

Supported operations:

- [`project`: Check project configuration or initialize a new one at the `.perpetual` directory](docs/op_project.md)
- [`onboard`: Check global environment configuration or create a default one](docs/op_onboard.md)
- [`annotate`: Generate annotations for project files](docs/op_annotate.md)
- [`embed`: Generate embeddings for project files to enable semantic search](docs/op_embed.md)
- [`implement`: Implement code according to task or instructions marked with `###IMPLEMENT###` comments](docs/op_implement.md)
- [`stash`: Rollback or re-apply generated code](docs/op_stash.md)
- [`report`: Create report from project source code, that can be manually copypasted into the LLM user-interface for further manual analysis](docs/op_report.md)
- [`doc`: Create or rework documentation files (in markdown or plain-text format)](docs/op_doc.md)
- [`explain`: Getting answers to questions and clarifications on the project (based on source code analysis)](docs/op_explain.md)

Every operation accepts `-h` to print its own usage, `-v` and `-vv` to enable debug and trace logging, and most of them require the `-m` flag to select the operation mode. Common additional flags are: `-df` for the project description file, `-x` for a user-supplied regex filter file, `-u` to exclude unit-test files, and `-c` for the context-saving mode (`auto|off|medium|high`), which limits the number of project files sent to the LLM in large projects.

### Initialize a New Project

To initialize a new project, navigate to the root directory of your project in the console and run the following command:

```sh
Perpetual project -m init -l <language>
```

The `-l` flag selects the programming language or project type (`go|dotnet|bash|python3|vb6|c|cpp|arduino|flutter`), which is used to generate default LLM prompts. Pass `-ex` to also create the example `.env` configuration files.

This command creates a `.perpetual` directory in the root of your project, which contains various system settings (that you can customize as needed) and other service files:

- Config files with prompts and settings for different operations and regular expressions used for parsing responses from the LLM.
- The project description file (`description.md`) if it was provided with `-df`, or a `description.md.template` file to fill in manually otherwise. The project description is an optional extra context that is prepended to the requests of the `implement`, `explain` and `doc` operations.
- Optionally, `*.env.example` files with example settings (created with the `-ex` flag): a general [.env.example](.perpetual/.env.example) file with provider selection for different operations, and provider-specific examples for [openai](.perpetual/openai.env.example), [anthropic](.perpetual/anthropic.env.example), and [generic](.perpetual/generic.env.example).
- A `.gitignore` file that keeps the generated service files out of your VCS.
- Automatic backups for source code files it changes
- LLM chat logs

Additional files created when executing program operations. **DO NOT ADD THESE TO YOUR VCS** — these files are platform and instance dependent:

- `.annotations.json` — Current annotations generated for your project files.
- `.embeddings.msgpack` — Current vector embeddings generated from your project files.
- `.message_log.txt`, `.message_log.txt.0`, `.message_log.txt.1`, etc — Raw LLM interaction logs (see below).
- `.stash` subdirectory — Contains backups of source code files it changes.
- `.implement_state.json` — Intermediate state of a step-by-step `implement` run (see below).
- `.perpetual.lock` — Lock file that prevents running two instances against the same project.

You should be cautious when modifying these settings. You can always rewrite them by running the `project -m init` command in the project root directory again.

The `project` operation also provides diagnostic modes: `-m test` checks that the configuration is valid, `-m list` lists the files visible to `Perpetual`, while `-m check-read`, `-m check-ascii` and `-m save-utf` verify text encodings of the project files and optionally convert non-UTF files to UTF-8.

Next, you need to configure LLM provider access. You can either manually create one or multiple `.env` files from the provided `*.env.example` files and place them in the appropriate global config directory, or use the `onboard` operation to automatically generate this configuration for a selected LLM provider, e.g.:

```sh
Perpetual onboard -m install -p <provider> -k <api-key>
```

You can check the current environment configuration at any time by running `Perpetual onboard -m check`. See [this](docs/op_onboard.md) and [this](docs/op_project.md) for more info.

### Creating Project Annotations

After initializing a new `Perpetual` project and setting up the environment configuration, the next step is to create your project source code annotations. These annotations will be used by the LLM to request relevant files for analysis, which is essential for generating accurate and relevant code while not overloading the LLM's context window with irrelevant code. **NOTE**: It is not required to run this command now; it will be triggered automatically when needed. However, you can still do it manually. This operation may take a considerable amount of time when run for the first time or with a local LLM (so it may be convenient to start it manually and take a break).

To create source code annotations, use the `annotate` command:

```sh
Perpetual annotate -m normal
```

**Tip**: Use a more affordable model for generating annotations. This will be much more cost-effective and faster because it needs to upload **ALL** suitable source code files from your project to the LLM to generate their summaries. Subsequent annotations will run automatically before other operations and **only re-annotate changed files** to minimize costs. You can also try local models served through the `generic` provider (for example Qwen with Ollama) - this is somewhat experimental, but it may provide decent quality annotations if using a model large enough.

### Generating Embeddings for Semantic Search

The `embed` operation generates vector embeddings for the project files. They are used by the local similarity search to pre-select only the most relevant files before querying the LLM, which is a part of the context-saving measures for large projects. Like annotations, embeddings are generated automatically (and only for changed files) before the `doc`, `explain` and `implement` operations, so running this command manually is usually not required.

```sh
Perpetual embed -m normal
```

You can also use the stored embeddings for a manual similarity search: pass a question with the `-i` flag (or pipe it to stdin) and the operation will print the most relevant files:

```sh
Perpetual embed -m query -i question.txt
```

### Writing Code with Perpetual

There are two main ways for code generation:

#### Task Mode

Task mode allows you to directly provide instructions to `Perpetual` without adding special comments to your code. This is particularly useful for complex and abstract tasks, when starting a new project - when your project does not have any structure yet. You can pipe your instruction to the assistant using task mode:

##### Example

```sh
Perpetual project -m init -l python3
echo "write me a simple snake game with pygame" | Perpetual implement -m task
```

You can also write the task in a text file and source it with the `-i` flag. See [`implement` operation reference for more info](docs/op_implement.md).

#### Using Special Comments

Alternatively, the assistant can generate code for tasks that are marked in your source code files using the special comment `###IMPLEMENT###` followed by instructions (also comments). It will automatically analyze the code of your project and write its own code in the context of your project. Depending on command-line flags, it may be allowed only to write code at the files where the `###IMPLEMENT###` comments present, or it can be also allowed to modify related code or even create new files.

This mode can be used both for smaller routine tasks, and for big complex tasks when you want to specify the exact places where code must be written. When you run `implement` operation in `comment-fast` mode, it is only allowed to modify files marked with `###IMPLEMENT###` comments, and it minimizes the use of the context window by skipping the planning stage, saving you money and time. The `comment` mode, on the other hand, uses the same planning stage as `task` mode, so — just like with tasks — it may also modify related files or create new ones, in addition to writing code in the files marked with `###IMPLEMENT###` comments.

##### Example

```go
func ParseCustomer(jsonMessage string) (Customer, error) {
	//###IMPLEMENT###
	// Parse jsonMessage into the Customer struct
	// Check all fields in the same way as in the code for adding a new client
	// If reporting an error, use helper methods from the "reporting" subproject
	// Write unit tests in a separate file
}
```

Then, run `Perpetual` with the `implement` operation:

```sh
Perpetual implement -m comment
```

#### Managed Step-by-Step Execution

Both `task` and `comment` modes support a managed step-by-step execution, which lets you review the plan before any code is written:

```sh
Perpetual implement -m task -p start -o plan.md
Perpetual implement -p finish
```

The `-p start` run performs only the preparation stages, saves the intermediate state to `.perpetual/.implement_state.json`, and outputs a report with the generated work plan and the list of files that will be modified, created, or deleted. The `-p finish` run resumes from this state and applies the actual code changes, which are then applied to the project through a new stash. Any pending state is silently discarded if `implement` is run without `-p`.

### Generating Project Report for Manual Use with LLM

The `report` operation allows you to generate a report from your project's source code in Markdown format. You can then upload this file into your LLM chat interface, knowledge base, or Vector DB for manual analysis, bug searching, etc. Currently, it only supports Markdown formatting for code that seems to be optimal for both popular commercial and open-source LLMs.

[See this documentation for more info](docs/op_report.md)

### Creating Project Documentation

The `doc` operation is designed to assist in creating and refining project documentation. Currently, it can only work with plain-text or markdown-formatted files. The operation can be particularly useful for maintaining up-to-date documentation that accurately reflects the current state of your project. This is a highly experimental feature, and it will provide good results only with large and sufficiently advanced models. It will also consume more tokens to generate or refine a document than writing code with the `implement` operation. It may work better or worse with some particular model, using reasoning models here can lead to the document being reformatted and rewritten too much each time.

[See this documentation for more info](docs/op_doc.md)

### Explaining Project Code

The `explain` operation allows you to ask questions about your project based on thorough source code analysis. The assistant here uses an LLM to analyze the relevant parts of your codebase to provide accurate and insightful answers to your queries.

[See this documentation for more info](docs/op_explain.md)

## Disclaimer

This project and its associated materials are provided "as is" and without warranty of any kind, either expressed or implied. The author(s) do not accept any liability for any issues, damages, or losses that may arise from the use of this project or its components. Users are responsible for their own use of the project and should exercise caution and due diligence when incorporating any of the provided code or functionality into their own projects.

The project is intended for educational and experimental purposes only. It should not be used in production environments or for any mission-critical applications without thorough testing and validation. The author(s) make no guarantees about the reliability, security, or suitability of this project for any particular use case.

Users are encouraged to review the project's documentation, logs, and source code carefully before relying on it. If you encounter any problems or have suggestions for improvement, please feel free to reach out to the project maintainers.

## Used Third-party Libraries

[LangChain Go](https://github.com/tmc/langchaingo) — bundled with the project as a modified copy, to add functionality and model support missing in the upstream package.

[GoDotEnv](https://github.com/joho/godotenv)

[MessagePack encoding for Golang](https://github.com/vmihailenco/msgpack)
