package toolkit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// ToolExecutionResult contains the output from executing a built-in tool.
type ToolExecutionResult struct {
	CallID string `json:"call_id"`
	Output string `json:"output"`
}

// BuiltinToolExecutor defines the interface for gateway-side tool execution.
type BuiltinToolExecutor interface {
	// Name returns the tool suffix (e.g., "web_search" for _builtin_web_search).
	Name() string
	// Execute runs the tool with the given arguments and returns the result.
	Execute(ctx context.Context, args json.RawMessage, callID string) (*ToolExecutionResult, error)
	// Enabled returns whether this tool is configured and ready to use.
	Enabled() bool
}

var (
	registry   = make(map[string]BuiltinToolExecutor)
	registryMu sync.RWMutex
)

// Register adds a tool executor to the global registry.
func Register(executor BuiltinToolExecutor) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[executor.Name()] = executor
}

// GetExecutor returns the executor for the given tool name, or nil if not found.
// The name can be "_builtin_xxx" or just "xxx".
func GetExecutor(name string) BuiltinToolExecutor {
	registryMu.RLock()
	defer registryMu.RUnlock()

	// Strip _builtin_ prefix if present
	suffix := strings.TrimPrefix(name, "_builtin_")
	return registry[suffix]
}

// IsBuiltinTool checks if a function name is a built-in tool.
func IsBuiltinTool(name string) bool {
	return strings.HasPrefix(name, "_builtin_")
}

// ExecuteTool executes a built-in tool and returns the result.
// If the tool is not enabled, it returns an error message as output.
// Usage statistics are recorded for monitoring.
func ExecuteTool(ctx context.Context, toolName string, args json.RawMessage, callID string) *ToolExecutionResult {
	executor := GetExecutor(toolName)
	if executor == nil {
		errJSON, _ := common.Marshal(map[string]string{"error": fmt.Sprintf("tool %s is not available on this gateway", toolName)})
		return &ToolExecutionResult{
			CallID: callID,
			Output: string(errJSON),
		}
	}

	// Check DB override first; fall back to executor's own Enabled() check
	toolSuffix := strings.TrimPrefix(toolName, "_builtin_")
	if !Manager.IsToolEnabled(toolSuffix) || !executor.Enabled() {
		errJSON, _ := common.Marshal(map[string]string{"error": fmt.Sprintf("tool %s is not enabled on this gateway", toolName)})
		return &ToolExecutionResult{
			CallID: callID,
			Output: string(errJSON),
		}
	}

	start := time.Now()
	result, err := executor.Execute(ctx, args, callID)
	durationMs := time.Since(start).Milliseconds()

	// Record usage stats
	success := err == nil
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	Manager.RecordUsage(toolSuffix, success, durationMs, errMsg)

	if err != nil {
		errJSON, _ := common.Marshal(map[string]string{"error": fmt.Sprintf("tool execution failed: %s", err.Error())})
		return &ToolExecutionResult{
			CallID: callID,
			Output: string(errJSON),
		}
	}

	return result
}

// marshalToolError creates a properly JSON-encoded error string for tool results.
func marshalToolError(msg string) string {
	b, _ := common.Marshal(map[string]string{"error": msg})
	return string(b)
}
