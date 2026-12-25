package op_embed

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/usage"
	"github.com/DarkCaster/Perpetual/utils"
)

const OpName = "embed"
const OpDesc = "Generate embeddings for project files to enable semantic search"

func embedFlags() *flag.FlagSet {
	return flag.NewFlagSet(OpName, flag.ExitOnError)
}

// isEmptyEmbeddingSource reports whether decoded source text contains only
// Unicode whitespace, including spaces, tabs and line breaks. This policy
// applies only to source files; search queries keep their existing handling.
func isEmptyEmbeddingSource(content string) bool {
	return strings.TrimSpace(content) == ""
}

func Run(args []string, innerCall bool, logger logging.ILogger) {
	var help, verbose, trace, excludeTests bool
	var inputFile, userFilterFile, mode string
	var searchLimit int
	var noRequestSizeLimit bool

	flags := embedFlags()
	flags.BoolVar(&help, "h", false, "Show usage")
	flags.StringVar(&mode, "m", "", "Select operation mode (valid values: normal|dryrun|full|query).\n"+
		"normal: re-embed only changed files.\n"+
		"dryrun: do not generate embeddings, just list files that would be embedded.\n"+
		"full:   re-embed all files, even those with up-to-date embeddings.\n"+
		"query:  read question from file or stdin and find relevant files using embeddings.")
	flags.StringVar(&inputFile, "i", "", "Input file. For normal|dryrun|full modes: forcefully (re)embed a single project file.\n"+
		"For query mode: path to any text/markdown file with the question, or '-' to read the question from stdin")
	flags.IntVar(&searchLimit, "s", 5, "Limit on the number of files returned that are relevant to the question")
	flags.BoolVar(&excludeTests, "u", false, "Exclude unit-tests source files from processing with '-m query' (unit-tests are included by default)")
	flags.StringVar(&userFilterFile, "x", "", "Path to user-supplied regex filter-file for filtering out certain files from processing")
	flags.BoolVar(&verbose, "v", false, "Enable debug logging")
	flags.BoolVar(&trace, "vv", false, "Enable debug and trace logging")
	llm.RegisterMaxRequestSizeFlag(flags, &noRequestSizeLimit)
	flags.Parse(args)

	if noRequestSizeLimit {
		llm.SetMaxRequestSizeLimitDisabled(true)
		logger.Warnln("LLM request size limits are temporarily disabled by the 'nr' flag")
	}

	mode = strings.ToUpper(mode)
	if mode == "" {
		usage.PrintOperationUsage("You must provide a valid operation mode with the '-m' flag (valid values: normal|dryrun|full|query)", flags)
	}

	if mode != "NORMAL" && mode != "DRYRUN" && mode != "FULL" && mode != "QUERY" {
		logger.Errorln("Invalid mode:", mode)
		usage.PrintOperationUsage("You must provide a valid operation mode with the '-m' flag (valid values: normal|dryrun|full|query)", flags)
	}

	dryRun := mode == "DRYRUN"
	force := mode == "FULL"

	if verbose {
		logger.EnableLevel(logging.DebugLevel)
	}
	if trace {
		logger.EnableLevel(logging.DebugLevel)
		logger.EnableLevel(logging.TraceLevel)
	}

	logger.Debugln("Starting 'embed' operation")
	logger.Traceln("Args:", args)

	if help {
		usage.PrintOperationUsage("", flags)
	}

	outerCallLogger := logger.Clone()
	if innerCall {
		outerCallLogger.DisableLevel(logging.ErrorLevel)
		outerCallLogger.DisableLevel(logging.WarnLevel)
		outerCallLogger.DisableLevel(logging.InfoLevel)
	}

	projectRootDir, perpetualDir, err := utils.FindProjectRoot(outerCallLogger, innerCall)
	if err != nil {
		logger.Panicln("Error finding project root directory:", err)
	}

	globalConfigDir, err := utils.FindConfigDir()
	if err != nil {
		logger.Panicln("Error finding perpetual config directory:", err)
	}

	outerCallLogger.Infoln("Project root directory:", projectRootDir)
	outerCallLogger.Debugln("Perpetual directory:", perpetualDir)

	if innerCall {
		logger.Debugln("Not re-loading env files for inner call of embed operation")
	} else {
		utils.LoadEnvFiles(logger, perpetualDir, globalConfigDir)
	}

	projectConfig := config.LoadProjectConfig(perpetualDir, logger)

	// Create llm connector for generating embeddings early
	// So we can stop right here if embeddings not supported or disabled
	connector, err := llm.NewLLMConnector(OpName, "", "",
		projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
		llm.GetSimpleRawMessageLogger(perpetualDir))
	if err != nil {
		if innerCall {
			logger.Debugln("Failed to create LLM connector for embed operation:", err)
			logger.Infoln("Embedding model is not configured or not available for selected LLM provider")
			return
		} else {
			logger.Panicln("Failed to create LLM connector:", err)
		}
	}

	var userBlacklist []*regexp.Regexp
	if mode == "QUERY" && excludeTests {
		userBlacklist = append(userBlacklist, projectConfig.RegexpArray(config.K_ProjectTestFilesBlacklist)...)
	}
	if userFilterFile != "" {
		userBlacklist, err = utils.AppendUserFilterFromFile(userFilterFile, userBlacklist)
		if err != nil {
			logger.Panicln("Error processing user blacklist-filter:", err)
		}
	}

	// Preparation of project files
	outerCallLogger.Infoln("Fetching project files")
	fileNames, _, err := utils.GetProjectFileList(
		projectRootDir,
		perpetualDir,
		projectConfig.RegexpArray(config.K_ProjectFilesWhitelist),
		projectConfig.RegexpArray(config.K_ProjectFilesBlacklist))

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
	if mode == "QUERY" {
		if inputFile == "" || inputFile == "-" {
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
		if len(question) < 1 {
			logger.Panicln("Question is empty, cannot continue")
		}
	}

	logger.Infoln("Calculating checksums for project files")
	fileChecksums, err := utils.CalculateFilesChecksums(projectRootDir, fileNames)
	if err != nil {
		logger.Panicln("Error getting project-files checksums:", err)
	}

	embeddingsFilePath := filepath.Join(perpetualDir, utils.EmbeddingsFileName)

	// A full rebuild does not need the previous index, which may be malformed
	// or truncated. Keep its on-disk contents untouched until saving results.
	// With -i, even FULL mode updates only one file and must load the old index.
	fullRebuild := force && inputFile == ""
	var embeddings map[string][][]float32
	var oldChecksums map[string]string
	var vectorDimensions int
	if fullRebuild {
		logger.Debugln("Preparing full embeddings rebuild; keeping existing storage until processing finishes")
		embeddings = make(map[string][][]float32)
		oldChecksums = make(map[string]string)
	} else {
		logger.Traceln("Loading embeddings")
		embeddings, oldChecksums, vectorDimensions, err = utils.GetEmbeddings(embeddingsFilePath, fileNames)
		if err != nil {
			logger.Panicln("Failed to load embeddings:", err)
		}
		logger.Traceln("Done loading embeddings")
	}

	var filesToEmbed []string
	if mode != "QUERY" && inputFile != "" {
		// Check if requested file is within fileNames array
		requestedFile, err := utils.MakePathRelative(projectRootDir, inputFile, false)
		if err != nil {
			logger.Panicln("Requested file is not inside project root", requestedFile)
		}
		requestedFile, found := utils.CaseInsensitiveFileSearch(requestedFile, fileNames)
		if !found {
			logger.Panicln("Requested file not found in project")
		}
		filesToEmbed = utils.NewSlice(requestedFile)
	} else if fullRebuild {
		filesToEmbed = utils.NewSlice(fileNames...)
		sort.Strings(filesToEmbed)
	} else {
		logger.Traceln("Detecting changes")
		filesToEmbed = utils.GetChangedFiles(oldChecksums, fileChecksums)
		logger.Traceln("Done detecting changes")
	}

	if vectorDimensions > 0 {
		logger.Infoln("Vectors dimensions detected from existing embeddings:", vectorDimensions)
	}

	if vectorDimensions < 0 {
		logger.Panicln("Vectors dimensions inconsistency detected for existing embeddings, check your LLM embeddings configuration and rebuild all embeddings by running 'embed -m full'")
	}

	// Filter filesToEmbed with the user blacklist. Existing embeddings retain
	// their previous checksums unless new vectors are successfully generated.
	filesToEmbed, droppedFiles := utils.FilterFilesWithBlacklist(filesToEmbed, userBlacklist)
	if len(droppedFiles) > 0 {
		logger.Infoln("Number of files to embed, filtered by blacklists:", len(droppedFiles))
	}
	for _, file := range droppedFiles {
		logger.Debugln("Filtered-out:", file)
	}

	if dryRun {
		logger.Infoln("Files to embed:")
		for _, file := range filesToEmbed {
			fmt.Println(file)
		}
		return
	}

	// Keep checksums paired with the embeddings they describe. The current
	// fileChecksums and loaded oldChecksums remain unchanged throughout processing.
	// A full rebuild starts with empty in-memory maps, while the previous
	// on-disk index remains untouched until replacement data is ready.
	checksumsToSave := make(map[string]string, len(fileNames))
	for file := range embeddings {
		checksumsToSave[file] = oldChecksums[file]
	}

	logger.Infoln("Generating embeddings, file count:", len(filesToEmbed))

	if len(filesToEmbed) > 0 {
		// only rotate logfile for outer call if we have files to proceed
		if !innerCall {
			logger.Debugln("Rotating log file")
			if err := llm.RotateLLMRawLogFile(perpetualDir); err != nil {
				logger.Panicln("Failed to rotate log file:", err)
			}
		}
		debugString := connector.GetDebugString()
		logger.Notifyln(debugString)
		llm.GetSimpleRawMessageLogger(perpetualDir)(fmt.Sprintf("=== Embed (files): %s\n\n\n", debugString))
	}

	errorFlag := false
	changedFlag := false
	// Successfully handling an empty source file also counts as progress,
	// even when there was no existing embedding record to remove.
	processedAnyFile := false
	for i, filePath := range filesToEmbed {
		// Read file contents and generate embedding
		fileBytes, wrn, err := utils.LoadTextFile(filepath.Join(projectRootDir, filePath))
		if err != nil {
			logger.Errorf("Failed to read file %s: %s", filePath, err)
			errorFlag = true
			continue
		}
		if wrn != "" {
			logger.Warnf("%s: %s", filePath, wrn)
		}
		fileContents := string(fileBytes)
		if isEmptyEmbeddingSource(fileContents) {
			logger.Debugln("Skipping embedding generation for empty source file:", filePath)
			if _, exists := embeddings[filePath]; exists {
				// Empty files have no searchable contents. Remove both the
				// old vectors and their checksum instead of storing a marker.
				delete(embeddings, filePath)
				delete(checksumsToSave, filePath)
				changedFlag = true
			}
			processedAnyFile = true
			continue
		}

		onFailRetriesLeft := max(connector.GetOnFailureRetryLimit(), 1)
		for ; onFailRetriesLeft >= 0; onFailRetriesLeft-- {
			logger.Infof("%d: %s", i+1, filePath)
			vectors, status, err := connector.CreateEmbeddings(llm.DocEmbed, fmt.Sprintf("file:%s", filePath), fileContents)
			// Check for general error on query
			if err != nil {
				logger.Errorf("LLM query failed with status %d, error: %s", status, err)
				if status == llm.QueryInitFailed || onFailRetriesLeft < 1 {
					errorFlag = true
					break
				}
				continue
			}
			// Check for hitting token limit, ideally should not occur at all for embedding models
			if status == llm.QueryMaxTokens {
				logger.Errorln("LLM response(s) reached max tokens, that's probably an error with configuration of embedding model")
				// do not retry, go to the next file
				errorFlag = true
				break
			}

			// Empty results must not replace existing embeddings or advance their
			// checksums. Retry them using the same budget as other generation failures.
			if len(vectors) == 0 || len(vectors[0]) == 0 {
				logger.Errorf("No valid embeddings received for file: %s", filePath)
				if onFailRetriesLeft < 1 {
					errorFlag = true
					break
				}
				continue
			}

			// Check vector dimensions consistency
			if vectorDimensions == 0 && len(vectors) > 0 && len(vectors[0]) > 0 {
				// This is the first valid vector, set the dimensions
				vectorDimensions = len(vectors[0])
				logger.Infoln("Vectors dimensions detected:", vectorDimensions)
			}

			if vectorDimensions > 0 && len(vectors) > 0 {
				for _, vector := range vectors {
					if len(vector) != vectorDimensions {
						logger.Panicf(
							"Vector dimensions mismatch for file %s: expected %d, got %d, please check your LLM configuration and rebuild all embeddings if needed by running 'embed -m full'",
							filePath,
							vectorDimensions,
							len(vector))
					}
				}
			}

			// Update vectors and their corresponding checksum together, only after
			// generation and validation have succeeded.
			embeddings[filePath] = vectors
			checksumsToSave[filePath] = fileChecksums[filePath]
			changedFlag = true
			processedAnyFile = true
			break
		}
	}

	// Save generated vectors and deletions together. A full rebuild replaces
	// the old index after any successful processing, including empty files,
	// or when there was no work to perform. If every attempted file failed,
	// leave the previous storage untouched.
	//
	// Saving an empty index is intentional: it removes stale records when
	// the last indexed file becomes empty or a rebuild produces no vectors.
	if changedFlag || (fullRebuild && (processedAnyFile || !errorFlag)) {
		logger.Infoln("Saving embeddings")
		if err := utils.SaveEmbeddings(embeddingsFilePath, checksumsToSave, embeddings); err != nil {
			logger.Panicln("Failed to save embeddings:", err)
		}
		logger.Traceln("Done saving embeddings")
	} else if fullRebuild && errorFlag {
		logger.Warnln("Full embeddings rebuild failed; existing storage was left unchanged")
	} else {
		logger.Infoln("Embeddings unchanged")
	}

	if errorFlag {
		logger.Panicln("Not all files were successfully processed. Run embed again to process failed files.")
	}

	if mode != "QUERY" || question == "" {
		return
	}

	//file-list for search
	fileNames, droppedFiles = utils.FilterFilesWithBlacklist(fileNames, userBlacklist)
	if len(droppedFiles) > 0 {
		logger.Infoln("Number of files to search, filtered by blacklists:", len(droppedFiles))
	}
	for _, file := range droppedFiles {
		logger.Debugln("Filtered-out:", file)
	}

	results := SimilaritySearchStage(
		SelectAggressive,
		searchLimit,
		perpetualDir,
		[]string{question},
		[]string{"question"},
		fileNames,
		[]string{},
		logger)
	for _, file := range results {
		fmt.Println(file)
	}
}

var searchCacheLock sync.Mutex // Just as precaution for future
var searchVectorsCache map[string][][]float32 = map[string][][]float32{}

func TryReadFromCache(data string) [][]float32 {
	searchCacheLock.Lock()
	defer searchCacheLock.Unlock()
	if result, ok := searchVectorsCache[data]; ok {
		return result
	}
	return nil
}

func ClearCache() {
	searchCacheLock.Lock()
	defer searchCacheLock.Unlock()
	searchVectorsCache = map[string][][]float32{}
}

func WriteToCache(data string, vectors [][]float32) {
	searchCacheLock.Lock()
	defer searchCacheLock.Unlock()
	searchVectorsCache[data] = vectors
}

// Called internally to generate embeddings for local similarity search queries
func generateEmbeddings(tag, content string, logger logging.ILogger) ([][]float32, float32, error) {
	logger.Debugln("Running GenerateVectors")

	silentLogger := logger.Clone()
	silentLogger.DisableLevel(logging.ErrorLevel)
	silentLogger.DisableLevel(logging.WarnLevel)
	silentLogger.DisableLevel(logging.InfoLevel)

	_, perpetualDir, err := utils.FindProjectRoot(silentLogger, true)
	if err != nil {
		logger.Panicln("Error finding project root directory:", err)
	}

	projectConfig := config.LoadProjectConfig(perpetualDir, logger)

	// Create llm connector for generating embeddings
	connector, err := llm.NewLLMConnector(OpName, "", "",
		projectConfig.TextMatcherString(config.K_ProjectMdCodeMappings),
		llm.GetSimpleRawMessageLogger(perpetualDir))
	if err != nil {
		return [][]float32{}, 0, err
	}

	logger.Notifyln("Generating search query embeddings for:", tag)

	debugString := connector.GetDebugString()
	logger.Notifyln(debugString)
	llm.GetSimpleRawMessageLogger(perpetualDir)(fmt.Sprintf("=== Embed (search query): %s\n\n\n", debugString))

	// Try cached vectors first
	if cachedVectors := TryReadFromCache(content); cachedVectors != nil {
		logger.Notifyln("Using cached search query embeddings for:", tag)
		llm.GetSimpleRawMessageLogger(perpetualDir)(
			fmt.Sprintf("Using cached search query embeddings for %s, chunk/vector count: %d\n\n\n", tag, len(cachedVectors)))
		return cachedVectors, connector.GetEmbedScoreThreshold(), nil
	}

	onFailRetriesLeft := max(connector.GetOnFailureRetryLimit(), 1)
	for ; onFailRetriesLeft >= 0; onFailRetriesLeft-- {
		vectors, status, err := connector.CreateEmbeddings(llm.SearchEmbed, tag, content)
		// Check for general error on query
		if err != nil {
			logger.Errorf("LLM query failed with status %d, error: %v", status, err)
			if status == llm.QueryInitFailed || onFailRetriesLeft < 1 {
				return [][]float32{}, 0, err
			}
			continue
		}
		// Check for hitting token limit, ideally should not occur at all for embedding models
		if status == llm.QueryMaxTokens {
			err := "LLM response(s) reached max tokens, that's probably an error with configuration of embedding model"
			logger.Errorln(err)
			return [][]float32{}, 0, errors.New(err)
		}
		// Save search query vectors to cache
		WriteToCache(content, vectors)
		return vectors, connector.GetEmbedScoreThreshold(), nil
	}

	return [][]float32{}, 0, errors.New("unknown error")
}

func CheckEmbedSupport() bool {
	_, err := llm.NewLLMConnector(OpName, "", "", nil, func(v ...any) {})
	return err == nil
}
