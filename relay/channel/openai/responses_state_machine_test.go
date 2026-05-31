package openai

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/dto"
)

// findEvent returns the first event with the given name, or nil.
func findEvent(events []ResponsesStreamEvent, name string) *ResponsesStreamEvent {
	for i := range events {
		if events[i].Event == name {
			return &events[i]
		}
	}
	return nil
}

// collectEventNames extracts event names from a slice of events.
func collectEventNames(events []ResponsesStreamEvent) []string {
	names := make([]string, len(events))
	for i, e := range events {
		names[i] = e.Event
	}
	return names
}

// ---------------------------------------------------------------------------
// 1. NewReasoningStateMachine: initial state, prefixes, outputIndex
// ---------------------------------------------------------------------------

func TestNewReasoningStateMachine(t *testing.T) {
	tests := []struct {
		name       string
		responseId string
	}{
		{"basic id", "resp-123"},
		{"empty id", ""},
		{"complex id", "resp_abc-def-456"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sm := NewReasoningStateMachine(tt.responseId)

			if sm.GetState() != ReasoningStateIdle {
				t.Errorf("initial state = %v, want ReasoningStateIdle", sm.GetState())
			}
			if sm.GetOutputIndex() != 0 {
				t.Errorf("initial outputIndex = %d, want 0", sm.GetOutputIndex())
			}
			wantItemId := fmt.Sprintf("rs_%s", tt.responseId)
			if sm.itemId != wantItemId {
				t.Errorf("itemId = %q, want %q", sm.itemId, wantItemId)
			}
			wantMsgItemId := fmt.Sprintf("msg_%s", tt.responseId)
			if sm.msgItemId != wantMsgItemId {
				t.Errorf("msgItemId = %q, want %q", sm.msgItemId, wantMsgItemId)
			}
			if sm.responseId != tt.responseId {
				t.Errorf("responseId = %q, want %q", sm.responseId, tt.responseId)
			}
			if sm.createdAt == 0 {
				t.Error("createdAt should be non-zero (set to time.Now)")
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 2. SetModel / SetCreatedAt: verify they take effect via Finish
// ---------------------------------------------------------------------------

func TestSetModel_SetCreatedAt(t *testing.T) {
	sm := NewReasoningStateMachine("resp-set")

	sm.SetModel("gpt-4o")
	sm.SetCreatedAt(1234567890)

	events := sm.Finish(nil)
	completed := findEvent(events, "response.completed")
	if completed == nil {
		t.Fatal("expected response.completed event")
	}

	resp := completed.Data["response"].(map[string]any)
	if resp["model"] != "gpt-4o" {
		t.Errorf("model = %v, want gpt-4o", resp["model"])
	}
	if resp["created_at"] != int64(1234567890) {
		t.Errorf("created_at = %v, want 1234567890", resp["created_at"])
	}
}

// ---------------------------------------------------------------------------
// 3. ProcessChunk state transitions (table-driven)
// ---------------------------------------------------------------------------

func TestProcessChunk_StateTransitions(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(sm *ReasoningStateMachine)
		reasoningDelta   string
		contentDelta     string
		wantState        ReasoningState
		wantEventNames   []string
		wantOutputIndex  int
	}{
		{
			name:             "IDLE -> REASONING (reasoningDelta only)",
			setup:            nil,
			reasoningDelta:   "Let me think",
			contentDelta:     "",
			wantState:        ReasoningStateReasoning,
			wantEventNames:   []string{"response.output_item.added", "response.reasoning_summary_part.added", "response.reasoning_summary_text.delta"},
			wantOutputIndex:  0,
		},
		{
			name:             "IDLE -> TEXT (contentDelta only)",
			setup:            nil,
			reasoningDelta:   "",
			contentDelta:     "Hello world",
			wantState:        ReasoningStateText,
			wantEventNames:   []string{"response.output_item.added", "response.content_part.added", "response.output_text.delta"},
			wantOutputIndex:  0,
		},
		{
			name:             "REASONING continues (reasoningDelta)",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("first", "") },
			reasoningDelta:   " more",
			contentDelta:     "",
			wantState:        ReasoningStateReasoning,
			wantEventNames:   []string{"response.reasoning_summary_text.delta"},
			wantOutputIndex:  0,
		},
		{
			name:             "REASONING -> TEXT (contentDelta received)",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("thinking", "") },
			reasoningDelta:   "",
			contentDelta:     "the answer",
			wantState:        ReasoningStateText,
			wantEventNames:   []string{"response.reasoning_summary_part.done", "response.output_item.done", "response.output_item.added", "response.content_part.added", "response.output_text.delta"},
			wantOutputIndex:  1,
		},
		{
			name:             "TEXT continues (contentDelta)",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("", "Hello") },
			reasoningDelta:   "",
			contentDelta:     " world",
			wantState:        ReasoningStateText,
			wantEventNames:   []string{"response.output_text.delta"},
			wantOutputIndex:  0,
		},
		{
			name:             "Empty deltas produce no events (IDLE)",
			setup:            nil,
			reasoningDelta:   "",
			contentDelta:     "",
			wantState:        ReasoningStateIdle,
			wantEventNames:   []string{},
			wantOutputIndex:  0,
		},
		{
			name:             "Empty deltas produce no events (REASONING)",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("t", "") },
			reasoningDelta:   "",
			contentDelta:     "",
			wantState:        ReasoningStateReasoning,
			wantEventNames:   []string{},
			wantOutputIndex:  0,
		},
		{
			name:             "Empty deltas produce no events (TEXT)",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("", "h") },
			reasoningDelta:   "",
			contentDelta:     "",
			wantState:        ReasoningStateText,
			wantEventNames:   []string{},
			wantOutputIndex:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sm := NewReasoningStateMachine("resp-trans")
			if tt.setup != nil {
				tt.setup(sm)
			}

			events := sm.ProcessChunk(tt.reasoningDelta, tt.contentDelta)

			if sm.GetState() != tt.wantState {
				t.Errorf("state = %v, want %v", sm.GetState(), tt.wantState)
			}
			if sm.GetOutputIndex() != tt.wantOutputIndex {
				t.Errorf("outputIndex = %d, want %d", sm.GetOutputIndex(), tt.wantOutputIndex)
			}

			gotNames := collectEventNames(events)
			if len(gotNames) != len(tt.wantEventNames) {
				t.Fatalf("event count = %d, want %d\ngot:  %v\nwant: %v", len(gotNames), len(tt.wantEventNames), gotNames, tt.wantEventNames)
			}
			for i, want := range tt.wantEventNames {
				if gotNames[i] != want {
					t.Errorf("event[%d] = %q, want %q", i, gotNames[i], want)
				}
			}
		})
	}
}

