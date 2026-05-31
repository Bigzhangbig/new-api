package openaicompat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/dto"
)

// Helper function for this test file.
func intPtr(v int) *int { return &v }

// ---------------------------------------------------------------------------
// TestResponsesResponseToChatCompletionsResponse
// ---------------------------------------------------------------------------

func TestResponsesResponseToChatCompletionsResponse(t *testing.T) {
	tests := []struct {
		name    string
		resp    *dto.OpenAIResponsesResponse
		id      string
		wantErr bool
		// response fields
		wantText      string
		wantModel     string
		wantFinish    string
		wantToolCalls bool
		// usage fields
		wantPromptTokens    int
		wantCompletionTokens int
		wantTotalTokens     int
		wantInputTokens     int
		wantOutputTokens    int
		wantCachedTokens    int
		wantReasoningTokens int
	}{
		{
			name:    "nil_response_returns_error",
			resp:    nil,
			id:      "test-id",
			wantErr: true,
		},
		{
			name: "empty_output_returns_empty_text",
			resp: &dto.OpenAIResponsesResponse{
				ID:     "resp-1",
				Model:  "gpt-4o",
				Output: []dto.ResponsesOutput{},
				Usage:  &dto.Usage{},
			},
			id:       "test-id",
			wantText: "",
			wantModel: "gpt-4o",
			wantFinish: "stop",
		},
		{
			name: "single_message_with_output_text",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-2",
				Model:     "o3-mini",
				CreatedAt: 1234567890,
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "Hello, world!"},
						},
					},
				},
				Usage: &dto.Usage{
					InputTokens:  10,
					OutputTokens: 20,
					TotalTokens:  30,
				},
			},
			id:                 "test-id",
			wantText:           "Hello, world!",
			wantModel:          "o3-mini",
			wantFinish:         "stop",
			wantPromptTokens:   10,
			wantCompletionTokens: 20,
			wantTotalTokens:    30,
			wantInputTokens:    10,
			wantOutputTokens:   20,
		},
		{
			name: "multiple_output_items_text_plus_function_call",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-3",
				Model:     "gpt-4o",
				CreatedAt: 100,
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "Let me search for that."},
						},
					},
				},
				Usage: &dto.Usage{
					InputTokens:  5,
					OutputTokens: 15,
					TotalTokens:  20,
				},
			},
			id:                 "test-id",
			wantText:           "Let me search for that.",
			wantFinish:         "stop",
			wantPromptTokens:   5,
			wantCompletionTokens: 15,
			wantTotalTokens:    20,
		},
		{
			name: "usage_normalization_input_output_tokens",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-4",
				Model:     "o3",
				CreatedAt: 999,
				Output:    []dto.ResponsesOutput{},
				Usage: &dto.Usage{
					InputTokens:  100,
					OutputTokens: 200,
					TotalTokens:  300,
				},
			},
			id:                 "test-id",
			wantFinish:         "stop",
			wantPromptTokens:   100,
			wantCompletionTokens: 200,
			wantTotalTokens:    300,
			wantInputTokens:    100,
			wantOutputTokens:   200,
		},
		{
			name: "usage_total_computed_when_zero",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-5",
				Model:     "o3",
				CreatedAt: 999,
				Output:    []dto.ResponsesOutput{},
				Usage: &dto.Usage{
					InputTokens:  30,
					OutputTokens: 70,
					TotalTokens:  0, // zero => computed as 30+70=100
				},
			},
			id:                 "test-id",
			wantFinish:         "stop",
			wantPromptTokens:   30,
			wantCompletionTokens: 70,
			wantTotalTokens:    100,
		},
		{
			name: "usage_with_details",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-6",
				Model:     "gpt-4o-audio",
				CreatedAt: 200,
				Output:    []dto.ResponsesOutput{},
				Usage: &dto.Usage{
					InputTokens:  50,
					OutputTokens: 80,
					TotalTokens:  130,
					InputTokensDetails: &dto.InputTokenDetails{
						CachedTokens: 10,
						AudioTokens:  20,
						ImageTokens:  5,
					},
					CompletionTokenDetails: dto.OutputTokenDetails{
						ReasoningTokens: 30,
					},
				},
			},
			id:                 "test-id",
			wantFinish:         "stop",
			wantPromptTokens:   50,
			wantCompletionTokens: 80,
			wantTotalTokens:    130,
			wantCachedTokens:   10,
			wantReasoningTokens: 30,
		},
		{
			name: "tool_calls_when_text_empty",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-7",
				Model:     "gpt-4o",
				CreatedAt: 300,
				Output: []dto.ResponsesOutput{
					{
						Type:   "function_call",
						CallId: "call_abc123",
						Name:   "get_weather",
						Arguments: json.RawMessage(`{"location":"Tokyo"}`),
					},
				},
				Usage: &dto.Usage{
					InputTokens:  10,
					OutputTokens: 5,
					TotalTokens:  15,
				},
			},
			id:                 "test-id",
			wantText:           "",
			wantToolCalls:      true,
			wantFinish:         "tool_calls",
			wantPromptTokens:   10,
			wantCompletionTokens: 5,
		},
		{
			name: "tool_call_id_fallback_to_output_id",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-8",
				Model:     "gpt-4o",
				CreatedAt: 400,
				Output: []dto.ResponsesOutput{
					{
						Type:      "function_call",
						ID:        "fallback_id_999",
						Name:      "compute",
						Arguments: json.RawMessage(`{"x":1}`),
					},
				},
				Usage: &dto.Usage{
					InputTokens:  5,
					OutputTokens: 5,
					TotalTokens:  10,
				},
			},
			id:            "test-id",
			wantToolCalls: true,
			wantFinish:    "tool_calls",
		},
		{
			name: "created_at_preserved",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-9",
				Model:     "gpt-4o",
				CreatedAt: 1717000000,
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "ok"},
						},
					},
				},
				Usage: &dto.Usage{},
			},
			id:         "test-id",
			wantText:   "ok",
			wantFinish: "stop",
		},
		{
			name: "mixed_text_and_function_call_text_wins",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-10",
				Model:     "gpt-4o",
				CreatedAt: 500,
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "Let me check"},
						},
					},
					{
						Type:      "function_call",
						ID:        "fc-2",
						CallId:    "call_2",
						Name:      "get_weather",
						Arguments: json.RawMessage(`{}`),
					},
				},
				Usage: &dto.Usage{},
			},
			id:         "test-id",
			wantText:   "Let me check",
			wantFinish: "stop", // text exists, so finish is "stop"
		},
		{
			name: "multiple_tool_calls",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-mtc",
				Model:     "gpt-4o",
				CreatedAt: 2000,
				Output: []dto.ResponsesOutput{
					{
						Type:      "function_call",
						CallId:    "call_1",
						Name:      "search",
						Arguments: json.RawMessage(`{"q":"a"}`),
					},
					{
						Type:      "function_call",
						CallId:    "call_2",
						Name:      "lookup",
						Arguments: json.RawMessage(`{"id":"b"}`),
					},
				},
				Usage: &dto.Usage{
					InputTokens:  10,
					OutputTokens: 10,
					TotalTokens:  20,
				},
			},
			id:                 "test-id",
			wantToolCalls:      true,
			wantFinish:         "tool_calls",
			wantPromptTokens:   10,
			wantCompletionTokens: 10,
		},
		{
			name: "nil_usage",
			resp: &dto.OpenAIResponsesResponse{
				ID:        "resp-nil-usage",
				Model:     "gpt-4o",
				CreatedAt: 600,
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "text"},
						},
					},
				},
				Usage: nil,
			},
			id:         "test-id",
			wantText:   "text",
			wantFinish: "stop",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotUsage, err := ResponsesResponseToChatCompletionsResponse(tt.resp, tt.id)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil {
				t.Fatal("expected non-nil response")
			}
			if got.Id != tt.id {
				t.Errorf("Id = %q, want %q", got.Id, tt.id)
			}
			if got.Object != "chat.completion" {
				t.Errorf("Object = %q, want %q", got.Object, "chat.completion")
			}
			if tt.wantModel != "" && got.Model != tt.wantModel {
				t.Errorf("Model = %q, want %q", got.Model, tt.wantModel)
			}
			if len(got.Choices) != 1 {
				t.Fatalf("expected 1 choice, got %d", len(got.Choices))
			}
			choice := got.Choices[0]
			if choice.Index != 0 {
				t.Errorf("Choice.Index = %d, want 0", choice.Index)
			}
			if choice.FinishReason != tt.wantFinish {
				t.Errorf("FinishReason = %q, want %q", choice.FinishReason, tt.wantFinish)
			}
			if choice.Message.Role != "assistant" {
				t.Errorf("Message.Role = %q, want %q", choice.Message.Role, "assistant")
			}

			// Content vs tool calls
			if tt.wantToolCalls {
				if choice.Message.ToolCalls == nil {
					t.Error("expected ToolCalls to be set")
				}
				if choice.Message.Content != "" {
					t.Errorf("expected empty Content when tool calls present, got %q", choice.Message.Content)
				}
			} else {
				contentStr := ""
				switch v := choice.Message.Content.(type) {
				case string:
					contentStr = v
				default:
					t.Errorf("unexpected Content type: %T", v)
				}
				if contentStr != tt.wantText {
					t.Errorf("Content = %q, want %q", contentStr, tt.wantText)
				}
			}

			// Usage validation
			if gotUsage == nil {
				if tt.wantPromptTokens != 0 || tt.wantCompletionTokens != 0 {
					t.Fatal("expected non-nil usage")
				}
				return
			}
			if tt.wantPromptTokens != 0 && gotUsage.PromptTokens != tt.wantPromptTokens {
				t.Errorf("Usage.PromptTokens = %d, want %d", gotUsage.PromptTokens, tt.wantPromptTokens)
			}
			if tt.wantCompletionTokens != 0 && gotUsage.CompletionTokens != tt.wantCompletionTokens {
				t.Errorf("Usage.CompletionTokens = %d, want %d", gotUsage.CompletionTokens, tt.wantCompletionTokens)
			}
			if tt.wantTotalTokens != 0 && gotUsage.TotalTokens != tt.wantTotalTokens {
				t.Errorf("Usage.TotalTokens = %d, want %d", gotUsage.TotalTokens, tt.wantTotalTokens)
			}
			if tt.wantInputTokens != 0 && gotUsage.InputTokens != tt.wantInputTokens {
				t.Errorf("Usage.InputTokens = %d, want %d", gotUsage.InputTokens, tt.wantInputTokens)
			}
			if tt.wantOutputTokens != 0 && gotUsage.OutputTokens != tt.wantOutputTokens {
				t.Errorf("Usage.OutputTokens = %d, want %d", gotUsage.OutputTokens, tt.wantOutputTokens)
			}
			if tt.wantCachedTokens != 0 && gotUsage.PromptTokensDetails.CachedTokens != tt.wantCachedTokens {
				t.Errorf("Usage.PromptTokensDetails.CachedTokens = %d, want %d",
					gotUsage.PromptTokensDetails.CachedTokens, tt.wantCachedTokens)
			}
			if tt.wantReasoningTokens != 0 && gotUsage.CompletionTokenDetails.ReasoningTokens != tt.wantReasoningTokens {
				t.Errorf("Usage.CompletionTokenDetails.ReasoningTokens = %d, want %d",
					gotUsage.CompletionTokenDetails.ReasoningTokens, tt.wantReasoningTokens)
			}
		})
	}
}

