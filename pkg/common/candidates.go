package common

// CandidatesForScan returns the ordered candidates to test for a given UA,
// using the compiled matcher (shared through scan when it belongs to idx).
func CandidatesForScan[T Pattern](all []T, idx *PatternIndex[T], ua string, scan *Scan) []T {
	if len(all) == 0 {
		return nil
	}
	if idx == nil {
		return all
	}
	return idx.CompiledCandidates(ua, true, scan)
}
