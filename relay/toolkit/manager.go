package toolkit

import (
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// Manager coordinates toolkit config persistence, hot-reload, and usage tracking.
var Manager = &toolkitManager{}

type toolkitManager struct {
	mu          sync.RWMutex
	initialized bool

	// toolOverrides stores per-tool DB config overrides for quick enable/disable checks.
	toolOverrides map[string]bool

	// flushTicker controls periodic flushing of usage stats to DB.
	flushTicker *time.Ticker
	stopCh      chan struct{}
	stopOnce    sync.Once
}

// Init initializes the toolkit manager:
// 1. Loads per-tool overrides from DB
// 2. Starts periodic hot-reload from DB
// 3. Starts periodic usage stats flush
func (m *toolkitManager) Init() {
	m.mu.Lock()
	m.toolOverrides = make(map[string]bool)
	m.initialized = true
	m.stopCh = make(chan struct{})
	m.mu.Unlock()

	// Load initial state from DB
	m.loadOverrides()

	// Start periodic reload (every SyncFrequency seconds)
	go m.startReloadLoop()

	// Start periodic usage stats flush (every 30 seconds)
	m.flushTicker = time.NewTicker(30 * time.Second)
	go m.startFlushLoop()

	common.SysLog("toolkit manager initialized")
}

// Stop stops the manager's background goroutines.
// Safe to call multiple times; only the first call closes the stop channel.
func (m *toolkitManager) Stop() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	if m.flushTicker != nil {
		m.stopFlushLoop()
	}
}