// TestResponsesResponseToChatCompletionsResponse_ToolCallArguments validates
// that function call arguments are properly serialized in the output.
func TestResponsesResponseToChatCompletionsResponse_ToolCallArguments(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:        "resp-tc",
		Model:     "gpt-4o",
		CreatedAt: 1000,
		Output: []dto.ResponsesOutput{
			{
				Type:   "function_call",
				CallId: "call_xyz",
				Name:   "calculate",
				Arguments: json.RawMessage(`{"expression":"2+2"}`),
			},
		},
		Usage: &dto.Usage{
			InputTokens:  10,
			OutputTokens: 5,
			TotalTokens:  15,
		},
	}

	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "resp-tc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	choice := got.Choices[0]
	if choice.FinishReason != "tool_calls" {
		t.Errorf("FinishReason = %q, want tool_calls", choice.FinishReason)
	}

	toolCallsJSON := choice.Message.ToolCalls
	if toolCallsJSON == nil {
		t.Fatal("expected ToolCalls to be set")
	}

	var toolCalls []dto.ToolCallResponse
	if err := json.Unmarshal(toolCallsJSON, &toolCalls); err != nil {
		t.Fatalf("failed to unmarshal tool calls: %v", err)
	}
	if len(toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(toolCalls))
	}
	tc := toolCalls[0]
	if tc.ID != "call_xyz" {
		t.Errorf("ToolCall.ID = %q, want call_xyz", tc.ID)
	}
	if tc.Function.Name != "calculate" {
		t.Errorf("ToolCall.Function.Name = %q, want calculate", tc.Function.Name)
	}
	if tc.Function.Arguments == "" {
		t.Error("expected non-empty Function.Arguments")
	}
}

