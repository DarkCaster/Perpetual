package llm

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestAnthropicCacheConfigEnabled(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		enabled bool
	}{
		{name: "empty", config: "", enabled: false},
		{name: "zero", config: "0", enabled: false},
		{name: "explicit", config: "1", enabled: true},
		{name: "implicit", config: "2", enabled: true},
		{name: "five-minute-ttl", config: "5m", enabled: true},
		{name: "one-hour-ttl", config: "1h", enabled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var connector LLMConnector = &AnthropicLLMConnector{
				CacheConfig: tc.config,
			}
			if got := connector.GetCachingEnabled(); got != tc.enabled {
				t.Errorf("GetCachingEnabled() for %q = %v, want %v", tc.config, got, tc.enabled)
			}
		})
	}
}

// These tests must remain serial: connector construction reads process-wide
// environment variables.
func TestAnthropicCacheConfigEnvironment(t *testing.T) {
	tests := []struct {
		name       string
		settings   map[string]string
		wantConfig string
		enabled    bool
	}{
		{
			name: "unset",
		},
		{
			name:     "empty-global",
			settings: map[string]string{"CACHE": ""},
		},
		{
			name:       "disabled-global",
			settings:   map[string]string{"CACHE": "0"},
			wantConfig: "0",
		},
		{
			name:       "explicit-global",
			settings:   map[string]string{"CACHE": "1"},
			wantConfig: "1",
			enabled:    true,
		},
		{
			name:       "implicit-global",
			settings:   map[string]string{"CACHE": "2"},
			wantConfig: "2",
			enabled:    true,
		},
		{
			name:       "ttl-global",
			settings:   map[string]string{"CACHE": "1h"},
			wantConfig: "1h",
			enabled:    true,
		},
		{
			name: "annotation-disables-global",
			settings: map[string]string{
				"CACHE":             "1",
				"CACHE_OP_ANNOTATE": "0",
			},
			wantConfig: "0",
		},
		{
			name: "annotation-enables-global",
			settings: map[string]string{
				"CACHE":             "0",
				"CACHE_OP_ANNOTATE": "1",
			},
			wantConfig: "1",
			enabled:    true,
		},
		{
			name: "annotation-overrides-mode-with-ttl",
			settings: map[string]string{
				"CACHE":             "2",
				"CACHE_OP_ANNOTATE": "1h",
			},
			wantConfig: "1h",
			enabled:    true,
		},
		{
			name: "empty-annotation-overrides-global",
			settings: map[string]string{
				"CACHE":             "1",
				"CACHE_OP_ANNOTATE": "",
			},
		},
		{
			name:       "annotation-without-global",
			settings:   map[string]string{"CACHE_OP_ANNOTATE": "1"},
			wantConfig: "1",
			enabled:    true,
		},
		{
			name: "unrelated-operation-does-not-override-global",
			settings: map[string]string{
				"CACHE":                     "0",
				"CACHE_OP_IMPLEMENT_STAGE1": "1",
			},
			wantConfig: "0",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			isolateAnthropicCacheConfigEnvironment(t)

			for suffix, value := range tc.settings {
				t.Setenv("ANTHROPIC_"+suffix, value)
			}

			connector, err := NewAnthropicLLMConnectorFromEnv(
				"",
				"annotate",
				"Test system prompt.",
				nil,
				nil,
			)
			if err != nil {
				t.Fatalf("create connector: %v", err)
			}
			if connector.CacheConfig != tc.wantConfig {
				t.Errorf("CacheConfig = %q, want %q", connector.CacheConfig, tc.wantConfig)
			}
			if got := connector.GetCachingEnabled(); got != tc.enabled {
				t.Errorf("GetCachingEnabled() = %v, want %v", got, tc.enabled)
			}
		})
	}
}

func isolateAnthropicCacheConfigEnvironment(t *testing.T) {
	t.Helper()

	// Remove inherited authentication, operation overrides, proxy settings,
	// and other provider options. An absent variable must remain distinct from
	// a variable explicitly set to an empty string.
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if !strings.HasPrefix(key, "ANTHROPIC_") {
			continue
		}
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}

	// Construction is local; these values never reach an API.
	t.Setenv("ANTHROPIC_API_KEY", "anthropic-cache-test-key")
	t.Setenv("ANTHROPIC_MODEL", "anthropic-cache-test-model")
	t.Setenv("ANTHROPIC_MAX_TOKENS", "128")
}

func TestAnthropicCacheConfigRequestControls(t *testing.T) {
	tests := []struct {
		name       string
		config     string
		allow      bool
		breakpoint int
		wantTop    map[string]string
		wantText   map[string]string
	}{
		{
			name:       "empty-leaves-request-unchanged",
			config:     "",
			allow:      true,
			breakpoint: 0,
		},
		{
			name:       "zero-leaves-request-unchanged",
			config:     "0",
			allow:      true,
			breakpoint: 0,
		},
		{
			name:       "explicit-breakpoint",
			config:     "1",
			allow:      true,
			breakpoint: 0,
			wantText:   map[string]string{"type": "ephemeral"},
		},
		{
			name:       "explicit-ttl-breakpoint",
			config:     "1h",
			allow:      true,
			breakpoint: 0,
			wantText:   map[string]string{"type": "ephemeral", "ttl": "1h"},
		},
		{
			name:       "explicit-respects-permission",
			config:     "1",
			allow:      false,
			breakpoint: 0,
		},
		{
			name:       "ttl-respects-permission",
			config:     "1h",
			allow:      false,
			breakpoint: 0,
		},
		{
			name:       "explicit-without-breakpoint",
			config:     "1",
			allow:      true,
			breakpoint: -1,
		},
		{
			name:       "ttl-without-breakpoint",
			config:     "1h",
			allow:      true,
			breakpoint: -1,
		},
		{
			name:       "out-of-range-breakpoint",
			config:     "1",
			allow:      true,
			breakpoint: 1,
		},
		{
			name:       "implicit-uses-top-level-control",
			config:     "2",
			allow:      true,
			breakpoint: 0,
			wantTop:    map[string]string{"type": "ephemeral"},
		},
		{
			// Mode 2 deliberately forces implicit caching independently of
			// the permission and breakpoint controls used by explicit mode.
			name:       "implicit-remains-forced-without-permission-or-breakpoint",
			config:     "2",
			allow:      false,
			breakpoint: -1,
			wantTop:    map[string]string{"type": "ephemeral"},
		},
	}

	newBody := func() (map[string]any, map[string]any) {
		text := map[string]any{
			"type": "text",
			"text": "Stable prompt.",
		}
		body := map[string]any{
			"model":  "anthropic-cache-test-model",
			"system": "Test system prompt.",
			"messages": []any{
				map[string]any{
					"role":    "user",
					"content": []any{text},
				},
			},
		}
		return body, text
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := newBody()
			want, wantText := newBody()
			if tc.wantTop != nil {
				want["cache_control"] = tc.wantTop
			}
			if tc.wantText != nil {
				wantText["cache_control"] = tc.wantText
			}

			manager := newAnthropicCacheManager(tc.breakpoint, tc.config, tc.allow)
			got := manager.ProcessBody(body)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("transformed request:\ngot:  %#v\nwant: %#v", got, want)
			}
		})
	}
}
