package responses_metrics

import (
	"fmt"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// AlertRule represents a Prometheus alert rule configuration
type AlertRule struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Enabled     bool              `json:"enabled"`
	Expr        string            `json:"expr"`        // PromQL expression
	For         string            `json:"for"`         // Duration (e.g., "5m")
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
	Severity    string            `json:"severity"`    // critical, warning, info
	Description string            `json:"description,omitempty"`
}

// Validate validates the alert rule
func (r *AlertRule) Validate() error {
	if r.ID == "" {
		return fmt.Errorf("alert rule ID is required")
	}
	if r.Name == "" {
		return fmt.Errorf("alert rule name is required")
	}
	if r.Expr == "" {
		return fmt.Errorf("alert rule expression is required")
	}
	if r.For == "" {
		return fmt.Errorf("alert rule duration is required")
	}
	// Validate duration format
	if _, err := time.ParseDuration(r.For); err != nil {
		return fmt.Errorf("invalid duration format %q: %w", r.For, err)
	}
	// Validate severity
	validSeverities := []string{"critical", "warning", "info"}
	validSeverity := false
	for _, s := range validSeverities {
		if r.Severity == s {
			validSeverity = true
			break
		}
	}
	if !validSeverity {
		return fmt.Errorf("invalid severity: %s, must be one of: critical, warning, info", r.Severity)
	}
	return nil
}

// AlertRuleConfig manages alert rules configuration
type AlertRuleConfig struct {
	Rules []AlertRule `json:"rules"`
	mu    sync.RWMutex
}

// NewAlertRuleConfig creates a new AlertRuleConfig
func NewAlertRuleConfig() *AlertRuleConfig {
	return &AlertRuleConfig{
		Rules: make([]AlertRule, 0),
	}
}

// AddRule adds a new alert rule
func (c *AlertRuleConfig) AddRule(rule AlertRule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Check for duplicate ID
	for _, r := range c.Rules {
		if r.ID == rule.ID {
			return fmt.Errorf("alert rule with ID %s already exists", rule.ID)
		}
	}
	c.Rules = append(c.Rules, rule)
	return nil
}

// UpdateRule updates an existing alert rule
func (c *AlertRuleConfig) UpdateRule(rule AlertRule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, r := range c.Rules {
		if r.ID == rule.ID {
			c.Rules[i] = rule
			return nil
		}
	}
	return fmt.Errorf("alert rule with ID %s not found", rule.ID)
}

