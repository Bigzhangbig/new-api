package openai

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// ReasoningState represents the current state of the reasoning state machine.
type ReasoningState int

const (
	ReasoningStateIdle ReasoningState = iota
	ReasoningStateReasoning
	ReasoningStateText
	ReasoningStateDone
)

// ResponsesStreamEvent represents a single SSE event in the OpenAI Responses API stream format.
type ResponsesStreamEvent struct {
	Event string
	Data  map[string]any
}

// ReasoningStateMachine manages the state transitions for converting chat completion
// stream chunks (reasoning_content + content) into OpenAI Responses API stream events.
type ReasoningStateMachine struct {
	state         ReasoningState
	reasoningText string
	contentText   string
	itemId        string
	msgItemId     string
	responseId    string
	outputIndex   int
	createdAt     int64
	model         string
}

// NewReasoningStateMachine creates a new state machine with the given response metadata.
func NewReasoningStateMachine(responseId string) *ReasoningStateMachine {
	return &ReasoningStateMachine{
		state:      ReasoningStateIdle,
		itemId:     fmt.Sprintf("rs_%s", responseId),
		msgItemId:  fmt.Sprintf("msg_%s", responseId),
		responseId: responseId,
		outputIndex: 0,
		createdAt:  time.Now().Unix(),
	}
}

// SetModel sets the model name used in response.completed events.
func (m *ReasoningStateMachine) SetModel(model string) {
	m.model = model
}

// SetCreatedAt sets the created_at timestamp used in response.completed events.
func (m *ReasoningStateMachine) SetCreatedAt(createdAt int64) {
	m.createdAt = createdAt
}

// GetState returns the current state of the state machine.
func (m *ReasoningStateMachine) GetState() ReasoningState {
	return m.state
}

// GetOutputIndex returns the current output index used by the state machine.
// This is useful for external code that needs to assign output indices to
// additional items (e.g., tool calls) that come after the reasoning/message items.
func (m *ReasoningStateMachine) GetOutputIndex() int {
	return m.outputIndex
}

// ProcessChunk processes a reasoning or content delta and returns the appropriate
// Responses API stream events based on state transitions.
func (m *ReasoningStateMachine) ProcessChunk(reasoningDelta string, contentDelta string) []ResponsesStreamEvent {
	var events []ResponsesStreamEvent

	switch m.state {
	case ReasoningStateIdle:
		if reasoningDelta != "" {
			// IDLE -> REASONING
			m.state = ReasoningStateReasoning
			m.reasoningText += reasoningDelta
			events = append(events, m.makeOutputItemAdded("reasoning"))
			events = append(events, m.makeReasoningSummaryPartAdded())
			events = append(events, m.makeReasoningSummaryTextDelta(reasoningDelta))
		} else if contentDelta != "" {
			// IDLE -> TEXT
			m.state = ReasoningStateText
			m.contentText += contentDelta
			events = append(events, m.makeOutputItemAdded("message"))
			events = append(events, m.makeContentPartAdded())
			events = append(events, m.makeOutputTextDelta(contentDelta))
		}

	case ReasoningStateReasoning:
		if reasoningDelta != "" {
			// Continue reasoning
			m.reasoningText += reasoningDelta
			events = append(events, m.makeReasoningSummaryTextDelta(reasoningDelta))
		}
		if contentDelta != "" {
			// REASONING -> TEXT
			m.state = ReasoningStateText
			m.contentText += contentDelta
			m.outputIndex++
			events = append(events, m.makeReasoningSummaryPartDone())
			events = append(events, m.makeReasoningItemDone())
			events = append(events, m.makeOutputItemAdded("message"))
			events = append(events, m.makeContentPartAdded())
			events = append(events, m.makeOutputTextDelta(contentDelta))
		}

	case ReasoningStateText:
		if contentDelta != "" {
			m.contentText += contentDelta
			events = append(events, m.makeOutputTextDelta(contentDelta))
		}

	case ReasoningStateDone:
		// No more events after done
	}

	return events
}