func TestProcessChunk_IdleToReasoning_Detail(t *testing.T) {
	sm := NewReasoningStateMachine("resp-r1")
	events := sm.ProcessChunk("Let me think", "")

	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(events))
	}

	// output_item.added
	if events[0].Event != "response.output_item.added" {
		t.Errorf("event[0] = %q, want response.output_item.added", events[0].Event)
	}
	if events[0].Data["output_index"] != 0 {
		t.Errorf("output_index = %v, want 0", events[0].Data["output_index"])
	}
	item := events[0].Data["item"].(map[string]any)
	if item["type"] != "reasoning" {
		t.Errorf("item type = %v, want reasoning", item["type"])
	}
	if item["status"] != "in_progress" {
		t.Errorf("item status = %v, want in_progress", item["status"])
	}

	// reasoning_summary_part.added
	if events[1].Event != "response.reasoning_summary_part.added" {
		t.Errorf("event[1] = %q, want response.reasoning_summary_part.added", events[1].Event)
	}

	// reasoning_summary_text.delta
	if events[2].Event != "response.reasoning_summary_text.delta" {
		t.Errorf("event[2] = %q, want response.reasoning_summary_text.delta", events[2].Event)
	}
	if events[2].Data["delta"] != "Let me think" {
		t.Errorf("delta = %v, want 'Let me think'", events[2].Data["delta"])
	}
}

func TestProcessChunk_IdleToText_Detail(t *testing.T) {
	sm := NewReasoningStateMachine("resp-t1")
	events := sm.ProcessChunk("", "Hello world")

	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(events))
	}

	item := events[0].Data["item"].(map[string]any)
	if item["type"] != "message" {
		t.Errorf("item type = %v, want message", item["type"])
	}
	if _, ok := item["content"]; !ok {
		t.Error("message item should have content field")
	}

	// content_part.added
	if events[1].Event != "response.content_part.added" {
		t.Errorf("event[1] = %q, want response.content_part.added", events[1].Event)
	}

	if events[2].Data["content_index"] != 0 {
		t.Errorf("content_index = %v, want 0", events[2].Data["content_index"])
	}
}

func TestProcessChunk_ReasoningAndContentSimultaneous(t *testing.T) {
	// When in REASONING state and both deltas arrive in same call
	sm := NewReasoningStateMachine("resp-both")
	sm.ProcessChunk("thinking", "")
	events := sm.ProcessChunk("more", "answer")

	// Should emit: reasoning_summary_text.delta + reasoning_summary_part.done + reasoning_item.done + output_item.added + content_part.added + output_text.delta
	if len(events) != 6 {
		t.Fatalf("expected 6 events, got %d", len(events))
	}
	expected := []string{
		"response.reasoning_summary_text.delta",
		"response.reasoning_summary_part.done",
		"response.output_item.done",
		"response.output_item.added",
		"response.content_part.added",
		"response.output_text.delta",
	}
	gotNames := collectEventNames(events)
	for i, want := range expected {
		if gotNames[i] != want {
			t.Errorf("event[%d] = %q, want %q", i, gotNames[i], want)
		}
	}
}

