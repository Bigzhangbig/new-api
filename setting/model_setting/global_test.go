package model_setting

import (
	"testing"
)

func TestPolicyRuleMatchUsesCompiledCache(t *testing.T) {
	rule := PolicyRule{
		ID:            "cache-test",
		Enabled:       true,
		Action:        "enable",
		ModelPatterns: []string{"^gpt-.*", "claude-.*"},
	}

	// Before Validate(), compiledPatterns should be nil — Match should
	// still work via lazy compilation and cache the result.
	if got := rule.Match(0, 0, "gpt-4"); !got {
		t.Fatal("Match() should work without prior Validate()")
	}
	if len(rule.compiledPatterns) != 2 {
		t.Fatal("Match() should cache compiled patterns after lazy compilation")
	}

	// After Validate(), compiledPatterns should be populated.
	if err := rule.Validate(); err != nil {
		t.Fatalf("Validate() failed: %v", err)
	}
	if len(rule.compiledPatterns) != 2 {
		t.Fatalf("expected 2 compiled patterns, got %d", len(rule.compiledPatterns))
	}

	// Match should use the cached patterns.
	if got := rule.Match(0, 0, "gpt-4o"); !got {
		t.Fatal("expected match for gpt-4o")
	}
	if got := rule.Match(0, 0, "claude-3-opus"); !got {
		t.Fatal("expected match for claude-3-opus")
	}
	if got := rule.Match(0, 0, "gemini-pro"); got {
		t.Fatal("should not match gemini-pro")
	}
}

func TestPolicyRuleCompiledCacheSurvivesCopy(t *testing.T) {
	original := PolicyRule{
		ID:            "copy-test",
		Enabled:       true,
		Action:        "enable",
		ModelPatterns: []string{"gpt-.*"},
	}
	if err := original.Validate(); err != nil {
		t.Fatalf("Validate() failed: %v", err)
	}

	// copy (as happens in GetChatCompletionsToResponsesPolicyRules)
	copied := original
	// The slice header is copied, so the underlying []*regexp.Regexp is shared.
	if len(copied.compiledPatterns) != 1 {
		t.Fatal("copied rule should share compiled patterns")
	}
	if got := copied.Match(0, 0, "gpt-4"); !got {
		t.Fatal("copied rule should still match")
	}
}

