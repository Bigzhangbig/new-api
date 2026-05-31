package openaicompat

import (
	"github.com/QuantumNous/new-api/setting/model_setting"
)

// PolicyDecision represents the result of a policy evaluation
type PolicyDecision struct {
	ShouldConvert bool
	MatchedRule   string
	FallbackMode  string
}

// ShouldChatCompletionsUseResponsesPolicy evaluates the policy and returns a decision
func ShouldChatCompletionsUseResponsesPolicy(policy model_setting.ChatCompletionsToResponsesPolicy, channelID int, channelType int, model string) bool {
	decision := EvaluateChatCompletionsToResponsesPolicy(policy, channelID, channelType, model)
	return decision.ShouldConvert
}

// EvaluateChatCompletionsToResponsesPolicy evaluates the policy and returns a detailed decision
func EvaluateChatCompletionsToResponsesPolicy(policy model_setting.ChatCompletionsToResponsesPolicy, channelID int, channelType int, model string) PolicyDecision {
	if !policy.Enabled {
		return PolicyDecision{ShouldConvert: false, FallbackMode: policy.FallbackMode}
	}

	// Check rules first (higher priority)
	rules := model_setting.GetChatCompletionsToResponsesPolicyRules(&policy)
	for _, rule := range rules {
		if rule.Match(channelID, channelType, model) {
			return PolicyDecision{
				ShouldConvert: rule.Action == "enable",
				MatchedRule:   rule.ID,
				FallbackMode:  policy.FallbackMode,
			}
		}
	}

	// Check channel-level settings
	if !policy.IsChannelEnabled(channelID, channelType) {
		return PolicyDecision{ShouldConvert: false, FallbackMode: policy.FallbackMode}
	}

	// If no model patterns specified, match all models
	if len(policy.ModelPatterns) == 0 {
		return PolicyDecision{ShouldConvert: true, FallbackMode: policy.FallbackMode}
	}

	// Check model patterns
	if matchAnyRegex(policy.ModelPatterns, model) {
		return PolicyDecision{ShouldConvert: true, FallbackMode: policy.FallbackMode}
	}

	return PolicyDecision{ShouldConvert: false, FallbackMode: policy.FallbackMode}
}

func ShouldChatCompletionsUseResponsesGlobal(channelID int, channelType int, model string) bool {
	return ShouldChatCompletionsUseResponsesPolicy(
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy,
		channelID,
		channelType,
		model,
	)
}

// ShouldResponsesUseChatCompletionsPolicy evaluates the policy and returns a decision
func ShouldResponsesUseChatCompletionsPolicy(policy model_setting.ResponsesToChatCompletionsPolicy, channelID int, channelType int, model string) bool {
	decision := EvaluateResponsesToChatCompletionsPolicy(policy, channelID, channelType, model)
	return decision.ShouldConvert
}

// EvaluateResponsesToChatCompletionsPolicy evaluates the policy and returns a detailed decision
func EvaluateResponsesToChatCompletionsPolicy(policy model_setting.ResponsesToChatCompletionsPolicy, channelID int, channelType int, model string) PolicyDecision {
	if !policy.Enabled {
		return PolicyDecision{ShouldConvert: false, FallbackMode: policy.FallbackMode}
	}

	// Check rules first (higher priority)
	rules := model_setting.GetResponsesToChatCompletionsPolicyRules(&policy)
	for _, rule := range rules {
		if rule.Match(channelID, channelType, model) {
			return PolicyDecision{
				ShouldConvert: rule.Action == "enable",
				MatchedRule:   rule.ID,
				FallbackMode:  policy.FallbackMode,
			}
		}
	}

	// Check channel-level settings
	if !policy.IsChannelEnabled(channelID, channelType) {
		return PolicyDecision{ShouldConvert: false, FallbackMode: policy.FallbackMode}
	}

	// If no model patterns specified, match all models
	if len(policy.ModelPatterns) == 0 {
		return PolicyDecision{ShouldConvert: true, FallbackMode: policy.FallbackMode}
	}

	// Check model patterns
	if matchAnyRegex(policy.ModelPatterns, model) {
		return PolicyDecision{ShouldConvert: true, FallbackMode: policy.FallbackMode}
	}

	return PolicyDecision{ShouldConvert: false, FallbackMode: policy.FallbackMode}
}

func ShouldResponsesUseChatCompletionsGlobal(channelID int, channelType int, model string) bool {
	return ShouldResponsesUseChatCompletionsPolicy(
		model_setting.GetGlobalSettings().ResponsesToChatCompletionsPolicy,
		channelID,
		channelType,
		model,
	)
}