// ---------------------------------------------------------------------------
// 4. Finish states (table-driven)
// ---------------------------------------------------------------------------

func TestFinish_States(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(sm *ReasoningStateMachine)
		wantEventNames   []string
		wantState        ReasoningState
	}{
		{
			name:             "Finish from IDLE",
			setup:            nil,
			wantEventNames:   []string{"response.completed"},
			wantState:        ReasoningStateDone,
		},
		{
			name:             "Finish from REASONING",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("thinking", "") },
			wantEventNames:   []string{"response.reasoning_summary_part.done", "response.output_item.done", "response.completed"},
			wantState:        ReasoningStateDone,
		},
		{
			name:             "Finish from TEXT",
			setup:            func(sm *ReasoningStateMachine) { sm.ProcessChunk("", "hello") },
			wantEventNames:   []string{"response.output_text.done", "response.content_part.done", "response.output_item.done", "response.completed"},
			wantState:        ReasoningStateDone,
		},
		{
			name:             "Finish from DONE (empty)",
			setup: func(sm *ReasoningStateMachine) {
				sm.ProcessChunk("", "hello")
				sm.Finish(nil)
			},
			wantEventNames: []string{},
			wantState:      ReasoningStateDone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sm := NewReasoningStateMachine("resp-finish")
			if tt.setup != nil {
				tt.setup(sm)
			}

			events := sm.Finish(nil)

			gotNames := collectEventNames(events)
			if len(gotNames) != len(tt.wantEventNames) {
				t.Fatalf("event count = %d, want %d\ngot:  %v\nwant: %v", len(gotNames), len(tt.wantEventNames), gotNames, tt.wantEventNames)
			}
			for i, want := range tt.wantEventNames {
				if gotNames[i] != want {
					t.Errorf("event[%d] = %q, want %q", i, gotNames[i], want)
				}
			}
			if sm.GetState() != tt.wantState {
				t.Errorf("state = %v, want %v", sm.GetState(), tt.wantState)
			}
		})
	}
}

func TestFinish_FromReasoning_DoneItemType(t *testing.T) {
	sm := NewReasoningStateMachine("resp-fr")
	sm.ProcessChunk("thinking", "")
	events := sm.Finish(nil)

	// events[0] = reasoning_summary_part.done, events[1] = output_item.done
	doneEvent := findEvent(events, "response.output_item.done")
	if doneEvent == nil {
		t.Fatal("expected response.output_item.done event")
	}
	item := doneEvent.Data["item"].(map[string]any)
	if item["type"] != "reasoning" {
		t.Errorf("done item type = %v, want reasoning", item["type"])
	}
	if item["status"] != "completed" {
		t.Errorf("done item status = %v, want completed", item["status"])
	}
}

func TestFinish_FromText_DoneItemType(t *testing.T) {
	sm := NewReasoningStateMachine("resp-ft")
	sm.ProcessChunk("", "hello")
	events := sm.Finish(nil)

	// events[0] = content_part.done, events[1] = output_item.done
	doneEvent := findEvent(events, "response.output_item.done")
	if doneEvent == nil {
		t.Fatal("expected response.output_item.done event")
	}
	item := doneEvent.Data["item"].(map[string]any)
	if item["type"] != "message" {
		t.Errorf("done item type = %v, want message", item["type"])
	}
	if item["status"] != "completed" {
		t.Errorf("done item status = %v, want completed", item["status"])
	}
}

// ---------------------------------------------------------------------------
// 5. Finish with usage: correct usage data in response.completed
// ---------------------------------------------------------------------------

func TestFinish_WithUsage(t *testing.T) {
	sm := NewReasoningStateMachine("resp-usage")
	sm.ProcessChunk("", "answer")
	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
	}
	events := sm.Finish(usage)

	completed := findEvent(events, "response.completed")
	if completed == nil {
		t.Fatal("expected response.completed event")
	}

	resp := completed.Data["response"].(map[string]any)
	usageData := resp["usage"].(map[string]any)

	if usageData["input_tokens"] != 100 {
		t.Errorf("input_tokens = %v, want 100", usageData["input_tokens"])
	}
	if usageData["output_tokens"] != 50 {
		t.Errorf("output_tokens = %v, want 50", usageData["output_tokens"])
	}
	if usageData["total_tokens"] != 150 {
		t.Errorf("total_tokens = %v, want 150", usageData["total_tokens"])
	}
}

