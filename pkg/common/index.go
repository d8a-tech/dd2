package common

import "sync"

// Pattern is the interface that pattern types must implement.
type Pattern interface {
	GetRegex() string
}

// PatternIndex holds the rules of one parser in YAML order and resolves
// candidates through the compiled matcher (see CompiledCandidates and FileCandidates).
type PatternIndex[T Pattern] struct {
	shared      *SharedMatcher
	offset      int
	once        sync.Once
	filter      *literalFilter
	allPatterns []T // all patterns for fallback
}

// NewRuleIndex builds the index of a parser's rules and registers it with the
// shared matcher, if any.
func NewRuleIndex[T Pattern](patterns []T, cfg FactoryConfig) *PatternIndex[T] {
	idx := &PatternIndex[T]{allPatterns: patterns}
	idx.Register(cfg.Shared)
	return idx
}

// AllPatterns returns all patterns (for fallback scenarios).
func (idx *PatternIndex[T]) AllPatterns() []T {
	return idx.allPatterns
}
