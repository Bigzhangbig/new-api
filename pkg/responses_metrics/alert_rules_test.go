package responses_metrics

import (
	"testing"
)

func TestAlertRuleValidate(t *testing.T) {
	tests := []struct {
		name    string
		rule    AlertRule
		wantErr bool
	}{
		{
			name: "valid alert rule",
			rule: AlertRule{
				ID:       "test-rule",
				Name:     "TestRule",
				Enabled:  true,
				Expr:     "rate(errors_total[5m]) > 0.1",
				For:      "5m",
				Severity: "warning",
			},
			wantErr: false,
		},
		{
			name: "invalid alert rule - missing ID",
			rule: AlertRule{
				Name:     "TestRule",
				Enabled:  true,
				Expr:     "rate(errors_total[5m]) > 0.1",
				For:      "5m",
				Severity: "warning",
			},
			wantErr: true,
		},
		{
			name: "invalid alert rule - missing name",
			rule: AlertRule{
				ID:       "test-rule",
				Enabled:  true,
				Expr:     "rate(errors_total[5m]) > 0.1",
				For:      "5m",
				Severity: "warning",
			},
			wantErr: true,
		},
		{
			name: "invalid alert rule - missing expression",
			rule: AlertRule{
				ID:       "test-rule",
				Name:     "TestRule",
				Enabled:  true,
				For:      "5m",
				Severity: "warning",
			},
			wantErr: true,
		},
		{
			name: "invalid alert rule - missing duration",
			rule: AlertRule{
				ID:       "test-rule",
				Name:     "TestRule",
				Enabled:  true,
				Expr:     "rate(errors_total[5m]) > 0.1",
				Severity: "warning",
			},
			wantErr: true,
		},
		{
			name: "invalid alert rule - invalid duration format",
			rule: AlertRule{
				ID:       "test-rule",
				Name:     "TestRule",
				Enabled:  true,
				Expr:     "rate(errors_total[5m]) > 0.1",
				For:      "invalid",
				Severity: "warning",
			},
			wantErr: true,
		},
		{
			name: "invalid alert rule - invalid severity",
			rule: AlertRule{
				ID:       "test-rule",
				Name:     "TestRule",
				Enabled:  true,
				Expr:     "rate(errors_total[5m]) > 0.1",
				For:      "5m",
				Severity: "invalid",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.rule.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("AlertRule.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAlertRuleConfigAddRule(t *testing.T) {
	config := NewAlertRuleConfig()

	rule := AlertRule{
		ID:       "test-rule",
		Name:     "TestRule",
		Enabled:  true,
		Expr:     "rate(errors_total[5m]) > 0.1",
		For:      "5m",
		Severity: "warning",
	}

	err := config.AddRule(rule)
	if err != nil {
		t.Errorf("AddRule() error = %v", err)
	}

	if len(config.Rules) != 1 {
		t.Errorf("AddRule() rules count = %d, want 1", len(config.Rules))
	}

	// Try adding duplicate rule
	err = config.AddRule(rule)
	if err == nil {
		t.Error("AddRule() should return error for duplicate rule")
	}
}

func TestAlertRuleConfigUpdateRule(t *testing.T) {
	config := NewAlertRuleConfig()

	rule := AlertRule{
		ID:       "test-rule",
		Name:     "TestRule",
		Enabled:  true,
		Expr:     "rate(errors_total[5m]) > 0.1",
		For:      "5m",
		Severity: "warning",
	}

	err := config.AddRule(rule)
	if err != nil {
		t.Errorf("AddRule() error = %v", err)
	}

	// Update rule
	updatedRule := AlertRule{
		ID:       "test-rule",
		Name:     "UpdatedTestRule",
		Enabled:  false,
		Expr:     "rate(errors_total[5m]) > 0.2",
		For:      "10m",
		Severity: "critical",
	}

	err = config.UpdateRule(updatedRule)
	if err != nil {
		t.Errorf("UpdateRule() error = %v", err)
	}

	got, err := config.GetRule("test-rule")
	if err != nil {
		t.Errorf("GetRule() error = %v", err)
	}

	if got.Name != "UpdatedTestRule" {
		t.Errorf("UpdateRule() name = %s, want UpdatedTestRule", got.Name)
	}

	if got.Enabled != false {
		t.Errorf("UpdateRule() enabled = %v, want false", got.Enabled)
	}

	// Try updating non-existent rule
	nonExistentRule := AlertRule{
		ID:       "non-existent",
		Name:     "NonExistent",
		Enabled:  true,
		Expr:     "rate(errors_total[5m]) > 0.1",
		For:      "5m",
		Severity: "warning",
	}

	err = config.UpdateRule(nonExistentRule)
	if err == nil {
		t.Error("UpdateRule() should return error for non-existent rule")
	}
}

func TestAlertRuleConfigRemoveRule(t *testing.T) {
	config := NewAlertRuleConfig()

	rule := AlertRule{
		ID:       "test-rule",
		Name:     "TestRule",
		Enabled:  true,
		Expr:     "rate(errors_total[5m]) > 0.1",
		For:      "5m",
		Severity: "warning",
	}

	err := config.AddRule(rule)
	if err != nil {
		t.Errorf("AddRule() error = %v", err)
	}

	err = config.RemoveRule("test-rule")
	if err != nil {
		t.Errorf("RemoveRule() error = %v", err)
	}

	if len(config.Rules) != 0 {
		t.Errorf("RemoveRule() rules count = %d, want 0", len(config.Rules))
	}

	// Try removing non-existent rule
	err = config.RemoveRule("non-existent")
	if err == nil {
		t.Error("RemoveRule() should return error for non-existent rule")
	}
}

func TestAlertRuleConfigGetRule(t *testing.T) {
	config := NewAlertRuleConfig()

	rule := AlertRule{
		ID:       "test-rule",
		Name:     "TestRule",
		Enabled:  true,
		Expr:     "rate(errors_total[5m]) > 0.1",
		For:      "5m",
		Severity: "warning",
	}

	err := config.AddRule(rule)
	if err != nil {
		t.Errorf("AddRule() error = %v", err)
	}

	got, err := config.GetRule("test-rule")
	if err != nil {
		t.Errorf("GetRule() error = %v", err)
	}

	if got.ID != "test-rule" {
		t.Errorf("GetRule() ID = %s, want test-rule", got.ID)
	}

	// Try getting non-existent rule
	_, err = config.GetRule("non-existent")
	if err == nil {
		t.Error("GetRule() should return error for non-existent rule")
	}
}

func TestAlertRuleConfigGetEnabledRules(t *testing.T) {
	config := NewAlertRuleConfig()

	rules := []AlertRule{
		{
			ID:       "enabled-rule",
			Name:     "EnabledRule",
			Enabled:  true,
			Expr:     "rate(errors_total[5m]) > 0.1",
			For:      "5m",
			Severity: "warning",
		},
		{
			ID:       "disabled-rule",
			Name:     "DisabledRule",
			Enabled:  false,
			Expr:     "rate(errors_total[5m]) > 0.2",
			For:      "10m",
			Severity: "critical",
		},
	}

	for _, rule := range rules {
		err := config.AddRule(rule)
		if err != nil {
			t.Errorf("AddRule() error = %v", err)
		}
	}

	enabled := config.GetEnabledRules()
	if len(enabled) != 1 {
		t.Errorf("GetEnabledRules() returned %d rules, want 1", len(enabled))
	}

	if enabled[0].ID != "enabled-rule" {
		t.Errorf("GetEnabledRules() first rule ID = %s, want enabled-rule", enabled[0].ID)
	}
}

func TestAlertRuleConfigToPrometheusRules(t *testing.T) {
	config := NewAlertRuleConfig()

	rules := []AlertRule{
		{
			ID:       "enabled-rule",
			Name:     "EnabledRule",
			Enabled:  true,
			Expr:     "rate(errors_total[5m]) > 0.1",
			For:      "5m",
			Severity: "warning",
			Labels: map[string]string{
				"team": "backend",
			},
			Annotations: map[string]string{
				"summary": "High error rate",
			},
		},
		{
			ID:       "disabled-rule",
			Name:     "DisabledRule",
			Enabled:  false,
			Expr:     "rate(errors_total[5m]) > 0.2",
			For:      "10m",
			Severity: "critical",
		},
	}

	for _, rule := range rules {
		err := config.AddRule(rule)
		if err != nil {
			t.Errorf("AddRule() error = %v", err)
		}
	}

	prometheusRules := config.ToPrometheusRules()

	// Check that enabled rule is included
	if !contains(prometheusRules, "EnabledRule") {
		t.Error("ToPrometheusRules() should include enabled rule")
	}

	// Check that disabled rule is not included
	if contains(prometheusRules, "DisabledRule") {
		t.Error("ToPrometheusRules() should not include disabled rule")
	}

	// Check that labels are included
	if !contains(prometheusRules, "team: \"backend\"") {
		t.Error("ToPrometheusRules() should include labels")
	}

	// Check that annotations are included
	if !contains(prometheusRules, "summary: \"High error rate\"") {
		t.Error("ToPrometheusRules() should include annotations")
	}
}

func TestDefaultAlertRules(t *testing.T) {
	rules := DefaultAlertRules()

	if len(rules) == 0 {
		t.Error("DefaultAlertRules() should return at least one rule")
	}

	// Check that all default rules are valid
	for _, rule := range rules {
		err := rule.Validate()
		if err != nil {
			t.Errorf("DefaultAlertRules() rule %s validation failed: %v", rule.ID, err)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && (s[0:len(substr)] == substr || contains(s[1:], substr)))
}
