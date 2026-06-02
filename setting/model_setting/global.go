package model_setting

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// PolicyRule represents a single policy rule with priority and conditions
type PolicyRule struct {
	ID           string   `json:"id"`
	Priority     int      `json:"priority"`
	Enabled      bool     `json:"enabled"`
	ChannelIDs   []int    `json:"channel_ids,omitempty"`
	ChannelTypes []int    `json:"channel_types,omitempty"`
	ModelPatterns []string `json:"model_patterns,omitempty"`
	Action       string   `json:"action"` // "enable", "disable", "fallback"
	Description  string   `json:"description,omitempty"`

	// compiledPatterns holds pre-compiled regexps for ModelPatterns.
	// Populated by Validate(); not serialized to JSON.
	compiledPatterns []*regexp.Regexp `json:"-"`
}

// Validate validates the policy rule and pre-compiles model patterns for
// efficient matching in subsequent Match() calls.
func (r *PolicyRule) Validate() error {
	if r.ID == "" {
		return fmt.Errorf("rule ID is required")
	}
	if r.Action == "" {
		return fmt.Errorf("rule action is required")
	}
	validActions := []string{"enable", "disable", "fallback"}
	if !slices.Contains(validActions, r.Action) {
		return fmt.Errorf("invalid action: %s, must be one of: %s", r.Action, strings.Join(validActions, ", "))
	}
	// Validate and pre-compile model patterns
	compiled := make([]*regexp.Regexp, 0, len(r.ModelPatterns))
	for _, pattern := range r.ModelPatterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("invalid model pattern regex %q: %w", pattern, err)
		}
		compiled = append(compiled, re)
	}
	r.compiledPatterns = compiled
	return nil
}

// Match checks if the rule matches the given channel and model.
// Uses pre-compiled patterns from Validate(); falls back to on-the-fly
// compilation if Validate() was never called (e.g. in tests).
func (r *PolicyRule) Match(channelID int, channelType int, model string) bool {
	if !r.Enabled {
		return false
	}

	// Check channel ID match
	if len(r.ChannelIDs) > 0 && channelID > 0 {
		if !slices.Contains(r.ChannelIDs, channelID) {
			return false
		}
	}

	// Check channel type match
	if len(r.ChannelTypes) > 0 && channelType > 0 {
		if !slices.Contains(r.ChannelTypes, channelType) {
			return false
		}
	}

	// Check model pattern match
	if len(r.ModelPatterns) > 0 && model != "" {
		// Use pre-compiled patterns when available; otherwise compile lazily.
		patterns := r.compiledPatterns
		if len(patterns) != len(r.ModelPatterns) {
			patterns = make([]*regexp.Regexp, 0, len(r.ModelPatterns))
			for _, p := range r.ModelPatterns {
				if re, err := regexp.Compile(p); err == nil {
					patterns = append(patterns, re)
				}
			}
			r.compiledPatterns = patterns
		}
		matched := false
		for _, re := range patterns {
			if re.MatchString(model) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	return true
}

type ChatCompletionsToResponsesPolicy struct {
	Enabled       bool         `json:"enabled"`
	AllChannels   bool         `json:"all_channels"`
	ChannelIDs    []int        `json:"channel_ids,omitempty"`
	ChannelTypes  []int        `json:"channel_types,omitempty"`
	ModelPatterns []string     `json:"model_patterns,omitempty"`
	MatchAllModels bool        `json:"match_all_models,omitempty"` // When true, matches all models if ModelPatterns is empty
	Rules         []PolicyRule `json:"rules,omitempty"`
	FallbackMode  string       `json:"fallback_mode,omitempty"` // "chat_completions", "responses", "error"
}

// Validate validates the policy configuration
func (p *ChatCompletionsToResponsesPolicy) Validate() error {
	// Validate model patterns are valid regex
	for _, pattern := range p.ModelPatterns {
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("invalid model pattern regex %q: %w", pattern, err)
		}
	}
	// Validate rules — iterate by index so Validate() can write
	// compiledPatterns back into the slice element.
	for i := range p.Rules {
		if err := p.Rules[i].Validate(); err != nil {
			return fmt.Errorf("rule %d validation failed: %w", i, err)
		}
	}
	// Validate fallback mode
	if p.FallbackMode != "" {
		validFallbacks := []string{"chat_completions", "responses", "error"}
		if !slices.Contains(validFallbacks, p.FallbackMode) {
			return fmt.Errorf("invalid fallback_mode: %s", p.FallbackMode)
		}
	}
	return nil
}

func (p ChatCompletionsToResponsesPolicy) IsChannelEnabled(channelID int, channelType int) bool {
	if !p.Enabled {
		return false
	}

	// Check rules first (higher priority)
	for _, rule := range p.Rules {
		if rule.Match(channelID, channelType, "") {
			return rule.Action == "enable"
		}
	}

	if p.AllChannels {
		return true
	}

	if channelID > 0 && len(p.ChannelIDs) > 0 && slices.Contains(p.ChannelIDs, channelID) {
		return true
	}
	if channelType > 0 && len(p.ChannelTypes) > 0 && slices.Contains(p.ChannelTypes, channelType) {
		return true
	}
	return false
}

type ResponsesToChatCompletionsPolicy struct {
	Enabled       bool         `json:"enabled"`
	AllChannels   bool         `json:"all_channels"`
	ChannelIDs    []int        `json:"channel_ids,omitempty"`
	ChannelTypes  []int        `json:"channel_types,omitempty"`
	ModelPatterns []string     `json:"model_patterns,omitempty"`
	MatchAllModels bool        `json:"match_all_models,omitempty"` // When true, matches all models if ModelPatterns is empty
	Rules         []PolicyRule `json:"rules,omitempty"`
	FallbackMode  string       `json:"fallback_mode,omitempty"` // "chat_completions", "responses", "error"
}

// Validate validates the policy configuration
func (p *ResponsesToChatCompletionsPolicy) Validate() error {
	// Validate model patterns are valid regex
	for _, pattern := range p.ModelPatterns {
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("invalid model pattern regex %q: %w", pattern, err)
		}
	}
	// Validate rules — iterate by index so Validate() can write
	// compiledPatterns back into the slice element.
	for i := range p.Rules {
		if err := p.Rules[i].Validate(); err != nil {
			return fmt.Errorf("rule %d validation failed: %w", i, err)
		}
	}
	// Validate fallback mode
	if p.FallbackMode != "" {
		validFallbacks := []string{"chat_completions", "responses", "error"}
		if !slices.Contains(validFallbacks, p.FallbackMode) {
			return fmt.Errorf("invalid fallback_mode: %s", p.FallbackMode)
		}
	}
	return nil
}