func TestFinish_WithUsageDetails(t *testing.T) {
	sm := NewReasoningStateMachine("resp-usage-details")
	sm.ProcessChunk("", "answer")
	usage := &dto.Usage{
		PromptTokens:     200,
		CompletionTokens: 100,
		TotalTokens:      300,
		InputTokensDetails: &dto.InputTokenDetails{
			CachedTokens: 50,
		},
		CompletionTokenDetails: dto.OutputTokenDetails{
			ReasoningTokens: 30,
		},
	}
	events := sm.Finish(usage)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	usageData := resp["usage"].(map[string]any)

	inputDetails, ok := usageData["input_tokens_details"].(map[string]any)
	if !ok {
		t.Fatal("expected input_tokens_details")
	}
	if inputDetails["cached_tokens"] != 50 {
		t.Errorf("cached_tokens = %v, want 50", inputDetails["cached_tokens"])
	}

	outputDetails, ok := usageData["output_tokens_details"].(map[string]any)
	if !ok {
		t.Fatal("expected output_tokens_details")
	}
	if outputDetails["reasoning_tokens"] != 30 {
		t.Errorf("reasoning_tokens = %v, want 30", outputDetails["reasoning_tokens"])
	}
}

// ---------------------------------------------------------------------------
// 6. Finish without usage: zero values
// ---------------------------------------------------------------------------

func TestFinish_WithoutUsage(t *testing.T) {
	sm := NewReasoningStateMachine("resp-nousage")
	sm.ProcessChunk("", "answer")
	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	usageData := resp["usage"].(map[string]any)

	if usageData["input_tokens"] != 0 {
		t.Errorf("input_tokens = %v, want 0", usageData["input_tokens"])
	}
	if usageData["output_tokens"] != 0 {
		t.Errorf("output_tokens = %v, want 0", usageData["output_tokens"])
	}
	if usageData["total_tokens"] != 0 {
		t.Errorf("total_tokens = %v, want 0", usageData["total_tokens"])
	}

	// Verify no details keys when usage is nil
	if _, ok := usageData["input_tokens_details"]; ok {
		t.Error("input_tokens_details should not exist when usage is nil")
	}
	if _, ok := usageData["output_tokens_details"]; ok {
		t.Error("output_tokens_details should not exist when usage is nil")
	}
}

func TestFinish_WithZeroUsage(t *testing.T) {
	sm := NewReasoningStateMachine("resp-zero-usage")
	sm.ProcessChunk("", "answer")
	usage := &dto.Usage{
		PromptTokens:     0,
		CompletionTokens: 0,
		TotalTokens:      0,
	}
	events := sm.Finish(usage)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	usageData := resp["usage"].(map[string]any)

	if usageData["input_tokens"] != 0 {
		t.Errorf("input_tokens = %v, want 0", usageData["input_tokens"])
	}
	if usageData["output_tokens"] != 0 {
		t.Errorf("output_tokens = %v, want 0", usageData["output_tokens"])
	}
}

func TestFinish_UsageWithoutReasoningTokens(t *testing.T) {
	sm := NewReasoningStateMachine("resp-no-reason-tokens")
	sm.ProcessChunk("", "answer")
	usage := &dto.Usage{
		PromptTokens:     10,
		CompletionTokens: 20,
		TotalTokens:      30,
		InputTokensDetails: &dto.InputTokenDetails{
			CachedTokens: 5,
		},
		// ReasoningTokens is 0
	}
	events := sm.Finish(usage)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	usageData := resp["usage"].(map[string]any)

	// input_tokens_details should exist because CachedTokens > 0
	if _, ok := usageData["input_tokens_details"]; !ok {
		t.Error("input_tokens_details should exist when InputTokensDetails is non-nil")
	}

	// output_tokens_details should NOT exist because ReasoningTokens is 0
	if _, ok := usageData["output_tokens_details"]; ok {
		t.Error("output_tokens_details should not exist when ReasoningTokens is 0")
	}
}

// ---------------------------------------------------------------------------
// 7. Content accumulation: multiple chunks accumulate text correctly
// ---------------------------------------------------------------------------

func TestContentAccumulation_Reasoning(t *testing.T) {
	sm := NewReasoningStateMachine("resp-accum-r")
	sm.ProcessChunk("Let", "")
	sm.ProcessChunk(" me", "")
	sm.ProcessChunk(" think", "")

	if sm.reasoningText != "Let me think" {
		t.Errorf("reasoningText = %q, want 'Let me think'", sm.reasoningText)
	}
}

func TestContentAccumulation_Text(t *testing.T) {
	sm := NewReasoningStateMachine("resp-accum-t")
	sm.ProcessChunk("", "Hello")
	sm.ProcessChunk("", " ")
	sm.ProcessChunk("", "world")

	if sm.contentText != "Hello world" {
		t.Errorf("contentText = %q, want 'Hello world'", sm.contentText)
	}
}

func TestContentAccumulation_TextInCompletedOutput(t *testing.T) {
	sm := NewReasoningStateMachine("resp-accum-out")
	sm.ProcessChunk("", "Hello")
	sm.ProcessChunk("", " ")
	sm.ProcessChunk("", "World")

	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	outputs := resp["output"].([]map[string]any)
	if len(outputs) != 1 {
		t.Fatalf("expected 1 output, got %d", len(outputs))
	}
	content := outputs[0]["content"].([]map[string]any)
	text := content[0]["text"].(string)
	if text != "Hello World" {
		t.Errorf("text in completed output = %q, want 'Hello World'", text)
	}
}

