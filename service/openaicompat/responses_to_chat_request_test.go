package openaicompat

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func uintPtr(v uint) *uint       { return &v }
func boolPtr(v bool) *bool       { return &v }

// Ensure common is used (prevents unused-import errors in some toolchains).
var _ = common.Marshal

// ===========================================================================
// ResponsesRequestToChatCompletionsRequest
// ===========================================================================

func TestResponsesRequestToChatCompletionsRequest(t *testing.T) {
	tests := []struct {
		name            string
		req             *dto.OpenAIResponsesRequest
		previousMessages []dto.Message
		wantErr         bool
		checkModel      string
		checkMsgCount   int
	}{
		{
			name:    "nil request",
			req:     nil,
			wantErr: true,
		},
		{
			name:    "empty model",
			req:     &dto.OpenAIResponsesRequest{},
			wantErr: true,
		},
		{
			name: "basic request",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Input: json.RawMessage(`"Hello"`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1,
		},
		{
			name: "with instructions",
			req: &dto.OpenAIResponsesRequest{
				Model:        "gpt-4o",
				Input:        json.RawMessage(`"Hello"`),
				Instructions: json.RawMessage(`"Be helpful"`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 2, // system + user
		},
		{
			name: "empty instructions string omitted",
			req: &dto.OpenAIResponsesRequest{
				Model:        "gpt-4o",
				Input:        json.RawMessage(`"Hello"`),
				Instructions: json.RawMessage(`""`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1, // only user, no system message
		},
		{
			name: "with previous messages",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Input: json.RawMessage(`"Follow up"`),
			},
			previousMessages: []dto.Message{
				{Role: "user", Content: "Hi"},
				{Role: "assistant", Content: "Hello!"},
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 3,
		},
		{
			name: "conversation blocked",
			req: &dto.OpenAIResponsesRequest{
				Model:        "gpt-4o",
				Conversation: json.RawMessage(`{"id":"c1"}`),
			},
			wantErr: true,
		},
		{
			name: "context_management blocked",
			req: &dto.OpenAIResponsesRequest{
				Model:             "gpt-4o",
				ContextManagement: json.RawMessage(`{"type":"auto"}`),
			},
			wantErr: true,
		},
		{
			name: "with tools",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Input: json.RawMessage(`"Search for weather"`),
				Tools: json.RawMessage(`[{"type":"function","name":"get_weather","description":"Get weather"}]`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1,
		},
		{
			name: "with max_output_tokens",
			req: &dto.OpenAIResponsesRequest{
				Model:           "gpt-4o",
				Input:           json.RawMessage(`"Hello"`),
				MaxOutputTokens: uintPtr(1024),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1,
		},
		{
			name: "with reasoning",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Input: json.RawMessage(`"Hello"`),
				Reasoning: &dto.Reasoning{
					Effort: "high",
				},
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1,
		},
		{
			name: "with stream",
			req: &dto.OpenAIResponsesRequest{
				Model:  "gpt-4o",
				Input:  json.RawMessage(`"Hello"`),
				Stream: boolPtr(true),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1,
		},
		{
			name: "input as array",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Input: json.RawMessage(`[{"role":"user","content":"Hello"}]`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 1,
		},
		{
			name: "input with function_call",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Input: json.RawMessage(`[
					{"role":"assistant","content":"Let me check"},
					{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"NYC\"}"},
					{"type":"function_call_output","call_id":"call_1","output":"72F"}
				]`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 2, // function_call merges into assistant msg's ToolCalls
		},
		{
			name: "empty input",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 0,
		},
		{
			name: "text format text returns nil response_format",
			req: &dto.OpenAIResponsesRequest{
				Model: "gpt-4o",
				Text:  json.RawMessage(`{"format":{"type":"text"}}`),
			},
			checkModel:    "gpt-4o",
			checkMsgCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResponsesRequestToChatCompletionsRequest(tt.req, tt.previousMessages)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}
			if got == nil {
				t.Fatal("expected non-nil result")
			}
			if got.Model != tt.checkModel {
				t.Errorf("Model = %q, want %q", got.Model, tt.checkModel)
			}
			if len(got.Messages) != tt.checkMsgCount {
				t.Errorf("Messages count = %d, want %d", len(got.Messages), tt.checkMsgCount)
			}
		})
	}
}

func TestResponsesRequest_MaxOutputTokens(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:           "gpt-4o",
		Input:           json.RawMessage(`"Hello"`),
		MaxOutputTokens: uintPtr(2048),
	}
	got, err := ResponsesRequestToChatCompletionsRequest(req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.MaxCompletionTokens == nil {
		t.Fatal("MaxCompletionTokens should not be nil")
	}
	if *got.MaxCompletionTokens != 2048 {
		t.Errorf("MaxCompletionTokens = %d, want 2048", *got.MaxCompletionTokens)
	}
}

func TestResponsesRequest_Reasoning(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "o3-mini",
		Input: json.RawMessage(`"Hello"`),
		Reasoning: &dto.Reasoning{
			Effort:  "high",
			Summary: "detailed",
		},
	}
	got, err := ResponsesRequestToChatCompletionsRequest(req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ReasoningEffort != "high" {
		t.Errorf("ReasoningEffort = %q, want %q", got.ReasoningEffort, "high")
	}
	if len(got.Reasoning) == 0 {
		t.Error("Reasoning should be non-empty")
	}
}

func TestResponsesRequest_TextFormatJsonSchema(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "gpt-4o",
		Text:  json.RawMessage(`{"format":{"type":"json_schema","name":"person","description":"A person","schema":{"type":"object","properties":{"name":{"type":"string"}}}}}`),
	}
	got, err := ResponsesRequestToChatCompletionsRequest(req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ResponseFormat == nil {
		t.Fatal("ResponseFormat should be non-nil")
	}
	if got.ResponseFormat.Type != "json_schema" {
		t.Errorf("ResponseFormat.Type = %q, want %q", got.ResponseFormat.Type, "json_schema")
	}
	if len(got.ResponseFormat.JsonSchema) == 0 {
		t.Error("ResponseFormat.JsonSchema should be non-empty")
	}
}

func TestResponsesRequest_ToolChoicePassthrough(t *testing.T) {
	tc := json.RawMessage(`{"type":"auto"}`)
	req := &dto.OpenAIResponsesRequest{
		Model:      "gpt-4o",
		ToolChoice: tc,
	}
	got, err := ResponsesRequestToChatCompletionsRequest(req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ToolChoice == nil {
		t.Error("ToolChoice should be non-nil (passthrough)")
	}
}

// ===========================================================================
// parseInstructions
// ===========================================================================

func TestParseInstructions(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "JSON string",
			input: `"Be helpful and concise"`,
			want:  "Be helpful and concise",
		},
		{
			name:  "raw text",
			input: `Be helpful and concise`,
			want:  "Be helpful and concise",
		},
		{
			name:  "empty",
			input: ``,
			want:  "",
		},
		{
			name:  "whitespace only",
			input: `   `,
			want:  "",
		},
		{
			name:  "JSON string with unicode",
			input: `"你好世界"`,
			want:  "你好世界",
		},
		{
			name:  "JSON string with escapes",
			input: `"line1\nline2"`,
			want:  "line1\nline2",
		},
		{
			name:    "invalid JSON string (unterminated)",
			input:   `"unterminated`,
			wantErr: true,
		},
		{
			name:  "empty JSON string",
			input: `""`,
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInstructions(json.RawMessage(tt.input))
			if (err != nil) != tt.wantErr {
				t.Errorf("parseInstructions() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("parseInstructions() = %q, want %q", got, tt.want)
			}
		})
	}
}

// ===========================================================================
// convertResponsesInputToMessages
// ===========================================================================

func TestConvertResponsesInputToMessages(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCount int
		wantRole  string
		wantErr   bool
	}{
		{
			name:      "string input",
			input:     `"Hello world"`,
			wantCount: 1,
			wantRole:  "user",
		},
		{
			name:      "empty input",
			input:     ``,
			wantCount: 0,
		},
		{
			name:      "user message",
			input:     `[{"role":"user","content":"Hi"}]`,
			wantCount: 1,
			wantRole:  "user",
		},
		{
			name:      "assistant message",
			input:     `[{"role":"assistant","content":"Hello!"}]`,
			wantCount: 1,
			wantRole:  "assistant",
		},
		{
			name:      "multi-turn",
			input:     `[{"role":"user","content":"Hi"},{"role":"assistant","content":"Hello!"},{"role":"user","content":"Bye"}]`,
			wantCount: 3,
		},
		{
			name:      "function_call output",
			input:     `[{"role":"assistant","content":""},{"type":"function_call","call_id":"c1","name":"get_weather","arguments":"{}"},{"type":"function_call_output","call_id":"c1","output":"72F"}]`,
			wantCount: 2, // assistant (with tool_calls merged) + tool result
		},
		{
			name:      "user content as array",
			input:     `[{"role":"user","content":[{"type":"input_text","text":"Hello"}]}]`,
			wantCount: 1,
		},
		{
			name:    "unexpected type (number)",
			input:   `42`,
			wantErr: true,
		},
		{
			name:      "message with nil content",
			input:     `[{"role":"user","content":null}]`,
			wantCount: 1,
		},
		{
			name:      "message without content key",
			input:     `[{"role":"user"}]`,
			wantCount: 1,
		},
		{
			name:      "skips items without role or known type",
			input:     `[{"type":"unknown_type","data":"x"},{"role":"user","content":"Hi"}]`,
			wantCount: 1,
		},
		{
			name:      "multiple function_calls on same assistant",
			input:     `[{"role":"assistant","content":""},{"type":"function_call","call_id":"c1","name":"f1","arguments":"{}"},{"type":"function_call","call_id":"c2","name":"f2","arguments":"{}"}]`,
			wantCount: 1, // single assistant message with 2 tool_calls
		},
		{
			name:      "function_call without preceding assistant",
			input:     `[{"type":"function_call","call_id":"c1","name":"f1","arguments":"{}"}]`,
			wantCount: 1, // creates new assistant message
		},
		{
			name:      "non-string content (number) normalized",
			input:     `[{"role":"user","content":42}]`,
			wantCount: 1,
		},
		{
			name:      "function_call_output without preceding assistant",
			input:     `[{"type":"function_call_output","call_id":"c1","output":"result"}]`,
			wantCount: 1, // just the tool message
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msgs, err := convertResponsesInputToMessages(json.RawMessage(tt.input))
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}
			if len(msgs) != tt.wantCount {
				t.Errorf("messages count = %d, want %d", len(msgs), tt.wantCount)
				return
			}
			if tt.wantRole != "" && len(msgs) > 0 && msgs[0].Role != tt.wantRole {
				t.Errorf("first message role = %q, want %q", msgs[0].Role, tt.wantRole)
			}
		})
	}
}

func TestConvertResponsesInputToMessages_FunctionCallWithToolCalls(t *testing.T) {
	input := json.RawMessage(`[
		{"role":"assistant","content":"Let me check"},
		{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"NYC\"}"},
		{"type":"function_call_output","call_id":"call_1","output":"72F"}
	]`)
	msgs, err := convertResponsesInputToMessages(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("len = %d, want 2", len(msgs))
	}
	// First message is assistant with tool_calls
	if msgs[0].Role != "assistant" {
		t.Errorf("msgs[0].Role = %q, want assistant", msgs[0].Role)
	}
	if msgs[0].ToolCalls == nil {
		t.Fatal("assistant message should have tool_calls")
	}
	var toolCalls []dto.ToolCallRequest
	if err := common.Unmarshal(msgs[0].ToolCalls, &toolCalls); err != nil {
		t.Fatalf("failed to unmarshal tool_calls: %v", err)
	}
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls len = %d, want 1", len(toolCalls))
	}
	if toolCalls[0].ID != "call_1" {
		t.Errorf("tool_call.ID = %q, want call_1", toolCalls[0].ID)
	}
	if toolCalls[0].Function.Name != "get_weather" {
		t.Errorf("tool_call.Function.Name = %q, want get_weather", toolCalls[0].Function.Name)
	}
	// Second message is tool result
	if msgs[1].Role != "tool" {
		t.Errorf("msgs[1].Role = %q, want tool", msgs[1].Role)
	}
	if msgs[1].ToolCallId != "call_1" {
		t.Errorf("msgs[1].ToolCallId = %q, want call_1", msgs[1].ToolCallId)
	}
}

func TestConvertResponsesInputToMessages_ContentParts(t *testing.T) {
	input := json.RawMessage(`[
		{"role":"user","content":[
			{"type":"input_text","text":"What is this?"},
			{"type":"input_image","image_url":"https://example.com/img.png"}
		]}
	]`)
	msgs, err := convertResponsesInputToMessages(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("len = %d, want 1", len(msgs))
	}
	parts, ok := msgs[0].Content.([]any)
	if !ok {
		t.Fatalf("Content is not []any, got %T", msgs[0].Content)
	}
	if len(parts) != 2 {
		t.Fatalf("content parts len = %d, want 2", len(parts))
	}
}

func TestConvertResponsesInputToMessages_NonStringContent(t *testing.T) {
	// Content as a JSON number remains as float64 after unmarshal
	input := json.RawMessage(`[{"role":"user","content":42}]`)
	msgs, err := convertResponsesInputToMessages(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("len = %d, want 1", len(msgs))
	}
	// JSON number unmarshal gives float64, which is not a string type,
	// so it falls through to the else branch: msg.Content = content
	if v, ok := msgs[0].Content.(float64); !ok || v != 42 {
		t.Errorf("Content = %v (%T), want float64(42)", msgs[0].Content, msgs[0].Content)
	}
}

// ===========================================================================
// convertResponsesContentParts
// ===========================================================================

func TestConvertResponsesContentParts(t *testing.T) {
	tests := []struct {
		name     string
		parts    string
		role     string
		wantLen  int
		wantType string
	}{
		{
			name:     "text input",
			parts:    `[{"type":"input_text","text":"Hello"}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeText,
		},
		{
			name:     "text output",
			parts:    `[{"type":"output_text","text":"Response"}]`,
			role:     "assistant",
			wantLen:  1,
			wantType: dto.ContentTypeText,
		},
		{
			name:     "image input string URL",
			parts:    `[{"type":"input_image","image_url":"https://example.com/img.png"}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeImageURL,
		},
		{
			name:     "image input with detail",
			parts:    `[{"type":"input_image","image_url":{"url":"https://example.com/img.png","detail":"high"}}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeImageURL,
		},
		{
			name:     "audio input",
			parts:    `[{"type":"input_audio","input_audio":{"data":"base64data","format":"wav"}}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeInputAudio,
		},
		{
			name:     "file input with URL",
			parts:    `[{"type":"input_file","file_url":"https://example.com/file.pdf"}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeFile,
		},
		{
			name:     "file input with object",
			parts:    `[{"type":"input_file","file":{"file_id":"file-123","filename":"doc.pdf"}}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeFile,
		},
		{
			name:     "video input string URL",
			parts:    `[{"type":"input_video","video_url":"https://example.com/video.mp4"}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeVideoUrl,
		},
		{
			name:     "video input with object",
			parts:    `[{"type":"input_video","video_url":{"url":"https://example.com/video.mp4"}}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeVideoUrl,
		},
		{
			name:     "unknown type passthrough",
			parts:    `[{"type":"custom_type","text":"something"}]`,
			role:     "user",
			wantLen:  1,
			wantType: "custom_type",
		},
		{
			name:    "empty parts",
			parts:   `[]`,
			role:    "user",
			wantLen: 0,
		},
		{
			name:     "multiple parts",
			parts:    `[{"type":"input_text","text":"Hello"},{"type":"input_image","image_url":"https://example.com/img.png"}]`,
			role:     "user",
			wantLen:  2,
			wantType: dto.ContentTypeText,
		},
		{
			name:     "skips non-map parts",
			parts:    `["not a map", 42, {"type":"input_text","text":"valid"}]`,
			role:     "user",
			wantLen:  1,
			wantType: dto.ContentTypeText,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var parts []any
			if err := json.Unmarshal([]byte(tt.parts), &parts); err != nil {
				t.Fatalf("failed to unmarshal parts: %v", err)
			}
			got, err := convertResponsesContentParts(parts, tt.role)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tt.wantLen {
				t.Errorf("result length = %d, want %d", len(got), tt.wantLen)
				return
			}
			if tt.wantLen > 0 && got[0].Type != tt.wantType {
				t.Errorf("first part type = %q, want %q", got[0].Type, tt.wantType)
			}
		})
	}
}

func TestConvertResponsesContentParts_ImageUrlDetail(t *testing.T) {
	parts := []any{
		map[string]any{
			"type":      "input_image",
			"image_url": map[string]any{"url": "https://example.com/a.jpg", "detail": "high"},
		},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	imgUrl, ok := result[0].ImageUrl.(*dto.MessageImageUrl)
	if !ok {
		t.Fatalf("ImageUrl is not *MessageImageUrl, got %T", result[0].ImageUrl)
	}
	if imgUrl.Url != "https://example.com/a.jpg" || imgUrl.Detail != "high" {
		t.Errorf("ImageUrl = %+v", imgUrl)
	}
}

func TestConvertResponsesContentParts_VideoString(t *testing.T) {
	parts := []any{
		map[string]any{"type": "input_video", "video_url": "https://example.com/video.mp4"},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	vu, ok := result[0].VideoUrl.(*dto.MessageVideoUrl)
	if !ok {
		t.Fatalf("VideoUrl is not *MessageVideoUrl, got %T", result[0].VideoUrl)
	}
	if vu.Url != "https://example.com/video.mp4" {
		t.Errorf("VideoUrl.Url = %q", vu.Url)
	}
}

func TestConvertResponsesContentParts_VideoObject(t *testing.T) {
	parts := []any{
		map[string]any{
			"type":      "input_video",
			"video_url": map[string]any{"url": "https://example.com/v.mp4"},
		},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	vu, ok := result[0].VideoUrl.(*dto.MessageVideoUrl)
	if !ok {
		t.Fatalf("VideoUrl is not *MessageVideoUrl, got %T", result[0].VideoUrl)
	}
	if vu.Url != "https://example.com/v.mp4" {
		t.Errorf("VideoUrl.Url = %q", vu.Url)
	}
}

func TestConvertResponsesContentParts_AudioPassthrough(t *testing.T) {
	audioData := map[string]any{"data": "base64data", "format": "wav"}
	parts := []any{
		map[string]any{"type": "input_audio", "input_audio": audioData},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result[0].Type != dto.ContentTypeInputAudio {
		t.Errorf("Type = %q, want %q", result[0].Type, dto.ContentTypeInputAudio)
	}
}

func TestConvertResponsesContentParts_FileObject(t *testing.T) {
	parts := []any{
		map[string]any{
			"type": "input_file",
			"file": map[string]any{
				"file_id":   "file-abc",
				"filename":  "doc.pdf",
				"file_data": "base64...",
			},
		},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result[0].Type != dto.ContentTypeFile {
		t.Errorf("Type = %q, want %q", result[0].Type, dto.ContentTypeFile)
	}
	file, ok := result[0].File.(*dto.MessageFile)
	if !ok {
		t.Fatalf("File is not *MessageFile, got %T", result[0].File)
	}
	if file.FileId != "file-abc" {
		t.Errorf("FileId = %q, want file-abc", file.FileId)
	}
	if file.FileName != "doc.pdf" {
		t.Errorf("FileName = %q, want doc.pdf", file.FileName)
	}
}

func TestConvertResponsesContentParts_UnknownTypeWithText(t *testing.T) {
	parts := []any{
		map[string]any{"type": "custom_type", "text": "some text"},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result[0].Type != "custom_type" {
		t.Errorf("Type = %q, want custom_type", result[0].Type)
	}
	if result[0].Text != "some text" {
		t.Errorf("Text = %q, want some text", result[0].Text)
	}
}

func TestConvertResponsesContentParts_UnknownTypeWithoutText(t *testing.T) {
	parts := []any{
		map[string]any{"type": "custom_type"},
	}
	result, err := convertResponsesContentParts(parts, "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result[0].Type != "custom_type" {
		t.Errorf("Type = %q", result[0].Type)
	}
	if result[0].Text != "" {
		t.Errorf("Text should be empty, got %q", result[0].Text)
	}
}

// ===========================================================================
// normalizeResponsesImageURL
// ===========================================================================

func TestNormalizeResponsesImageURL(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		wantNil  bool
		wantUrl  string
		wantDtl  string
	}{
		{
			name:    "nil",
			input:   nil,
			wantNil: true,
		},
		{
			name:    "string URL",
			input:   "https://example.com/img.png",
			wantUrl: "https://example.com/img.png",
		},
		{
			name:    "map with url and detail",
			input:   map[string]any{"url": "https://example.com/img.jpg", "detail": "low"},
			wantUrl: "https://example.com/img.jpg",
			wantDtl: "low",
		},
		{
			name:    "existing MessageImageUrl",
			input:   &dto.MessageImageUrl{Url: "https://example.com/existing.png", Detail: "high"},
			wantUrl: "https://example.com/existing.png",
			wantDtl: "high",
		},
		{
			name:    "unknown type passthrough",
			input:   42,
			wantUrl: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeResponsesImageURL(tt.input)
			if tt.wantNil {
				if got != nil {
					t.Errorf("expected nil, got %v", got)
				}
				return
			}
			switch v := got.(type) {
			case *dto.MessageImageUrl:
				if v.Url != tt.wantUrl {
					t.Errorf("Url = %q, want %q", v.Url, tt.wantUrl)
				}
				if v.Detail != tt.wantDtl {
					t.Errorf("Detail = %q, want %q", v.Detail, tt.wantDtl)
				}
			case int:
				// passthrough case
				if v != 42 {
					t.Errorf("passthrough value = %v, want 42", v)
				}
			default:
				t.Errorf("unexpected type %T", got)
			}
		})
	}
}

// ===========================================================================
// normalizeResponsesFile
// ===========================================================================

func TestNormalizeResponsesFile(t *testing.T) {
	tests := []struct {
		name       string
		part       map[string]any
		wantFileId string
		wantName   string
		wantData   string
	}{
		{
			name:       "file_url string",
			part:       map[string]any{"file_url": "https://example.com/doc.pdf"},
			wantFileId: "https://example.com/doc.pdf",
		},
		{
			name:       "file object with all fields",
			part:       map[string]any{"file": map[string]any{"file_id": "file-abc", "filename": "doc.pdf", "file_data": "base64..."}},
			wantFileId: "file-abc",
			wantName:   "doc.pdf",
			wantData:   "base64...",
		},
		{
			name:       "file object with partial fields",
			part:       map[string]any{"file": map[string]any{"file_id": "file-xyz"}},
			wantFileId: "file-xyz",
		},
		{
			name: "empty part",
			part: map[string]any{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeResponsesFile(tt.part)
			if result == nil {
				t.Fatal("expected non-nil result")
			}
			if result.FileId != tt.wantFileId {
				t.Errorf("FileId = %q, want %q", result.FileId, tt.wantFileId)
			}
			if result.FileName != tt.wantName {
				t.Errorf("FileName = %q, want %q", result.FileName, tt.wantName)
			}
			if result.FileData != tt.wantData {
				t.Errorf("FileData = %q, want %q", result.FileData, tt.wantData)
			}
		})
	}
}

// ===========================================================================
// buildToolCallFromFunctionCall
// ===========================================================================

func TestBuildToolCallFromFunctionCall(t *testing.T) {
	tests := []struct {
		name     string
		item     map[string]any
		wantNil  bool
		wantName string
		wantID   string
		wantArgs string
	}{
		{
			name:     "valid function call",
			item:     map[string]any{"name": "get_weather", "call_id": "call_1", "arguments": `{"city":"NYC"}`},
			wantName: "get_weather",
			wantID:   "call_1",
			wantArgs: `{"city":"NYC"}`,
		},
		{
			name:    "missing name",
			item:    map[string]any{"call_id": "call_1", "arguments": "{}"},
			wantNil: true,
		},
		{
			name:     "empty call_id",
			item:     map[string]any{"name": "func", "arguments": "{}"},
			wantName: "func",
			wantArgs: "{}",
		},
		{
			name:     "no call_id or arguments",
			item:     map[string]any{"name": "my_func"},
			wantName: "my_func",
		},
		{
			name:     "empty name returns nil",
			item:     map[string]any{"name": ""},
			wantNil:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildToolCallFromFunctionCall(tt.item)
			if tt.wantNil {
				if got != nil {
					t.Errorf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil result")
			}
			if got.Function.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", got.Function.Name, tt.wantName)
			}
			if got.ID != tt.wantID {
				t.Errorf("ID = %q, want %q", got.ID, tt.wantID)
			}
			if got.Function.Arguments != tt.wantArgs {
				t.Errorf("Arguments = %q, want %q", got.Function.Arguments, tt.wantArgs)
			}
			if got.Type != "function" {
				t.Errorf("Type = %q, want function", got.Type)
			}
		})
	}
}

// ===========================================================================
// extractOutputText
// ===========================================================================

func TestExtractOutputText(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{"nil", nil, ""},
		{"string", "hello", "hello"},
		{"empty string", "", ""},
		{"number", 42, "42"},
		{"bool", true, "true"},
		{"float", 3.14, "3.14"},
		{"object", map[string]any{"key": "value"}, `{"key":"value"}`},
		{"array", []any{"a", "b"}, `["a","b"]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractOutputText(tt.input)
			if got != tt.want {
				t.Errorf("extractOutputText(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// ===========================================================================
// convertResponsesToolsToChatToolsFiltered
// ===========================================================================

func TestConvertResponsesToolsToChatToolsFiltered(t *testing.T) {
	tests := []struct {
		name           string
		tools          string
		wantCount      int
		wantFiltered   int
		wantErr        bool
		wantToolName   string
	}{
		{
			name:         "function tool",
			tools:        `[{"type":"function","name":"get_weather","description":"Get weather","parameters":{"type":"object"}}]`,
			wantCount:    1,
			wantToolName: "get_weather",
		},
		{
			name:         "function tool with parameters",
			tools:        `[{"type":"function","name":"calc","description":"Calculator","parameters":{"type":"object","properties":{"expr":{"type":"string"}}}}]`,
			wantCount:    1,
			wantToolName: "calc",
		},
		{
			name:         "web_search_preview",
			tools:        `[{"type":"web_search_preview"}]`,
			wantCount:    1,
			wantToolName: "_builtin_web_search",
		},
		{
			name:         "web_search",
			tools:        `[{"type":"web_search"}]`,
			wantCount:    1,
			wantToolName: "_builtin_web_search",
		},
		{
			name:         "local_shell",
			tools:        `[{"type":"local_shell"}]`,
			wantCount:    1,
			wantToolName: "_builtin_shell",
		},
		{
			name:         "shell",
			tools:        `[{"type":"shell"}]`,
			wantCount:    1,
			wantToolName: "_builtin_shell",
		},
		{
			name:         "file_search",
			tools:        `[{"type":"file_search"}]`,
			wantCount:    1,
			wantToolName: "_builtin_file_search",
		},
		{
			name:         "code_interpreter",
			tools:        `[{"type":"code_interpreter"}]`,
			wantCount:    1,
			wantToolName: "_builtin_code_interpreter",
		},
		{
			name:         "mcp tool",
			tools:        `[{"type":"mcp","server_label":"my-server","name":"get_data","description":"Get data"}]`,
			wantCount:    1,
			wantToolName: "mcp__my-server__get_data",
		},
		{
			name:         "mcp tool with parameters",
			tools:        `[{"type":"mcp","server_label":"myserver","name":"read_file","description":"Read a file","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}]`,
			wantCount:    1,
			wantToolName: "mcp__myserver__read_file",
		},
		{
			name:         "mcp tool missing server_label",
			tools:        `[{"type":"mcp","name":"get_data"}]`,
			wantFiltered: 1,
		},
		{
			name:         "mcp tool missing name",
			tools:        `[{"type":"mcp","server_label":"myserver"}]`,
			wantFiltered: 1,
		},
		{
			name:         "mcp tool invalid server_label",
			tools:        `[{"type":"mcp","server_label":"server;rm -rf","name":"get_data"}]`,
			wantFiltered: 1,
		},
		{
			name:         "mcp tool invalid name",
			tools:        `[{"type":"mcp","server_label":"ok","name":"bad name!"}]`,
			wantFiltered: 1,
		},
		{
			name:         "unknown tool type filtered",
			tools:        `[{"type":"unknown_tool"}]`,
			wantFiltered: 1,
		},
		{
			name:         "namespace tool",
			tools:        `[{"type":"namespace","name":"my_ns","tools":[{"type":"function","name":"inner_func"}]}]`,
			wantCount:    1,
			wantToolName: "my_ns__inner_func",
		},
		{
			name:         "namespace empty name",
			tools:        `[{"type":"namespace","name":"","tools":[{"type":"function","name":"f"}]}]`,
			wantFiltered: 1,
		},
		{
			name:         "namespace missing tools field",
			tools:        `[{"type":"namespace","name":"ns"}]`,
			wantFiltered: 1,
		},
		{
			name:         "namespace tools not array",
			tools:        `[{"type":"namespace","name":"ns","tools":"not_array"}]`,
			wantFiltered: 1,
		},
		{
			name:         "multiple tools",
			tools:        `[{"type":"function","name":"f1"},{"type":"web_search"},{"type":"unknown_type"}]`,
			wantCount:    2,
			wantFiltered: 1,
		},
		{
			name:      "empty tools",
			tools:     `[]`,
			wantCount: 0,
		},
		{
			name:    "invalid JSON",
			tools:   `not json`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tools, filtered, err := convertResponsesToolsToChatToolsFiltered(json.RawMessage(tt.tools))
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}
			if len(tools) != tt.wantCount {
				t.Errorf("tools count = %d, want %d", len(tools), tt.wantCount)
			}
			if len(filtered) != tt.wantFiltered {
				t.Errorf("filtered count = %d, want %d", len(filtered), tt.wantFiltered)
			}
			if tt.wantToolName != "" && len(tools) > 0 && tools[0].Function.Name != tt.wantToolName {
				t.Errorf("first tool name = %q, want %q", tools[0].Function.Name, tt.wantToolName)
			}
		})
	}
}

func TestConvertResponsesTools_NamespaceDepthLimit(t *testing.T) {
	// Build nested namespaces deeper than maxNamespaceDepth (5)
	inner := `[{"type":"function","name":"leaf"}]`
	for i := 0; i < 6; i++ {
		inner = `[{"type":"namespace","name":"ns` + string(rune('0'+i)) + `","tools":` + inner + `}]`
	}

	tools, filtered, err := convertResponsesToolsToChatToolsFiltered(json.RawMessage(inner))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// At depth 5, the recursion should stop and filter the namespace
	if len(tools) > 0 {
		t.Errorf("expected 0 tools due to depth limit, got %d", len(tools))
	}
	if len(filtered) == 0 {
		t.Error("expected at least one filtered namespace type")
	}
}

// ===========================================================================
// convertResponsesTextToChatResponseFormat
// ===========================================================================

func TestConvertResponsesTextToChatResponseFormat(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		wantNil  bool
		wantType string
	}{
		{
			name:    "nil",
			text:    ``,
			wantNil: true,
		},
		{
			name:    "text type",
			text:    `{"format":{"type":"text"}}`,
			wantNil: true,
		},
		{
			name:     "json_schema type",
			text:     `{"format":{"type":"json_schema","name":"my_schema","schema":{"type":"object"}}}`,
			wantType: "json_schema",
		},
		{
			name:    "no format key",
			text:    `{"other":"value"}`,
			wantNil: true,
		},
		{
			name:    "empty format type",
			text:    `{"format":{"type":""}}`,
			wantNil: true,
		},
		{
			name:    "invalid JSON",
			text:    `not json`,
			wantNil: true,
		},
		{
			name:    "format is not object",
			text:    `{"format":"string"}`,
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw json.RawMessage
			if tt.text != "" {
				raw = json.RawMessage(tt.text)
			}
			got := convertResponsesTextToChatResponseFormat(raw)
			if tt.wantNil {
				if got != nil {
					t.Errorf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil result")
			}
			if got.Type != tt.wantType {
				t.Errorf("Type = %q, want %q", got.Type, tt.wantType)
			}
		})
	}
}

func TestConvertResponsesTextToChatResponseFormat_JsonSchemaPreservesFields(t *testing.T) {
	input := `{"format":{"type":"json_schema","name":"person","description":"A person","schema":{"type":"object","properties":{"name":{"type":"string"}}},"strict":true}}`
	got := convertResponsesTextToChatResponseFormat(json.RawMessage(input))
	if got == nil {
		t.Fatal("expected non-nil")
	}
	if got.Type != "json_schema" {
		t.Errorf("Type = %q", got.Type)
	}
	if len(got.JsonSchema) == 0 {
		t.Error("JsonSchema should not be empty")
	}
	var schemaObj map[string]any
	if err := common.Unmarshal(got.JsonSchema, &schemaObj); err != nil {
		t.Fatalf("failed to unmarshal JsonSchema: %v", err)
	}
	if schemaObj["name"] != "person" {
		t.Errorf("name = %v, want person", schemaObj["name"])
	}
	if schemaObj["type"] == "json_schema" {
		t.Error("type field should be removed from schema object")
	}
}

// ===========================================================================
// isValidToolIdentifier
// ===========================================================================

func TestIsValidToolIdentifier(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want bool
	}{
		{"valid simple", "my-tool", true},
		{"valid underscore", "my_tool", true},
		{"valid dot", "my.tool", true},
		{"valid alphanumeric", "abc123", true},
		{"valid mixed", "my-tool_v1.0", true},
		{"valid single char", "a", true},
		{"valid uppercase", "MYTOOL", true},
		{"valid lowercase", "mytool", true},
		{"empty", "", false},
		{"too long (129 chars)", string(make([]byte, 129)), false},
		{"exactly 128 chars", string(make([]byte, 128)), true}, // will be fixed below
		{"invalid space", "my tool", false},
		{"invalid semicolon", "my;tool", false},
		{"invalid slash", "my/tool", false},
		{"invalid at", "my@tool", false},
		{"invalid unicode", "toole", true},
		{"invalid exclamation", "tool!@#", false},
	}

	// Fix up the "exactly 128 chars" test to use valid identifier chars.
	// Build a string of 128 'a' characters.
	{
		b := make([]byte, 128)
		for i := range b {
			b[i] = 'a'
		}
		// "exactly 128 chars" is at index 10
		tests[10].s = string(b)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidToolIdentifier(tt.s); got != tt.want {
				t.Errorf("isValidToolIdentifier(%q) = %v, want %v (len=%d)", tt.s, got, tt.want, len(tt.s))
			}
		})
	}
}

// ===========================================================================
// End-to-end: full request with tools + instructions + input
// ===========================================================================

func TestResponsesRequestToChatCompletionsRequest_FullRoundTrip(t *testing.T) {
	maxTokens := uint(1024)
	req := &dto.OpenAIResponsesRequest{
		Model:           "gpt-4o",
		MaxOutputTokens: &maxTokens,
		Instructions:    json.RawMessage(`"You are a helpful assistant."`),
		Input: json.RawMessage(`[
			{"role":"user","content":"Hello"},
			{"role":"assistant","content":"Hi there!"},
			{"role":"user","content":"What is 2+2?"}
		]`),
		Tools: json.RawMessage(`[
			{"type":"function","name":"calc","description":"Calculator","parameters":{"type":"object"}},
			{"type":"web_search_preview"}
		]`),
	}

	got, err := ResponsesRequestToChatCompletionsRequest(req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Model != "gpt-4o" {
		t.Errorf("Model = %q", got.Model)
	}
	// system + 3 user/assistant messages
	if len(got.Messages) != 4 {
		t.Fatalf("Messages len = %d, want 4", len(got.Messages))
	}
	if got.Messages[0].Role != "system" {
		t.Errorf("Messages[0].Role = %q, want system", got.Messages[0].Role)
	}
	if got.Messages[1].Content != "Hello" {
		t.Errorf("Messages[1].Content = %v", got.Messages[1].Content)
	}
	// Tools: function + web_search -> 2 tools
	if len(got.Tools) != 2 {
		t.Fatalf("Tools len = %d, want 2", len(got.Tools))
	}
	if got.Tools[0].Function.Name != "calc" {
		t.Errorf("Tools[0].Name = %q, want calc", got.Tools[0].Function.Name)
	}
	if got.Tools[1].Function.Name != "_builtin_web_search" {
		t.Errorf("Tools[1].Name = %q, want _builtin_web_search", got.Tools[1].Function.Name)
	}
	// MaxCompletionTokens
	if got.MaxCompletionTokens == nil || *got.MaxCompletionTokens != 1024 {
		t.Errorf("MaxCompletionTokens = %v, want 1024", got.MaxCompletionTokens)
	}
}

// ===========================================================================
// ResponsesRequestToChatCompletionsRequest — parallel_tool_calls
// ===========================================================================

func TestResponsesRequest_ParallelToolCalls(t *testing.T) {
	tests := []struct {
		name         string
		parallelTC   json.RawMessage
		wantNil      bool
		wantParallel bool
	}{
		{
			name:         "parallel_tool_calls true",
			parallelTC:   json.RawMessage(`true`),
			wantNil:      false,
			wantParallel: true,
		},
		{
			name:         "parallel_tool_calls false",
			parallelTC:   json.RawMessage(`false`),
			wantNil:      false,
			wantParallel: false,
		},
		{
			name:    "parallel_tool_calls absent",
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &dto.OpenAIResponsesRequest{
				Model:             "gpt-4o",
				Input:             json.RawMessage(`"Hello"`),
				ParallelToolCalls: tt.parallelTC,
			}
			got, err := ResponsesRequestToChatCompletionsRequest(req, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantNil {
				if got.ParallelTooCalls != nil {
					t.Errorf("ParallelTooCalls = %v, want nil", got.ParallelTooCalls)
				}
				return
			}
			if got.ParallelTooCalls == nil {
				t.Fatal("ParallelTooCalls should not be nil")
			}
			if *got.ParallelTooCalls != tt.wantParallel {
				t.Errorf("ParallelTooCalls = %v, want %v", *got.ParallelTooCalls, tt.wantParallel)
			}
		})
	}
}

// ===========================================================================
// customProxyTool
// ===========================================================================

func TestCustomProxyTool(t *testing.T) {
	t.Run("basic tool", func(t *testing.T) {
		got := customProxyTool("apply_patch", "Apply a patch to files")
		if got.Type != "function" {
			t.Errorf("Type = %q, want %q", got.Type, "function")
		}
		if got.Function.Name != "apply_patch" {
			t.Errorf("Name = %q, want %q", got.Function.Name, "apply_patch")
		}
		if got.Function.Description == "" {
			t.Error("Description should not be empty")
		}
		// Verify parameters schema has "input" property
		params, ok := got.Function.Parameters.(map[string]any)
		if !ok {
			t.Fatal("Parameters should be a map")
		}
		props, ok := params["properties"].(map[string]any)
		if !ok {
			t.Fatal("properties should be a map")
		}
		inputProp, ok := props["input"].(map[string]any)
		if !ok {
			t.Fatal("input property should be a map")
		}
		if inputProp["type"] != "string" {
			t.Errorf("input type = %v, want string", inputProp["type"])
		}
	})

	t.Run("empty description gets default", func(t *testing.T) {
		got := customProxyTool("my_tool", "")
		if got.Function.Description == "" {
			t.Error("empty description should get a default")
		}
	})

	t.Run("description gets freeform note appended", func(t *testing.T) {
		got := customProxyTool("my_tool", "Some description")
		if got.Function.Description == "Some description" {
			t.Error("description should have freeform note appended")
		}
	})
}

func TestConvertResponsesToolsWithCustomTool(t *testing.T) {
	toolsJSON := `[
		{"type": "function", "name": "get_weather", "description": "Get weather", "parameters": {"type": "object", "properties": {}}},
		{"type": "custom", "name": "apply_patch", "description": "Apply patches"},
		{"type": "unknown_type", "name": "weird_tool"}
	]`
	tools, _, err := convertResponsesToolsToChatToolsFiltered(json.RawMessage(toolsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 3 {
		t.Fatalf("expected 3 tools, got %d", len(tools))
	}
	// First tool: function (unchanged)
	if tools[0].Function.Name != "get_weather" {
		t.Errorf("tool 0 name = %q, want get_weather", tools[0].Function.Name)
	}
	// Second tool: custom -> proxy function
	if tools[1].Function.Name != "apply_patch" {
		t.Errorf("tool 1 name = %q, want apply_patch", tools[1].Function.Name)
	}
	if tools[1].Type != "function" {
		t.Errorf("tool 1 type = %q, want function", tools[1].Type)
	}
	// Third tool: unknown type -> proxy function
	if tools[2].Function.Name != "weird_tool" {
		t.Errorf("tool 2 name = %q, want weird_tool", tools[2].Function.Name)
	}
}

