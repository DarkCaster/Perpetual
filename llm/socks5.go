package llm

import (
	"fmt"
	"net/http"

	"github.com/DarkCaster/Perpetual/langchaingo/httputil"
	"github.com/DarkCaster/Perpetual/utils"
)

// newSOCKS5TransportFromEnv reads the proxy settings for a provider profile.
// A nil transport and nil error mean that no SOCKS5 proxy is configured.
func newSOCKS5TransportFromEnv(prefix string, debug *llmDebug) (http.RoundTripper, error) {
	addrVarName := prefix + "_SOCKS5_ADDR"
	authVarName := prefix + "_SOCKS5_AUTH"

	addrVar, err := utils.GetEnvString(addrVarName)
	if err != nil {
		return nil, nil
	}
	authVar, _ := utils.GetEnvString(authVarName)

	transport, err := httputil.NewSOCKS5Transport(httputil.SOCKS5Config{Addr: addrVar, Auth: authVar})
	if err != nil {
		return nil, fmt.Errorf("invalid SOCKS5 configuration (%s, %s): %w", addrVarName, authVarName, err)
	}

	if debug != nil {
		debug.Add("proxy", "socks5")
	}
	return transport, nil
}
