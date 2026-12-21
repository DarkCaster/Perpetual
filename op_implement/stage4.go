package op_implement

import (
	"fmt"
	"strings"

	"github.com/DarkCaster/Perpetual/config"
	"github.com/DarkCaster/Perpetual/llm"
	"github.com/DarkCaster/Perpetual/logging"
	"github.com/DarkCaster/Perpetual/utils"
)

// createStage4ChangesDoneMessages creates a pair of messages that records the completed result of
// implementing the planned changes in a single file:
//
//   - a user request containing the instruction to apply the planned changes to the file;
//   - a simulated assistant response built directly from the complete resulting file contents as a
//     fenced Markdown code block, marked as a cache breakpoint.
//
// Neither message mentions xml-like filename tags. No real edit request asks the model to return
// filename tags, so the synthetic history must not contradict the outgoing requests: doing so makes
// the model emit stray filename tags before or even inside the code block. The filename still
// travels inside the request (substituted into the prompt template, or appended as plain text on
// template error) and inside the response fragment, where it only selects the language of the
// emitted code block.
//
// Because the pair is self-contained and never modifies previously produced messages, the stage4
// message history stays append-only and the generated prefix remains unchanged between requests,
// which keeps explicit and implicit prefix-caching opportunities intact.
func createStage4ChangesDoneMessages(
	cfg config.Config,
	fileName string,
	fileContents string,
	logger logging.ILogger,
) (llm.Message, llm.Message) {
	// Create the request message with the changes instruction
	request := llm.NewMessage(llm.UserRequest)
	changesDonePrompt := cfg.String(config.K_ImplementStage4ChangesDonePrompt)
	requestText, err := utils.ReplaceTagRx(
		changesDonePrompt,
		cfg.Regexp(config.K_ImplementFilenameEmbedRx),
		fileName)
	if err != nil {
		// The stage4 changes-done prompt template must contain the filename tag used for automatic
		// filename substitution, so provide the filename separately as plain text. Filename tags are
		// deliberately not used here, because the generated history must stay consistent with the
		// real edit requests, which never mention xml-like tags.
		logger.Errorln("Stage4 changes-done prompt template must contain the filename tag for filename auto-substitution:", err)
		request = llm.AddPlainTextFragment(request, changesDonePrompt)
		request = llm.AddPlainTextFragment(request, fmt.Sprintf("File: %s", fileName))
	} else {
		request = llm.AddPlainTextFragment(request, requestText)
	}

	// Create the simulated response message with the resulting file contents, rendered as a plain
	// fenced code block without any filename tags around the filename
	response := llm.NewMessage(llm.SimulatedAIResponse)
	response = llm.AddFileCodeBlockFragment(response, fileName, fileContents)
	// Only the assistant response is used as a cache breakpoint, the request belongs to the
	// changing part of the history
	response.CacheBreakpoint = true

	return request, response
}

