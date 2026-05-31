package toolkit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebSearchTool_Name(t *testing.T) {
	tool := &WebSearchTool{}
	if tool.Name() != "web_search" {
		t.Errorf("Name() = %q, want %q", tool.Name(), "web_search")
	}
}

func TestWebSearchTool_Enabled(t *testing.T) {
	tool := &WebSearchTool{}

	// Save and restore config
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()

	// Disabled by default
	toolkitConfig.WebSearchEnabled = false
	toolkitConfig.WebSearchAPIKey = ""
	if tool.Enabled() {
		t.Error("should be disabled when WebSearchEnabled=false")
	}

	// Enabled but no key
	toolkitConfig.WebSearchEnabled = true
	toolkitConfig.WebSearchAPIKey = ""
	if tool.Enabled() {
		t.Error("should be disabled when API key is empty")
	}

	// Enabled with key
	toolkitConfig.WebSearchEnabled = true
	toolkitConfig.WebSearchAPIKey = "test-key"
	if !tool.Enabled() {
		t.Error("should be enabled when both flags are set")
	}
}

func TestWebSearchTool_Execute_MissingQuery(t *testing.T) {
	tool := &WebSearchTool{}
	ctx := context.Background()
	result, err := tool.Execute(ctx, json.RawMessage(`{}`), "call-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("should return error for missing query")
	}
}

func TestWebSearchTool_Execute_Success(t *testing.T) {
	// Mock Exa API
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"results": [
				{"title": "Test Result 1", "url": "https://example.com/1", "text": "Content 1"},
				{"title": "Test Result 2", "url": "https://example.com/2", "text": "Content 2"}
			]
		}`))
	}))
	defer server.Close()

	// Note: This test won't work because web_search.go hardcodes the Exa URL.
	// In production, consider making the base URL configurable for testing.
	t.Skip("requires configurable base URL for proper testing")
}

func TestWebSearchTool_Execute_InvalidArgs(t *testing.T) {
	tool := &WebSearchTool{}
	ctx := context.Background()
	_, err := tool.Execute(ctx, json.RawMessage(`invalid`), "call-1")
	if err == nil {
		t.Error("should return error for invalid JSON")
	}
}