// loadOverrides reads per-tool enabled state from DB into memory.
func (m *toolkitManager) loadOverrides() {
	records, err := model.GetAllToolkitConfigs()
	if err != nil {
		common.SysLog("toolkit manager: failed to load overrides from DB: " + err.Error())
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.toolOverrides = make(map[string]bool, len(records))
	for _, r := range records {
		m.toolOverrides[r.ToolName] = r.Enabled
	}
	common.SysLog("toolkit manager: loaded " + strings.TrimSpace(time.Now().String()) + " tool overrides from DB")
}

// startReloadLoop periodically reloads config from the database.
func (m *toolkitManager) startReloadLoop() {
	for {
		select {
		case <-m.stopCh:
			return
		case <-time.After(time.Duration(common.SyncFrequency) * time.Second):
			m.reloadConfig()
		}
	}
}

// reloadConfig refreshes the in-memory toolkit config from DB and applies
// per-tool overrides to the existing global config.
func (m *toolkitManager) reloadConfig() {
	cfg := GetToolkitConfig()

	// Reload per-tool overrides from DB
	records, err := model.GetAllToolkitConfigs()
	if err != nil {
		common.SysLog("toolkit manager: failed to reload config: " + err.Error())
		return
	}

	newOverrides := make(map[string]bool, len(records))
	for _, r := range records {
		newOverrides[r.ToolName] = r.Enabled

		// Apply per-tool config overrides to the global config
		if r.Config != "" && r.Config != "{}" {
			applyToolConfig(cfg, r.ToolName, r.Config)
		}
	}

	m.mu.Lock()
	m.toolOverrides = newOverrides
	m.mu.Unlock()

	// Apply enabled/disabled state from DB overrides to the global config
	applyEnabledOverrides(cfg, newOverrides)
}

// applyToolConfig applies tool-specific JSON config overrides to the global config.
func applyToolConfig(cfg *ToolkitConfig, toolName, configJSON string) {
	var toolCfg map[string]interface{}
	if err := common.Unmarshal([]byte(configJSON), &toolCfg); err != nil {
		return
	}

	switch toolName {
	case "web_search":
		if v, ok := toolCfg["api_key"].(string); ok {
			cfg.WebSearchAPIKey = v
		}
		if v, ok := toolCfg["engine"].(string); ok {
			cfg.WebSearchEngine = v
		}
		if v, ok := toolCfg["max_results"].(float64); ok {
			cfg.WebSearchMaxResults = int(v)
		}
	case "code_interpreter":
		if v, ok := toolCfg["image"].(string); ok {
			cfg.CodeInterpreterImage = v
		}
		if v, ok := toolCfg["timeout"].(float64); ok {
			cfg.CodeInterpreterTimeout = int(v)
		}
	case "shell":
		if v, ok := toolCfg["allowed_commands"].([]interface{}); ok {
			cmds := make([]string, 0, len(v))
			for _, c := range v {
				if s, ok := c.(string); ok {
					cmds = append(cmds, s)
				}
			}
			cfg.ShellAllowedCommands = cmds
		}
		if v, ok := toolCfg["timeout"].(float64); ok {
			cfg.ShellTimeout = int(v)
		}
	}
}

// applyEnabledOverrides applies per-tool enabled/disabled state to the global config.
func applyEnabledOverrides(cfg *ToolkitConfig, overrides map[string]bool) {
	if enabled, ok := overrides["web_search"]; ok {
		cfg.WebSearchEnabled = enabled
	}
	if enabled, ok := overrides["code_interpreter"]; ok {
		cfg.CodeInterpreterEnabled = enabled
	}
	if enabled, ok := overrides["shell"]; ok {
		cfg.ShellEnabled = enabled
	}
	if enabled, ok := overrides["file_search"]; ok {
		cfg.FileSearchEnabled = enabled
	}
}

// IsToolEnabled checks if a tool is enabled, checking DB overrides first.
// Returns false if the manager is not initialized (tests without DB).
func (m *toolkitManager) IsToolEnabled(toolName string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if !m.initialized {
		return true // not initialized, allow executor to decide
	}

	if enabled, ok := m.toolOverrides[toolName]; ok {
		return enabled
	}
	// Fall back to global config
	return isToolEnabledFromConfig(toolName)
}

// isToolEnabledFromConfig checks the global config for tool enabled state.
// It first checks the in-memory ToolkitConfig struct. If the value is false,
// it also checks common.OptionMap (which is always synced from the DB options
// table) as a fallback, because the reflection-based config loading path may
// not always propagate values correctly.
func isToolEnabledFromConfig(toolName string) bool {
	cfg := GetToolkitConfig()
	switch toolName {
	case "web_search":
		if cfg.WebSearchEnabled {
			return true
		}
		return getOptionBool("builtin_toolkit.web_search_enabled")
	case "code_interpreter":
		if cfg.CodeInterpreterEnabled {
			return true
		}
		return getOptionBool("builtin_toolkit.code_interpreter_enabled")
	case "shell":
		if cfg.ShellEnabled {
			return true
		}
		return getOptionBool("builtin_toolkit.shell_enabled")
	case "file_search":
		if cfg.FileSearchEnabled {
			return true
		}
		return getOptionBool("builtin_toolkit.file_search_enabled")
	default:
		return false
	}
}

// getOptionBool reads a boolean value from common.OptionMap.
// Returns false if the key doesn't exist or the value isn't a valid boolean.
func getOptionBool(key string) bool {
	common.OptionMapRWMutex.RLock()
	val, ok := common.OptionMap[key]
	common.OptionMapRWMutex.RUnlock()
	if !ok {
		return false
	}
	return val == "true"
}

// getOptionString reads a string value from common.OptionMap.
func getOptionString(key string) string {
	common.OptionMapRWMutex.RLock()
	val, _ := common.OptionMap[key]
	common.OptionMapRWMutex.RUnlock()
	return val
}

// SetToolEnabled enables or disables a specific tool in the database and applies immediately.
func (m *toolkitManager) SetToolEnabled(toolName string, enabled bool) error {
	err := model.UpsertToolkitConfig(toolName, enabled, "{}")
	if err != nil {
		return err
	}

	// Apply immediately in memory
	m.mu.Lock()
	m.toolOverrides[toolName] = enabled
	m.mu.Unlock()

	// Update global config
	cfg := GetToolkitConfig()
	applyEnabledOverrides(cfg, map[string]bool{toolName: enabled})

	return nil
}

// UpdateToolConfig updates a tool's configuration in the database.
func (m *toolkitManager) UpdateToolConfig(toolName string, enabled bool, configJSON string) error {
	err := model.UpsertToolkitConfig(toolName, enabled, configJSON)
	if err != nil {
		return err
	}

	// Apply immediately in memory
	m.mu.Lock()
	m.toolOverrides[toolName] = enabled
	m.mu.Unlock()

	cfg := GetToolkitConfig()
	applyEnabledOverrides(cfg, map[string]bool{toolName: enabled})
	applyToolConfig(cfg, toolName, configJSON)

	return nil
}

// GetToolConfig returns the database config for a specific tool.
func (m *toolkitManager) GetToolConfig(toolName string) (*model.ToolkitConfigRecord, error) {
	return model.GetToolkitConfigByToolName(toolName)
}

// GetAllToolConfigs returns all tool configurations from the database.
func (m *toolkitManager) GetAllToolConfigs() ([]*model.ToolkitConfigRecord, error) {
	return model.GetAllToolkitConfigs()
}

// GetUsageStats returns current usage statistics for all tools.
func (m *toolkitManager) GetUsageStats() (*model.ToolkitUsageStatsSnapshot, error) {
	return model.GetToolkitUsageStats()
}

// GetToolUsageStats returns usage statistics for a specific tool.
func (m *toolkitManager) GetToolUsageStats(toolName string) (*model.ToolkitUsageStat, error) {
	return model.GetToolkitUsageStatByTool(toolName)
}

// ResetUsageStats resets all usage statistics.
func (m *toolkitManager) ResetUsageStats() error {
	return model.ResetToolkitUsageStats()
}

// startFlushLoop periodically flushes in-memory usage records to DB.
func (m *toolkitManager) startFlushLoop() {
	for {
		select {
		case <-m.stopCh:
			return
		case <-m.flushTicker.C:
			model.FlushUsageStats()
		}
	}
}

func (m *toolkitManager) stopFlushLoop() {
	if m.flushTicker != nil {
		m.flushTicker.Stop()
	}
}

// Shutdown flushes remaining usage stats and stops the manager.
func (m *toolkitManager) Shutdown() {
	model.FlushUsageStats()
	m.Stop()
}

// ForceFlush forces an immediate flush of buffered usage stats to DB.
func (m *toolkitManager) ForceFlush() {
	model.FlushUsageStats()
}

// RecordUsage records a tool execution for usage statistics.
func (m *toolkitManager) RecordUsage(toolName string, success bool, durationMs int64, errMsg string) {
	model.RecordToolkitUsage(toolName, success, durationMs, errMsg)
}
