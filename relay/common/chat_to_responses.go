package common

import (
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// ExtractProxyToolInput extracts the "input" field from a proxy tool's JSON
// arguments. Returns the raw input text for custom_tool_call reconstruction.
// If the arguments don't contain an "input" field, returns the original string.
func ExtractProxyToolInput(arguments string) string {
	var parsed map[string]any
	if err := common.Unmarshal([]byte(arguments), &parsed); err != nil {
		return arguments
	}
	if input, ok := parsed["input"].(string); ok {
		return input
	}
	return arguments
}

// ToInt converts an any-typed JSON number to int.
func ToInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}

// ExtractThinkTagContent extracts the content between <think> and </think> tags.
// Returns empty string if no <think> tags are found.
func ExtractThinkTagContent(content string) string {
	start := strings.Index(content, "<think>")
	if start < 0 {
		return ""
	}
	end := strings.Index(content[start:], "</think>")
	if end <= 0 {
		return ""
	}
	return content[start+len("<think>") : start+end]
}

// StripThinkTagContent removes the leading <think>...</think> block and trims leading newlines.
func StripThinkTagContent(content string) string {
	start := strings.Index(content, "<think>")
	if start < 0 {
		return content
	}
	end := strings.Index(content[start:], "</think>")
	if end <= 0 {
		return content
	}
	rest := content[start+end+len("</think>"):]
	return strings.TrimLeft(rest, "\n")
}

// ConvertChatChoicesToOutputs converts chat completion choices into Responses API output items.
// It handles:
//   - Reasoning extraction from reasoning_content field
//   - Reasoning extraction from <think>...</think> tags in content
//   - Content → message output item
//   - Tool calls → function_call output items
//   - Proxied custom tools → custom_tool_call output items (when customProxyToolNames is set)
//
// customProxyToolNames, if non-nil, contains tool names that were originally custom/freeform
// tools in the Responses API and were wrapped as function tools during request conversion.
// Their arguments contain a JSON wrapper {"input": "..."} that needs to be unwrapped.
func ConvertChatChoicesToOutputs(choices []dto.OpenAITextResponseChoice, responseID string, customProxyToolNames map[string]bool) []dto.ResponsesOutput {
	output := make([]dto.ResponsesOutput, 0, len(choices))
	for _, choice := range choices {
		msg := choice.Message

		hasReasoning := false
		// Reasoning content -> reasoning output item (must come before message)
		if reasoning := msg.GetReasoningContent(); reasoning != "" {
			hasReasoning = true
			output = append(output, dto.ResponsesOutput{
				Type:   "reasoning",
				ID:     responseID + "_reasoning",
				Status: "completed",
				Summary: []dto.ResponsesReasoningSummaryPart{
					{Type: "summary_text", Text: reasoning},
				},
			})
		}

		// Text content -> message output
		content := msg.StringContent()

		// Extract <think>...</think> tags embedded in content as reasoning output (only if no native reasoning).
		if !hasReasoning {
			if reasoning := ExtractThinkTagContent(content); reasoning != "" {
				output = append(output, dto.ResponsesOutput{
					Type:   "reasoning",
					ID:     responseID + "_reasoning",
					Status: "completed",
					Summary: []dto.ResponsesReasoningSummaryPart{
						{Type: "summary_text", Text: reasoning},
					},
				})
				content = StripThinkTagContent(content)
			}
		}
		if content != "" {
			output = append(output, dto.ResponsesOutput{
				Type:   "message",
				ID:     responseID,
				Status: "completed",
				Role:   "assistant",
				Content: []dto.ResponsesOutputContent{
					{
						Type: "output_text",
						Text: content,
					},
				},
			})
		}

		// Tool calls -> function_call or custom_tool_call outputs
		if len(msg.ToolCalls) > 0 {
			var toolCalls []dto.ToolCallResponse
			if err := common.Unmarshal(msg.ToolCalls, &toolCalls); err == nil {
				for _, tc := range toolCalls {
					callId := tc.ID
					if callId == "" {
						callId = tc.Function.Name
					}
					if customProxyToolNames != nil && customProxyToolNames[tc.Function.Name] {
						// Proxied custom tool — extract input from JSON wrapper
						input := ExtractProxyToolInput(tc.Function.Arguments)
						output = append(output, dto.ResponsesOutput{
							Type:   "custom_tool_call",
							ID:     tc.ID,
							Status: "completed",
							CallId: callId,
							Name:   tc.Function.Name,
							Input:  input,
						})
					} else {
						var args json.RawMessage
						if tc.Function.Arguments != "" {
							args = json.RawMessage(tc.Function.Arguments)
						}
						output = append(output, dto.ResponsesOutput{
							Type:      "function_call",
							ID:        tc.ID,
							Status:    "completed",
							CallId:    callId,
							Name:      tc.Function.Name,
							Arguments: args,
						})
					}
				}
			}
		}
	}
	return output
}
