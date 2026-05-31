package toolkit

import (
	"encoding/json"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

func init() {
	Register(&CodeInterpreterTool{})
}

// CodeInterpreterTool implements Python code execution in a sandboxed subprocess.
// For production, consider using Docker containers for better isolation.
type CodeInterpreterTool struct{}

func (t *CodeInterpreterTool) Name() string {
	return "code_interpreter"
}

func (t *CodeInterpreterTool) Enabled() bool {
	return GetToolkitConfig().CodeInterpreterEnabled
}

func (t *CodeInterpreterTool) Execute(ctx context.Context, args json.RawMessage, callID string) (*ToolExecutionResult, error) {
	cfg := GetToolkitConfig()

	var params struct {
		Code string `json:"code"`
	}
	if err := common.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}

	if params.Code == "" {
		return &ToolExecutionResult{
			CallID: callID,
			Output: `{"error": "code is required"}`,
		}, nil
	}

	// Apply timeout
	timeout := time.Duration(cfg.CodeInterpreterTimeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Execute Python code
	cmd := exec.CommandContext(ctx, "python3", "-c", params.Code)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	var sb strings.Builder
	if stdout.Len() > 0 {
		sb.WriteString("stdout:\n")
		sb.WriteString(stdout.String())
		sb.WriteString("\n")
	}
	if stderr.Len() > 0 {
		sb.WriteString("stderr:\n")
		sb.WriteString(stderr.String())
		sb.WriteString("\n")
	}

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return &ToolExecutionResult{
				CallID: callID,
				Output: fmt.Sprintf(`{"error": "code execution timed out after %s"}`, timeout),
			}, nil
		}
		sb.WriteString(fmt.Sprintf("exit code: %s\n", err.Error()))
	}

	output := sb.String()
	if output == "" {
		output = "(no output)"
	}

	return &ToolExecutionResult{
		CallID: callID,
		Output: output,
	}, nil
}
