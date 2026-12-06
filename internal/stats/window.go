package stats

import "time"

// clipToWindow returns a copy of s whose token and cost totals only include
// usage events inside [from, to] (either bound may be nil). It reports false
// when the session has no usage event in the window.
func clipToWindow(s Session, from, to *time.Time) (Session, bool) {
	var kept []UsageEvent
	for _, u := range s.Usage {
		if from != nil && u.At.Before(*from) {
			continue
		}
		if to != nil && u.At.After(*to) {
			continue
		}
		kept = append(kept, u)
	}
	if len(kept) == 0 {
		return s, false
	}
	if len(kept) == len(s.Usage) {
		return s, true
	}
	s.Usage = kept
	s.InputTokens, s.CacheReadTokens, s.OutputTokens = 0, 0, 0
	s.InputCostUSD, s.CacheReadCostUSD, s.OutputCostUSD, s.EstimatedCostUSD, s.CacheSavedUSD = 0, 0, 0, 0, 0
	for _, u := range kept {
		s.InputTokens += u.InputTokens
		s.CacheReadTokens += u.CacheReadTokens
		s.OutputTokens += u.OutputTokens
		s.InputCostUSD += u.InputCostUSD
		s.CacheReadCostUSD += u.CacheReadCostUSD
		s.OutputCostUSD += u.OutputCostUSD
		s.CacheSavedUSD += u.CacheSavedUSD
	}
	s.EstimatedCostUSD = s.InputCostUSD + s.CacheReadCostUSD + s.OutputCostUSD
	s.TotalTokens = s.InputTokens + s.CacheReadTokens + s.OutputTokens
	return s, true
}
