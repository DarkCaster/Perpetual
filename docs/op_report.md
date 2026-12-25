# Report Operation

The `report` operation generates a report of the project's source code that can be manually copied and pasted into an LLM user interface for further analysis or added to its internal knowledge base. The operation provides two types of reports: a detailed code report and a brief summary report.

The `report` operation relies on both the `op_report` and `project` configurations. For the brief report type, the `annotate` operation is executed first to update changed file annotations before the report is generated.

## Usage

To run the `report` operation, use the following command:

```sh
Perpetual report [flags]
```

The `report` operation supports several command-line flags to customize its behavior:

- `-h`: Display the help message, showing all available flags and their descriptions.

- `-m <mode>`: Select the report mode. This flag is required. Mode values are case-insensitive. Valid values are:
  - `code`: Generates a detailed report containing the full source code of the selected project files.
  - `brief`: Generates a concise report from source code annotations, providing a summary of each selected file when an annotation is available.

- `-o <file>`: Specify the file path to write the report to. If set to `-`, not provided, or empty, the report will be written to stdout.

- `-df <file|disabled>`: Optional path to a project description file to forward into the `annotate` operation when generating a brief report. Use `disabled` to explicitly disable loading the project description during annotation.

- `-u`: Exclude unit test source files from the report using the project's test-file blacklist. By default, unit test source files are included.

- `-x <file>`: Specify a path to a user-supplied regex filter file for excluding certain files from the report. The filter is added to the project-wide blacklist for this operation before the file list is collected. See more information about using the filter [here](user_filter.md).

- `-c <mode>`: Set the context saving mode used when the brief report mode runs annotation generation. Valid values are:
  - `auto` (default)
  - `off`
  - `medium`
  - `high`

- `-nr`: Disable LLM request size limits for the current process. In brief mode, this also applies to the internal annotation step.

- `-v`: Enable debug logging. This flag increases the verbosity of the operation's output, providing more detailed information about the report generation process.

- `-vv`: Enable both debug and trace logging. This flag provides the highest level of verbosity, useful for troubleshooting or understanding the internal workings of the report generation process.

### Examples

1. **Generate a detailed code report and display it in the console:**

   ```sh
   Perpetual report -m code
   ```

2. **Generate a brief report and save it to a file:**

   ```sh
   Perpetual report -m brief -o project_summary.txt
   ```

3. **Generate a detailed code report with debug logging:**

   ```sh
   Perpetual report -m code -v
   ```

4. **Generate a report excluding unit test files:**

   ```sh
   Perpetual report -m code -u
   ```

5. **Generate a report using a custom filter file:**

   ```sh
   Perpetual report -m code -x custom_filter.json
   ```

6. **Generate a brief report while forwarding a custom project description to annotation generation:**

   ```sh
   Perpetual report -m brief -df ./docs/project_description.md
   ```

When executed, the `report` operation finds the project root, loads environment files, validates the project and report configurations, collects project files, and generates the requested report type. The report includes files that match the project's whitelist and are not excluded by the project blacklist, the unit-test blacklist when `-u` is used, or the user-supplied blacklist. Collected filenames are relative to the project root.

For the `code` report mode, the operation reads the selected source files and formats them into a single report using the report configuration's code prompt and filename tags. The output renderer also uses the project's Markdown code block mappings when formatting file contents.

For the `brief` report mode, the operation first rotates the raw LLM log file and runs the `annotate` operation as an internal step. It then loads the stored annotations from the project's annotations file and formats them into a summary report using the report configuration's brief prompt and filename tags. A file without a stored annotation is listed by filename without annotation text. The `-c`, `-df`, `-x`, and `-nr` flags are forwarded to the internal annotation step where applicable (`-c` is forwarded only when it differs from `auto`). The `-u` flag controls which files are included in the final report; annotation generation itself follows the `annotate` operation's own file-selection behavior. The project description is used during annotation when available, but is not itself added to the report.

In both modes, the composed message is rendered to plain text before being written to the output file or to stdout.

The `code` report mode includes the contents of all selected project files, including files that might contain sensitive information. The `report` operation itself does not apply the `no-upload` comment filter, so use the project blacklist or a user filter file if particular files must not be included in generated reports.

For the `brief` report mode, the `annotate` operation may also process files marked as no-upload. It is possible to configure annotation to use a local LLM for privacy if needed.

The generated report can be used for various purposes, such as:

1. Providing an overview of the project structure and contents.
2. Facilitating code reviews by presenting the codebase in a single document.
3. Enabling analysis of the project using an LLM by uploading the report into an LLM user interface.
4. Creating documentation or summaries of the project's current state.