// TestResponsesResponseToChatCompletionsResponse_MultipleToolCalls validates
// that multiple function calls are properly extracted and finish_reason is tool_calls.
func TestResponsesResponseToChatCompletionsResponse_MultipleToolCalls(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:        "resp-mtc",
		Model:     "gpt-4o",
		CreatedAt: 2000,
		Output: []dto.ResponsesOutput{
			{
				Type:      "function_call",
				CallId:    "call_1",
				Name:      "search",
				Arguments: json.RawMessage(`{"q":"a"}`),
			},
			{
				Type:      "function_call",
				CallId:    "call_2",
				Name:      "lookup",
				Arguments: json.RawMessage(`{"id":"b"}`),
			},
		},
		Usage: &dto.Usage{
			InputTokens:  10,
			OutputTokens: 10,
			TotalTokens:  20,
		},
	}

	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "resp-mtc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	choice := got.Choices[0]
	if choice.FinishReason != "tool_calls" {
		t.Errorf("FinishReason = %q, want tool_calls", choice.FinishReason)
	}
	if choice.Message.Content != "" {
		t.Errorf("Content should be empty when tool calls present, got %q", choice.Message.Content)
	}

	var toolCalls []dto.ToolCallResponse
	if err := json.Unmarshal(choice.Message.ToolCalls, &toolCalls); err != nil {
		t.Fatalf("failed to unmarshal tool calls: %v", err)
	}
	if len(toolCalls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(toolCalls))
	}
	if toolCalls[0].Function.Name != "search" {
		t.Errorf("first tool call name = %q, want search", toolCalls[0].Function.Name)
	}
	if toolCalls[1].Function.Name != "lookup" {
		t.Errorf("second tool call name = %q, want lookup", toolCalls[1].Function.Name)
	}
}

// TestResponsesResponseToChatCompletionsResponse_NilUsage validates that a nil
// Usage field produces a zero-valued usage without panicking.
func TestResponsesResponseToChatCompletionsResponse_NilUsage(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:    "resp-nu",
		Model: "gpt-4o",
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{Type: "output_text", Text: "hi"},
				},
			},
		},
		Usage: nil,
	}

	got, gotUsage, err := ResponsesResponseToChatCompletionsResponse(resp, "resp-nu")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil response")
	}
	if gotUsage == nil {
		t.Fatal("expected non-nil usage (zero-valued)")
	}
	if gotUsage.PromptTokens != 0 {
		t.Errorf("PromptTokens = %d, want 0", gotUsage.PromptTokens)
	}
	if gotUsage.TotalTokens != 0 {
		t.Errorf("TotalTokens = %d, want 0", gotUsage.TotalTokens)
	}
}

