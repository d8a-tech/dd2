package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCompareVersions tests version comparison.
func TestCompareVersions(t *testing.T) {
	tests := []struct {
		v1       string
		v2       string
		expected int
	}{
		{"1.0", "1.0", 0},
		{"1.0", "2.0", -1},
		{"2.0", "1.0", 1},
		{"1.0.0", "1.0", 1},  // PHP: 1.0.0 > 1.0
		{"1.0", "1.0.0", -1}, // PHP: 1.0 < 1.0.0
		{"1.0.1", "1.0", 1},
		{"1.0", "1.0.1", -1},
		{"10.0", "9.0", 1},
		{"", "", 0},
		{"1.0", "", 1},
		{"", "1.0", -1},
		{"112", "112.0.0.0", -1}, // PHP: 112 < 112.0.0.0
		{"112.0.0.0", "112", 1},  // PHP: 112.0.0.0 > 112
	}

	for _, tc := range tests {
		t.Run(tc.v1+"_vs_"+tc.v2, func(t *testing.T) {
			got := CompareVersions(tc.v1, tc.v2)
			assert.Equal(t, tc.expected, got)
		})
	}
}
