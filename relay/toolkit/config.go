package toolkit

import (
	"github.com/QuantumNous/new-api/setting/config"
)

// ToolkitConfig holds configuration for all built-in tools.
type ToolkitConfig struct {
	// WebSearch
	WebSearchEnabled bool   `json:"web_search_enabled"`
	WebSearchAPIKey  string `json:"web_search_api_key,omitempty"`
	WebSearchEngine  string `json:"web_search_engine"` // "exa" (default)
	WebSearchMaxResults int  `json:"web_search_max_results"` // default 5

	// CodeInterpreter
	CodeInterpreterEnabled bool   `json:"code_interpreter_enabled"`
	CodeInterpreterImage   string `json:"code_interpreter_image"` // Docker image
	CodeInterpreterTimeout int    `json:"code_interpreter_timeout"` // seconds, default 30

	// FileSearch
	FileSearchEnabled bool `json:"file_search_enabled"`

	// Shell
	ShellEnabled        bool     `json:"shell_enabled"`
	ShellAllowedCommands []string `json:"shell_allowed_commands,omitempty"`
	ShellTimeout        int      `json:"shell_timeout"` // seconds, default 10

	// Agentic loop
	MaxToolLoopIterations int `json:"max_tool_loop_iterations"` // default 10
}

var toolkitConfig = ToolkitConfig{
	WebSearchEngine:       "exa",
	WebSearchMaxResults:   5,
	CodeInterpreterImage:   "python:3.12-slim",
	CodeInterpreterTimeout: 30,
	ShellTimeout:           10,
	MaxToolLoopIterations:  10,
}

func init() {
	config.GlobalConfig.Register("builtin_toolkit", &toolkitConfig)
}

// GetToolkitConfig returns the current toolkit configuration.
func GetToolkitConfig() *ToolkitConfig {
	return &toolkitConfig
}
