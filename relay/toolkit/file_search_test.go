package toolkit

import (
	"context"
	"encoding/json"
	"testing"
)

func TestFileSearchTool_Name(t *testing.T) {
	tool := &FileSearchTool{}
	if tool.Name() != "file_search" {
		t.Errorf("Name() = %q, want %q", tool.Name(), "file_search")
	}
}

func TestFileSearchTool_Enabled(t *testing.T) {
	tool := &FileSearchTool{}
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()

	toolkitConfig.FileSearchEnabled = false
	if tool.Enabled() {
		t.Error("should be disabled when FileSearchEnabled=false")
	}

	toolkitConfig.FileSearchEnabled = true
	if !tool.Enabled() {
		t.Error("should be enabled when FileSearchEnabled=true")
	}
}

func TestFileSearchTool_Execute_NotImplemented(t *testing.T) {
	tool := &FileSearchTool{}
	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{"query": "test"}`), "call-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return not implemented message")
	}
	if result.CallID != "call-1" {
		t.Errorf("CallID = %q, want %q", result.CallID, "call-1")
	}
}

func TestFileSearchTool_Execute_MissingQuery(t *testing.T) {
	tool := &FileSearchTool{}
	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{}`), "call-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return error for missing query")
	}
}