// ---------------------------------------------------------------------------
// 8. FormatResponsesEvent: SSE format verification
// ---------------------------------------------------------------------------

func TestFormatResponsesEvent(t *testing.T) {
	tests := []struct {
		name      string
		event     ResponsesStreamEvent
		wantEvent string
	}{
		{
			name: "output_item.added",
			event: ResponsesStreamEvent{
				Event: "response.output_item.added",
				Data: map[string]any{
					"type":         "response.output_item.added",
					"output_index": 0,
				},
			},
			wantEvent: "response.output_item.added",
		},
		{
			name: "output_text.delta",
			event: ResponsesStreamEvent{
				Event: "response.output_text.delta",
				Data: map[string]any{
					"type":  "response.output_text.delta",
					"delta": "hello",
				},
			},
			wantEvent: "response.output_text.delta",
		},
		{
			name: "response.completed",
			event: ResponsesStreamEvent{
				Event: "response.completed",
				Data: map[string]any{
					"type": "response.completed",
					"response": map[string]any{
						"id":     "resp-1",
						"status": "completed",
					},
				},
			},
			wantEvent: "response.completed",
		},
		{
			name: "reasoning_summary_text.delta",
			event: ResponsesStreamEvent{
				Event: "response.reasoning_summary_text.delta",
				Data: map[string]any{
					"type":  "response.reasoning_summary_text.delta",
					"delta": "thinking",
				},
			},
			wantEvent: "response.reasoning_summary_text.delta",
		},
		{
			name: "output_item.done",
			event: ResponsesStreamEvent{
				Event: "response.output_item.done",
				Data: map[string]any{
					"type": "response.output_item.done",
				},
			},
			wantEvent: "response.output_item.done",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FormatResponsesEvent(tt.event)
			if err != nil {
				t.Fatalf("FormatResponsesEvent error: %v", err)
			}

			// Verify format: "event: {event}\ndata: {json}\n\n"
			parts := strings.SplitN(got, "\n", 3)
			if len(parts) < 3 {
				t.Fatalf("expected at least 3 lines, got %d: %q", len(parts), got)
			}
			if parts[0] != "event: "+tt.wantEvent {
				t.Errorf("first line = %q, want %q", parts[0], "event: "+tt.wantEvent)
			}
			if !strings.HasPrefix(parts[1], "data: ") {
				t.Errorf("second line = %q, should start with 'data: '", parts[1])
			}
			if !strings.HasSuffix(got, "\n\n") {
				t.Errorf("output should end with \\n\\n")
			}

			// Verify the data section is valid JSON
			jsonStr := parts[1][len("data: "):]
			var parsed map[string]any
			if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
				t.Fatalf("invalid JSON in event data: %v", err)
			}
		})
	}
}