// Finish generates the final events to close the stream. It should be called
// when the upstream stream ends (e.g., finish_reason received).
func (m *ReasoningStateMachine) Finish(usage *dto.Usage) []ResponsesStreamEvent {
	var events []ResponsesStreamEvent

	switch m.state {
	case ReasoningStateIdle:
		// Nothing was received; still emit a minimal completed event
	case ReasoningStateReasoning:
		// Only reasoning was received, close the reasoning item
		events = append(events, m.makeReasoningSummaryPartDone())
		events = append(events, m.makeReasoningItemDone())
	case ReasoningStateText:
		// Normal path: close the message item
		events = append(events, m.makeOutputTextDone())
		events = append(events, m.makeContentPartDone())
		events = append(events, m.makeMessageItemDone())
	case ReasoningStateDone:
		// Already done
		return events
	}

	m.state = ReasoningStateDone
	events = append(events, m.makeResponseCompleted(usage))
	return events
}

// makeOutputItemAdded creates a response.output_item.added event.
func (m *ReasoningStateMachine) makeOutputItemAdded(itemType string) ResponsesStreamEvent {
	item := map[string]any{
		"id":     m.itemId,
		"type":   itemType,
		"status": "in_progress",
		"role":   "assistant",
	}
	if itemType == "message" {
		item["id"] = m.msgItemId
		item["content"] = []map[string]any{}
	}

	return ResponsesStreamEvent{
		Event: "response.output_item.added",
		Data: map[string]any{
			"type":         "response.output_item.added",
			"output_index": m.outputIndex,
			"item":         item,
		},
	}
}

// makeReasoningSummaryTextDelta creates a response.reasoning_summary_text.delta event.
func (m *ReasoningStateMachine) makeReasoningSummaryTextDelta(delta string) ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.reasoning_summary_text.delta",
		Data: map[string]any{
			"type":         "response.reasoning_summary_text.delta",
			"item_id":      m.itemId,
			"output_index": m.outputIndex,
			"delta":        delta,
		},
	}
}

// makeOutputTextDelta creates a response.output_text.delta event.
func (m *ReasoningStateMachine) makeOutputTextDelta(delta string) ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.output_text.delta",
		Data: map[string]any{
			"type":          "response.output_text.delta",
			"item_id":       m.msgItemId,
			"output_index":  m.outputIndex,
			"content_index": 0,
			"delta":         delta,
		},
	}
}

// makeOutputTextDone creates a response.output_text.done event.
func (m *ReasoningStateMachine) makeOutputTextDone() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.output_text.done",
		Data: map[string]any{
			"type":          "response.output_text.done",
			"item_id":       m.msgItemId,
			"output_index":  m.outputIndex,
			"content_index": 0,
			"text":          m.contentText,
		},
	}
}

// makeContentPartAdded creates a response.content_part.added event for a message item.
func (m *ReasoningStateMachine) makeContentPartAdded() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.content_part.added",
		Data: map[string]any{
			"type":          "response.content_part.added",
			"output_index":  m.outputIndex,
			"content_index": 0,
			"part": map[string]any{
				"type": "output_text",
				"text": "",
			},
		},
	}
}

// makeContentPartDone creates a response.content_part.done event for a message item.
func (m *ReasoningStateMachine) makeContentPartDone() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.content_part.done",
		Data: map[string]any{
			"type":          "response.content_part.done",
			"output_index":  m.outputIndex,
			"content_index": 0,
			"part": map[string]any{
				"type": "output_text",
				"text": m.contentText,
			},
		},
	}
}

// makeReasoningSummaryPartAdded creates a response.reasoning_summary_part.added event.
func (m *ReasoningStateMachine) makeReasoningSummaryPartAdded() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.reasoning_summary_part.added",
		Data: map[string]any{
			"type":         "response.reasoning_summary_part.added",
			"output_index": m.outputIndex,
			"summary_index": 0,
		},
	}
}

