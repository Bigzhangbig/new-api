package common

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/dto"
)

// ===========================================================================
// ExtractProxyToolInput
// ===========================================================================

func TestExtractProxyToolInput(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "valid wrapper",
			in:   `{"input": "hello world"}`,
			want: "hello world",
		},
		{
			name: "valid wrapper with extra fields",
			in:   `{"input": "test", "other": 123}`,
			want: "test",
		},
		{
			name: "invalid JSON returns original",
			in:   `not json`,
			want: "not json",
		},
		{
			name: "empty string",
			in:   "",
			want: "",
		},
		{
			name: "no input field returns original",
			in:   `{"foo": "bar"}`,
			want: `{"foo": "bar"}`,
		},
		{
			name: "input is not string returns original",
			in:   `{"input": 42}`,
			want: `{"input": 42}`,
		},
		{
			name: "input with newlines and special chars",
			in:   `{"input": "*** Begin Patch\n*** Add File: hello.py\n+print('hello')\n*** End Patch"}`,
			want: "*** Begin Patch\n*** Add File: hello.py\n+print('hello')\n*** End Patch",
		},
		{
			name: "empty input value",
			in:   `{"input": ""}`,
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractProxyToolInput(tt.in)
			if got != tt.want {
				t.Errorf("ExtractProxyToolInput(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// ===========================================================================
// ConvertChatChoicesToOutputs with proxy tool names
// ===========================================================================

func TestConvertChatChoicesToOutputs_ProxyTools(t *testing.T) {
	t.Run("proxy tool call becomes custom_tool_call", func(t *testing.T) {
		choices := []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					ToolCalls: json.RawMessage(`[{"id":"call_1","type":"function","function":{"name":"apply_patch","arguments":"{\"input\":\"*** Begin Patch\"}"}}]`),
				},
			},
		}
		proxyNames := map[string]bool{"apply_patch": true}
		outputs := ConvertChatChoicesToOutputs(choices, "resp_1", proxyNames)
		if len(outputs) != 1 {
			t.Fatalf("expected 1 output, got %d", len(outputs))
		}
		if outputs[0].Type != "custom_tool_call" {
			t.Errorf("type = %q, want custom_tool_call", outputs[0].Type)
		}
		if outputs[0].Name != "apply_patch" {
			t.Errorf("name = %q, want apply_patch", outputs[0].Name)
		}
		if outputs[0].Input != "*** Begin Patch" {
			t.Errorf("input = %q, want '*** Begin Patch'", outputs[0].Input)
		}
		if outputs[0].CallId != "call_1" {
			t.Errorf("call_id = %q, want call_1", outputs[0].CallId)
		}
	})

	t.Run("non-proxy tool call stays function_call", func(t *testing.T) {
		choices := []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					ToolCalls: json.RawMessage(`[{"id":"call_2","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Tokyo\"}"}}]`),
				},
			},
		}
		proxyNames := map[string]bool{"apply_patch": true}
		outputs := ConvertChatChoicesToOutputs(choices, "resp_1", proxyNames)
		if len(outputs) != 1 {
			t.Fatalf("expected 1 output, got %d", len(outputs))
		}
		if outputs[0].Type != "function_call" {
			t.Errorf("type = %q, want function_call", outputs[0].Type)
		}
		if outputs[0].Input != "" {
			t.Errorf("input should be empty for function_call, got %q", outputs[0].Input)
		}
	})

	t.Run("nil proxy names treats all as function_call", func(t *testing.T) {
		choices := []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					ToolCalls: json.RawMessage(`[{"id":"call_3","type":"function","function":{"name":"apply_patch","arguments":"{\"input\":\"test\"}"}}]`),
				},
			},
		}
		outputs := ConvertChatChoicesToOutputs(choices, "resp_1", nil)
		if len(outputs) != 1 {
			t.Fatalf("expected 1 output, got %d", len(outputs))
		}
		if outputs[0].Type != "function_call" {
			t.Errorf("type = %q, want function_call when proxyNames is nil", outputs[0].Type)
		}
	})
}