func (p ResponsesToChatCompletionsPolicy) IsChannelEnabled(channelID int, channelType int) bool {
	if !p.Enabled {
		return false
	}

	// Check rules first (higher priority)
	for _, rule := range p.Rules {
		if rule.Match(channelID, channelType, "") {
			return rule.Action == "enable"
		}
	}

	if p.AllChannels {
		return true
	}

	if channelID > 0 && len(p.ChannelIDs) > 0 && slices.Contains(p.ChannelIDs, channelID) {
		return true
	}
	if channelType > 0 && len(p.ChannelTypes) > 0 && slices.Contains(p.ChannelTypes, channelType) {
		return true
	}
	return false
}

type GlobalSettings struct {
	PassThroughRequestEnabled        bool                             `json:"pass_through_request_enabled"`
	ThinkingModelBlacklist           []string                         `json:"thinking_model_blacklist"`
	ChatCompletionsToResponsesPolicy ChatCompletionsToResponsesPolicy `json:"chat_completions_to_responses_policy"`
	ResponsesToChatCompletionsPolicy ResponsesToChatCompletionsPolicy `json:"responses_to_chat_completions_policy"`
}

// Validate validates all global settings
func (s *GlobalSettings) Validate() error {
	if err := s.ChatCompletionsToResponsesPolicy.Validate(); err != nil {
		return fmt.Errorf("chat_completions_to_responses_policy validation failed: %w", err)
	}
	if err := s.ResponsesToChatCompletionsPolicy.Validate(); err != nil {
		return fmt.Errorf("responses_to_chat_completions_policy validation failed: %w", err)
	}
	return nil
}

// 默认配置
var defaultOpenaiSettings = GlobalSettings{
	PassThroughRequestEnabled: false,
	ThinkingModelBlacklist: []string{
		"moonshotai/kimi-k2-thinking",
		"kimi-k2-thinking",
	},
	ChatCompletionsToResponsesPolicy: ChatCompletionsToResponsesPolicy{
		Enabled:     false,
		AllChannels: true,
		FallbackMode: "error",
	},
	ResponsesToChatCompletionsPolicy: ResponsesToChatCompletionsPolicy{
		Enabled:     false,
		AllChannels: true,
		FallbackMode: "error",
	},
}

// 全局实例
var globalSettings = defaultOpenaiSettings

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("global", &globalSettings)
}

func GetGlobalSettings() *GlobalSettings {
	return &globalSettings
}

// ValidateAndApply validates and applies new settings, returning error if validation fails
func ValidateAndApply(settings GlobalSettings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	globalSettings = settings
	return nil
}

// GetChatCompletionsToResponsesPolicyRules returns the policy rules sorted by priority (descending)
func GetChatCompletionsToResponsesPolicyRules(policy *ChatCompletionsToResponsesPolicy) []PolicyRule {
	rules := make([]PolicyRule, len(policy.Rules))
	copy(rules, policy.Rules)
	// Sort by priority (descending - higher priority first)
	for i := 0; i < len(rules)-1; i++ {
		for j := i + 1; j < len(rules); j++ {
			if rules[j].Priority > rules[i].Priority {
				rules[i], rules[j] = rules[j], rules[i]
			}
		}
	}
	return rules
}

// GetResponsesToChatCompletionsPolicyRules returns the policy rules sorted by priority (descending)
func GetResponsesToChatCompletionsPolicyRules(policy *ResponsesToChatCompletionsPolicy) []PolicyRule {
	rules := make([]PolicyRule, len(policy.Rules))
	copy(rules, policy.Rules)
	// Sort by priority (descending - higher priority first)
	for i := 0; i < len(rules)-1; i++ {
		for j := i + 1; j < len(rules); j++ {
			if rules[j].Priority > rules[i].Priority {
				rules[i], rules[j] = rules[j], rules[i]
			}
		}
	}
	return rules
}

// ShouldPreserveThinkingSuffix 判断模型是否配置为保留 thinking/-nothinking/-low/-high/-medium 后缀
func ShouldPreserveThinkingSuffix(modelName string) bool {
	target := strings.TrimSpace(modelName)
	if target == "" {
		return false
	}

	for _, entry := range globalSettings.ThinkingModelBlacklist {
		if strings.TrimSpace(entry) == target {
			return true
		}
	}
	return false
}
