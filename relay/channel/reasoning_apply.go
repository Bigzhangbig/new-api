package channel

import (
	"encoding/json"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// ApplyReasoningToChatRequest applies provider-specific reasoning parameters to a chat request
// based on the given ProviderReasoningConfig and effort level.
func ApplyReasoningToChatRequest(config *ProviderReasoningConfig, request *dto.GeneralOpenAIRequest, effort string) {
	if config == nil || effort == "" {
		return
	}

	// Step 1: Apply thinking parameter if supported
	if config.SupportsThinking {
		applyThinkingParam(config, request, effort)
	}

	// Step 2: Apply effort parameter if supported
	if config.SupportsEffort {
		applyEffortParam(config, request, effort)
	}
}

func applyThinkingParam(config *ProviderReasoningConfig, request *dto.GeneralOpenAIRequest, effort string) {
	enabled := effort != "none"

	switch config.ThinkingParam {
	case "thinking":
		if enabled {
			request.THINKING = json.RawMessage(`{"type":"enabled"}`)
		} else {
			request.THINKING = json.RawMessage(`{"type":"disabled"}`)
		}
	case "enable_thinking":
		request.EnableThinking = json.RawMessage(boolToJSON(enabled))
	case "reasoning_split":
		request.ReasoningSplit = json.RawMessage(boolToJSON(enabled))
	}
}

func applyEffortParam(config *ProviderReasoningConfig, request *dto.GeneralOpenAIRequest, effort string) {
	mappedEffort := mapEffortValue(config.EffortValueMode, effort)

	switch config.EffortParam {
	case "reasoning_effort":
		request.ReasoningEffort = mappedEffort
	case "reasoning_nested":
		// OpenRouter format: reasoning={"enabled":true,"effort":"..."}
		if mappedEffort != "" && mappedEffort != "none" {
			reasoning := map[string]any{
				"enabled": true,
				"effort":  mappedEffort,
			}
			marshal, _ := common.Marshal(reasoning)
			request.Reasoning = marshal
		}
		request.ReasoningEffort = ""
	}
}

// mapEffortValue translates a normalized effort level to provider-specific values.
func mapEffortValue(mode, effort string) string {
	switch mode {
	case "deepseek":
		// DeepSeek only accepts high and max
		switch effort {
		case "none":
			return "none"
		case "low", "medium":
			return "high"
		case "high":
			return "high"
		case "xhigh", "max":
			return "max"
		default:
			return "high"
		}
	case "low_high":
		// xAI grok-3-mini: only low/high supported
		switch effort {
		case "low":
			return "low"
		case "medium", "high":
			return "high"
		default:
			return "low"
		}
	case "openai":
		// OpenAI standard: low/medium/high
		return effort
	default:
		return effort
	}
}

func boolToJSON(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
