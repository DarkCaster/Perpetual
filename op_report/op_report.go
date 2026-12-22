package op_report

import (
	"flag"
	"path/filepath"
	"strings"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/op_annotate"
	"github.com/DarkCaster/Perpetual/shared"
	"github.com/DarkCaster/Perpetual/usage"
	"github.com/DarkCaster/Perpetual/utils"
)

const (
	OpName = "report"
	OpDesc = "Create report from project source code, that can be manually copypasted into the LLM user-interface for further manual analysis"
)

func Run(args []string, logger logging.ILogger) {
	var help, verbose, trace, excludeTests, noRequestSizeLimit bool
	var reportMode, outputFile, userFilterFile, contextSaving, descFile string

	//TODO: add selection of llm-type and use llm-agnostic message formatting for that particular llm type
	flags := flag.NewFlagSet(OpName, flag.ExitOnError)
	flags.BoolVar(&help, "h", false, "Show usage")
	flags.StringVar(&contextSaving, "c", "auto", "Context saving mode, reduce LLM context use for large projects (valid values: auto|off|medium|high)")
	flags.StringVar(&reportMode, "m", "", "Select report mode (valid values: code|brief)\n"+
		"code:  Generate report with full project source code.\n"+
		"brief: Generate report with brief annotations of project files.")
	flags.StringVar(&outputFile, "o", "", "File path to write report to (write to stdout if set to '-', not provided or empty)")
	flags.StringVar(&descFile, "df", "", "Optional path to project description file for forwarding into annotate operation (valid values: file-path|disabled)")
	flags.BoolVar(&excludeTests, "u", false, "Exclude unit-tests source files from report (unit-tests are included by default)")
	flags.StringVar(&userFilterFile, "x", "", "Path to user-supplied regex filter-file for filtering out certain files from report")
	flags.BoolVar(&verbose, "v", false, "Enable debug logging")
	flags.BoolVar(&trace, "vv", false, "Enable debug and trace logging")
	llm.RegisterMaxRequestSizeFlag(flags, &noRequestSizeLimit)

	flags.Parse(args)

	if noRequestSizeLimit {
		llm.SetMaxRequestSizeLimitDisabled(true)
		logger.Warnln("LLM request size limits are temporarily disabled by the 'nr' flag")
	}

	// Treat "-" as stdout, same as empty value
	if outputFile == "-" {
		outputFile = ""
	}

	if verbose {
		logger.EnableLevel(logging.DebugLevel)
	}
	if trace {
		logger.EnableLevel(logging.DebugLevel)
		logger.EnableLevel(logging.TraceLevel)
	}

	logger.Debugln("Starting 'report' operation")
	logger.Traceln("Args:", args)

	if help {
		usage.PrintOperationUsage("", flags)
	}

	// Validate selected report mode
	switch strings.ToUpper(reportMode) {
	case "CODE":
		logger.Infoln("Running in code report mode")
	case "BRIEF":
		logger.Infoln("Running in brief report mode")
	case "":
		usage.PrintOperationUsage("You must provide a valid report mode with the '-m' flag (valid values: code|brief)", flags)
	default:
		logger.Errorln("Invalid report mode:", reportMode)
		usage.PrintOperationUsage("You must provide a valid report mode with the '-m' flag (valid values: code|brief)", flags)
	}

	contextSaving = shared.ValidateContextSavingValue(contextSaving, logger)

	// Initialize: detect work directories, load .env file with LLM settings, load file filtering regexps
	projectRootDir, perpetualDir, err := utils.FindProjectRoot(logger, false)
	if err != nil {
		logger.Panicln("Error finding project root directory:", err)
	}

	globalConfigDir, err := utils.FindConfigDir()
	if err != nil {
		logger.Panicln("Error finding perpetual config directory:", err)
	}

	logger.Infoln("Project root directory:", projectRootDir)
	logger.Debugln("Perpetual directory:", perpetualDir)

	utils.LoadEnvFiles(logger, perpetualDir, globalConfigDir)

	reportConfig := config.LoadOpReportConfig(perpetualDir, logger)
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

	var reportMessage llm.Message
	if strings.ToUpper(reportMode) == "BRIEF" {
		logger.Debugln("Running 'annotate' operation to update file annotations")
		op_annotate_params, _ := shared.GetAnnotateAndEmbedCmdLineFlags(userFilterFile, contextSaving, descFile, noRequestSizeLimit)
		logger.Debugln("Rotating log file")
		if err := llm.RotateLLMRawLogFile(perpetualDir); err != nil {
			logger.Panicln("Failed to rotate log file:", err)
		}
		op_annotate.Run(op_annotate_params, true, logger)
		// Load annotations
		annotations, err := utils.GetAnnotations(filepath.Join(perpetualDir, utils.AnnotationsFileName), fileNames)
		if err != nil {
			logger.Panicln("Error loading annotations:", err)
		}
		// Generate report message
		reportMessage = llm.ComposeMessageWithAnnotations(
			reportConfig.String(config.K_ReportBriefPrompt),
			fileNames,
			reportConfig.Tags(config.K_ReportFilenameTags),
			annotations,
			logger)
	} else {
		// Generate report messages
		reportMessage = llm.ComposeMessageWithSourceFiles(
			projectRootDir,
			reportConfig.String(config.K_ReportCodePrompt),
			fileNames,
			reportConfig.Tags(config.K_ReportFilenameTags),
			logger)
	}
	reportStrings, err := llm.RenderMessagesToAIStrings(projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings), []llm.Message{reportMessage}, "", "")

	if err != nil {
		logger.Panicln("Error rendering report messages:", err)
	}

	// Save report string to file or write it to stdout
	if outputFile != "" {
		wrn, err := utils.SaveTextFile(outputFile, strings.Join(reportStrings, "\n"))
		if err != nil {
			logger.Panicln("Error writing report to file:", err)
		}
		if wrn != "" {
			logger.Warnf("%s: %s", outputFile, wrn)
		}
	} else {
		err = utils.WriteTextStdout(strings.Join(reportStrings, "\n"))
		if err != nil {
			logger.Panicln("Error writing report to stdout:", err)
		}
	}
}