func TestPolicyRuleValidate(t *testing.T) {
	tests := []struct {
		name    string
		rule    PolicyRule
		wantErr bool
	}{
		{
			name: "valid rule with enable action",
			rule: PolicyRule{
				ID:       "test-rule-1",
				Priority: 10,
				Enabled:  true,
				Action:   "enable",
			},
			wantErr: false,
		},
		{
			name: "valid rule with disable action",
			rule: PolicyRule{
				ID:       "test-rule-2",
				Priority: 5,
				Enabled:  true,
				Action:   "disable",
			},
			wantErr: false,
		},
		{
			name: "valid rule with fallback action",
			rule: PolicyRule{
				ID:       "test-rule-3",
				Priority: 1,
				Enabled:  true,
				Action:   "fallback",
			},
			wantErr: false,
		},
		{
			name: "invalid rule - missing ID",
			rule: PolicyRule{
				Priority: 10,
				Enabled:  true,
				Action:   "enable",
			},
			wantErr: true,
		},
		{
			name: "invalid rule - missing action",
			rule: PolicyRule{
				ID:       "test-rule-4",
				Priority: 10,
				Enabled:  true,
			},
			wantErr: true,
		},
		{
			name: "invalid rule - invalid action",
			rule: PolicyRule{
				ID:       "test-rule-5",
				Priority: 10,
				Enabled:  true,
				Action:   "invalid",
			},
			wantErr: true,
		},
		{
			name: "invalid rule - invalid regex pattern",
			rule: PolicyRule{
				ID:           "test-rule-6",
				Priority:     10,
				Enabled:      true,
				Action:       "enable",
				ModelPatterns: []string{"[invalid"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.rule.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("PolicyRule.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPolicyRuleMatch(t *testing.T) {
	tests := []struct {
		name        string
		rule        PolicyRule
		channelID   int
		channelType int
		model       string
		want        bool
	}{
		{
			name: "disabled rule does not match",
			rule: PolicyRule{
				ID:      "test-rule",
				Enabled: false,
				Action:  "enable",
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4",
			want:        false,
		},
		{
			name: "rule with no conditions matches all",
			rule: PolicyRule{
				ID:      "test-rule",
				Enabled: true,
				Action:  "enable",
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4",
			want:        true,
		},
		{
			name: "rule matches by channel ID",
			rule: PolicyRule{
				ID:         "test-rule",
				Enabled:    true,
				Action:     "enable",
				ChannelIDs: []int{1, 2, 3},
			},
			channelID:   2,
			channelType: 1,
			model:       "gpt-4",
			want:        true,
		},
		{
			name: "rule does not match by channel ID",
			rule: PolicyRule{
				ID:         "test-rule",
				Enabled:    true,
				Action:     "enable",
				ChannelIDs: []int{1, 2, 3},
			},
			channelID:   4,
			channelType: 1,
			model:       "gpt-4",
			want:        false,
		},
		{
			name: "rule matches by channel type",
			rule: PolicyRule{
				ID:           "test-rule",
				Enabled:      true,
				Action:       "enable",
				ChannelTypes: []int{1, 2},
			},
			channelID:   1,
			channelType: 2,
			model:       "gpt-4",
			want:        true,
		},
		{
			name: "rule does not match by channel type",
			rule: PolicyRule{
				ID:           "test-rule",
				Enabled:      true,
				Action:       "enable",
				ChannelTypes: []int{1, 2},
			},
			channelID:   1,
			channelType: 3,
			model:       "gpt-4",
			want:        false,
		},
		{
			name: "rule matches by model pattern",
			rule: PolicyRule{
				ID:           "test-rule",
				Enabled:      true,
				Action:       "enable",
				ModelPatterns: []string{"gpt-.*"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4",
			want:        true,
		},
		{
			name: "rule does not match by model pattern",
			rule: PolicyRule{
				ID:           "test-rule",
				Enabled:      true,
				Action:       "enable",
				ModelPatterns: []string{"gpt-.*"},
			},
			channelID:   1,
			channelType: 1,
			model:       "claude-3",
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.rule.Match(tt.channelID, tt.channelType, tt.model)
			if got != tt.want {
				t.Errorf("PolicyRule.Match() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestChatCompletionsToResponsesPolicyValidate(t *testing.T) {
	tests := []struct {
		name    string
		policy  ChatCompletionsToResponsesPolicy
		wantErr bool
	}{
		{
			name: "valid policy",
			policy: ChatCompletionsToResponsesPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "error",
			},
			wantErr: false,
		},
		{
			name: "valid policy with rules",
			policy: ChatCompletionsToResponsesPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "error",
				Rules: []PolicyRule{
					{
						ID:       "rule-1",
						Priority: 10,
						Enabled:  true,
						Action:   "enable",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "invalid policy - invalid regex",
			policy: ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				FallbackMode:  "error",
				ModelPatterns: []string{"[invalid"},
			},
			wantErr: true,
		},
		{
			name: "invalid policy - invalid fallback mode",
			policy: ChatCompletionsToResponsesPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "invalid",
			},
			wantErr: true,
		},
		{
			name: "invalid policy - invalid rule",
			policy: ChatCompletionsToResponsesPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "error",
				Rules: []PolicyRule{
					{
						ID:       "",
						Priority: 10,
						Enabled:  true,
						Action:   "enable",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.policy.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("ChatCompletionsToResponsesPolicy.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestResponsesToChatCompletionsPolicyValidate(t *testing.T) {
	tests := []struct {
		name    string
		policy  ResponsesToChatCompletionsPolicy
		wantErr bool
	}{
		{
			name: "valid policy",
			policy: ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "error",
			},
			wantErr: false,
		},
		{
			name: "valid policy with rules",
			policy: ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "error",
				Rules: []PolicyRule{
					{
						ID:       "rule-1",
						Priority: 10,
						Enabled:  true,
						Action:   "enable",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "invalid policy - invalid regex",
			policy: ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				AllChannels:   true,
				FallbackMode:  "error",
				ModelPatterns: []string{"[invalid"},
			},
			wantErr: true,
		},
		{
			name: "invalid policy - invalid fallback mode",
			policy: ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "invalid",
			},
			wantErr: true,
		},
		{
			name: "invalid policy - invalid rule",
			policy: ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				FallbackMode: "error",
				Rules: []PolicyRule{
					{
						ID:       "",
						Priority: 10,
						Enabled:  true,
						Action:   "enable",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.policy.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("ResponsesToChatCompletionsPolicy.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGlobalSettingsValidate(t *testing.T) {
	tests := []struct {
		name    string
		settings GlobalSettings
		wantErr bool
	}{
		{
			name: "valid settings",
			settings: GlobalSettings{
				PassThroughRequestEnabled: false,
				ChatCompletionsToResponsesPolicy: ChatCompletionsToResponsesPolicy{
					Enabled:     true,
					AllChannels: true,
					FallbackMode: "error",
				},
				ResponsesToChatCompletionsPolicy: ResponsesToChatCompletionsPolicy{
					Enabled:     true,
					AllChannels: true,
					FallbackMode: "error",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid settings - chat completions policy invalid",
			settings: GlobalSettings{
				PassThroughRequestEnabled: false,
				ChatCompletionsToResponsesPolicy: ChatCompletionsToResponsesPolicy{
					Enabled:     true,
					AllChannels: true,
					FallbackMode: "invalid",
				},
				ResponsesToChatCompletionsPolicy: ResponsesToChatCompletionsPolicy{
					Enabled:     true,
					AllChannels: true,
					FallbackMode: "error",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid settings - responses policy invalid",
			settings: GlobalSettings{
				PassThroughRequestEnabled: false,
				ChatCompletionsToResponsesPolicy: ChatCompletionsToResponsesPolicy{
					Enabled:     true,
					AllChannels: true,
					FallbackMode: "error",
				},
				ResponsesToChatCompletionsPolicy: ResponsesToChatCompletionsPolicy{
					Enabled:     true,
					AllChannels: true,
					FallbackMode: "invalid",
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.settings.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("GlobalSettings.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetPolicyRules(t *testing.T) {
	policy := ChatCompletionsToResponsesPolicy{
		Enabled:     true,
		AllChannels: true,
		FallbackMode: "error",
		Rules: []PolicyRule{
			{ID: "low", Priority: 1, Enabled: true, Action: "enable"},
			{ID: "high", Priority: 10, Enabled: true, Action: "disable"},
			{ID: "medium", Priority: 5, Enabled: true, Action: "enable"},
		},
	}

	rules := GetChatCompletionsToResponsesPolicyRules(&policy)
	if len(rules) != 3 {
		t.Errorf("GetChatCompletionsToResponsesPolicyRules() returned %d rules, want 3", len(rules))
	}

	// Check that rules are sorted by priority (descending)
	if rules[0].ID != "high" || rules[0].Priority != 10 {
		t.Errorf("First rule should be 'high' with priority 10, got %s with priority %d", rules[0].ID, rules[0].Priority)
	}
	if rules[1].ID != "medium" || rules[1].Priority != 5 {
		t.Errorf("Second rule should be 'medium' with priority 5, got %s with priority %d", rules[1].ID, rules[1].Priority)
	}
	if rules[2].ID != "low" || rules[2].Priority != 1 {
		t.Errorf("Third rule should be 'low' with priority 1, got %s with priority %d", rules[2].ID, rules[2].Priority)
	}
}

func TestGetResponsesToChatCompletionsPolicyRules(t *testing.T) {
	policy := ResponsesToChatCompletionsPolicy{
		Enabled:     true,
		AllChannels: true,
		FallbackMode: "error",
		Rules: []PolicyRule{
			{ID: "low", Priority: 1, Enabled: true, Action: "enable"},
			{ID: "high", Priority: 10, Enabled: true, Action: "disable"},
			{ID: "medium", Priority: 5, Enabled: true, Action: "enable"},
		},
	}

	rules := GetResponsesToChatCompletionsPolicyRules(&policy)
	if len(rules) != 3 {
		t.Errorf("GetResponsesToChatCompletionsPolicyRules() returned %d rules, want 3", len(rules))
	}

	// Check that rules are sorted by priority (descending)
	if rules[0].ID != "high" || rules[0].Priority != 10 {
		t.Errorf("First rule should be 'high' with priority 10, got %s with priority %d", rules[0].ID, rules[0].Priority)
	}
	if rules[1].ID != "medium" || rules[1].Priority != 5 {
		t.Errorf("Second rule should be 'medium' with priority 5, got %s with priority %d", rules[1].ID, rules[1].Priority)
	}
	if rules[2].ID != "low" || rules[2].Priority != 1 {
		t.Errorf("Third rule should be 'low' with priority 1, got %s with priority %d", rules[2].ID, rules[2].Priority)
	}
}

// BenchmarkPolicyRuleMatchWithCache benchmarks Match() after Validate()
// (uses pre-compiled regexp cache).
func BenchmarkPolicyRuleMatchWithCache(b *testing.B) {
	rule := PolicyRule{
		ID:            "bench-cached",
		Enabled:       true,
		Action:        "enable",
		ModelPatterns: []string{"^gpt-4.*", "claude-.*-opus", "gemini-.*"},
	}
	if err := rule.Validate(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rule.Match(1, 1, "gpt-4o")
	}
}

// BenchmarkPolicyRuleMatchWithoutCache benchmarks the old behaviour:
// Match() calls regexp.Compile on every invocation (no prior Validate).
func BenchmarkPolicyRuleMatchWithoutCache(b *testing.B) {
	rule := PolicyRule{
		ID:            "bench-uncached",
		Enabled:       true,
		Action:        "enable",
		ModelPatterns: []string{"^gpt-4.*", "claude-.*-opus", "gemini-.*"},
	}
	// Deliberately skip Validate() to simulate the old hot-path.
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rule.Match(1, 1, "gpt-4o")
	}
}