// RemoveRule removes an alert rule by ID
func (c *AlertRuleConfig) RemoveRule(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, r := range c.Rules {
		if r.ID == id {
			c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("alert rule with ID %s not found", id)
}

// GetRule returns an alert rule by ID
func (c *AlertRuleConfig) GetRule(id string) (*AlertRule, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, r := range c.Rules {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, fmt.Errorf("alert rule with ID %s not found", id)
}

// GetEnabledRules returns all enabled alert rules
func (c *AlertRuleConfig) GetEnabledRules() []AlertRule {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var enabled []AlertRule
	for _, r := range c.Rules {
		if r.Enabled {
			enabled = append(enabled, r)
		}
	}
	return enabled
}

// ToPrometheusRules converts alert rules to Prometheus rule format
func (c *AlertRuleConfig) ToPrometheusRules() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	rules := "groups:\n  - name: responses_api_alerts\n    rules:\n"
	for _, r := range c.Rules {
		if !r.Enabled {
			continue
		}
		rules += fmt.Sprintf("      - alert: %s\n", r.Name)
		rules += fmt.Sprintf("        expr: %s\n", r.Expr)
		rules += fmt.Sprintf("        for: %s\n", r.For)
		if len(r.Labels) > 0 {
			rules += "        labels:\n"
			for k, v := range r.Labels {
				rules += fmt.Sprintf("          %s: \"%s\"\n", k, v)
			}
		}
		if len(r.Annotations) > 0 {
			rules += "        annotations:\n"
			for k, v := range r.Annotations {
				rules += fmt.Sprintf("          %s: \"%s\"\n", k, v)
			}
		}
	}
	return rules
}

// DefaultAlertRules returns default alert rules for Responses API
func DefaultAlertRules() []AlertRule {
	return []AlertRule{
		{
			ID:      "high_error_rate",
			Name:    "HighErrorRate",
			Enabled: true,
			Expr:    "rate(newapi_responses_requests_total{status=\"error\"}[5m]) / rate(newapi_responses_requests_total[5m]) > 0.1",
			For:     "5m",
			Labels: map[string]string{
				"severity": "warning",
			},
			Annotations: map[string]string{
				"summary":     "High error rate detected",
				"description": "Error rate is above 10% for the last 5 minutes",
			},
			Severity:    "warning",
			Description: "Alert when error rate exceeds 10%",
		},
		{
			ID:      "high_latency",
			Name:    "HighLatency",
			Enabled: true,
			Expr:    "histogram_quantile(0.95, rate(newapi_responses_request_duration_seconds_bucket[5m])) > 10",
			For:     "5m",
			Labels: map[string]string{
				"severity": "warning",
			},
			Annotations: map[string]string{
				"summary":     "High latency detected",
				"description": "95th percentile latency is above 10 seconds",
			},
			Severity:    "warning",
			Description: "Alert when 95th percentile latency exceeds 10 seconds",
		},
		{
			ID:      "conversion_errors",
			Name:    "ConversionErrors",
			Enabled: true,
			Expr:    "rate(newapi_responses_conversion_error_total[5m]) > 0.05",
			For:     "5m",
			Labels: map[string]string{
				"severity": "critical",
			},
			Annotations: map[string]string{
				"summary":     "High conversion error rate",
				"description": "Conversion error rate is above 5% for the last 5 minutes",
			},
			Severity:    "critical",
			Description: "Alert when conversion error rate exceeds 5%",
		},
		{
			ID:      "session_load_errors",
			Name:    "SessionLoadErrors",
			Enabled: true,
			Expr:    "rate(newapi_responses_session_load_total{status=\"error\"}[5m]) > 0.01",
			For:     "5m",
			Labels: map[string]string{
				"severity": "critical",
			},
			Annotations: map[string]string{
				"summary":     "Session load errors detected",
				"description": "Session load error rate is above 1% for the last 5 minutes",
			},
			Severity:    "critical",
			Description: "Alert when session load error rate exceeds 1%",
		},
		{
			ID:      "tool_execution_errors",
			Name:    "ToolExecutionErrors",
			Enabled: true,
			Expr:    "rate(newapi_responses_tool_executions_total{status=\"error\"}[5m]) > 0.1",
			For:     "5m",
			Labels: map[string]string{
				"severity": "warning",
			},
			Annotations: map[string]string{
				"summary":     "Tool execution errors detected",
				"description": "Tool execution error rate is above 10% for the last 5 minutes",
			},
			Severity:    "warning",
			Description: "Alert when tool execution error rate exceeds 10%",
		},
	}
}

// GlobalAlertRuleConfig is the global alert rule configuration
var GlobalAlertRuleConfig = NewAlertRuleConfig()

func init() {
	// Add default alert rules
	for _, rule := range DefaultAlertRules() {
		_ = GlobalAlertRuleConfig.AddRule(rule)
	}
}

// AlertRuleMetrics tracks alert rule evaluation metrics
var AlertRuleMetrics = struct {
	Evaluations prometheus.Counter
	Errors      prometheus.Counter
}{
	Evaluations: prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "newapi",
		Subsystem: "responses",
		Name:      "alert_rule_evaluations_total",
		Help:      "Total number of alert rule evaluations",
	}),
	Errors: prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "newapi",
		Subsystem: "responses",
		Name:      "alert_rule_errors_total",
		Help:      "Total number of alert rule evaluation errors",
	}),
}

func init() {
	prometheus.MustRegister(AlertRuleMetrics.Evaluations)
	prometheus.MustRegister(AlertRuleMetrics.Errors)
}
