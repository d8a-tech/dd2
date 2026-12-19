// Package mediaplayer implements the MediaPlayer client parser.
package mediaplayer

import "github.com/d8a-tech/dd2/v2/pkg/common"

// Entry represents a single media player definition from the YAML regex file.
type Entry struct {
	Regex   string `yaml:"regex"`
	Name    string `yaml:"name"`
	Version string `yaml:"version"`

	compiled common.UniversalRegexSubmatch
}

// GetRegex is used for keyword extraction / indexing.
func (e *Entry) GetRegex() string { return e.Regex }

// Match represents the result of a successful media player detection.
// This matches the PHP return structure (type/name/version).
type Match struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Version string `json:"version"`
}
