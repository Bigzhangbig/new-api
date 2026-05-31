package toolkit

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCodeInterpreterTool_Name(t *testing.T) {
	tool := &CodeInterpreterTool{}
	if tool.Name() != "code_interpreter" {
		t.Errorf("Name() = %q, want %q", tool.Name(), "code_interpreter")
	}
}

func TestCodeInterpreterTool_Enabled(t *testing.T) {
	tool := &CodeInterpreterTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()

	toolkitConfig.CodeInterpreterEnabled = false
	if tool.Enabled() {
		t.Error("should be disabled when CodeInterpreterEnabled=false")
	}

	toolkitConfig.CodeInterpreterEnabled = true
	if !tool.Enabled() {
		t.Error("should be enabled when CodeInterpreterEnabled=true")
	}
}

func TestCodeInterpreterTool_Execute_MissingCode(t *testing.T) {
	tool := &CodeInterpreterTool{}
	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{}`), "call-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return error for missing code")
	}
}

func TestCodeInterpreterTool_Execute_HelloWorld(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping code interpreter test in short mode")
	}

	tool := &CodeInterpreterTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.CodeInterpreterTimeout = 10

	ctx := context.Background()
	args := json.RawMessage(`{"code": "print('Hello, World!')"}`)
	result, err := tool.Execute(ctx, args, "call-2")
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

func TestCodeInterpreterTool_Execute_Error(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping code interpreter test in short mode")
	}

	tool := &CodeInterpreterTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.CodeInterpreterTimeout = 10

	ctx := context.Background()
	args := json.RawMessage(`{"code": "raise ValueError('test error')"}`)
	result, err := tool.Execute(ctx, args, "call-3")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return error output")
	}
}

func TestCodeInterpreterTool_Execute_Timeout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping code interpreter test in short mode")
	}

	tool := &CodeInterpreterTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.CodeInterpreterTimeout = 1

	ctx := context.Background()
	args := json.RawMessage(`{"code": "import time; time.sleep(10)"}`)
	result, err := tool.Execute(ctx, args, "call-4")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return timeout error")
	}
}
