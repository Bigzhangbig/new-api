package toolkit

import (
	"encoding/json"
	"context"
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

func init() {
	Register(&FileSearchTool{})
}

// FileSearchTool implements file/semantic search.
// Phase 1: returns not configured error.
// Phase 2: integrate with embeddings API + vector store.
type FileSearchTool struct{}

func (t *FileSearchTool) Name() string {
	return "file_search"
}

func (t *FileSearchTool) Enabled() bool {
	return GetToolkitConfig().FileSearchEnabled
}

func (t *FileSearchTool) Execute(ctx context.Context, args json.RawMessage, callID string) (*ToolExecutionResult, error) {
	var params struct {
		Query   string   `json:"query"`
		FileIDs []string `json:"file_ids"`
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

	// Phase 1: placeholder
	return &ToolExecutionResult{
		CallID: callID,
		Output: `{"error": "file_search is not yet implemented on this gateway"}`,
	}, nil
}
