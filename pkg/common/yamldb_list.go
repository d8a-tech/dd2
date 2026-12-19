package common

// YAMLListDB is a small helper for parsers whose DB is a YAML sequence (list) of entries.
// It centralizes: precompiled candidate index, and compilation-at-init.
//
// T is typically a pointer to an entry struct (e.g. *library.Entry) that implements Pattern.
type YAMLListDB[T Pattern] struct {
	Patterns []T
	Index    *PatternIndex[T]
}

// NewYAMLListDB builds an index and optionally compiles patterns once at init.
// The compile callback may set compiled regex fields on the entry.
func NewYAMLListDB[T Pattern](patterns []T, compile func(T, *RegexCompiler) error, opts ...FactoryOption) (*YAMLListDB[T], error) {
	cfg := ApplyFactoryOptions(opts)
	compiler := NewRegexCompiler(cfg.RegexMode)
	db := &YAMLListDB[T]{
		Patterns: patterns,
	}
	if len(patterns) > 0 {
		db.Index = NewRuleIndex(patterns, cfg)
	}
	if compile != nil {
		for _, p := range patterns {
			if err := compile(p, compiler); err != nil {
				return nil, err
			}
		}
	}
	return db, nil
}

// Candidates returns ordered candidates for a UA.
func (db *YAMLListDB[T]) Candidates(ua string) []T {
	return db.CandidatesForScan(ua, nil)
}

func (db *YAMLListDB[T]) CandidatesForScan(ua string, scan *Scan) []T {
	if db == nil {
		return nil
	}
	return CandidatesForScan(db.Patterns, db.Index, ua, CompiledCompatibility, scan)
}