func TestFormatResponsesEvent_JSONValidity(t *testing.T) {
	event := ResponsesStreamEvent{
		Event: "response.completed",
		Data: map[string]any{
			"type": "response.completed",
			"response": map[string]any{
				"id":     "resp-1",
				"object": "response",
				"usage": map[string]any{
					"input_tokens":  10,
					"output_tokens": 20,
					"total_tokens":  30,
				},
			},
		},
	}

	got, err := FormatResponsesEvent(event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Extract JSON from "data: " line
	lines := strings.Split(got, "\n")
	jsonStr := strings.TrimPrefix(lines[1], "data: ")

	var parsed map[string]any
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	resp := parsed["response"].(map[string]any)
	usage := resp["usage"].(map[string]any)
	if usage["input_tokens"] != float64(10) {
		t.Errorf("input_tokens = %v, want 10", usage["input_tokens"])
	}
}

// ---------------------------------------------------------------------------
// 9. OutputIndex tracking
// ---------------------------------------------------------------------------

func TestOutputIndexTracking(t *testing.T) {
	sm := NewReasoningStateMachine("resp-idx")

	// Initial index is 0
	if sm.GetOutputIndex() != 0 {
		t.Errorf("initial index = %d, want 0", sm.GetOutputIndex())
	}

	// Start reasoning
	sm.ProcessChunk("thinking", "")
	if sm.GetOutputIndex() != 0 {
		t.Errorf("after reasoning start, index = %d, want 0", sm.GetOutputIndex())
	}

	// Transition to text - index should increment
	sm.ProcessChunk("", "answer")
	if sm.GetOutputIndex() != 1 {
		t.Errorf("after reasoning->text, index = %d, want 1", sm.GetOutputIndex())
	}

	// Continue text - index stays the same
	sm.ProcessChunk("", " more")
	if sm.GetOutputIndex() != 1 {
		t.Errorf("after text continue, index = %d, want 1", sm.GetOutputIndex())
	}
}

func TestOutputIndexTracking_TextOnlyNoIncrement(t *testing.T) {
	sm := NewReasoningStateMachine("resp-idx-t")
	sm.ProcessChunk("", "a")
	sm.ProcessChunk("", "b")

	if sm.GetOutputIndex() != 0 {
		t.Errorf("outputIndex = %d, want 0 for text-only flow", sm.GetOutputIndex())
	}
}

func TestOutputIndexInEvents(t *testing.T) {
	sm := NewReasoningStateMachine("resp-idx-evt")
	sm.ProcessChunk("thinking", "")

	events := sm.ProcessChunk("", "answer")
	// events[0] = reasoning_summary_part.done
	// events[1] = output_item.done (reasoning)
	// events[2] = output_item.added (message)
	// events[3] = content_part.added
	// events[4] = output_text.delta
	// Note: outputIndex is incremented before makeReasoningItemDone is called,
	// so all events in the transition get outputIndex=1.

	reasoningDone := findEvent(events, "response.output_item.done")
	if reasoningDone == nil {
		t.Fatal("expected response.output_item.done event")
	}
	// All five events in the REASONING->TEXT transition share the same outputIndex
	// because the index is incremented before the done event is created.
	for i, evt := range events {
		if evt.Data["output_index"] != 1 {
			t.Errorf("event[%d] (%s) output_index = %v, want 1", i, evt.Event, evt.Data["output_index"])
		}
	}
}

// ---------------------------------------------------------------------------
// 10. Complete flow: simulate full reasoning+text flow and verify all events
// ---------------------------------------------------------------------------

func TestCompleteFlow_ReasoningThenText(t *testing.T) {
	sm := NewReasoningStateMachine("resp-full")
	sm.SetModel("o3-mini")
	sm.SetCreatedAt(1700000000)

	var allEvents []ResponsesStreamEvent

	// Reasoning phase
	allEvents = append(allEvents, sm.ProcessChunk("Let me", "")...)
	allEvents = append(allEvents, sm.ProcessChunk(" think", "")...)
	allEvents = append(allEvents, sm.ProcessChunk(" about this", "")...)

	// Transition to text
	allEvents = append(allEvents, sm.ProcessChunk("", "The answer")...)
	allEvents = append(allEvents, sm.ProcessChunk("", " is 42")...)

	// Finish
	usage := &dto.Usage{
		PromptTokens:     10,
		CompletionTokens: 20,
		TotalTokens:      30,
	}
	allEvents = append(allEvents, sm.Finish(usage)...)

	// Verify event sequence
	expectedEvents := []string{
		"response.output_item.added",            // reasoning added
		"response.reasoning_summary_part.added", // reasoning summary part added
		"response.reasoning_summary_text.delta", // "Let me"
		"response.reasoning_summary_text.delta", // " think"
		"response.reasoning_summary_text.delta", // " about this"
		"response.reasoning_summary_part.done",  // reasoning summary part done
		"response.output_item.done",             // reasoning done
		"response.output_item.added",            // message added
		"response.content_part.added",           // content part added
		"response.output_text.delta",            // "The answer"
		"response.output_text.delta",            // " is 42"
		"response.output_text.done",             // output text done
		"response.content_part.done",            // content part done
		"response.output_item.done",             // message done
		"response.completed",                    // final
	}

	gotNames := collectEventNames(allEvents)
	if len(allEvents) != len(expectedEvents) {
		t.Fatalf("event count = %d, want %d\ngot:  %v\nwant: %v", len(allEvents), len(expectedEvents), gotNames, expectedEvents)
	}
	for i, want := range expectedEvents {
		if allEvents[i].Event != want {
			t.Errorf("event[%d] = %q, want %q", i, allEvents[i].Event, want)
		}
	}

	// Verify output index incremented
	if sm.GetOutputIndex() != 1 {
		t.Errorf("final outputIndex = %d, want 1", sm.GetOutputIndex())
	}
	if sm.GetState() != ReasoningStateDone {
		t.Errorf("final state = %v, want ReasoningStateDone", sm.GetState())
	}
}

func TestCompleteFlow_TextOnly(t *testing.T) {
	sm := NewReasoningStateMachine("resp-textonly")
	sm.SetModel("gpt-4o")
	sm.SetCreatedAt(1700000001)

	var allEvents []ResponsesStreamEvent
	allEvents = append(allEvents, sm.ProcessChunk("", "Hello")...)
	allEvents = append(allEvents, sm.ProcessChunk("", " world")...)

	usage := &dto.Usage{PromptTokens: 5, CompletionTokens: 10, TotalTokens: 15}
	allEvents = append(allEvents, sm.Finish(usage)...)

	expectedEvents := []string{
		"response.output_item.added",
		"response.content_part.added",
		"response.output_text.delta",
		"response.output_text.delta",
		"response.output_text.done",
		"response.content_part.done",
		"response.output_item.done",
		"response.completed",
	}

	gotNames := collectEventNames(allEvents)
	if len(allEvents) != len(expectedEvents) {
		t.Fatalf("event count = %d, want %d\ngot:  %v\nwant: %v", len(allEvents), len(expectedEvents), gotNames, expectedEvents)
	}
	for i, want := range expectedEvents {
		if allEvents[i].Event != want {
			t.Errorf("event[%d] = %q, want %q", i, allEvents[i].Event, want)
		}
	}

	if sm.GetOutputIndex() != 0 {
		t.Errorf("outputIndex = %d, want 0 for text-only", sm.GetOutputIndex())
	}
}

func TestCompleteFlow_ReasoningOnly(t *testing.T) {
	sm := NewReasoningStateMachine("resp-reasononly")

	var allEvents []ResponsesStreamEvent
	allEvents = append(allEvents, sm.ProcessChunk("thinking", "")...)
	allEvents = append(allEvents, sm.ProcessChunk(" more", "")...)
	allEvents = append(allEvents, sm.Finish(nil)...)

	expectedEvents := []string{
		"response.output_item.added",
		"response.reasoning_summary_part.added",
		"response.reasoning_summary_text.delta",
		"response.reasoning_summary_text.delta",
		"response.reasoning_summary_part.done",
		"response.output_item.done",
		"response.completed",
	}

	gotNames := collectEventNames(allEvents)
	if len(allEvents) != len(expectedEvents) {
		t.Fatalf("event count = %d, want %d\ngot:  %v\nwant: %v", len(allEvents), len(expectedEvents), gotNames, expectedEvents)
	}
	for i, want := range expectedEvents {
		if allEvents[i].Event != want {
			t.Errorf("event[%d] = %q, want %q", i, allEvents[i].Event, want)
		}
	}
}

func TestCompleteFlow_IdleFinish(t *testing.T) {
	sm := NewReasoningStateMachine("resp-idle")
	events := sm.Finish(nil)

	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != "response.completed" {
		t.Errorf("event = %q, want response.completed", events[0].Event)
	}
}

func TestCompleteFlow_DoubleFinish(t *testing.T) {
	sm := NewReasoningStateMachine("resp-double")
	sm.ProcessChunk("", "hello")
	events1 := sm.Finish(nil)
	events2 := sm.Finish(nil)

	if len(events1) != 4 {
		t.Fatalf("first finish: expected 4 events, got %d", len(events1))
	}
	if len(events2) != 0 {
		t.Errorf("second finish: expected 0 events, got %d", len(events2))
	}
}

// ---------------------------------------------------------------------------
// Additional: item id prefixes in events
// ---------------------------------------------------------------------------

func TestItemIdPrefixes_InEvents(t *testing.T) {
	sm := NewReasoningStateMachine("abc123")

	// Reasoning item uses rs_ prefix
	events := sm.ProcessChunk("x", "")
	item := events[0].Data["item"].(map[string]any)
	if !strings.HasPrefix(item["id"].(string), "rs_") {
		t.Errorf("reasoning item id = %q, should have 'rs_' prefix", item["id"])
	}

	// Message item uses msg_ prefix
	events = sm.ProcessChunk("", "y")
	itemAdded := findEvent(events, "response.output_item.added")
	if itemAdded == nil {
		t.Fatal("expected response.output_item.added event")
	}
	item = itemAdded.Data["item"].(map[string]any) // output_item.added
	if !strings.HasPrefix(item["id"].(string), "msg_") {
		t.Errorf("message item id = %q, should have 'msg_' prefix", item["id"])
	}
}

func TestReasoningSummaryTextDelta_HasCorrectItemId(t *testing.T) {
	sm := NewReasoningStateMachine("resp-delta")
	sm.ProcessChunk("test", "")
	events := sm.ProcessChunk(" delta", "")

	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	itemId, ok := events[0].Data["item_id"].(string)
	if !ok {
		t.Fatal("expected item_id to be string")
	}
	if !strings.HasPrefix(itemId, "rs_") {
		t.Errorf("item_id = %q, should have 'rs_' prefix", itemId)
	}
}

func TestOutputTextDelta_HasCorrectItemId(t *testing.T) {
	sm := NewReasoningStateMachine("resp-tdelta")
	events := sm.ProcessChunk("", "text")

	if len(events) < 3 {
		t.Fatalf("expected at least 3 events, got %d", len(events))
	}
	deltaEvent := findEvent(events, "response.output_text.delta")
	if deltaEvent == nil {
		t.Fatal("expected response.output_text.delta event")
	}
	itemId, ok := deltaEvent.Data["item_id"].(string)
	if !ok {
		t.Fatal("expected item_id to be string")
	}
	if !strings.HasPrefix(itemId, "msg_") {
		t.Errorf("item_id = %q, should have 'msg_' prefix", itemId)
	}
}

func TestMessageItemDone_IncludesAccumulatedText(t *testing.T) {
	sm := NewReasoningStateMachine("resp-msgdone")
	sm.ProcessChunk("", "Hello")
	sm.ProcessChunk("", " ")
	sm.ProcessChunk("", "World")
	events := sm.Finish(nil)

	doneEvent := findEvent(events, "response.output_item.done")
	if doneEvent == nil {
		t.Fatal("expected response.output_item.done event")
	}
	item := doneEvent.Data["item"].(map[string]any)
	content := item["content"].([]map[string]any)
	text := content[0]["text"].(string)

	if text != "Hello World" {
		t.Errorf("text in message_item.done = %q, want 'Hello World'", text)
	}
}

// ---------------------------------------------------------------------------
// Additional: response.completed output array contents
// ---------------------------------------------------------------------------

func TestFinish_ResponseCompletedStructure(t *testing.T) {
	sm := NewReasoningStateMachine("resp-struct")
	sm.SetModel("claude-3")
	sm.SetCreatedAt(999999)
	sm.ProcessChunk("thinking", "result")
	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)

	if resp["id"] != "resp-struct" {
		t.Errorf("response id = %v, want 'resp-struct'", resp["id"])
	}
	if resp["object"] != "response" {
		t.Errorf("object = %v, want 'response'", resp["object"])
	}
	if resp["status"] != "completed" {
		t.Errorf("status = %v, want 'completed'", resp["status"])
	}
	if resp["model"] != "claude-3" {
		t.Errorf("model = %v, want 'claude-3'", resp["model"])
	}
}

