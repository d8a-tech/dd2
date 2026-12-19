package common

// FactoryConfig controls shared behavior across parser factories.
type FactoryConfig struct {
	Shared *SharedMatcher
}

// FactoryOption configures a parser factory at construction time.
type FactoryOption func(*FactoryConfig)

// ApplyFactoryOptions applies options to the default config and returns the result.
func ApplyFactoryOptions(opts []FactoryOption) FactoryConfig {
	var cfg FactoryConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}
