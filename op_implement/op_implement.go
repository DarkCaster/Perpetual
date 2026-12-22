package op_implement

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/op_annotate"
	"github.com/DarkCaster/Perpetual/op_embed"
	"github.com/DarkCaster/Perpetual/op_stash"
	"github.com/DarkCaster/Perpetual/shared"
	"github.com/DarkCaster/Perpetual/usage"
	"github.com/DarkCaster/Perpetual/utils"
)

const OpName = "implement"
const OpDesc = "Implement code accodring instructions from task or from ###IMPLEMENT### comments"

func implementFlags() *flag.FlagSet {
	flags := flag.NewFlagSet(OpName, flag.ExitOnError)
	return flags
}

func Run(args []string, logger logging.ILogger) {
	var forceUpload, help, noAnnotate, noIncrMode, verbose, trace, excludeTests, noRequestSizeLimit, newFirst bool
	var mode, descFile, inputFile, userFilterFile, contextSaving, stepMode, outputFile string
	var searchLimit, selectionPasses int

	// Parse flags for the "implement" operation
	flags := implementFlags()
	flags.BoolVar(&help, "h", false, "Show usage")
	flags.StringVar(&mode, "m", "", "Select operation mode: task, comment, comment-fast.\n"+
		"task:         Implement code based on a task read from a text file or stdin (see '-i' flag). Uses planning, can affect any project files.\n"+
		"comment:      Generate code marked with ###IMPLEMENT### comments in the source code. Uses planning, can affect any project files.\n"+
		"comment-fast: Generate code marked with ###IMPLEMENT### comments, works only inside that files and skips planning (stage 2 and 3)")
	flags.StringVar(&stepMode, "p", "", "Managed step-by-step execution (not available in 'comment-fast' mode). Valid values: start|finish.\n"+
		"start:  Perform preparation stages 1-3, display task planning and scheduled file changes, and save intermediate state for later completion.\n"+
		"finish: Complete a previously started step-by-step implementation by performing stage 4 (actual code changes).\n"+
		"If not provided, any pending state is silently removed and a normal full-scale implementation is performed.")
	flags.StringVar(&outputFile, "o", "", "File path for saving report with task planning and scheduled changes (used with '-p start'). Write to stdout if set to '-', not provided or empty")
	flags.StringVar(&contextSaving, "c", "auto", "Context saving mode, reduce LLM context use for large projects (valid values: auto|off|medium|high)")
	flags.StringVar(&descFile, "df", "", "Optional path to project description file for adding into LLM context (valid values: file-path|disabled)")
	flags.StringVar(&inputFile, "i", "", "Path to a text file (plain text or Markdown) with task to implement for task mode ('-m task'). If empty or '-' then read task from stdin")
	flags.BoolVar(&noAnnotate, "n", false, "No annotate mode: skip re-annotating of changed files and use current annotations if any")
	flags.BoolVar(&noIncrMode, "ni", false, "No incremental mode: disable using incremental 'search-and-replace' mode when generating file changes")
	flags.BoolVar(&newFirst, "nf", false, "Process files intended for creation before other edits, by default (if flag omitted) files will be processed in the order suggested by LLM")
	flags.BoolVar(&forceUpload, "f", false, "Disable 'no-upload' file-filter and upload such files for review and processing if reqested")
	flags.IntVar(&searchLimit, "s", 5, "Limit number of files related to the task returned by local search (0 = disable local search, only use LLM-requested files)")
	flags.IntVar(&selectionPasses, "sp", 1, "Set number of passes for related files selection at stage 1")
	flags.BoolVar(&excludeTests, "u", false, "Exclude unit-tests source files from processing (unit-tests are included by default)")
	flags.StringVar(&userFilterFile, "x", "", "Path to user-supplied regex filter-file for filtering out certain files from processing")
	flags.BoolVar(&verbose, "v", false, "Enable debug logging")
	flags.BoolVar(&trace, "vv", false, "Enable debug and trace logging")
	llm.RegisterMaxRequestSizeFlag(flags, &noRequestSizeLimit)
	flags.Parse(args)

	if noRequestSizeLimit {
		llm.SetMaxRequestSizeLimitDisabled(true)
		logger.Warnln("LLM request size limits are temporarily disabled by the 'nr' flag")
	}

	if verbose {
		logger.EnableLevel(logging.DebugLevel)
	}
	if trace {
		logger.EnableLevel(logging.DebugLevel)
		logger.EnableLevel(logging.TraceLevel)
	}

	logger.Debugln("Starting 'implement' operation")
	logger.Traceln("Args:", args)

	if help {
		usage.PrintOperationUsage("", flags)
	}

	switch stepMode {
	case "":
	case "start":
	case "finish":
		break
	default:
		usage.PrintOperationUsage("You must provide valid managed execution step-mode value (valid values: start|finish)", flags)
	}

	contextSaving = shared.ValidateContextSavingValue(contextSaving, logger)

	if searchLimit < 0 {
		logger.Panicln("Search limit (-s flag) value is invalid", searchLimit)
	}
	if selectionPasses < 1 {
		logger.Panicln("Selection passes count (-sp flag) value is invalid", selectionPasses)
	}

	// validate selected mode and set planning mode
	planningMode := false
	switch mode {
	case "task":
		logger.Infoln("Running in task-implement mode")
		planningMode = true
	case "comment":
		if inputFile != "" {
			usage.PrintOperationUsage("The '-i' flag can be only used in task mode ('-m task')", flags)
		}
		logger.Infoln("Running in direct-implement mode with extra planning")
		planningMode = true
	case "comment-fast":
		if inputFile != "" {
			usage.PrintOperationUsage("The '-i' flag can be only used in task mode ('-m task')", flags)
		}
		logger.Infoln("Running in direct-implement mode without planning")
		planningMode = false
	case "":
		usage.PrintOperationUsage("You must provide a valid operation mode with the '-m' flag (valid values: task|comment|comment-fast)", flags)
	default:
		logger.Errorln("Invalid operation mode:", mode)
		usage.PrintOperationUsage("You must provide a valid operation mode with the '-m' flag (valid values: task|comment|comment-fast)", flags)
	}

	// Initialize: detect work directories, load .env file with LLM settings, load file filtering regexps
	projectRootDir, perpetualDir, err := utils.FindProjectRoot(logger, false)
	if err != nil {
		logger.Panicln("Error finding project root directory:", err)
	}

	projectDesc := ""
	wrn := ""
	if descFile == "" {
		projectDesc, wrn, err = utils.LoadTextFile(filepath.Join(perpetualDir, config.ProjectDescriptionFile))
		if err != nil {
			if os.IsNotExist(err) {
				logger.Infoln("Not loading missing project description file (description.md)")
			} else {
				logger.Panicln("Failed to load project description file:", err)
			}
		}
		if wrn != "" {
			logger.Warnf("%s: %s", config.ProjectDescriptionFile, wrn)
		}
	} else if strings.ToLower(descFile) != "disabled" {
		projectDesc, wrn, err = utils.LoadTextFile(descFile)
		if err != nil {
			logger.Panicln("Failed to load project description file:", err)
		}
		if wrn != "" {
			logger.Warnf("%s: %s", descFile, wrn)
		}
	} else {
		logger.Infoln("Loading of project description file (description.md) is disabled")
	}

	globalConfigDir, err := utils.FindConfigDir()
	if err != nil {
		logger.Panicln("Error finding perpetual config directory:", err)
	}

	logger.Infoln("Project root directory:", projectRootDir)
	logger.Debugln("Perpetual directory:", perpetualDir)

	utils.LoadEnvFiles(logger, perpetualDir, globalConfigDir)

	implementConfig := config.LoadOpImplementConfig(perpetualDir, logger)
	projectConfig := config.LoadProjectConfig(perpetualDir, logger)

	projectFilesBlacklist := projectConfig.RegexpArray(config.K_ProjectFilesBlacklist)

	if userFilterFile != "" {
		projectFilesBlacklist, err = utils.AppendUserFilterFromFile(userFilterFile, projectFilesBlacklist)
		if err != nil {
			logger.Panicln("Error appending user blacklist-filter:", err)
		}
	}

	if excludeTests {
		projectFilesBlacklist = append(projectFilesBlacklist, projectConfig.RegexpArray(config.K_ProjectTestFilesBlacklist)...)
	}

	// Get project files, which names selected with whitelist regexps and filtered with blacklist regexps
	logger.Infoln("Fetching project files")
	fileNames, allFileNames, err := utils.GetProjectFileList(
		projectRootDir,
		perpetualDir,
		projectConfig.RegexpArray(config.K_ProjectFilesWhitelist),
		projectFilesBlacklist)

	if err != nil {
		logger.Panicln("Error getting project file-list:", err)
	}

	// Check fileNames array for case collisions
	if !utils.CheckFilenameCaseCollisions(fileNames) {
		logger.Panicln("Filename case collisions detected in project files")
	}
	// File names and dir-names must not contain path separators characters
	if !utils.CheckForPathSeparatorsInFilenames(fileNames) {
		logger.Panicln("Invalid characters detected in project filenames or directories: / and \\ characters are not allowed!")
	}

	if stepMode != "finish" {
		if rmErr := removeState(perpetualDir); rmErr != nil {
			logger.Panicln("Failed to remove stale state file:", rmErr)
		}
	}

	var state = state{}
	if stepMode == "" || stepMode == "start" {
		// Read input from file or stdin
		var task string
		if mode == "task" {
			if inputFile == "" || inputFile == "-" {
				logger.Infoln("Reading task from stdin")
				data, wrn, err := utils.LoadTextStdin()
				if err != nil {
					logger.Panicln("Error reading from stdin:", err)
				}
				if wrn != "" {
					logger.Warnf("stdin: %s", wrn)
				}
				task = string(data)
			} else {
				logger.Infoln("Reading task from file")
				data, wrn, err := utils.LoadTextFile(inputFile)
				if err != nil {
					logger.Panicln("Error reading task from input file:", err)
				}
				if wrn != "" {
					logger.Warnf("%s: %s", inputFile, wrn)
				}
				task = data
			}
			// Trim excess line breaks at both sides of task, and stop on empty input
			task = strings.Trim(task, "\n")
			if len(task) < 1 {
				logger.Panicln("Task is empty, cannot continue")
			}
		}

		var targetFiles []string
		if task != "" {
			logger.Debugln("Skipping search of source files with implement comment")
		} else {
			// Find files for operation. Select files that contains implement-mark
			logger.Debugln("Searching project files for implement comment")
			for _, filePath := range fileNames {
				logger.Traceln(filePath)
				found, _, err := utils.FindInFile(
					filepath.Join(projectRootDir, filePath),
					implementConfig.RegexpArray(config.K_ImplementCommentsRx))
				if err != nil {
					logger.Panicf("Failed to search 'implement' comment in file %s: %v", filePath, err)
				}
				if found {
					targetFiles = append(targetFiles, filePath)
				}
			}
			// Log files to process
			if len(targetFiles) < 1 {
				logger.Panicln("No files found for processing")
			}
			logger.Infoln("Files for processing:")
			for _, targetFile := range targetFiles {
				logger.Infoln(targetFile)
			}
		}

		logger.Debugln("Rotating log file")
		if err := llm.RotateLLMRawLogFile(perpetualDir); err != nil {
			logger.Panicln("Failed to rotate log file:", err)
		}

		// Check if target files includes all project files, and run annotate if needed
		skipStage1 := false
		if len(targetFiles) == len(fileNames) {
			logger.Warnln("All project files selected for processing, no need to run annotate and stage1")
			skipStage1 = true
		} else if !noAnnotate {
			logger.Debugln("Running 'annotate' operation to update file annotations")
			op_annotate_params, op_embed_params := shared.GetAnnotateAndEmbedCmdLineFlags(userFilterFile, contextSaving, descFile, noRequestSizeLimit)
			op_annotate.Run(op_annotate_params, true, logger)
			op_embed.Run(op_embed_params, true, logger)
		} else {
			logger.Warnln("File-annotations update disabled, this may worsen the final result")
		}

		var filesToReview []string
		if !skipStage1 {
			// Load annotations needed for stage1
			annotations, err := utils.GetAnnotations(filepath.Join(perpetualDir, utils.AnnotationsFileName), fileNames)
			if err != nil {
				logger.Panicln("Error reading annotations:", err)
			}
			// Find out do we have annotations for files not in targetFiles
			nonTargetFilesAnnotationsCount := 0
			for filename := range annotations {
				found := slices.Contains(targetFiles, filename)
				if !found {
					nonTargetFilesAnnotationsCount++
				}
			}
			var prompt string
			if task != "" {
				prompt = implementConfig.String(config.K_ImplementTaskStage1AnalysisPrompt)
			} else if len(targetFiles) > 0 {
				prompt = implementConfig.String(config.K_ImplementStage1AnalysisPrompt)
			} else {
				logger.Panicln("No task or files with implement-comments provided for processing, cannot continue!")
			}

			if nonTargetFilesAnnotationsCount > 0 {
				// Perform context saving measures - use local search to pre-select only some percentage of the most relevant project files
				filesPercent, randomizePercent := shared.GetLocalSearchLimitsForContextSaving(contextSaving, len(fileNames), projectConfig)
				preselectedFileNames, sameFilesForAllPasses := shared.Stage1Preselect(
					perpetualDir,
					projectRootDir,
					filesPercent,
					randomizePercent,
					fileNames,
					task,
					targetFiles,
					annotations,
					selectionPasses,
					logger)
				// Prepare for multi-pass stage 1
				selectionPasses = len(preselectedFileNames)
				stage1Logger := logger.Clone()
				if selectionPasses > 1 {
					stage1Logger.DisableLevel(logging.InfoLevel)
				}
				fileLists := make([][]string, selectionPasses)
				for pass := range selectionPasses {
					// Run stage 1
					fileLists[pass] = shared.Stage1(
						OpName,
						projectRootDir,
						perpetualDir,
						projectConfig,
						implementConfig,
						projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
						preselectedFileNames[pass],
						fileNames,
						projectDesc,
						annotations,
						[]string{}, []string{}, []string{},
						prompt,
						task,
						targetFiles,
						pass+1,
						selectionPasses,
						sameFilesForAllPasses,
						stage1Logger)
					// Prepare for local similarity search
					searchQueries, searchTags := op_embed.GetQueriesForSimilaritySearch(task, targetFiles, annotations)
					// Compose list of already requested files
					requestedFiles := append(utils.NewSlice(fileLists[pass]...), targetFiles...)
					// Select search mode
					searchMode := shared.GetLocalSearchModeFromContextSavingValue(contextSaving, len(requestedFiles), searchLimit)
					// Local similarity search stage
					similarFiles := op_embed.SimilaritySearchStage(
						searchMode,
						min(searchLimit, len(fileLists[pass])),
						perpetualDir,
						searchQueries,
						searchTags,
						fileNames,
						requestedFiles,
						stage1Logger)
					fileLists[pass] = append(fileLists[pass], similarFiles...)
				}
				// Merge fileLists together
				if selectionPasses > 1 {
					stage1Logger.EnableLevel(logging.InfoLevel)
				} else {
					stage1Logger.DisableLevel(logging.InfoLevel)
				}
				filesToReview = shared.MergeFileLists(fileLists, stage1Logger)
			} else {
				logger.Warnln("All source code files already selected for review, no need to run stage1")
			}
		}

		// Filter filesToReview files for presence of "no-upload" mark
		if !forceUpload {
			filesToReview = utils.FilterNoUploadProjectFiles(
				projectRootDir,
				filesToReview,
				projectConfig.RegexpArray(config.K_ProjectNoUploadCommentsRx),
				false,
				logger)
		}

		stage2TargetFilesPrompts := []string{}
		stage2TargetFilesNames := []any{}
		stage2TargetFilesResponses := []string{}

		var stage2MainPrompt string
		var stage2MainPromptFinal string
		var stage2MainPromptBody any

		if planningMode {
			// planning mode - generate workplan with reasonings and upcoming changes, LLM can modify other files and create new
			logger.Infoln("Running stage2: using planning, generating work plan")
			// this will produce messages with related file-list
			stage2TargetFilesPrompts = []string{}
			stage2TargetFilesNames = []any{}
			stage2TargetFilesResponses = []string{}
			// fill-up main prompts to generate workplan
			if task == "" {
				stage2MainPrompt = implementConfig.String(config.K_ImplementStage2ReasoningsPrompt)
				stage2MainPromptFinal = implementConfig.String(config.K_ImplementStage2ReasoningsPromptFinal)
				stage2MainPromptBody = targetFiles
			} else {
				stage2MainPrompt = implementConfig.String(config.K_ImplementTaskStage2ReasoningsPrompt)
				stage2MainPromptFinal = implementConfig.String(config.K_ImplementTaskStage2ReasoningsPromptFinal)
				stage2MainPromptBody = task
			}
		} else {
			// planning disabled, LLM will only modify targetFiles (files that contain IMPLEMENT comments)
			logger.Infoln("Running stage2: planning disabled, not generating work plan")
			// this will produce messages with target file-list + related file-list + instructions for further processing on next stages
			stage2TargetFilesPrompts = []string{implementConfig.String(config.K_ImplementStage2NoPlanningPrompt)}
			stage2TargetFilesNames = []any{targetFiles}
			stage2TargetFilesResponses = []string{implementConfig.String(config.K_ImplementStage2NoPlanningResponse)}
			// make main prompt empty to skip workplan generation
			stage2MainPrompt = ""
			stage2MainPromptFinal = ""
			stage2MainPromptBody = ""
		}

		// Run stage 2 - create file review, create reasonings
		workplan, messages := shared.Stage2(OpName,
			projectRootDir,
			perpetualDir,
			projectConfig,
			implementConfig,
			projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
			[]string{},
			filesToReview,
			projectDesc,
			map[string]string{},
			false,
			stage2TargetFilesPrompts,
			stage2TargetFilesNames,
			stage2TargetFilesResponses,
			stage2MainPrompt,
			stage2MainPromptFinal,
			stage2MainPromptBody,
			false,
			true,
			logger,
		)

		// Run stage 3 - get list of files to modify or delete
		messages, otherFilesToModify, targetFilesToModify, filesToDelete := Stage3(
			projectRootDir,
			perpetualDir,
			projectConfig,
			implementConfig,
			projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
			planningMode,
			newFirst,
			allFileNames,
			projectConfig.RegexpArray(config.K_ProjectFilesWhitelist),
			projectFilesBlacklist,
			projectConfig.RegexpArray(config.K_ProjectNoUploadCommentsRx),
			forceUpload,
			filesToReview,
			targetFiles,
			messages,
			task,
			logger)

		state.OtherFilesToModify = otherFilesToModify
		state.TargetFilesToModify = targetFilesToModify
		state.FilesToDelete = filesToDelete
		state.Messages = messages

		//termination point, need to save state:
		if stepMode == "start" {
			logger.Debugln("Saving state file")
			if err := saveState(perpetualDir, state); err != nil {
				if rmErr := removeState(perpetualDir); rmErr != nil {
					logger.Errorln("Failed to remove invalid state file:", rmErr)
				}
				logger.Panicln("Failed to save implement state file:", err)
			}
			logger.Infoln("Processing will stop here, to complete scheduled changes run implement again with '-p finish'")

			// Build a Markdown report with the generated reasoning and file changes.
			var report strings.Builder
			report.WriteString("# Work Plan for the Task\n\n")
			if strings.TrimSpace(workplan) == "" {
				report.WriteString("No work plan reasonings were generated.\n")
			} else {
				report.WriteString(strings.TrimSpace(workplan))
				report.WriteByte('\n')
			}

			report.WriteString("\n# Scheduled File Changes\n\n")
			report.WriteString("## Files to Modify or Create\n\n")

			for _, file := range otherFilesToModify {
				report.WriteString("- `")
				report.WriteString(file)
				report.WriteString("`\n")
			}
			for _, file := range targetFilesToModify {
				report.WriteString("- `")
				report.WriteString(file)
				report.WriteString("`\n")
			}
			if len(otherFilesToModify) == 0 && len(targetFilesToModify) == 0 {
				report.WriteString("None.\n")
			}

			report.WriteString("\n## Files to Delete\n\n")
			for _, file := range filesToDelete {
				report.WriteString("- `")
				report.WriteString(file)
				report.WriteString("`\n")
			}
			if len(filesToDelete) == 0 {
				report.WriteString("None.\n")
			}

			if outputFile == "" || outputFile == "-" {
				if err := utils.WriteTextStdout(report.String()); err != nil {
					logger.Panicln("Failed to write implement report to stdout:", err)
				}
			} else {
				logger.Infoln("Writing implement report:", outputFile)
				wrn, err := utils.SaveTextFile(outputFile, report.String())
				if err != nil {
					logger.Panicln("Failed to write implement report:", err)
				}
				if wrn != "" {
					logger.Warnf("%s: %s", outputFile, wrn)
				}
			}
			return
		}
	} else {
		logger.Infoln("Resuming processing from saved state")
		state, err = loadState(perpetualDir, projectRootDir)
		if err != nil {
			if rmErr := removeState(perpetualDir); rmErr != nil {
				logger.Errorln("Failed to remove invalid state file:", rmErr)
			}
			logger.Panicln("Failed to load implement state file:", err)
		}
	}

	// run either from json state file, or directly after stage 3
	runFinalStages(projectRootDir,
		perpetualDir,
		projectConfig,
		implementConfig,
		state.OtherFilesToModify,
		state.TargetFilesToModify,
		state.FilesToDelete,
		state.Messages,
		noIncrMode,
		fileNames,
		logger)
}

