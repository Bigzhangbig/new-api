package toolkit

import (
	"encoding/json"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

func init() {
	Register(&WebSearchTool{})
}

// WebSearchTool implements web search using Exa API.
type WebSearchTool struct{}

func (t *WebSearchTool) Name() string {
	return "web_search"
}

func (t *WebSearchTool) Enabled() bool {
	cfg := GetToolkitConfig()
	return cfg.WebSearchEnabled && cfg.WebSearchAPIKey != ""
}

func (t *WebSearchTool) Execute(ctx context.Context, args json.RawMessage, callID string) (*ToolExecutionResult, error) {
	cfg := GetToolkitConfig()

	// Parse arguments
	var params struct {
		Query          string `json:"query"`
		SearchType     string `json:"search_type"`     // "neural", "keyword", "auto"
		MaxResults     int    `json:"max_results"`
		Contents       *struct {
			Text *struct {
				Enabled bool `json:"enabled"`
			} `json:"text"`
			Highlights *struct {
				Enabled bool `json:"enabled"`
			} `json:"highlights"`
		} `json:"contents"`
	}
	if err := common.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}

	if params.Query == "" {
		return &ToolExecutionResult{
			CallID: callID,
			Output: `{"error": "query is required"}`,
		}, nil
	}

	maxResults := cfg.WebSearchMaxResults
	if params.MaxResults > 0 && params.MaxResults < maxResults {
		maxResults = params.MaxResults
	}

	searchType := params.SearchType
	if searchType == "" {
		searchType = "auto"
	}

	// Build Exa request
	exaReq := map[string]any{
		"query":       params.Query,
		"type":        searchType,
		"numResults":  maxResults,
		"contents": map[string]any{
			"text": map[string]any{
				"enabled": true,
			},
		},
	}

	reqBody, err := common.Marshal(exaReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Call Exa API
	httpReq, err := http.NewRequestWithContext(ctx, "POST", "https://api.exa.ai/search", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", cfg.WebSearchAPIKey)

	client := &http.Client{Timeout: 30 * time.Second}
	httpResp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("search request failed: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if httpResp.StatusCode != http.StatusOK {
		return &ToolExecutionResult{
			CallID: callID,
			Output: marshalToolError(fmt.Sprintf("search API returned status %d: %s", httpResp.StatusCode, string(respBody))),
		}, nil
	}

	// Parse and format results
	var exaResp struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Text    string `json:"text"`
			Score   float64 `json:"score"`
		} `json:"results"`
	}
	if err := common.Unmarshal(respBody, &exaResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// Format as structured output
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Search results for: %s\n\n", params.Query))
	maxOutputSize := 8192 // 8KB limit
	for i, r := range exaResp.Results {
		if sb.Len() > maxOutputSize {
			sb.WriteString("\n... (truncated)")
			break
		}
		sb.WriteString(fmt.Sprintf("%d. %s\n   URL: %s\n", i+1, r.Title, r.URL))
		if r.Text != "" {
			text := r.Text
			if len(text) > 500 {
				text = text[:500] + "..."
			}
			sb.WriteString(fmt.Sprintf("   %s\n", text))
		}
		sb.WriteString("\n")
	}

	return &ToolExecutionResult{
		CallID: callID,
		Output: sb.String(),
	}, nil
}
