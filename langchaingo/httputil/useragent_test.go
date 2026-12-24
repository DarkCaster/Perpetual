package httputil

import (
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/DarkCaster/Perpetual/assert"
)

func TestUserAgent(t *testing.T) {
	ua := UserAgent()

	// Check that User-Agent is not empty
	assert.True(t, ua != "")

	// Check that it contains expected components
	assert.True(t, strings.Contains(ua, "langchaingo/"))
	assert.True(t, strings.Contains(ua, "Go/"+runtime.Version()))
	assert.True(t, strings.Contains(ua, runtime.GOOS))
	assert.True(t, strings.Contains(ua, runtime.GOARCH))

	// Verify format includes parentheses for OS/arch
	assert.True(t, strings.Contains(ua, "("+runtime.GOOS+" "+runtime.GOARCH+")"))

	// Verify it doesn't have extra spaces
	assert.False(t, strings.Contains(ua, "  "))

	// Check that subsequent calls return the same value (cached)
	ua2 := UserAgent()
	assert.Equal(t, ua, ua2)
}

func TestUserAgentFormat(t *testing.T) {
	ua := UserAgent()

	// Check that User-Agent contains expected format
	assert.True(t, strings.Contains(ua, "langchaingo/"))
	assert.True(t, strings.Contains(ua, "Go/"))

	rxMatch := func(rx, target string) bool {
		testRx := regexp.MustCompile(rx)
		return testRx.Match(([]byte)(target))
	}

	// Check Go version format
	assert.True(t, rxMatch(`Go/go\d+\.\d+(\.\d+)?`, ua), "Should contain valid Go version")
	// Check OS/arch format - should end with "(OS ARCH)"
	assert.True(t, rxMatch(`\([a-z0-9]+ [a-z0-9_]+\)$`, ua), "Should end with '(OS ARCH)' format")
}

func TestUserAgentComponents(t *testing.T) {
	tests := []struct {
		name     string
		contains []string
	}{
		{
			name: "contains langchaingo version",
			contains: []string{
				"langchaingo/",
			},
		},
		{
			name: "contains Go version",
			contains: []string{
				"Go/" + runtime.Version(),
			},
		},
		{
			name: "contains OS and architecture",
			contains: []string{
				runtime.GOOS,
				runtime.GOARCH,
			},
		},
	}

	ua := UserAgent()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, substr := range tt.contains {
				assert.True(t, strings.Contains(ua, substr))
			}
		})
	}
}
