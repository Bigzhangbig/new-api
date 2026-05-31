package openaicompat

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/model_setting"
)

func TestShouldChatCompletionsUseResponsesPolicyComprehensive(t *testing.T) {
	tests := []struct {
		name        string
		policy      model_setting.ChatCompletionsToResponsesPolicy
		channelID   int
		channelType int
		model       string
		want        bool
	}{
		// --- Disabled policy ---
		{
			name: "policy disabled returns false",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:     false,
				AllChannels: true,
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Enabled, no rules ---
		{
			name: "enabled, all channels, no model patterns matches all",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:     true,
				AllChannels: true,
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, all channels, no model patterns, any model",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:     true,
				AllChannels: true,
			},
			channelID:   1,
			channelType: 1,
			model:       "claude-3-opus",
			want:        true,
		},

		// --- Enabled, specific channel IDs ---
		{
			name: "enabled, channel ID matches",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:    true,
				ChannelIDs: []int{1, 2, 3},
			},
			channelID:   2,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, channel ID does not match",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:    true,
				ChannelIDs: []int{1, 2, 3},
			},
			channelID:   4,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "enabled, channel ID 0 with channel IDs specified",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:    true,
				ChannelIDs: []int{1, 2},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Enabled, specific channel types ---
		{
			name: "enabled, channel type matches",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:      true,
				ChannelTypes: []int{10, 20},
			},
			channelID:   0,
			channelType: 10,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, channel type does not match",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:      true,
				ChannelTypes: []int{10, 20},
			},
			channelID:   0,
			channelType: 30,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "enabled, channel type 0 with channel types specified",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:      true,
				ChannelTypes: []int{10, 20},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Enabled, model patterns ---
		{
			name: "enabled, all channels, matching model pattern",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"^gpt-4o$", "^gpt-4o-mini$"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, all channels, non-matching model pattern",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"^gpt-4o$", "^gpt-4o-mini$"},
			},
			channelID:   1,
			channelType: 1,
			model:       "claude-3-opus",
			want:        false,
		},
		{
			name: "enabled, model patterns with wildcard",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{".*"},
			},
			channelID:   1,
			channelType: 1,
			model:       "any-model-name",
			want:        true,
		},
		{
			name: "enabled, invalid model pattern skipped, valid one matches",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"[invalid", "gpt-4o"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, invalid model pattern skipped, valid one does not match",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"[invalid", "claude-.*"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "enabled, all invalid model patterns",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"[invalid", "(unclosed"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Channel ID + model patterns combined ---
		{
			name: "channel ID matches but model does not",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				ChannelIDs:    []int{1},
				ModelPatterns: []string{"^claude-.*"},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "both channel ID and model match",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled:       true,
				ChannelIDs:    []int{1},
				ModelPatterns: []string{"^gpt-.*"},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},

		// --- Rules ---
		{
			name: "rule with enable action matches",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:          "rule-1",
						Priority:    10,
						Enabled:     true,
						ChannelIDs:  []int{1},
						Action:      "enable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule with disable action matches",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				AllChannels: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:          "rule-1",
						Priority:    10,
						Enabled:     true,
						ChannelIDs:  []int{1},
						Action:      "disable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "disabled rule is skipped",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				AllChannels: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:          "rule-1",
						Priority:    10,
						Enabled:     false,
						ChannelIDs:  []int{1},
						Action:      "disable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "higher priority rule wins",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:          "rule-low",
						Priority:    1,
						Enabled:     true,
						Action:      "disable",
					},
					{
						ID:          "rule-high",
						Priority:    100,
						Enabled:     true,
						Action:      "enable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule matches by channel type",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:           "rule-type",
						Priority:     10,
						Enabled:      true,
						ChannelTypes: []int{20},
						Action:       "enable",
					},
				},
			},
			channelID:   0,
			channelType: 20,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule matches by model pattern",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:            "rule-model",
						Priority:      10,
						Enabled:       true,
						ModelPatterns: []string{"^gpt-4o$"},
						Action:        "enable",
					},
				},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule model pattern does not match",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				AllChannels: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:            "rule-model",
						Priority:      10,
						Enabled:       true,
						ModelPatterns: []string{"^claude-.*"},
						Action:        "enable",
					},
				},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        true, // rule doesn't match, falls through to channel-level which has AllChannels=true
		},
		{
			name: "rule with channel ID that does not match",
			policy: model_setting.ChatCompletionsToResponsesPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:         "rule-wrong-channel",
						Priority:   10,
						Enabled:    true,
						ChannelIDs: []int{999},
						Action:     "disable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        false, // rule doesn't match, no channels enabled
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShouldChatCompletionsUseResponsesPolicy(tt.policy, tt.channelID, tt.channelType, tt.model)
			if got != tt.want {
				t.Errorf("ShouldChatCompletionsUseResponsesPolicy() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestShouldResponsesUseChatCompletionsPolicyComprehensive(t *testing.T) {
	tests := []struct {
		name        string
		policy      model_setting.ResponsesToChatCompletionsPolicy
		channelID   int
		channelType int
		model       string
		want        bool
	}{
		// --- Disabled policy ---
		{
			name: "policy disabled returns false",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:     false,
				AllChannels: true,
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Enabled, no rules ---
		{
			name: "enabled, all channels, no model patterns matches all",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, all channels, no model patterns, any model",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
			},
			channelID:   1,
			channelType: 1,
			model:       "claude-3-opus",
			want:        true,
		},

		// --- Enabled, specific channel IDs ---
		{
			name: "enabled, channel ID matches",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:    true,
				ChannelIDs: []int{1, 2, 3},
			},
			channelID:   2,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, channel ID does not match",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:    true,
				ChannelIDs: []int{1, 2, 3},
			},
			channelID:   4,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "enabled, channel ID 0 with channel IDs specified",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:    true,
				ChannelIDs: []int{1, 2},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Enabled, specific channel types ---
		{
			name: "enabled, channel type matches",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:      true,
				ChannelTypes: []int{10, 20},
			},
			channelID:   0,
			channelType: 10,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, channel type does not match",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:      true,
				ChannelTypes: []int{10, 20},
			},
			channelID:   0,
			channelType: 30,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "enabled, channel type 0 with channel types specified",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:      true,
				ChannelTypes: []int{10, 20},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Enabled, model patterns ---
		{
			name: "enabled, all channels, matching model pattern",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"^gpt-4o$", "^gpt-4o-mini$"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, all channels, non-matching model pattern",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"^gpt-4o$", "^gpt-4o-mini$"},
			},
			channelID:   1,
			channelType: 1,
			model:       "claude-3-opus",
			want:        false,
		},
		{
			name: "enabled, model patterns with wildcard",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{".*"},
			},
			channelID:   1,
			channelType: 1,
			model:       "any-model-name",
			want:        true,
		},
		{
			name: "enabled, invalid model pattern skipped, valid one matches",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"[invalid", "gpt-4o"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "enabled, all invalid model patterns",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				AllChannels:   true,
				ModelPatterns: []string{"[invalid", "(unclosed"},
			},
			channelID:   1,
			channelType: 1,
			model:       "gpt-4o",
			want:        false,
		},

		// --- Channel ID + model patterns combined ---
		{
			name: "channel ID matches but model does not",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				ChannelIDs:    []int{1},
				ModelPatterns: []string{"^claude-.*"},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "both channel ID and model match",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:       true,
				ChannelIDs:    []int{1},
				ModelPatterns: []string{"^gpt-.*"},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},

		// --- Rules ---
		{
			name: "rule with enable action matches",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:         "rule-1",
						Priority:   10,
						Enabled:    true,
						ChannelIDs: []int{1},
						Action:     "enable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule with disable action matches",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:         "rule-1",
						Priority:   10,
						Enabled:    true,
						ChannelIDs: []int{1},
						Action:     "disable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        false,
		},
		{
			name: "disabled rule is skipped",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:         "rule-1",
						Priority:   10,
						Enabled:    false,
						ChannelIDs: []int{1},
						Action:     "disable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "higher priority rule wins",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:       "rule-low",
						Priority: 1,
						Enabled:  true,
						Action:   "disable",
					},
					{
						ID:       "rule-high",
						Priority: 100,
						Enabled:  true,
						Action:   "enable",
					},
				},
			},
			channelID:   1,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule matches by channel type",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:           "rule-type",
						Priority:     10,
						Enabled:      true,
						ChannelTypes: []int{20},
						Action:       "enable",
					},
				},
			},
			channelID:   0,
			channelType: 20,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule matches by model pattern",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:            "rule-model",
						Priority:      10,
						Enabled:       true,
						ModelPatterns: []string{"^gpt-4o$"},
						Action:        "enable",
					},
				},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        true,
		},
		{
			name: "rule model pattern does not match, falls through to channel level",
			policy: model_setting.ResponsesToChatCompletionsPolicy{
				Enabled:     true,
				AllChannels: true,
				Rules: []model_setting.PolicyRule{
					{
						ID:            "rule-model",
						Priority:      10,
						Enabled:       true,
						ModelPatterns: []string{"^claude-.*"},
						Action:        "enable",
					},
				},
			},
			channelID:   0,
			channelType: 0,
			model:       "gpt-4o",
			want:        true, // rule doesn't match, falls through to channel-level AllChannels
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShouldResponsesUseChatCompletionsPolicy(tt.policy, tt.channelID, tt.channelType, tt.model)
			if got != tt.want {
				t.Errorf("ShouldResponsesUseChatCompletionsPolicy() = %v, want %v", got, tt.want)
			}
		})
	}
}
