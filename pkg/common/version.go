package common

import (
	"strconv"
	"strings"
)

// CompareVersions compares two version strings.
// Returns -1 if v1 < v2, 0 if v1 == v2, 1 if v1 > v2.
// This mirrors PHP's version_compare behavior where "112" < "112.0.0.0"
// (a longer version string with the same prefix is considered greater).
func CompareVersions(v1, v2 string) int {
	if v1 == "" && v2 == "" {
		return 0
	}
	if v1 == "" {
		return -1
	}
	if v2 == "" {
		return 1
	}

	parts1 := strings.Split(v1, ".")
	parts2 := strings.Split(v2, ".")

	maxLen := len(parts1)
	if len(parts2) > maxLen {
		maxLen = len(parts2)
	}

	for i := 0; i < maxLen; i++ {
		var n1, n2 int
		var has1, has2 bool

		if i < len(parts1) {
			n1, _ = strconv.Atoi(parts1[i])
			has1 = true
		}
		if i < len(parts2) {
			n2, _ = strconv.Atoi(parts2[i])
			has2 = true
		}

		if n1 < n2 {
			return -1
		}
		if n1 > n2 {
			return 1
		}

		// If values are equal but one has the part and one doesn't,
		// the one with more parts is greater (PHP behavior)
		if has1 && !has2 {
			return 1
		}
		if !has1 && has2 {
			return -1
		}
	}

	return 0
}