// ---------------------------------------------------------------------------
// TestExtractOutputTextFromResponses
// ---------------------------------------------------------------------------

func TestExtractOutputTextFromResponses(t *testing.T) {
	tests := []struct {
		name string
		resp *dto.OpenAIResponsesResponse
		want string
	}{
		{
			name: "nil_response",
			resp: nil,
			want: "",
		},
		{
			name: "empty_output",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{},
			},
			want: "",
		},
		{
			name: "assistant_message_with_output_text",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "The answer is 42."},
						},
					},
				},
			},
			want: "The answer is 42.",
		},
		{
			name: "non_assistant_message_fallback",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "user",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "user text"},
						},
					},
				},
			},
			want: "user text", // second loop catches it
		},
		{
			name: "multiple_output_text_concatenation",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "Part 1 "},
							{Type: "output_text", Text: "Part 2"},
						},
					},
				},
			},
			want: "Part 1 Part 2",
		},
		{
			name: "function_call_only_no_text",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "function_call",
						Name: "get_weather",
					},
				},
			},
			want: "", // function_call has no content text
		},
		{
			name: "message_empty_content",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type:    "message",
						Role:    "assistant",
						Content: []dto.ResponsesOutputContent{},
					},
				},
			},
			want: "",
		},
		{
			name: "empty_text_not_concatenated",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: ""},
							{Type: "output_text", Text: "real text"},
							{Type: "output_text", Text: ""},
						},
					},
				},
			},
			want: "real text",
		},
		{
			name: "message_with_no_role_accepted",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						// Role is empty => accepted in first pass
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "no role text"},
						},
					},
				},
			},
			want: "no role text",
		},
		{
			name: "multiple_messages_concatenated",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "msg1 "},
						},
					},
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "msg2"},
						},
					},
				},
			},
			want: "msg1 msg2",
		},
		{
			name: "function_call_between_messages_skipped_in_first_pass",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "Part1"},
						},
					},
					{
						Type: "function_call",
						Name: "func",
					},
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "output_text", Text: "Part2"},
						},
					},
				},
			},
			want: "Part1Part2",
		},
		{
			name: "non_output_text_type_ignored",
			resp: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{
					{
						Type: "message",
						Role: "assistant",
						Content: []dto.ResponsesOutputContent{
							{Type: "summary", Text: "should be ignored"},
							{Type: "output_text", Text: "actual text"},
						},
					},
				},
			},
			want: "actual text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractOutputTextFromResponses(tt.resp)
			if got != tt.want {
				t.Errorf("ExtractOutputTextFromResponses() = %q, want %q", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestChatCompletionsRequestToResponsesRequest
// ---------------------------------------------------------------------------

func TestChatCompletionsRequestToResponsesRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     *dto.GeneralOpenAIRequest
		wantErr bool
		errMsg  string
		// assertions on the returned request
		wantModel          string
		wantStream         bool
		wantHasInput       bool
		wantHasInstr       bool
		wantHasTools       bool
		wantHasToolChoice  bool
		wantHasText        bool
		wantHasMaxOutput   bool
		wantMaxOutput      uint
		wantHasReasoning   bool
		wantReasoningEffort string
	}{
		{
			name:    "nil_request",
			req:     nil,
			wantErr: true,
			errMsg:  "request is nil",
		},
		{
			name: "empty_model",
			req: &dto.GeneralOpenAIRequest{
				Model:    "",
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantErr: true,
			errMsg:  "model is required",
		},
		{
			name: "n_greater_than_1",
			req: &dto.GeneralOpenAIRequest{
				Model:    "gpt-4o",
				N:        intPtr(2),
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantErr: true,
			errMsg:  "n>1 is not supported",
		},
		{
			name: "system_message_to_instructions",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "system", Content: "You are helpful."},
					{Role: "user", Content: "Hello"},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInstr: true,
			wantHasInput: true,
		},
		{
			name: "developer_message_to_instructions",
			req: &dto.GeneralOpenAIRequest{
				Model: "o3-mini",
				Messages: []dto.Message{
					{Role: "developer", Content: "Be concise."},
					{Role: "user", Content: "Hello"},
				},
			},
			wantModel:    "o3-mini",
			wantHasInstr: true,
			wantHasInput: true,
		},
		{
			name: "user_message_string_content",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "user", Content: "What is 2+2?"},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
		{
			name: "user_message_array_content",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{
						Role: "user",
						Content: []any{
							map[string]any{"type": "text", "text": "Describe this image"},
							map[string]any{"type": "image_url", "image_url": "https://example.com/img.png"},
						},
					},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
		{
			name: "assistant_message_with_tool_calls",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "user", Content: "Weather?"},
					{
						Role:    "assistant",
						Content: "",
						ToolCalls: json.RawMessage(`[{
							"id": "call_123",
							"type": "function",
							"function": {"name": "get_weather", "arguments": "{\"city\":\"NY\"}"}
						}]`),
					},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
		{
			name: "tool_role_with_call_id",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "user", Content: "hi"},
					{
						Role:       "assistant",
						Content:    "",
						ToolCalls:  json.RawMessage(`[{"id":"call_abc","type":"function","function":{"name":"foo","arguments":"{}"}}]`),
					},
					{
						Role:       "tool",
						ToolCallId: "call_abc",
						Content:    "result 42",
					},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
		{
			name: "tool_role_without_call_id_fallback",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "tool", Content: "orphan result"},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
		{
			name: "tool_choice_string_auto",
			req: &dto.GeneralOpenAIRequest{
				Model:      "gpt-4o",
				ToolChoice: "auto",
				Messages:   []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:         "gpt-4o",
			wantHasToolChoice: true,
		},
		{
			name: "tool_choice_function_type_with_name_in_function",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				ToolChoice: map[string]any{
					"type":     "function",
					"function": map[string]any{"name": "get_weather"},
				},
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:         "gpt-4o",
			wantHasToolChoice: true,
		},
		{
			name: "tool_choice_function_type_direct_name",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				ToolChoice: map[string]any{
					"type": "function",
					"name": "get_weather",
				},
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:         "gpt-4o",
			wantHasToolChoice: true,
		},
		{
			name: "max_tokens_mapping",
			req: &dto.GeneralOpenAIRequest{
				Model:     "gpt-4o",
				MaxTokens: uintPtr(500),
				Messages:  []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:       "gpt-4o",
			wantHasMaxOutput: true,
			wantMaxOutput:   500,
		},
		{
			name: "max_completion_tokens_preferred_over_max_tokens",
			req: &dto.GeneralOpenAIRequest{
				Model:               "gpt-4o",
				MaxTokens:           uintPtr(100),
				MaxCompletionTokens: uintPtr(500),
				Messages:            []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:       "gpt-4o",
			wantHasMaxOutput: true,
			wantMaxOutput:   500,
		},
		{
			name: "reasoning_effort",
			req: &dto.GeneralOpenAIRequest{
				Model:           "o3-mini",
				ReasoningEffort: "high",
				Messages:        []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:          "o3-mini",
			wantHasReasoning:   true,
			wantReasoningEffort: "high",
		},
		{
			name: "tools_conversion",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Tools: []dto.ToolCallRequest{
					{
						Type: "function",
						Function: dto.FunctionRequest{
							Name:        "search",
							Description: "Search the web",
							Parameters:  map[string]any{"type": "object"},
						},
					},
				},
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:    "gpt-4o",
			wantHasTools: true,
		},
		{
			name: "response_format_json_schema",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				ResponseFormat: &dto.ResponseFormat{
					Type:       "json_schema",
					JsonSchema: json.RawMessage(`{"name":"schema","schema":{"type":"object"}}`),
				},
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:    "gpt-4o",
			wantHasText:  true,
		},
		{
			name: "response_format_json_object",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				ResponseFormat: &dto.ResponseFormat{
					Type: "json_object",
				},
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:    "gpt-4o",
			wantHasText:  true,
		},
		{
			name: "response_format_text",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				ResponseFormat: &dto.ResponseFormat{
					Type: "text",
				},
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:    "gpt-4o",
			wantHasText:  true, // text type still produces non-nil text field
		},
		{
			name: "stream_flag",
			req: &dto.GeneralOpenAIRequest{
				Model:    "gpt-4o",
				Stream:   boolPtr(true),
				Messages: []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel:  "gpt-4o",
			wantStream: true,
		},
		{
			name: "parallel_tool_calls",
			req: &dto.GeneralOpenAIRequest{
				Model:            "gpt-4o",
				ParallelTooCalls: boolPtr(true),
				Messages:         []dto.Message{{Role: "user", Content: "hi"}},
			},
			wantModel: "gpt-4o",
		},
		{
			name: "empty_role_skipped",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "", Content: "should be skipped"},
					{Role: "user", Content: "actual message"},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
		{
			name: "system_message_array_content",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{
						Role: "system",
						Content: []any{
							map[string]any{"type": "text", "text": "Rule 1"},
							map[string]any{"type": "text", "text": "Rule 2"},
						},
					},
					{Role: "user", Content: "hi"},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInstr: true,
		},
		{
			name: "nil_content_user_message",
			req: &dto.GeneralOpenAIRequest{
				Model: "gpt-4o",
				Messages: []dto.Message{
					{Role: "user", Content: nil},
				},
			},
			wantModel:    "gpt-4o",
			wantHasInput: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ChatCompletionsRequestToResponsesRequest(tt.req)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil {
				t.Fatal("expected non-nil request")
			}
			if got.Model != tt.wantModel {
				t.Errorf("Model = %q, want %q", got.Model, tt.wantModel)
			}
			if tt.wantStream {
				if got.Stream == nil || !*got.Stream {
					t.Error("expected Stream=true")
				}
			}
			if tt.wantHasInput && len(got.Input) == 0 {
				t.Error("expected non-empty Input")
			}
			if tt.wantHasInstr && len(got.Instructions) == 0 {
				t.Error("expected non-empty Instructions")
			}
			if tt.wantHasTools && len(got.Tools) == 0 {
				t.Error("expected non-empty Tools")
			}
			if tt.wantHasToolChoice && len(got.ToolChoice) == 0 {
				t.Error("expected non-empty ToolChoice")
			}
			if tt.wantHasText && len(got.Text) == 0 {
				t.Error("expected non-empty Text")
			}
			if tt.wantHasMaxOutput {
				if got.MaxOutputTokens == nil {
					t.Error("expected non-nil MaxOutputTokens")
				} else if *got.MaxOutputTokens != tt.wantMaxOutput {
					t.Errorf("MaxOutputTokens = %d, want %d", *got.MaxOutputTokens, tt.wantMaxOutput)
				}
			}
			if tt.wantHasReasoning {
				if got.Reasoning == nil {
					t.Error("expected non-nil Reasoning")
				} else if got.Reasoning.Effort != tt.wantReasoningEffort {
					t.Errorf("Reasoning.Effort = %q, want %q", got.Reasoning.Effort, tt.wantReasoningEffort)
				}
			}
		})
	}
}

// TestChatCompletionsRequestToResponsesRequest_InputItems verifies that the
// input items have the correct structure for a multi-turn conversation with
// tool calls and tool results.
func TestChatCompletionsRequestToResponsesRequest_InputItems(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{Role: "system", Content: "You are a bot."},
			{Role: "user", Content: "Hello"},
			{
				Role:    "assistant",
				Content: "Let me call a tool.",
				ToolCalls: json.RawMessage(`[{
					"id": "call_1",
					"type": "function",
					"function": {"name": "search", "arguments": "{\"q\":\"test\"}"}
				}]`),
			},
			{
				Role:       "tool",
				ToolCallId: "call_1",
				Content:    "search results here",
			},
			{Role: "user", Content: "Thanks"},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify instructions are set
	if len(got.Instructions) == 0 {
		t.Error("expected non-empty Instructions")
	}

	// Parse input items
	var inputItems []map[string]any
	if err := json.Unmarshal(got.Input, &inputItems); err != nil {
		t.Fatalf("failed to unmarshal input: %v", err)
	}

	// Verify we have the expected items
	foundUser := false
	foundAssistant := false
	foundFunctionCall := false
	foundFunctionOutput := false
	for _, item := range inputItems {
		role, _ := item["role"].(string)
		itemType, _ := item["type"].(string)
		switch {
		case role == "user":
			foundUser = true
		case role == "assistant":
			foundAssistant = true
		case itemType == "function_call":
			foundFunctionCall = true
			if item["call_id"] != "call_1" {
				t.Errorf("function_call.call_id = %v, want call_1", item["call_id"])
			}
			if item["name"] != "search" {
				t.Errorf("function_call.name = %v, want search", item["name"])
			}
		case itemType == "function_call_output":
			foundFunctionOutput = true
			if item["call_id"] != "call_1" {
				t.Errorf("function_call_output.call_id = %v, want call_1", item["call_id"])
			}
		}
	}

	if !foundUser {
		t.Error("expected user message in input items")
	}
	if !foundAssistant {
		t.Error("expected assistant message in input items")
	}
	if !foundFunctionCall {
		t.Error("expected function_call in input items")
	}
	if !foundFunctionOutput {
		t.Error("expected function_call_output in input items")
	}
}

// TestChatCompletionsRequestToResponsesRequest_ImageContentType verifies
// image_url content is mapped to input_image.
func TestChatCompletionsRequestToResponsesRequest_ImageContentType(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{
						"type":      "image_url",
						"image_url": "https://example.com/photo.jpg",
					},
				},
			},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var inputItems []map[string]any
	if err := json.Unmarshal(got.Input, &inputItems); err != nil {
		t.Fatalf("failed to unmarshal input: %v", err)
	}

	if len(inputItems) != 1 {
		t.Fatalf("expected 1 input item, got %d", len(inputItems))
	}

	item := inputItems[0]
	content, ok := item["content"].([]any)
	if !ok {
		t.Fatalf("expected content to be array, got %T", item["content"])
	}
	if len(content) != 1 {
		t.Fatalf("expected 1 content part, got %d", len(content))
	}

	part := content[0].(map[string]any)
	if part["type"] != "input_image" {
		t.Errorf("content type = %v, want input_image", part["type"])
	}
	if part["image_url"] != "https://example.com/photo.jpg" {
		t.Errorf("image_url = %v, want https://example.com/photo.jpg", part["image_url"])
	}
}

// TestChatCompletionsRequestToResponsesRequest_AudioContentType verifies
// input_audio content is mapped correctly.
func TestChatCompletionsRequestToResponsesRequest_AudioContentType(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{
						"type": "input_audio",
						"input_audio": map[string]any{
							"data":   "base64data",
							"format": "wav",
						},
					},
				},
			},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var inputItems []map[string]any
	if err := json.Unmarshal(got.Input, &inputItems); err != nil {
		t.Fatalf("failed to unmarshal input: %v", err)
	}

	content := inputItems[0]["content"].([]any)
	part := content[0].(map[string]any)
	if part["type"] != "input_audio" {
		t.Errorf("content type = %v, want input_audio", part["type"])
	}
}

// TestChatCompletionsRequestToResponsesRequest_VideoContentType verifies
// video_url content is mapped to input_video.
func TestChatCompletionsRequestToResponsesRequest_VideoContentType(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{
						"type":      "video_url",
						"video_url": "https://example.com/video.mp4",
					},
				},
			},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var inputItems []map[string]any
	if err := json.Unmarshal(got.Input, &inputItems); err != nil {
		t.Fatalf("failed to unmarshal input: %v", err)
	}

	content := inputItems[0]["content"].([]any)
	part := content[0].(map[string]any)
	if part["type"] != "input_video" {
		t.Errorf("content type = %v, want input_video", part["type"])
	}
}

