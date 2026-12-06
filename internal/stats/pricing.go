package stats

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

// ModelPrice holds USD prices per 1,000,000 tokens for a model.
type ModelPrice struct {
	InputPer1M     float64 `json:"input_per_1m"`
	CacheReadPer1M float64 `json:"cache_read_per_1m"`
	OutputPer1M    float64 `json:"output_per_1m"`
}

// PricingTable resolves token rates for exact model IDs or prefixes.
type PricingTable struct {
	Rates map[string]ModelPrice `json:"rates"`
	// Promos holds temporary promotional rates keyed like Rates. A promo
	// applies to events strictly before its Until instant.
	Promos map[string]Promo `json:"promos,omitempty"`
}

// Promo is a temporary discounted rate valid for events before Until.
type Promo struct {
	Until time.Time  `json:"until"`
	Rate  ModelPrice `json:"rate"`
}

// promoEnd is the end of the Argon/Carbon introductory pricing: events before
// 2026-12-01 00:00 (UTC-3, America/Sao_Paulo) use the promotional rate.
var promoEnd = time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600))

var argonCarbonPromo = Promo{Until: promoEnd, Rate: ModelPrice{InputPer1M: 2.00, CacheReadPer1M: 0.10, OutputPer1M: 10.00}}

// CostBreakdown breaks down USD cost across token categories.
type CostBreakdown struct {
	InputUSD      float64
	CacheReadUSD  float64
	OutputUSD     float64
	TotalUSD      float64
	CacheSavedUSD float64
}

// DefaultPricingTable returns built-in USD rates per 1M tokens for Gemini and Claude models.
func DefaultPricingTable() PricingTable {
	return PricingTable{
		Rates: map[string]ModelPrice{
			"gemini-4-hydrogen":     {InputPer1M: 1.50, CacheReadPer1M: 0.075, OutputPer1M: 7.50},
			"gemini-4-neon":         {InputPer1M: 3.00, CacheReadPer1M: 0.15, OutputPer1M: 15.00},
			"gemini-4-argon":        {InputPer1M: 4.00, CacheReadPer1M: 0.20, OutputPer1M: 20.00},
			"gemini-4-carbon":       {InputPer1M: 4.00, CacheReadPer1M: 0.20, OutputPer1M: 20.00},
			"orchestrator-argon":    {InputPer1M: 4.00, CacheReadPer1M: 0.20, OutputPer1M: 20.00},
			"gemini-3.8-flash":      {InputPer1M: 0.75, CacheReadPer1M: 0.075, OutputPer1M: 3.75},
			"gemini-3.7-flash":      {InputPer1M: 0.75, CacheReadPer1M: 0.075, OutputPer1M: 3.75},
			"gemini-3.6-flash":      {InputPer1M: 0.75, CacheReadPer1M: 0.075, OutputPer1M: 3.75},
			"gemini-flash-worker":   {InputPer1M: 0.75, CacheReadPer1M: 0.075, OutputPer1M: 3.75},
			"gemini-3.5-flash-lite": {InputPer1M: 0.25, CacheReadPer1M: 0.025, OutputPer1M: 1.50},
			"gemini-3.1-flash-lite": {InputPer1M: 0.25, CacheReadPer1M: 0.025, OutputPer1M: 1.50},
			"gemini-3.5-flash":      {InputPer1M: 0.75, CacheReadPer1M: 0.075, OutputPer1M: 3.75},
			"gemini-3-flash":        {InputPer1M: 0.75, CacheReadPer1M: 0.075, OutputPer1M: 3.75},
			"gemini-3.1-pro":        {InputPer1M: 2.00, CacheReadPer1M: 0.20, OutputPer1M: 12.00},
			"gemini-3":              {InputPer1M: 2.00, CacheReadPer1M: 0.20, OutputPer1M: 12.00},
			"gemini-pro":            {InputPer1M: 2.00, CacheReadPer1M: 0.20, OutputPer1M: 12.00},
			"claude-opus-5.5":       {InputPer1M: 4.00, CacheReadPer1M: 0.20, OutputPer1M: 20.00},
			"claude-opus-5":         {InputPer1M: 5.00, CacheReadPer1M: 0.50, OutputPer1M: 25.00},
			"claude-opus-4":         {InputPer1M: 5.00, CacheReadPer1M: 0.50, OutputPer1M: 25.00},
			"claude-sonnet-5.5":     {InputPer1M: 2.00, CacheReadPer1M: 0.10, OutputPer1M: 10.00},
			"claude-sonnet-5":       {InputPer1M: 2.00, CacheReadPer1M: 0.20, OutputPer1M: 10.00},
			"claude-sonnet-4":       {InputPer1M: 3.00, CacheReadPer1M: 0.30, OutputPer1M: 15.00},
			"claude-fable-5":        {InputPer1M: 8.00, CacheReadPer1M: 0.20, OutputPer1M: 40.00},
		},
		Promos: map[string]Promo{
			"gemini-4-argon":     argonCarbonPromo,
			"gemini-4-carbon":    argonCarbonPromo,
			"orchestrator-argon": argonCarbonPromo,
		},
	}
}