func TestFinish_OutputIncludesBothItems(t *testing.T) {
	sm := NewReasoningStateMachine("resp-both-out")
	sm.ProcessChunk("reasoning text", "")
	sm.ProcessChunk("", "content text")
	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	outputs := resp["output"].([]map[string]any)

	if len(outputs) != 2 {
		t.Fatalf("expected 2 outputs, got %d", len(outputs))
	}
	if outputs[0]["type"] != "reasoning" {
		t.Errorf("output[0] type = %v, want reasoning", outputs[0]["type"])
	}
	if outputs[1]["type"] != "message" {
		t.Errorf("output[1] type = %v, want message", outputs[1]["type"])
	}
}

func TestFinish_OutputIncludesOnlyReasoning(t *testing.T) {
	sm := NewReasoningStateMachine("resp-reason-only")
	sm.ProcessChunk("just reasoning", "")
	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	outputs := resp["output"].([]map[string]any)

	if len(outputs) != 1 {
		t.Fatalf("expected 1 output, got %d", len(outputs))
	}
	if outputs[0]["type"] != "reasoning" {
		t.Errorf("output type = %v, want reasoning", outputs[0]["type"])
	}
}

func TestFinish_OutputIncludesOnlyMessage(t *testing.T) {
	sm := NewReasoningStateMachine("resp-msg-only")
	sm.ProcessChunk("", "just text")
	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	outputs := resp["output"].([]map[string]any)

	if len(outputs) != 1 {
		t.Fatalf("expected 1 output, got %d", len(outputs))
	}
	if outputs[0]["type"] != "message" {
		t.Errorf("output type = %v, want message", outputs[0]["type"])
	}
}

