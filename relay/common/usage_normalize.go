package common

import "github.com/QuantumNous/new-api/dto"

// NormalizeUsage ensures that usage token fields are consistent:
// PromptTokens <-> InputTokens and CompletionTokens <-> OutputTokens
// are kept in sync (whichever is set is propagated to the other),
// and TotalTokens is computed if missing.
func NormalizeUsage(usage *dto.Usage) {
	if usage.InputTokens == 0 {
		usage.InputTokens = usage.PromptTokens
	}
	if usage.PromptTokens == 0 {
		usage.PromptTokens = usage.InputTokens
	}
	if usage.OutputTokens == 0 {
		usage.OutputTokens = usage.CompletionTokens
	}
	if usage.CompletionTokens == 0 {
		usage.CompletionTokens = usage.OutputTokens
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
}
