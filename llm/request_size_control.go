package llm

import (
	"flag"
	"sync"
)

const MaxRequestSizeFlagName = "nr"
const MaxRequestSizeFlagHelp = "Temporarily disable the LLM request size limits configured with the " +
	"*_MAX_REQUEST_SIZE and *_MAX_REQUEST_SIZE_OP_* environment variables. " +
	"The override is process-wide, applies to the current run only and is never saved to any config file"

var requestSizeOverrideLock sync.Mutex
var requestSizeOverrideDisabled bool

func SetMaxRequestSizeLimitDisabled(disabled bool) {
	requestSizeOverrideLock.Lock()
	defer requestSizeOverrideLock.Unlock()
	requestSizeOverrideDisabled = disabled
}

func IsMaxRequestSizeLimitDisabled() bool {
	requestSizeOverrideLock.Lock()
	defer requestSizeOverrideLock.Unlock()
	return requestSizeOverrideDisabled
}

func ClearMaxRequestSizeLimitOverride() {
	SetMaxRequestSizeLimitDisabled(false)
}

func RegisterMaxRequestSizeFlag(flags *flag.FlagSet, target *bool) {
	if flags == nil || target == nil {
		return
	}
	flags.BoolVar(target, MaxRequestSizeFlagName, false, MaxRequestSizeFlagHelp)
}