func TestFinish_OutputEmptyFromIdle(t *testing.T) {
	sm := NewReasoningStateMachine("resp-idle-out")
	events := sm.Finish(nil)

	completed := findEvent(events, "response.completed")
	resp := completed.Data["response"].(map[string]any)
	outputs := resp["output"].([]map[string]any)

	if len(outputs) != 0 {
		t.Errorf("expected 0 outputs from idle, got %d", len(outputs))
	}
}

// ---------------------------------------------------------------------------
// Additional: reasoning item done event structure
// ---------------------------------------------------------------------------

func TestReasoningItemDone_Structure(t *testing.T) {
	sm := NewReasoningStateMachine("resp-rid")
	sm.ProcessChunk("thinking", "")
	events := sm.Finish(nil)

	doneEvent := findEvent(events, "response.output_item.done")
	if doneEvent == nil {
		t.Fatal("expected response.output_item.done event")
	}
	item := doneEvent.Data["item"].(map[string]any)

	if item["id"] != "rs_resp-rid" {
		t.Errorf("item id = %v, want 'rs_resp-rid'", item["id"])
	}
	if item["type"] != "reasoning" {
		t.Errorf("item type = %v, want reasoning", item["type"])
	}
	if item["role"] != "assistant" {
		t.Errorf("item role = %v, want assistant", item["role"])
	}
	if _, ok := item["content"]; !ok {
		t.Error("item should have content field")
	}
	if _, ok := item["summary"]; !ok {
		t.Error("item should have summary field")
	}
}