// makeReasoningSummaryPartDone creates a response.reasoning_summary_part.done event.
func (m *ReasoningStateMachine) makeReasoningSummaryPartDone() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.reasoning_summary_part.done",
		Data: map[string]any{
			"type":         "response.reasoning_summary_part.done",
			"output_index": m.outputIndex,
			"summary_index": 0,
		},
	}
}

// makeReasoningItemDone creates a response.output_item.done event for the reasoning item.
func (m *ReasoningStateMachine) makeReasoningItemDone() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.output_item.done",
		Data: map[string]any{
			"type":         "response.output_item.done",
			"output_index": m.outputIndex,
			"item": map[string]any{
				"id":      m.itemId,
				"type":    "reasoning",
				"status":  "completed",
				"role":    "assistant",
				"content": []map[string]any{},
				"summary": []map[string]any{},
			},
		},
	}
}

// makeMessageItemDone creates a response.output_item.done event for the message item.
func (m *ReasoningStateMachine) makeMessageItemDone() ResponsesStreamEvent {
	return ResponsesStreamEvent{
		Event: "response.output_item.done",
		Data: map[string]any{
			"type":         "response.output_item.done",
			"output_index": m.outputIndex,
			"item": map[string]any{
				"id":     m.msgItemId,
				"type":   "message",
				"status": "completed",
				"role":   "assistant",
				"content": []map[string]any{
					{
						"type": "output_text",
						"text": m.contentText,
					},
				},
			},
		},
	}
}

// makeResponseCompleted creates the final response.completed event with usage info.
func (m *ReasoningStateMachine) makeResponseCompleted(usage *dto.Usage) ResponsesStreamEvent {
	outputs := []map[string]any{}

	// Include reasoning output if reasoning occurred
	if m.reasoningText != "" {
		outputs = append(outputs, map[string]any{
			"id":      m.itemId,
			"type":    "reasoning",
			"status":  "completed",
			"role":    "assistant",
			"content": []map[string]any{},
			"summary": []map[string]any{},
		})
	}

	// Include message output if text was generated
	if m.contentText != "" {
		outputs = append(outputs, map[string]any{
			"id":     m.msgItemId,
			"type":   "message",
			"status": "completed",
			"role":   "assistant",
			"content": []map[string]any{
				{
					"type": "output_text",
					"text": m.contentText,
				},
			},
		})
	}

	usageData := map[string]any{
		"input_tokens":  0,
		"output_tokens": 0,
		"total_tokens":  0,
	}
	if usage != nil {
		usageData["input_tokens"] = usage.PromptTokens
		usageData["output_tokens"] = usage.CompletionTokens
		usageData["total_tokens"] = usage.TotalTokens
		if usage.InputTokensDetails != nil {
			usageData["input_tokens_details"] = map[string]any{
				"cached_tokens": usage.InputTokensDetails.CachedTokens,
			}
		}
		if usage.CompletionTokenDetails.ReasoningTokens != 0 {
			usageData["output_tokens_details"] = map[string]any{
				"reasoning_tokens": usage.CompletionTokenDetails.ReasoningTokens,
			}
		}
	}

	return ResponsesStreamEvent{
		Event: "response.completed",
		Data: map[string]any{
			"type": "response.completed",
			"response": map[string]any{
				"id":         m.responseId,
				"object":     "response",
				"created_at": m.createdAt,
				"model":      m.model,
				"usage":      usageData,
				"output":     outputs,
				"status":     "completed",
			},
		},
	}
}

// FormatResponsesEvent formats a ResponsesStreamEvent as an SSE string.
func FormatResponsesEvent(event ResponsesStreamEvent) (string, error) {
	jsonData, err := common.Marshal(event.Data)
	if err != nil {
		return "", fmt.Errorf("failed to marshal event data: %w", err)
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", event.Event, string(jsonData)), nil
}
