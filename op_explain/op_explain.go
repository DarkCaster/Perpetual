package op_explain

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/op_annotate"
	"github.com/DarkCaster/Perpetual/op_embed"
	"github.com/DarkCaster/Perpetual/shared"
	"github.com/DarkCaster/Perpetual/usage"
	"github.com/DarkCaster/Perpetual/utils"
)

const OpName = "explain"
const OpDesc = "Getting answers to questions and clarifications on the project (based on source code analysis)"

func docFlags() *flag.FlagSet {
	flags := flag.NewFlagSet(OpName, flag.ExitOnError)
	return flags
}

func Run(args []string, logger logging.ILogger) {
	var help, addAnnotations, verbose, trace, noAnnotate, forceUpload, excludeTests, noRequestSizeLimit bool
	var descFile, outputFile, inputFile, extraFile, userFilterFile, contextSaving, mode string
	var searchLimit, selectionPasses int

	flags := docFlags()
	flags.BoolVar(&help, "h", false, "Show usage")
	flags.StringVar(&contextSaving, "c", "auto", "Context saving mode, reduce LLM context use for large projects (valid values: auto|off|medium|high)")
	flags.BoolVar(&addAnnotations, "a", false, "Add project annotation in addition to files requested by LLM to improve the quality of the answer")
	flags.StringVar(&mode, "m", "", "Select operation mode to perform (valid values: normal|list|full)\n"+
		"normal: generate the final answer to the question.\n"+
		"list:   only list files that LLM thinks are related to the question, do not generate the final answer. One filename per line, no formatting.\n"+
		"full:   include the question text and the list of relevant files in the generated answer.")
	flags.BoolVar(&noAnnotate, "n", false, "No annotate mode: skip re-annotating of changed files and use current annotations if any")
	flags.StringVar(&descFile, "df", "", "Optional path to project description file for adding into LLM context (valid values: file-path|disabled)")
	flags.StringVar(&outputFile, "o", "", "Output file to write result to. If empty or '-', write to stdout. Output type depends on the selected mode")
	flags.StringVar(&inputFile, "i", "", "Input file to read question from (plain text or Markdown). If empty or '-', read from stdin")
	flags.StringVar(&extraFile, "e", "", "Read instructions from a text or markdown file that will be used in step 1 to select relevant files. Use if the original question is not good enough for LLM to select relevant files.")
	flags.BoolVar(&forceUpload, "f", false, "Disable 'no-upload' file-filter and upload such files for review if reqested")
	flags.BoolVar(&excludeTests, "u", false, "Exclude unit-tests source files from processing (unit-tests are included by default)")
	flags.StringVar(&userFilterFile, "x", "", "Path to user-supplied regex filter-file for filtering out certain files from processing")
	flags.IntVar(&searchLimit, "s", 5, "Limit number of files related to question returned by local search (0 = disable local search, only use LLM-requested files)")
	flags.IntVar(&selectionPasses, "sp", 1, "Set number of passes for related files selection at stage 1")
	flags.BoolVar(&verbose, "v", false, "Enable debug logging")
	flags.BoolVar(&trace, "vv", false, "Enable debug and trace logging")
	llm.RegisterMaxRequestSizeFlag(flags, &noRequestSizeLimit)
	flags.Parse(args)

	if noRequestSizeLimit {
		llm.SetMaxRequestSizeLimitDisabled(true)
		logger.Warnln("LLM request size limits are temporarily disabled by the 'nr' flag")
	}

	readFromStdin := inputFile == "" || inputFile == "-"
	writeToStdout := outputFile == "" || outputFile == "-"

	if verbose {
		logger.EnableLevel(logging.DebugLevel)
	}
	if trace {
		logger.EnableLevel(logging.DebugLevel)
		logger.EnableLevel(logging.TraceLevel)
	}

	logger.Debugln("Starting 'explain' operation")
	logger.Traceln("Args:", args)

	if help {
		usage.PrintOperationUsage("", flags)
	}

	mode = strings.ToUpper(mode)
	if mode == "" {
		usage.PrintOperationUsage("You must provide a valid operation mode with the '-m' flag (valid values: normal|list|full)", flags)
	}

	if mode != "NORMAL" && mode != "LIST" && mode != "FULL" {
		logger.Errorln("Invalid mode:", mode)
		usage.PrintOperationUsage("You must provide a valid operation mode with the '-m' flag (valid values: normal|list|full)", flags)
	}

	listFilesOnly := mode == "LIST"
	addQuestion := mode == "FULL"

	contextSaving = shared.ValidateContextSavingValue(contextSaving, logger)

	if searchLimit < 0 {
		logger.Panicln("Search limit (-s flag) value is invalid", searchLimit)
	}
	if selectionPasses < 1 {
		logger.Panicln("Selection passes count (-sp flag) value is invalid", selectionPasses)
	}

	// Find project root and perpetual directories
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

	explainConfig := config.LoadOpExplainConfig(perpetualDir, logger)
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
	fileNames, _, err := utils.GetProjectFileList(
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

	// Read input from file or stdin
	var question string
	if readFromStdin {
		logger.Infoln("Reading question from stdin")
		data, wrn, err := utils.LoadTextStdin()
		if err != nil {
			logger.Panicln("Error reading from stdin:", err)
		}
		if wrn != "" {
			logger.Warnf("stdin: %s", wrn)
		}
		question = string(data)
	} else {
		data, wrn, err := utils.LoadTextFile(inputFile)
		if err != nil {
			logger.Panicln("Error reading input file:", err)
		}
		if wrn != "" {
			logger.Warnf("%s: %s", inputFile, wrn)
		}
		question = data
	}

	// Trim excess line breaks at both sides of question, and stop on empty input
	question = strings.Trim(question, "\n")
	if question == "" {
		logger.Panicln("Question is empty, cannot continue")
	}

	// Read extra file with stage 1 instructions
	var stage1query string
	if extraFile != "" {
		data, wrn, err := utils.LoadTextFile(extraFile)
		if err != nil {
			logger.Panicln("Error reading extra instructions file:", err)
		}
		if wrn != "" {
			logger.Warnf("%s: %s", extraFile, wrn)
		}
		stage1query = strings.Trim(data, "\n")
		logger.Infoln("Using stage 1 instructions from file:", extraFile)
	} else {
		stage1query = question
		logger.Debugln("Using question as stage 1 instructions")
	}

	if stage1query == "" {
		logger.Panicln("Extra stage 1 instructions query is empty, cannot continue")
	}

	logger.Debugln("Rotating log file")
	if err := llm.RotateLLMRawLogFile(perpetualDir); err != nil {
		logger.Panicln("Failed to rotate log file:", err)
	}

	if !noAnnotate {
		logger.Debugln("Running 'annotate' operation to update file annotations")
		op_annotate_params, op_embed_params := shared.GetAnnotateAndEmbedCmdLineFlags(userFilterFile, contextSaving, descFile, noRequestSizeLimit)
		op_annotate.Run(op_annotate_params, true, logger)
		op_embed.Run(op_embed_params, true, logger)
	}

	// Load annotations
	annotations, err := utils.GetAnnotations(filepath.Join(perpetualDir, utils.AnnotationsFileName), fileNames)
	if err != nil {
		logger.Panicln("Error loading annotations:", err)
	}

	// Perform context saving measures - use local search to pre-select only some percentage of the most relevant project files
	filesPercent, randomizePercent := shared.GetLocalSearchLimitsForContextSaving(contextSaving, len(fileNames), projectConfig)
	preselectedFileNames, sameFilesForAllPasses := shared.Stage1Preselect(
		perpetualDir,
		projectRootDir,
		filesPercent,
		randomizePercent,
		fileNames,
		stage1query,
		[]string{},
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
			explainConfig,
			projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
			preselectedFileNames[pass],
			fileNames,
			projectDesc,
			annotations,
			[]string{}, []string{}, []string{},
			explainConfig.String(config.K_ExplainStage1QuestionPrompt),
			stage1query,
			[]string{},
			pass+1,
			selectionPasses,
			sameFilesForAllPasses,
			stage1Logger)
		// Prepare for local similarity search
		searchMode := shared.GetLocalSearchModeFromContextSavingValue(contextSaving, len(fileLists[pass]), searchLimit)
		// Local similarity search stage
		searchQueries, searchTags := op_embed.GetQueriesForSimilaritySearch(stage1query, []string{}, annotations)
		similarFiles := op_embed.SimilaritySearchStage(
			searchMode,
			min(searchLimit, len(fileLists[pass])),
			perpetualDir,
			searchQueries,
			searchTags,
			fileNames,
			fileLists[pass],
			stage1Logger)
		fileLists[pass] = append(fileLists[pass], similarFiles...)
	}
	// Merge fileLists together
	if selectionPasses > 1 {
		stage1Logger.EnableLevel(logging.InfoLevel)
	} else {
		stage1Logger.DisableLevel(logging.InfoLevel)
	}
	requestedFiles := shared.MergeFileLists(fileLists, stage1Logger)

	if listFilesOnly {
		// for this mode, just list files one file per line for easier parsing with 3-rd party tool
		if !writeToStdout {
			wrn, err := utils.SaveTextFile(outputFile, strings.Join(requestedFiles, "\n"))
			if err != nil {
				logger.Panicln("Error writing to output file:", err)
			}
			if wrn != "" {
				logger.Warnf("%s: %s", outputFile, wrn)
			}
		} else {
			for _, filename := range requestedFiles {
				fmt.Println(filename)
			}
		}
		return
	}

	var filteredRequestedFiles []string
	if forceUpload {
		filteredRequestedFiles = requestedFiles
	} else {
		for _, file := range requestedFiles {
			if found, _, err := utils.FindInRelativeFile(
				projectRootDir,
				file,
				projectConfig.RegexpArray(config.K_ProjectNoUploadCommentsRx)); err == nil && !found {
				filteredRequestedFiles = append(filteredRequestedFiles, file)
			} else if found {
				logger.Warnln("Skipping file marked with 'no-upload' comment:", file)
			} else {
				logger.Errorln("Error searching for 'no-upload' comment in file:", file, err)
			}
		}
	}

	// Run stage2 to generate answer to requested question
	answer, _ := shared.Stage2(
		OpName,
		projectRootDir,
		perpetualDir,
		projectConfig,
		explainConfig,
		projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
		fileNames,
		filteredRequestedFiles,
		projectDesc,
		annotations,
		addAnnotations,
		[]string{},
		[]any{},
		[]string{},
		explainConfig.String(config.K_ExplainStage2QuestionPrompt),
		"",
		question,
		true,
		false,
		logger)

	// Here we proposing that LLM returned markdown-formatted content, so format file-list and the rest of the answer accordingly
	var outputMessage llm.Message
	outputMessage = llm.NewMessage(llm.UserRequest)

	if addQuestion {
		// Add question
		outputMessage = llm.AddPlainTextFragment(outputMessage, explainConfig.String(config.K_ExplainOutQuestionHeader))
		outputMessage = llm.AddPlainTextFragment(outputMessage, question)
		// Add header for file list
		if len(requestedFiles) > 0 {
			outputMessage = llm.AddPlainTextFragment(outputMessage, explainConfig.String(config.K_ExplainOutFilesHeader))
		}
		// Add files with status indicators
		for _, file := range requestedFiles {
			var isFiltered bool = true
			if slices.Contains(filteredRequestedFiles, file) {
				isFiltered = false
			}
			if isFiltered {
				outputMessage = llm.AddTaggedFragment(outputMessage, file, explainConfig.Tags(config.K_ExplainOutFilteredFilenameTags))
			} else {
				outputMessage = llm.AddTaggedFragment(outputMessage, file, explainConfig.Tags(config.K_ExplainOutFilenameTags))
			}
		}
		// Add header and answer text
		outputMessage = llm.AddPlainTextFragment(outputMessage, explainConfig.String(config.K_ExplainOutAnswerHeader))
	}

	outputMessage = llm.AddPlainTextFragment(outputMessage, answer)
	outputStrings, err := llm.RenderMessagesToAIStrings(projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings), []llm.Message{outputMessage}, "", "")
	if err != nil {
		logger.Panicln("Error rendering report messages:", err)
	}

	// Write output to file or stdout
	if !writeToStdout {
		logger.Infoln("Writing answer to file:", outputFile)
		wrn, err := utils.SaveTextFile(outputFile, strings.Join(outputStrings, "\n"))
		if err != nil {
			logger.Panicln("Error writing to output file:", err)
		}
		if wrn != "" {
			logger.Warnf("%s: %s", outputFile, wrn)
		}
	} else {
		err := utils.WriteTextStdout(strings.Join(outputStrings, "\n"))
		if err != nil {
			logger.Panicln("Error writing answer to stdout:", err)
		}
	}
}
