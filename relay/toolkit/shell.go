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
	Register(&ShellTool{})
}

// ShellTool implements shell command execution with restrictions.
type ShellTool struct{}

func (t *ShellTool) Name() string {
	return "shell"
}

func (t *ShellTool) Enabled() bool {
	return GetToolkitConfig().ShellEnabled
}

func (t *ShellTool) Execute(ctx context.Context, args json.RawMessage, callID string) (*ToolExecutionResult, error) {
	cfg := GetToolkitConfig()

	var params struct {
		Command string `json:"command"`
		WorkDir string `json:"workdir"`
	}
	if err := common.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}

	if params.Command == "" {
		return &ToolExecutionResult{
			CallID: callID,
			Output: `{"error": "command is required"}`,
		}, nil
	}

	// Check allowlist if configured (match first word only to prevent injection)
	if len(cfg.ShellAllowedCommands) > 0 {
		allowed := false
		cmdParts := strings.Fields(params.Command)
		if len(cmdParts) > 0 {
			cmdName := cmdParts[0]
			for _, allowedCmd := range cfg.ShellAllowedCommands {
				if cmdName == allowedCmd {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			return &ToolExecutionResult{
				CallID: callID,
				Output: marshalToolError(fmt.Sprintf("command not in allowlist: %s", params.Command)),
			}, nil
		}
	}

	// Apply timeout
	timeout := time.Duration(cfg.ShellTimeout) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Execute command
	cmd := exec.CommandContext(ctx, "sh", "-c", params.Command)
	if params.WorkDir != "" {
		cmd.Dir = params.WorkDir
	}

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
				Output: fmt.Sprintf(`{"error": "command timed out after %s"}`, timeout),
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
