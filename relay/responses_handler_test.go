package relay

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// ===========================================================================
// toInt
// ===========================================================================

func TestToInt(t *testing.T) {
	tests := []struct {
		name string
		val  any
		want int
	}{
		{"int", 42, 42},
		{"int64", int64(100), 100},
		{"float64", float64(3.14), 3},
		{"json.Number", json.Number("99"), 99},
		{"string", "not a number", 0},
		{"nil", nil, 0},
		{"bool", true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := relaycommon.ToInt(tt.val)
			if got != tt.want {
				t.Errorf("toInt(%v) = %d, want %d", tt.val, got, tt.want)
			}
		})
	}
}

// ===========================================================================
// buildSessionMessages
// ===========================================================================

func TestBuildSessionMessages(t *testing.T) {
	tests := []struct {
		name             string
		previousMessages []dto.Message
		chatMessages     []dto.Message
		lastResp         *dto.OpenAITextResponse
		wantLen          int
		wantFirstRole    string
		wantLastRole     string
		wantLastContent  string
	}{
		{
			name:          "no previous, no response",
			chatMessages:  []dto.Message{{Role: "user", Content: "Hi"}},
			lastResp:      nil,
			wantLen:       2, // user + assistant placeholder
			wantFirstRole: "user",
			wantLastRole:  "assistant",
		},
		{
			name:             "with previous messages",
			previousMessages: []dto.Message{{Role: "user", Content: "Hi"}, {Role: "assistant", Content: "Hello!"}},
			chatMessages:     []dto.Message{{Role: "user", Content: "Follow up"}},
			lastResp: &dto.OpenAITextResponse{
				Choices: []dto.OpenAITextResponseChoice{
					{Message: dto.Message{Role: "assistant", Content: "Sure!"}},
				},
			},
			wantLen:       4, // 2 previous + 1 user + 1 assistant
			wantFirstRole: "user",
			wantLastRole:  "assistant",
			wantLastContent: "Sure!",
		},
		{
			name:         "system message skipped from chatReq",
			chatMessages: []dto.Message{
				{Role: "system", Content: "You are helpful."},
				{Role: "user", Content: "Hello"},
			},
			lastResp: &dto.OpenAITextResponse{
				Choices: []dto.OpenAITextResponseChoice{
					{Message: dto.Message{Role: "assistant", Content: "Hi!"}},
				},
			},
			wantLen:       2, // system skipped + user + assistant
			wantFirstRole: "user",
			wantLastRole:  "assistant",
			wantLastContent: "Hi!",
		},
		{
			name:         "response with tool calls",
			chatMessages: []dto.Message{{Role: "user", Content: "Weather?"}},
			lastResp: &dto.OpenAITextResponse{
				Choices: []dto.OpenAITextResponseChoice{
					{
						Message: dto.Message{
							Role:    "assistant",
							Content: "",
							ToolCalls: json.RawMessage(`[{
								"id": "call_1",
								"type": "function",
								"function": {"name": "get_weather", "arguments": "{}"}
							}]`),
						},
						FinishReason: "tool_calls",
					},
				},
			},
			wantLen:       2, // user + assistant with tool calls
			wantFirstRole: "user",
			wantLastRole:  "assistant",
			wantLastContent: "",
		},
		{
			name:         "response with text and tool calls",
			chatMessages: []dto.Message{{Role: "user", Content: "Weather?"}},
			lastResp: &dto.OpenAITextResponse{
				Choices: []dto.OpenAITextResponseChoice{
					{
						Message: dto.Message{
							Role:    "assistant",
							Content: "Let me check the weather.",
							ToolCalls: json.RawMessage(`[{
								"id": "call_1",
								"type": "function",
								"function": {"name": "get_weather", "arguments": "{}"}
							}]`),
						},
					},
				},
			},
			wantLen:       2,
			wantFirstRole: "user",
			wantLastRole:  "assistant",
			wantLastContent: "Let me check the weather.",
		},
		{
			name:         "multi-turn with system",
			chatMessages: []dto.Message{
				{Role: "system", Content: "Rule"},
				{Role: "user", Content: "Q1"},
				{Role: "assistant", Content: "A1"},
				{Role: "user", Content: "Q2"},
			},
			lastResp: &dto.OpenAITextResponse{
				Choices: []dto.OpenAITextResponseChoice{
					{Message: dto.Message{Role: "assistant", Content: "A2"}},
				},
			},
			wantLen:       4, // Q1 + A1 + Q2 + A2 (system skipped)
			wantFirstRole: "user",
			wantLastRole:  "assistant",
			wantLastContent: "A2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildSessionMessages(tt.previousMessages, tt.chatMessages, tt.lastResp)
			if len(got) != tt.wantLen {
				t.Errorf("len = %d, want %d", len(got), tt.wantLen)
				for i, m := range got {
					t.Logf("  [%d] role=%s content=%v", i, m.Role, m.Content)
				}
				return
			}
			if len(got) > 0 && got[0].Role != tt.wantFirstRole {
				t.Errorf("first role = %q, want %q", got[0].Role, tt.wantFirstRole)
			}
			if len(got) > 0 {
				last := got[len(got)-1]
				if last.Role != tt.wantLastRole {
					t.Errorf("last role = %q, want %q", last.Role, tt.wantLastRole)
				}
				if tt.wantLastContent != "" {
					contentStr := ""
					switch v := last.Content.(type) {
					case string:
						contentStr = v
					default:
						t.Errorf("unexpected content type: %T", v)
					}
					if contentStr != tt.wantLastContent {
						t.Errorf("last content = %q, want %q", contentStr, tt.wantLastContent)
					}
				}
			}
		})
	}
}