// LoadPricingTable starts from DefaultPricingTable and merges optional JSON overrides from path.
func LoadPricingTable(path string) (PricingTable, error) {
	tbl := DefaultPricingTable()
	path = strings.TrimSpace(path)
	if path == "" {
		return tbl, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return tbl, err
	}
	var custom map[string]ModelPrice
	if err := json.Unmarshal(raw, &custom); err != nil {
		return tbl, err
	}
	for k, v := range custom {
		key := strings.ToLower(strings.TrimSpace(k))
		if key != "" {
			tbl.Rates[key] = v
		}
	}
	return tbl, nil
}

// Lookup finds the most specific rate entry matching model by exact ID or prefix.
func (p PricingTable) Lookup(model string) (ModelPrice, bool) {
	_, rate, ok := p.lookupKey(model)
	return rate, ok
}

// lookupKey is Lookup but also returns the matched table key.
func (p PricingTable) lookupKey(model string) (string, ModelPrice, bool) {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" || m == "unknown" {
		return "", ModelPrice{}, false
	}
	if rate, ok := p.Rates[m]; ok {
		return m, rate, true
	}
	bestLen := -1
	var bestRate ModelPrice
	bestKey := ""
	for prefix, rate := range p.Rates {
		if strings.HasPrefix(m, prefix) && len(prefix) > bestLen {
			// Guard boundary so "gemini-3" does not match "gemini-3.8-flash" before a specific prefix,
			// or require end-of-string / '-' / '.' after prefix.
			rest := m[len(prefix):]
			if rest == "" || rest[0] == '-' || rest[0] == '.' {
				bestLen = len(prefix)
				bestRate = rate
				bestKey = prefix
			}
		}
	}
	if bestLen >= 0 {
		return bestKey, bestRate, true
	}
	return "", ModelPrice{}, false
}

// Calculate computes USD cost and cache savings for the given token counts.
func (p PricingTable) Calculate(model string, inputTok, cacheTok, outputTok int64) (CostBreakdown, bool) {
	return p.CalculateAt(model, time.Time{}, inputTok, cacheTok, outputTok)
}

// CalculateAt is Calculate honoring promotional rates in effect at the given
// event time. A zero time uses the standard rate.
func (p PricingTable) CalculateAt(model string, at time.Time, inputTok, cacheTok, outputTok int64) (CostBreakdown, bool) {
	key, rate, ok := p.lookupKey(model)
	if !ok {
		return CostBreakdown{}, false
	}
	if promo, has := p.Promos[key]; has && !at.IsZero() && at.Before(promo.Until) {
		rate = promo.Rate
	}
	const perM = 1_000_000.0
	inCost := (float64(inputTok) / perM) * rate.InputPer1M
	cacheCost := (float64(cacheTok) / perM) * rate.CacheReadPer1M
	outCost := (float64(outputTok) / perM) * rate.OutputPer1M
	uncachedCacheCost := (float64(cacheTok) / perM) * rate.InputPer1M
	saved := uncachedCacheCost - cacheCost
	if saved < 0 {
		saved = 0
	}
	return CostBreakdown{
		InputUSD:      inCost,
		CacheReadUSD:  cacheCost,
		OutputUSD:     outCost,
		TotalUSD:      inCost + cacheCost + outCost,
		CacheSavedUSD: saved,
	}, true
}
