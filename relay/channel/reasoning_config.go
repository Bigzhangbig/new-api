package channel

import (
	channelconstant "github.com/QuantumNous/new-api/constant"
)

// ProviderReasoningConfig describes how a provider handles reasoning/thinking parameters.
// ThinkingParam controls how thinking is enabled/disabled in the request.
// EffortParam controls where the effort level is placed.
// EffortValueMode controls how effort values are mapped.
// OutputFormat controls how reasoning content appears in the response.
type ProviderReasoningConfig struct {
	SupportsThinking bool
	SupportsEffort   bool
	ThinkingParam    string // "thinking" | "enable_thinking" | "reasoning_split" | "none"
	EffortParam      string // "reasoning_effort" | "reasoning.effort" | "none"
	EffortValueMode  string // "deepseek" | "openrouter" | "low_high" | "openai" | "none"
	OutputFormat     string // "reasoning_content" | "reasoning" | "reasoning_details" | "auto"
}

var providerReasoningConfigs = map[int]*ProviderReasoningConfig{
	// DeepSeek: thinking={type}, reasoning_effort, output=reasoning_content, effort=deepseek (none/low/medium/high)
	channelconstant.ChannelTypeDeepSeek: {
		SupportsThinking: true,
		SupportsEffort:   true,
		ThinkingParam:    "thinking",
		EffortParam:      "reasoning_effort",
		EffortValueMode:  "deepseek",
		OutputFormat:     "reasoning_content",
	},
	// Moonshot/Kimi: thinking={type}, no effort, output=reasoning_content
	channelconstant.ChannelTypeMoonshot: {
		SupportsThinking: true,
		SupportsEffort:   false,
		ThinkingParam:    "thinking",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "reasoning_content",
	},
	// GLM/Zhipu: thinking={type}, no effort, output=reasoning_content
	channelconstant.ChannelTypeZhipu: {
		SupportsThinking: true,
		SupportsEffort:   false,
		ThinkingParam:    "thinking",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "reasoning_content",
	},
	// GLM/Zhipu v4: thinking={type}, no effort, output=reasoning_content
	channelconstant.ChannelTypeZhipu_v4: {
		SupportsThinking: true,
		SupportsEffort:   false,
		ThinkingParam:    "thinking",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "reasoning_content",
	},
	// Qwen/DashScope/Ali: enable_thinking=bool, no effort, output=reasoning_content
	channelconstant.ChannelTypeAli: {
		SupportsThinking: true,
		SupportsEffort:   false,
		ThinkingParam:    "enable_thinking",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "reasoning_content",
	},
	// MiniMax: reasoning_split=bool, no effort, output=reasoning_details
	channelconstant.ChannelTypeMiniMax: {
		SupportsThinking: true,
		SupportsEffort:   false,
		ThinkingParam:    "reasoning_split",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "reasoning_details",
	},
	// SiliconFlow: enable_thinking=bool, no effort, output=reasoning_content
	channelconstant.ChannelTypeSiliconFlow: {
		SupportsThinking: true,
		SupportsEffort:   false,
		ThinkingParam:    "enable_thinking",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "reasoning_content",
	},
	// OpenRouter: reasoning={enabled,effort}, no thinking param, output=auto
	channelconstant.ChannelTypeOpenRouter: {
		SupportsThinking: false,
		SupportsEffort:   true,
		ThinkingParam:    "none",
		EffortParam:      "reasoning_nested",
		EffortValueMode:  "low_high",
		OutputFormat:     "auto",
	},
	// xAI: reasoning_effort, no thinking param, output=reasoning_content
	channelconstant.ChannelTypeXai: {
		SupportsThinking: false,
		SupportsEffort:   true,
		ThinkingParam:    "none",
		EffortParam:      "reasoning_effort",
		EffortValueMode:  "low_high",
		OutputFormat:     "reasoning_content",
	},
	// MiMo: no thinking param, native <think> tag reasoning, output=think_tags
	channelconstant.ChannelTypeMiMo: {
		SupportsThinking: false,
		SupportsEffort:   false,
		ThinkingParam:    "none",
		EffortParam:      "none",
		EffortValueMode:  "none",
		OutputFormat:     "think_tags",
	},
	// VolcEngine (DeepSeek via Volcano): thinking={type}, reasoning_effort, output=reasoning_content
	channelconstant.ChannelTypeVolcEngine: {
		SupportsThinking: true,
		SupportsEffort:   true,
		ThinkingParam:    "thinking",
		EffortParam:      "reasoning_effort",
		EffortValueMode:  "deepseek",
		OutputFormat:     "reasoning_content",
	},
}

// defaultOpenAIConfig is the fallback for unknown or OpenAI-compatible providers.
var defaultOpenAIConfig = &ProviderReasoningConfig{
	SupportsThinking: false,
	SupportsEffort:   true,
	ThinkingParam:    "none",
	EffortParam:      "reasoning_effort",
	EffortValueMode:  "openai",
	OutputFormat:     "auto",
}

// GetProviderReasoningConfig returns the reasoning config for a given channel type.
// Unknown channel types fall back to the default OpenAI-compatible config.
func GetProviderReasoningConfig(channelType int) *ProviderReasoningConfig {
	if cfg, ok := providerReasoningConfigs[channelType]; ok {
		return cfg
	}
	return defaultOpenAIConfig
}