// Perform the actual code implementation process based on the Stage 2 and 3 answers, which includes the contents of other files related to the files for which we need to implement the code and extra reasonings (if enabled).
func Stage4(projectRootDir string,
	perpetualDir string,
	prCfg config.Config,
	cfg config.Config,
	filesToMdLangMappings utils.TextMatcher[string],
	previousMessages []llm.Message,
	otherFiles []string,
	targetFiles []string,
	noIncrMode bool,
	logger logging.ILogger) map[string]string {

	logger.Traceln("Stage4: Starting")       // Add trace logging
	defer logger.Traceln("Stage4: Finished") // Add trace logging

	// Create stage4 llm connector
	connector, err := llm.NewLLMConnector(
		OpName+"_stage4",
		cfg.String(config.K_SystemPrompt),
		cfg.String(config.K_SystemPromptAck),
		filesToMdLangMappings,
		llm.GetSimpleRawMessageLogger(perpetualDir))
	if err != nil {
		logger.Panicln("Failed to create stage4 LLM connector:", err)
	}

	processedFileContents := make(map[string]string)

	logger.Infoln("Running stage4: implementing code")
	debugString := connector.GetDebugString()
	logger.Notifyln(debugString)
	llm.GetSimpleRawMessageLogger(perpetualDir)(fmt.Sprintf("=== Implement (stage 4): %s\n\n\n", debugString))

	if noIncrMode {
		logger.Infoln("Incremental file-modification mode is manually disabled")
	}

	// Main processing loop
	allowCaching := len(otherFiles)+len(targetFiles) >= connector.GetMinPrefixRepsForCaching()
	// Persistent message history inherited from the previous stages. Each successfully processed
	// file is appended to it as a request/response pair, so the generated prefix never changes
	// between requests and both explicit and implicit prefix caching stay usable.
	stage4Messages := utils.NewSlice(previousMessages...)
	// we can benefit from caching at this point, messages up to this point should not change
	if len(stage4Messages) > 0 {
		stage4Messages[len(stage4Messages)-1].CacheBreakpoint = true
	}
	for workPending := true; workPending; workPending = len(otherFiles) > 0 || len(targetFiles) > 0 {
		logger.Debugln("Work pending:", workPending) // Add debug logging

		pendingFile := ""
		if len(otherFiles) > 0 {
			pendingFile, otherFiles = otherFiles[0], otherFiles[1:]
		} else if len(targetFiles) > 0 {
			pendingFile, targetFiles = targetFiles[0], targetFiles[1:]
		}

		if pendingFile == "" {
			break
		}

		// If this is the last file left to process, the current request will not be followed by
		// any other one, so the newest cache breakpoint written by it could never be read back.
		// Trim it to avoid paying for an useless cache-write. This does not affect the persistent
		// message history, where breakpoint markers stay intact.
		trimLastCacheBreakpoint := len(otherFiles) < 1 && len(targetFiles) < 1

		logger.Infoln(pendingFile)

		// Create prompt from stage4ProcessFilePromptTemplate
		stage4ProcessFilePrompt, err := utils.ReplaceTagRx(
			cfg.String(config.K_ImplementStage4ProcessPrompt),
			cfg.Regexp(config.K_ImplementFilenameEmbedRx),
			pendingFile)
		if err != nil {
			logger.Errorln("Failed to replace filename tag", err)
			stage4ProcessFilePrompt = cfg.String(config.K_ImplementStage4ProcessPrompt)
		}

		// Create prompt for incremental search-and-replace processing
		stage4ProcessIncrPrompt, err := utils.ReplaceTagRx(
			cfg.String(config.K_ImplementStage4ProcessIncrPrompt),
			cfg.Regexp(config.K_ImplementFilenameEmbedRx),
			pendingFile)
		if err != nil {
			logger.Errorln("Failed to replace filename tag", err)
			stage4ProcessIncrPrompt = cfg.String(config.K_ImplementStage4ProcessIncrPrompt)
		}

		incrModeTries := 1
		if noIncrMode {
			incrModeTries = 0
		} else {
			incrModeTries = connector.GetIncrModeTryCount()
		}

		if incrModeTries > 0 {
			//detect if we can use incremental mode depending on file size and filename match
			_, fileSize, err := llm.GetSourceFileFromCache(pendingFile)
			if err != nil {
				incrModeTries = 0
				logger.Debugln("Not using incremental mode, new file:", pendingFile)
			} else {
				matcher := prCfg.TextMatcherInteger(config.K_ProjectFilesIncrModeMinLen)
				if ok, v, _ := matcher.TryMatch(pendingFile); ok {
					if fileSize < v[0] {
						incrModeTries = 0
						logger.Debugln("Not using incremental mode, file too small:", pendingFile)
					}
				} else {
					incrModeTries = 0
					logger.Debugln("Not using incremental mode for file:", pendingFile)
				}
			}
		}

		var fileBodies []string
		onFailRetriesLeft := max(connector.GetOnFailureRetryLimit(), 1)
		for ; onFailRetriesLeft >= 0; onFailRetriesLeft-- {
			llm.GetSimpleRawMessageLogger(perpetualDir)(fmt.Sprintf("=== Implement (stage 4): %s\n\n\n", pendingFile))

			// Create a copy, so it will be discarded on retry. Temporary query messages - the file
			// processing prompt, partial responses and continuation requests - are appended only to
			// this copy and never touch the persistent history.
			stage4MessagesTry := utils.NewSlice(stage4Messages...)
			// Create LLM message for incremental search-and-replace mode, or for regular mode
			if incrModeTries > 0 {
				stage4MessagesTry = append(stage4MessagesTry, llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), stage4ProcessIncrPrompt))
			} else {
				stage4MessagesTry = append(stage4MessagesTry, llm.AddPlainTextFragment(llm.NewMessage(llm.UserRequest), stage4ProcessFilePrompt))
			}
			// Initialize temporary variables for handling partial answers
			var responses []string
			continueGeneration := true
			ignoreUnclosedTagErrors := false
			generateTry := 1
			fileRetry := false
			for continueGeneration && !fileRetry {
				// Run query
				continueGeneration = false
				aiResponse, status, err := connector.Query(allowCaching, trimLastCacheBreakpoint, stage4MessagesTry...)
				if perfString := connector.GetPerfString(); perfString != "" {
					logger.Traceln(perfString)
				}
				// Request-size violations cannot be resolved by retrying or
				// continuing generation, so terminate immediately.
				if status == llm.QueryRequestTooLarge {
					logger.Panicf("LLM request size limit reached during stage4 while processing %s: %v", pendingFile, err)
				}
				if err != nil {
					// Retry file on LLM error
					if onFailRetriesLeft < 1 {
						logger.Panicln("LLM query failed:", err)
					} else {
						logger.Warnln("LLM query failed, retrying:", err)
						fileRetry = true
						break
					}
				} else if status == llm.QueryMaxTokens {
					if incrModeTries > 0 {
						// Try to recover other parts of the file if reached max tokens
						if onFailRetriesLeft < 1 {
							logger.Errorln("LLM query reached token limit, no retries left!")
						} else {
							incrModeTries--
							fileRetry = true
							if incrModeTries > 0 {
								logger.Warnln("LLM query reached token limit, retrying")
							} else {
								logger.Warnln("LLM query reached token limit, turning off incremental mode and retrying")
							}
							break
						}
					} else if generateTry >= connector.GetMaxTokensSegments() {
						logger.Errorln("LLM query reached token limit, and we are reached segment limit, not attempting to continue")
					} else {
						logger.Warnln("LLM query reached token limit, attempting to continue and file recover")
						continueGeneration = true
						generateTry++
						// Disable some possible parsing errors in future
						ignoreUnclosedTagErrors = true
					}
					// Add partial response to stage4 messages, with request to continue
					stage4MessagesTry = append(stage4MessagesTry, llm.SetRawResponse(llm.NewMessage(llm.SimulatedAIResponse), aiResponse))
					stage4MessagesTry = append(stage4MessagesTry, llm.AddPlainTextFragment(
						llm.NewMessage(llm.UserRequest),
						cfg.String(config.K_ImplementStage4ContinuePrompt)))
				}
				// Append response fragment
				responses = append(responses, aiResponse)
			}
			if fileRetry {
				continue
			}

			if incrModeTries > 0 {
				// check we have inconsistent number of responses generated, this is an internal error on this step
				if len(responses) != 1 {
					logger.Panicln("Incorrect number of LLM responses was generated:", len(responses))
				}
				// filter search-and-replace blocks from response
				blocks, err := utils.ParseIncrBlocks(responses[0], prCfg.RegexpArray(config.K_ProjectFilesIncrModeRx))
				if err != nil {
					if onFailRetriesLeft < 1 {
						logger.Errorln("Error while parsing incremental search-and-replace blocks:", err)
					} else {
						incrModeTries--
						if incrModeTries > 0 {
							logger.Warnln("Error while parsing incremental search-and-replace blocks, retrying:", err)
						} else {
							logger.Warnln("Error while parsing incremental search-and-replace blocks, retrying in normal mode:", err)
						}
						continue
					}
				} else if len(blocks) < 1 {
					incrModeTries = 0
					logger.Infoln("No incremental search-and-replace blocks found in response, trying apply changes in full-file mode")
				} else {
					// apply additional code-blocks filter to the search-and-replace blocks
					blocks = utils.FilterIncrBlocks(blocks,
						utils.GetEvenRegexps(prCfg.RegexpArray(config.K_ProjectCodeTagsRx)),
						utils.GetOddRegexps(prCfg.RegexpArray(config.K_ProjectCodeTagsRx)))
					// get file from cache
					fileBody, _, err := llm.GetSourceFileFromCache(pendingFile)
					if err != nil {
						//should not occur, so this is an internal error
						logger.Panicf("Internal error: failed to get file from cache: %v", err)
					}
					changedOk := true
					// iterate over each search-and-replace blocks
					for i, block := range blocks {
						logger.Debugf("Applying block #%d", i)
						if block.Search == "" {
							logger.Debugln("block.Search is empty")
							changedOk = false
							break
						}
						// search requested text
						searchIdx := strings.Index(fileBody, block.Search)
						if searchIdx < 0 {
							logger.Debugln("Cannot find position in file to apply changes")
							changedOk = false
							break
						}
						if strings.LastIndex(fileBody, block.Search) != searchIdx {
							logger.Debugln("Multiple positions to apply changes was found in file")
							changedOk = false
							break
						}
						// replace requested text once
						fileBody = strings.Replace(fileBody, block.Search, block.Replace, 1)
					}
					if changedOk {
						// save modified file contents
						fileBodies = []string{fileBody}
					} else {
						if onFailRetriesLeft < 1 {
							logger.Errorln("Error applying incremental changes to file")
						} else {
							incrModeTries--
							if incrModeTries > 0 {
								logger.Warnln("Error applying incremental changes to file, retrying")
							} else {
								logger.Warnln("Error applying incremental changes to file, retrying in normal mode")
							}
							continue
						}
					}
				}
			}

			if incrModeTries < 1 {
				// Remove extra output tag from the start from non first response-fragments
				for i := range responses {
					if i > 0 {
						responses[i] = utils.GetTextAfterFirstMatchesRx(responses[i], utils.GetEvenRegexps(prCfg.RegexpArray(config.K_ProjectCodeTagsRx)))
					}
				}

				// Parse LLM output, detect file body in response
				combinedResponse := strings.Join(responses, "")
				fileBodies, err = utils.ParseMultiTaggedTextRx(
					combinedResponse,
					utils.GetEvenRegexps(prCfg.RegexpArray(config.K_ProjectCodeTagsRx)),
					utils.GetOddRegexps(prCfg.RegexpArray(config.K_ProjectCodeTagsRx)),
					ignoreUnclosedTagErrors)
				if err != nil {
					if onFailRetriesLeft < 1 {
						logger.Errorln("Error while parsing LLM response with output file:", err)
					} else {
						logger.Warnln("Error while parsing LLM response with output file, retrying:", err)
						continue
					}
					// Try to remove only first match then, last resort
					fileBody := utils.GetTextAfterFirstMatchesRx(combinedResponse, utils.GetEvenRegexps(prCfg.RegexpArray(config.K_ProjectCodeTagsRx)))
					fileBodies = []string{fileBody}
				}

				if len(fileBodies) > 1 {
					if onFailRetriesLeft < 1 {
						logger.Errorln("Multiple file bodies detected in LLM response")
					} else {
						logger.Warnln("Multiple file bodies detected in LLM response")
						continue
					}
				}

				if len(fileBodies) < 1 {
					if onFailRetriesLeft < 1 {
						logger.Errorln("No file bodies detected in LLM response")
					} else {
						logger.Warnln("No file bodies detected in LLM response")
						continue
					}
				}
			}

			// We are done here, exiting loop
			break
		}

		// Save body to processedFileContents and record the completed file in the persistent history
		if len(fileBodies) > 0 {
			logger.Debugln("Found output for:", pendingFile)
			processedFileContents[pendingFile] = fileBodies[0]

			request, response := createStage4ChangesDoneMessages(
				cfg,
				pendingFile,
				fileBodies[0],
				logger,
			)

			stage4Messages = append(stage4Messages, request, response)
		}
	}

	return processedFileContents
}
