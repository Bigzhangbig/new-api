package toolkit

import (
	"context"
	"encoding/json"
	"testing"
)

func TestShellTool_Name(t *testing.T) {
	tool := &ShellTool{}
	if tool.Name() != "shell" {
		t.Errorf("Name() = %q, want %q", tool.Name(), "shell")
	}
}

func TestShellTool_Enabled(t *testing.T) {
	tool := &ShellTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()

	toolkitConfig.ShellEnabled = false
	if tool.Enabled() {
		t.Error("should be disabled when ShellEnabled=false")
	}

	toolkitConfig.ShellEnabled = true
	if !tool.Enabled() {
		t.Error("should be enabled when ShellEnabled=true")
	}
}

func TestShellTool_Execute_MissingCommand(t *testing.T) {
	tool := &ShellTool{}
	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{}`), "call-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return error for missing command")
	}
}

func TestShellTool_Execute_Success(t *testing.T) {
	tool := &ShellTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellTimeout = 5

	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "echo hello"}`), "call-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return output")
	}
	if result.CallID != "call-2" {
		t.Errorf("CallID = %q, want %q", result.CallID, "call-2")
	}
}

func TestShellTool_Execute_WithWorkDir(t *testing.T) {
	tool := &ShellTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellTimeout = 5

	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "pwd", "workdir": "/tmp"}`), "call-3")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return output")
	}
}

func TestShellTool_Execute_Allowlist(t *testing.T) {
	tool := &ShellTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellTimeout = 5
	toolkitConfig.ShellAllowedCommands = []string{"echo", "pwd"}

	// Allowed command
	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "echo test"}`), "call-4")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return output for allowed command")
	}

	// Blocked command
	result, err = tool.Execute(ctx, json.RawMessage(`{"command": "rm -rf /"}`), "call-5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" || result.Output == "(no output)" {
		t.Error("should return error for blocked command")
	}
}

func TestShellTool_Execute_Timeout(t *testing.T) {
	tool := &ShellTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellTimeout = 1

	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "sleep 10"}`), "call-6")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return timeout error")
	}
}
