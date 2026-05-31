package openaicompat

import "testing"

func TestMatchAnyRegexComprehensive(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		s        string
		want     bool
	}{
		// Basic edge cases
		{
			name:     "empty patterns list",
			patterns: []string{},
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "nil patterns list",
			patterns: nil,
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "empty string input",
			patterns: []string{".*"},
			s:        "",
			want:     false,
		},

		// Matching scenarios
		{
			name:     "single matching pattern",
			patterns: []string{"gpt-4o"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "multiple patterns, one matches",
			patterns: []string{"claude-.*", "gpt-4o", "gemini-.*"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "multiple patterns, first matches",
			patterns: []string{"claude-.*", "gpt-4o"},
			s:        "claude-3-opus",
			want:     true,
		},
		{
			name:     "multiple patterns, last matches",
			patterns: []string{"gemini-.*", "palm-.*", "gpt-4o"},
			s:        "gpt-4o",
			want:     true,
		},

		// No match
		{
			name:     "no matching patterns",
			patterns: []string{"claude-.*", "gemini-.*"},
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "plain string pattern is a partial (substring) match",
			patterns: []string{"gpt-4"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "anchored pattern prevents partial match",
			patterns: []string{"^gpt-4$"},
			s:        "gpt-4o",
			want:     false,
		},

		// Invalid regex patterns (should be skipped gracefully)
		{
			name:     "invalid regex pattern among valid ones, none match",
			patterns: []string{"[invalid", "also-[bad"},
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "invalid regex pattern skipped, valid pattern matches",
			patterns: []string{"[invalid", "gpt-4o"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "single invalid regex pattern",
			patterns: []string{"(unbalanced"},
			s:        "gpt-4o",
			want:     false,
		},

		// Empty pattern entries (should be skipped)
		{
			name:     "empty pattern entry skipped",
			patterns: []string{"", "gpt-4o", ""},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "all empty pattern entries",
			patterns: []string{"", "", ""},
			s:        "gpt-4o",
			want:     false,
		},

		// Case sensitivity
		{
			name:     "case sensitive regex",
			patterns: []string{"GPT-4o"},
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "case insensitive regex with flag",
			patterns: []string{"(?i)gpt-4o"},
			s:        "GPT-4O",
			want:     true,
		},

		// Regex anchors
		{
			name:     "start anchor matches",
			patterns: []string{"^gpt-"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "start anchor does not match",
			patterns: []string{"^4o"},
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "end anchor matches",
			patterns: []string{"-4o$"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "end anchor does not match",
			patterns: []string{"gpt-$"},
			s:        "gpt-4o",
			want:     false,
		},
		{
			name:     "both anchors exact match",
			patterns: []string{"^gpt-4o$"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "both anchors no partial match",
			patterns: []string{"^gpt-4o$"},
			s:        "gpt-4o-mini",
			want:     false,
		},

		// Special regex characters
		{
			name:     "dot matches any character",
			patterns: []string{"gpt.4o"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "escaped dot matches literal dot",
			patterns: []string{"gpt\\.4o"},
			s:        "gpt.4o",
			want:     true,
		},
		{
			name:     "escaped dot does not match dash",
			patterns: []string{"gpt\\.4o"},
			s:        "gpt-4o",
			want:     false,
		},

		// Wildcard and quantifier patterns
		{
			name:     "star quantifier",
			patterns: []string{".*"},
			s:        "anything-goes",
			want:     true,
		},
		{
			name:     "plus quantifier",
			patterns: []string{"gpt-\\d+"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "plus quantifier no match",
			patterns: []string{"gpt-\\d+"},
			s:        "gpt-abc",
			want:     false,
		},

		// Alternation
		{
			name:     "alternation pattern matches first option",
			patterns: []string{"gpt-4o|claude-3"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "alternation pattern matches second option",
			patterns: []string{"gpt-4o|claude-3"},
			s:        "claude-3",
			want:     true,
		},
		{
			name:     "alternation pattern no match",
			patterns: []string{"gpt-4o|claude-3"},
			s:        "gemini-pro",
			want:     false,
		},

		// Character class
		{
			name:     "character class matches",
			patterns: []string{"gpt-[0-9]o"},
			s:        "gpt-4o",
			want:     true,
		},
		{
			name:     "character class no match",
			patterns: []string{"gpt-[0-3]o"},
			s:        "gpt-4o",
			want:     false,
		},

		// Realistic model patterns
		{
			name:     "gpt model family",
			patterns: []string{"^gpt-.*"},
			s:        "gpt-4o-mini",
			want:     true,
		},
		{
			name:     "claude model family",
			patterns: []string{"^claude-.*"},
			s:        "claude-3-5-sonnet",
			want:     true,
		},
		{
			name:     "complex combined pattern",
			patterns: []string{"^(gpt-4o|gpt-4-turbo|gpt-3\\.5-turbo)$"},
			s:        "gpt-4o",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchAnyRegex(tt.patterns, tt.s)
			if got != tt.want {
				t.Errorf("matchAnyRegex(%v, %q) = %v, want %v", tt.patterns, tt.s, got, tt.want)
			}
		})
	}
}