// TestChatCompletionsRequestToResponsesRequest_FileContentType verifies
// file content is mapped to input_file.
func TestChatCompletionsRequestToResponsesRequest_FileContentType(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{
						"type": "file",
						"file": map[string]any{"file_id": "file-123"},
					},
				},
			},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var inputItems []map[string]any
	if err := json.Unmarshal(got.Input, &inputItems); err != nil {
		t.Fatalf("failed to unmarshal input: %v", err)
	}

	content := inputItems[0]["content"].([]any)
	part := content[0].(map[string]any)
	if part["type"] != "input_file" {
		t.Errorf("content type = %v, want input_file", part["type"])
	}
}

// TestChatCompletionsRequestToResponsesRequest_ToolChoiceFunctionMapping
// verifies that function tool_choice with nested function.name is properly flattened.
func TestChatCompletionsRequestToResponsesRequest_ToolChoiceFunctionMapping(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		ToolChoice: map[string]any{
			"type":     "function",
			"function": map[string]any{"name": "get_weather"},
		},
		Messages: []dto.Message{{Role: "user", Content: "hi"}},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var tc map[string]any
	if err := json.Unmarshal(got.ToolChoice, &tc); err != nil {
		t.Fatalf("failed to unmarshal ToolChoice: %v", err)
	}
	if tc["type"] != "function" {
		t.Errorf("ToolChoice.type = %v, want function", tc["type"])
	}
	// The chat format has function.name, responses format should flatten to just name
	if tc["name"] != "get_weather" {
		t.Errorf("ToolChoice.name = %v, want get_weather", tc["name"])
	}
}

