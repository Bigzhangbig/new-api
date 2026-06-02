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

// --- New security tests ---

func TestShellTool_SafeMode_BlocksDangerousCommands(t *testing.T) {
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellSafeMode = true
	toolkitConfig.ShellTimeout = 5

	tool := &ShellTool{}
	ctx := context.Background()

	dangerous := []string{
		"rm -rf /",
		"sudo apt-get install malware",
		"chmod 777 /etc/passwd",
		"shutdown -h now",
		"kill -9 1",
		"docker run evil-image",
		"python3 -c 'import os'",
		"nc -l 4444",
	}
	for _, cmd := range dangerous {
		result, err := tool.Execute(ctx, json.RawMessage(`{"command":"`+cmd+`"}`), "call-block")
		if err != nil {
			t.Fatalf("command %q: unexpected error: %v", cmd, err)
		}
		if result.Output == "" || result.Output == "(no output)" {
			t.Errorf("command %q: expected error output, got empty", cmd)
		}
		// Should contain "blocked" or "dangerous" or "not in allowlist"
		out := result.Output
		if !containsAny(out, "blocked", "dangerous", "not in allowlist") {
			t.Errorf("command %q: expected security error, got: %s", cmd, out)
		}
	}
}

func TestShellTool_SafeMode_AllowsSafeCommands(t *testing.T) {
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellSafeMode = true
	toolkitConfig.ShellTimeout = 5

	tool := &ShellTool{}
	ctx := context.Background()

	safe := []string{
		"echo hello",
		"pwd",
		"whoami",
		"ls /tmp",
		"date",
		"hostname",
	}
	for _, cmd := range safe {
		result, err := tool.Execute(ctx, json.RawMessage(`{"command":"`+cmd+`"}`), "call-safe")
		if err != nil {
			t.Fatalf("command %q: unexpected error: %v", cmd, err)
		}
		if result.Output == "" {
			t.Errorf("command %q: expected output, got empty", cmd)
		}
	}
}

func TestShellTool_SafeMode_Off_AllowsDangerousCommands(t *testing.T) {
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellSafeMode = false
	toolkitConfig.ShellAllowedCommands = nil
	toolkitConfig.ShellTimeout = 5

	tool := &ShellTool{}
	ctx := context.Background()

	// With safe mode off and no allowlist, all commands should be allowed
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "echo dangerous"}`), "call-nosafe")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" {
		t.Error("expected output when safe mode is off")
	}
}

func TestShellTool_SafeMode_PathPrefix(t *testing.T) {
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellSafeMode = true
	toolkitConfig.ShellTimeout = 5

	tool := &ShellTool{}
	ctx := context.Background()

	// Try to bypass by using full path
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "/bin/rm -rf /tmp/test"}`), "call-path")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" || result.Output == "(no output)" {
		t.Error("should block /bin/rm even with path prefix")
	}
}

func TestShellTool_ExplicitAllowlist_OverridesSafeMode(t *testing.T) {
	oldConfig := toolkitConfig
	defer func() { toolkitConfig = oldConfig }()
	toolkitConfig.ShellSafeMode = true
	toolkitConfig.ShellAllowedCommands = []string{"echo", "custom-tool"}
	toolkitConfig.ShellTimeout = 5

	tool := &ShellTool{}
	ctx := context.Background()

	// "cat" is in default safe commands but NOT in explicit allowlist
	result, err := tool.Execute(ctx, json.RawMessage(`{"command": "cat /etc/passwd"}`), "call-explicit")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Output == "" || result.Output == "(no output)" {
		t.Error("should block cat when not in explicit allowlist")
	}

	// "custom-tool" is in explicit allowlist
	result, err = tool.Execute(ctx, json.RawMessage(`{"command": "custom-tool args"}`), "call-explicit2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// custom-tool will fail to execute but should not be blocked by allowlist
	if containsAny(result.Output, "not in allowlist", "blocked") {
		t.Error("custom-tool should be allowed by explicit allowlist")
	}
}

func TestValidateCommand_EmptyCommand(t *testing.T) {
	cfg := &ToolkitConfig{ShellSafeMode: true}
	ok, reason := validateCommand("", cfg)
	if ok {
		t.Error("empty command should be rejected")
	}
	if reason == "" {
		t.Error("should provide rejection reason")
	}
}

func TestValidateCommand_BlockedCommandWithSudo(t *testing.T) {
	cfg := &ToolkitConfig{ShellSafeMode: true}
	ok, _ := validateCommand("sudo ls", cfg)
	if ok {
		t.Error("sudo should be blocked in safe mode")
	}
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if len(s) >= len(sub) {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}
