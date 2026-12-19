package llm

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DarkCaster/Perpetual/utils"
)

const LLMRawLogFile = ".message_log.txt"
const LLMRawLogFileRotationCount = 5

type QueryStatus int

const (
	QueryOk QueryStatus = iota
	QueryInitFailed
	QueryMaxTokens
	QueryFailed
	QueryRequestTooLarge
)

type EmbedMode int

const (
	DocEmbed EmbedMode = iota
	SearchEmbed
)

type providerAuthType int

const (
	Bearer providerAuthType = iota
	Basic
)

type systemPromptRole int

const (
	SystemRole systemPromptRole = iota
	DeveloperRole
	UserRole
)

type LLMConnector interface {
	// Generate embeddings
	CreateEmbeddings(mode EmbedMode, tag, content string) ([][]float32, QueryStatus, error)
	GetEmbedScoreThreshold() float32
	// Generate text messages
	// trimLastCacheBreakpoint suppresses the last cache breakpoint marker in the outgoing API
	// request. It should be set to true when the current request is known to be the final one:
	// writing the newest stable prefix segment into the cache is paid for immediately, but it can
	// only be reused by a subsequent request, which will never happen, so such a cache-write is a
	// pure expense. This option works independently of the GetMinPrefixRepsForCaching mechanism.
	Query(allowCaching bool, trimLastCacheBreakpoint bool, messages ...Message) (string, QueryStatus, error)
	GetMinPrefixRepsForCaching() int
	GetCachingEnabled() bool
	// When response bumps max token limit, try to continue generating next segment, until reaching this limit
	GetMaxTokensSegments() int
	GetOnFailureRetryLimit() int
	GetDebugString() string
	GetPerfString() string
	GetIncrModeTryCount() int // 0 - do not use increment mode at all
}

func NewLLMConnector(
	operation string,
	systemPrompt string,
	systemPromptAck string,
	filesToMdLangMappings utils.TextMatcher[string],
	llmRawMessageLogger func(v ...any)) (LLMConnector, error) {
	// Input parameters check
	if operation == "" {
		return nil, errors.New("operation name is empty")
	}
	operation = strings.ToUpper(operation)

	if operation != "EMBED" {
		if systemPrompt == "" {
			return nil, errors.New("system prompt is empty")
		}
		if systemPromptAck == "" {
			return nil, errors.New("system prompt acknowledge is empty")
		}
	}

	provider, err := utils.GetEnvUpperString(
		fmt.Sprintf("LLM_PROVIDER_OP_%s", operation),
		"LLM_PROVIDER")
	if err != nil {
		return nil, err
	}
	if provider == "" {
		return nil, errors.New("LLM provider is empty")
	}

	// Split provider name and profile number using regex
	matches := regexp.MustCompile(`^([A-Z]+)(\d*)$`).FindStringSubmatch(provider)
	if len(matches) > 1 {
		provider = matches[1]
	} else {
		return nil, fmt.Errorf("provider name is invalid: %s", provider)
	}

	subProfile := ""
	if len(matches) > 2 {
		subProfile = matches[2]
	}

	switch provider {
	case "ANTHROPIC":
		return NewAnthropicLLMConnectorFromEnv(
			subProfile,
			operation,
			systemPrompt,
			filesToMdLangMappings,
			llmRawMessageLogger)
	case "OPENAI":
		return NewOpenAILLMConnectorFromEnv(
			subProfile,
			operation,
			systemPrompt,
			systemPromptAck,
			filesToMdLangMappings,
			llmRawMessageLogger)
	case "OLLAMA":
		return NewOllamaLLMConnectorFromEnv(
			subProfile,
			operation,
			systemPrompt,
			systemPromptAck,
			filesToMdLangMappings,
			llmRawMessageLogger)
	case "GENERIC":
		return NewGenericLLMConnectorFromEnv(
			subProfile,
			operation,
			systemPrompt,
			systemPromptAck,
			filesToMdLangMappings,
			llmRawMessageLogger)
	default:
		return nil, fmt.Errorf("unsupported LLM provider: %s", provider)
	}
}

func GetSimpleRawMessageLogger(perpetualDir string) func(v ...any) {
	logFunc := func(v ...any) {
		if len(v) < 1 {
			return
		}
		str := fmt.Sprintf(v[0].(string), v[1:]...)
		utils.AppendToTextFile(filepath.Join(perpetualDir, LLMRawLogFile), str)
	}
	return logFunc
}

func RotateLLMRawLogFile(perpetualDir string) error {
	logFilePath := filepath.Join(perpetualDir, LLMRawLogFile)
	return utils.RotateFiles(logFilePath, LLMRawLogFileRotationCount)
}