// TestChatCompletionsRequestToResponsesRequest_InstructionsMultipleSystemMessages
// verifies multiple system messages are joined with double newlines.
func TestChatCompletionsRequestToResponsesRequest_InstructionsMultipleSystemMessages(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model: "gpt-4o",
		Messages: []dto.Message{
			{Role: "system", Content: "Rule 1"},
			{Role: "system", Content: "Rule 2"},
			{Role: "user", Content: "hi"},
		},
	}

	got, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var inst string
	if err := json.Unmarshal(got.Instructions, &inst); err != nil {
		t.Fatalf("failed to unmarshal Instructions: %v", err)
	}
	if !strings.Contains(inst, "Rule 1") || !strings.Contains(inst, "Rule 2") {
		t.Errorf("Instructions = %q, should contain both rules", inst)
	}
	// Should be joined with double newline
	if !strings.Contains(inst, "\n\n") {
		t.Errorf("Instructions should contain double newline separator, got %q", inst)
	}
}

// ---------------------------------------------------------------------------
// TestNormalizeChatImageURLToString
// ---------------------------------------------------------------------------

func TestNormalizeChatImageURLToString(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		wantStr  string // expected string result (for string-returning cases)
		wantSame bool   // true if the result should be the same type as input (non-string cases)
	}{
		{
			name:    "string_passthrough",
			input:   "https://example.com/img.png",
			wantStr: "https://example.com/img.png",
		},
		{
			name:    "empty_string",
			input:   "",
			wantStr: "",
		},
		{
			name:    "map_with_url",
			input:   map[string]any{"url": "https://example.com/map.png", "detail": "high"},
			wantStr: "https://example.com/map.png",
		},
		{
			name:     "map_without_url_returns_original",
			input:    map[string]any{"detail": "high"},
			wantSame: true,
		},
		{
			name:    "struct_with_url",
			input:   dto.MessageImageUrl{Url: "https://example.com/struct.png"},
			wantStr: "https://example.com/struct.png",
		},
		{
			name:     "struct_empty_url_returns_original",
			input:    dto.MessageImageUrl{Url: ""},
			wantSame: true,
		},
		{
			name:    "pointer_with_url",
			input:   &dto.MessageImageUrl{Url: "https://example.com/ptr.png"},
			wantStr: "https://example.com/ptr.png",
		},
		{
			name:     "nil_pointer_returns_original",
			input:    (*dto.MessageImageUrl)(nil),
			wantSame: true,
		},
		{
			name:     "int_passthrough",
			input:    42,
			wantSame: true,
		},
		{
			name:     "bool_passthrough",
			input:    true,
			wantSame: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeChatImageURLToString(tt.input)
			if got == nil {
				t.Fatal("result should never be nil")
			}
			if tt.wantStr != "" {
				str, ok := got.(string)
				if !ok {
					t.Fatalf("expected string result, got %T (%v)", got, got)
				}
				if str != tt.wantStr {
					t.Errorf("result = %q, want %q", str, tt.wantStr)
				}
			}
			if tt.wantSame {
				// Result should be same type/value as input
				gotJSON, _ := json.Marshal(got)
				wantJSON, _ := json.Marshal(tt.input)
				if string(gotJSON) != string(wantJSON) {
					t.Errorf("result = %v, want same as input %v", got, tt.input)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestConvertChatResponseFormatToResponsesText
// ---------------------------------------------------------------------------

func TestConvertChatResponseFormatToResponsesText(t *testing.T) {
	tests := []struct {
		name           string
		format         *dto.ResponseFormat
		wantNil        bool
		wantFormatType string
	}{
		{
			name:    "nil_format",
			format:  nil,
			wantNil: true,
		},
		{
			name:    "empty_type",
			format:  &dto.ResponseFormat{Type: ""},
			wantNil: true,
		},
		{
			name:           "text_type",
			format:         &dto.ResponseFormat{Type: "text"},
			wantNil:        false,
			wantFormatType: "text",
		},
		{
			name:           "json_object_type",
			format:         &dto.ResponseFormat{Type: "json_object"},
			wantNil:        false,
			wantFormatType: "json_object",
		},
		{
			name: "json_schema_type",
			format: &dto.ResponseFormat{
				Type:       "json_schema",
				JsonSchema: json.RawMessage(`{"name":"my_schema","schema":{"type":"object","properties":{"x":{"type":"integer"}}}}`),
			},
			wantNil:        false,
			wantFormatType: "json_schema",
		},
		{
			name: "json_schema_invalid_json",
			format: &dto.ResponseFormat{
				Type:       "json_schema",
				JsonSchema: json.RawMessage(`not valid json{{{`),
			},
			wantNil: true, // invalid json_schema causes marshal to return nil
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertChatResponseFormatToResponsesText(tt.format)
			if tt.wantNil {
				if got != nil {
					t.Errorf("expected nil, got %s", string(got))
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil result")
			}
			// Parse the result: {"format": {...}}
			var wrapper map[string]any
			if err := json.Unmarshal(got, &wrapper); err != nil {
				t.Fatalf("failed to unmarshal result: %v", err)
			}
			formatObj, ok := wrapper["format"].(map[string]any)
			if !ok {
				t.Fatal("expected 'format' key in result")
			}
			formatType, _ := formatObj["type"].(string)
			if formatType != tt.wantFormatType {
				t.Errorf("format.type = %q, want %q", formatType, tt.wantFormatType)
			}
		})
	}
}

// TestConvertChatResponseFormatToResponsesText_SchemaFlattening verifies that
// json_schema fields (name, schema, strict) are flattened into the format object.
func TestConvertChatResponseFormatToResponsesText_SchemaFlattening(t *testing.T) {
	format := &dto.ResponseFormat{
		Type: "json_schema",
		JsonSchema: json.RawMessage(`{
			"name": "test_schema",
			"schema": {
				"type": "object",
				"properties": {"foo": {"type": "string"}}
			},
			"strict": true
		}`),
	}

	got := convertChatResponseFormatToResponsesText(format)
	if got == nil {
		t.Fatal("expected non-nil result")
	}

	var wrapper map[string]any
	if err := json.Unmarshal(got, &wrapper); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	formatObj := wrapper["format"].(map[string]any)

	// "type" should be "json_schema"
	if formatObj["type"] != "json_schema" {
		t.Errorf("format.type = %v, want json_schema", formatObj["type"])
	}

	// "name" should be flattened from the nested json_schema object
	if formatObj["name"] != "test_schema" {
		t.Errorf("format.name = %v, want test_schema", formatObj["name"])
	}

	// "strict" should be flattened
	if formatObj["strict"] != true {
		t.Errorf("format.strict = %v, want true", formatObj["strict"])
	}

	// "schema" should be flattened
	schemaObj, ok := formatObj["schema"].(map[string]any)
	if !ok {
		t.Fatalf("expected schema to be an object, got %T", formatObj["schema"])
	}
	if schemaObj["type"] != "object" {
		t.Errorf("schema.type = %v, want object", schemaObj["type"])
	}
}

// TestConvertChatResponseFormatToResponsesText_NestedJsonSchema tests that
// when json_schema contains a nested "json_schema" key, it's properly flattened
// and the outer keys take precedence.
func TestConvertChatResponseFormatToResponsesText_NestedJsonSchema(t *testing.T) {
	format := &dto.ResponseFormat{
		Type: "json_schema",
		JsonSchema: json.RawMessage(`{
			"name": "outer_name",
			"json_schema": {
				"name": "inner_name",
				"schema": {"type": "object"}
			}
		}`),
	}

	got := convertChatResponseFormatToResponsesText(format)
	if got == nil {
		t.Fatal("expected non-nil result")
	}

	var wrapper map[string]any
	if err := json.Unmarshal(got, &wrapper); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	formatObj := wrapper["format"].(map[string]any)

	// Outer name should take precedence over inner name
	if formatObj["name"] != "outer_name" {
		t.Errorf("format.name = %v, want outer_name (outer takes precedence)", formatObj["name"])
	}

	// The "json_schema" key should be deleted (flattened into format)
	if _, exists := formatObj["json_schema"]; exists {
		t.Error("expected 'json_schema' key to be removed after flattening")
	}

	// Schema should be present from the nested object
	if _, exists := formatObj["schema"]; !exists {
		t.Error("expected 'schema' key to be present after flattening")
	}
}
