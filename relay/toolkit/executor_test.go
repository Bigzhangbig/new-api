package toolkit

import (
	"context"
	"encoding/json"
	"testing"
)

func TestIsBuiltinTool(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"_builtin_web_search", true},
		{"_builtin_shell", true},
		{"_builtin_code_interpreter", true},
		{"_builtin_file_search", true},
		{"web_search", false},
		{"shell", false},
		{"user_function", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsBuiltinTool(tt.name); got != tt.want {
				t.Errorf("IsBuiltinTool(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestGetExecutor(t *testing.T) {
	tests := []struct {
		name       string
		wantName   string
		wantExists bool
	}{
		{"_builtin_web_search", "web_search", true},
		{"web_search", "web_search", true},
		{"_builtin_shell", "shell", true},
		{"_builtin_nonexistent", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			executor := GetExecutor(tt.name)
			if tt.wantExists {
				if executor == nil {
					t.Errorf("GetExecutor(%q) = nil, want executor", tt.name)
					return
				}
				if executor.Name() != tt.wantName {
					t.Errorf("GetExecutor(%q).Name() = %q, want %q", tt.name, executor.Name(), tt.wantName)
				}
			} else if executor != nil {
				t.Errorf("GetExecutor(%q) = %v, want nil", tt.name, executor)
			}
		})
	}
}

func TestExecuteTool_NotFound(t *testing.T) {
	ctx := context.Background()
	result := ExecuteTool(ctx, "_builtin_nonexistent", json.RawMessage(`{}`), "call-1")
	if result.CallID != "call-1" {
		t.Errorf("CallID = %q, want %q", result.CallID, "call-1")
	}
	if result.Output == "" {
		t.Error("Output should contain error message")
	}
}

type mockExecutor struct {
	name    string
	enabled bool
	output  string
}

func (m *mockExecutor) Name() string { return m.name }
func (m *mockExecutor) Enabled() bool { return m.enabled }
func (m *mockExecutor) Execute(ctx context.Context, args json.RawMessage, callID string) (*ToolExecutionResult, error) {
	return &ToolExecutionResult{CallID: callID, Output: m.output}, nil
}

func TestExecuteTool_Disabled(t *testing.T) {
	// Temporarily register a mock executor
	oldRegistry := make(map[string]BuiltinToolExecutor)
	registryMu.Lock()
	for k, v := range registry {
		oldRegistry[k] = v
	}
	registry["mock"] = &mockExecutor{name: "mock", enabled: false, output: "should not reach"}
	registryMu.Unlock()

	defer func() {
		registryMu.Lock()
		registry = oldRegistry
		registryMu.Unlock()
	}()

	ctx := context.Background()
	result := ExecuteTool(ctx, "_builtin_mock", json.RawMessage(`{}`), "call-2")
	if result.CallID != "call-2" {
		t.Errorf("CallID = %q, want %q", result.CallID, "call-2")
	}
	if result.Output == "" || result.Output == "should not reach" {
		t.Errorf("Output = %q, should contain 'not enabled' error", result.Output)
	}
}

func TestExecuteTool_Success(t *testing.T) {
	oldRegistry := make(map[string]BuiltinToolExecutor)
	registryMu.Lock()
	for k, v := range registry {
		oldRegistry[k] = v
	}
	registry["mock"] = &mockExecutor{name: "mock", enabled: true, output: "mock result"}
	registryMu.Unlock()

	defer func() {
		registryMu.Lock()
		registry = oldRegistry
		registryMu.Unlock()
	}()

	ctx := context.Background()
	result := ExecuteTool(ctx, "_builtin_mock", json.RawMessage(`{}`), "call-3")
	if result.CallID != "call-3" {
		t.Errorf("CallID = %q, want %q", result.CallID, "call-3")
	}
	if result.Output != "mock result" {
		t.Errorf("Output = %q, want %q", result.Output, "mock result")
	}
}