// run stage 4 from here and finalize, may be run after continue
func runFinalStages(
	projectRootDir string,
	perpetualDir string,
	projectConfig config.Config,
	implementConfig config.Config,
	otherFilesToModify []string,
	targetFilesToModify []string,
	filesToDelete []string,
	messages []llm.Message,
	noIncrMode bool,
	fileNames []string,
	logger logging.ILogger) {

	// Run stage 4 - implement code in selected files
	results := Stage4(
		projectRootDir,
		perpetualDir,
		projectConfig,
		implementConfig,
		projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
		messages,
		otherFilesToModify,
		targetFilesToModify,
		noIncrMode,
		logger)

	// Extra failsafe: filter-out files from results that not among initial files to modify
	var filteredResults = make(map[string]string)
	finalFilesToModify := append(utils.NewSlice(targetFilesToModify...), otherFilesToModify...)
	for file, content := range results {
		skip := !slices.Contains(finalFilesToModify, file)
		if skip {
			logger.Warnln("Skipping file from results that not among files to modify:", file)
			continue
		}
		filteredResults[file] = content
	}

	// Create and apply stash from generated results
	newStashFileName := op_stash.CreateStash(filteredResults, fileNames, filesToDelete, logger)
	op_stash.Run([]string{"-m", "apply", "-s", newStashFileName}, true, logger)
}
