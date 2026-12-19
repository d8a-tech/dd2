package common

import (
	"strings"
	"testing"
)

func TestExtractKeywords(t *testing.T) {
	tests := []struct {
		name     string
		pattern  string
		expected []string
	}{
		{
			name:     "simple literal",
			pattern:  "Googlebot",
			expected: []string{"Googlebot"},
		},
		{
			name:     "literal with version",
			pattern:  `Chrome/(\d+[\.\d]+)`,
			expected: []string{"Chrome/"},
		},
		{
			name:     "alternation",
			pattern:  "SAMSUNG|Galaxy|GT-",
			expected: []string{"SAMSUNG", "Galaxy", "GT-"},
		},
		{
			name:     "complex pattern",
			pattern:  `SM-G998([BNU])`,
			expected: []string{"SM-G998"},
		},
		{
			name:     "no useful keywords",
			pattern:  `\d+\.\d+`,
			expected: []string{},
		},
		{
			name:     "pattern with common prefix",
			pattern:  "Mozilla/5.0",
			expected: []string{"Mozilla/5"}, // extracts the literal part
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractKeywords(tt.pattern)
			if len(got) != len(tt.expected) {
				t.Errorf("ExtractKeywords(%q) = %v, want %v", tt.pattern, got, tt.expected)
				return
			}
			for i, kw := range got {
				if kw != tt.expected[i] {
					t.Errorf("ExtractKeywords(%q)[%d] = %q, want %q", tt.pattern, i, kw, tt.expected[i])
				}
			}
		})
	}
}

func TestExtractKeywords_SkipsGroupPrefixTokens(t *testing.T) {
	// Regression: patterns with (?:...) should not produce bogus literals like ":Tesla/".
	pattern := `(?:Tesla/(?:(?:develop|feature|terminal-das-fsd-eap)-)?[0-9.]+|QtCarBrowser)`
	got := ExtractKeywords(pattern)

	hasTesla := false
	hasQt := false
	hasBogus := false
	for _, kw := range got {
		if kw == "Tesla/" {
			hasTesla = true
		}
		if kw == "QtCarBrowser" {
			hasQt = true
		}
		if strings.Contains(kw, ":Tesla/") || strings.HasPrefix(kw, ":") {
			hasBogus = true
		}
	}

	if hasBogus {
		t.Fatalf("ExtractKeywords() produced bogus group-prefix keyword(s): %v", got)
	}
	if !hasTesla && !hasQt {
		t.Fatalf("ExtractKeywords() did not extract expected literals from pattern; got: %v", got)
	}
}
