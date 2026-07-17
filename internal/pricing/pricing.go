// Package pricing holds per-model token rates so cost can be estimated
// from raw usage numbers pulled out of a Claude Code transcript.
//
// Rates are USD per 1,000,000 tokens, current as of July 2026.
// Anthropic updates pricing periodically — check
// https://docs.claude.com/en/docs/about-claude/pricing before trusting
// these numbers for anything beyond rough budgeting, and update the
// table below if they've drifted.
package pricing

import "strings"

type Rate struct {
	InputPerMTok      float64
	OutputPerMTok     float64
	CacheReadPerMTok  float64 // cache reads are billed far below fresh input
	CacheWritePerMTok float64
}

// table maps a substring of the model id (as it appears in transcripts,
// e.g. "claude-sonnet-4-6-20260101") to a rate. Matched via Lookup below.
var table = map[string]Rate{
	"haiku-4-5":  {InputPerMTok: 1, OutputPerMTok: 5, CacheReadPerMTok: 0.1, CacheWritePerMTok: 1.25},
	"sonnet-4-6": {InputPerMTok: 3, OutputPerMTok: 15, CacheReadPerMTok: 0.3, CacheWritePerMTok: 3.75},
	"sonnet-5":   {InputPerMTok: 3, OutputPerMTok: 15, CacheReadPerMTok: 0.3, CacheWritePerMTok: 3.75},
	"opus-4-8":   {InputPerMTok: 5, OutputPerMTok: 25, CacheReadPerMTok: 0.5, CacheWritePerMTok: 6.25},
	"opus-4-7":   {InputPerMTok: 5, OutputPerMTok: 25, CacheReadPerMTok: 0.5, CacheWritePerMTok: 6.25},
	"fable-5":    {InputPerMTok: 10, OutputPerMTok: 50, CacheReadPerMTok: 1, CacheWritePerMTok: 12.5},
	"mythos-5":   {InputPerMTok: 10, OutputPerMTok: 50, CacheReadPerMTok: 1, CacheWritePerMTok: 12.5},
}

// fallback used when the model id doesn't match anything known, so cost
// estimates degrade gracefully instead of silently reading as zero.
var fallback = Rate{InputPerMTok: 3, OutputPerMTok: 15, CacheReadPerMTok: 0.3, CacheWritePerMTok: 3.75}

// Lookup finds the best-matching rate for a model id string.
func Lookup(modelID string) Rate {
	m := strings.ToLower(modelID)
	for key, r := range table {
		if strings.Contains(m, key) {
			return r
		}
	}
	return fallback
}

// EstimateCost converts raw token counts into a USD estimate.
func EstimateCost(modelID string, inputTok, outputTok, cacheReadTok, cacheWriteTok int64) float64 {
	r := Lookup(modelID)
	cost := float64(inputTok)/1_000_000*r.InputPerMTok +
		float64(outputTok)/1_000_000*r.OutputPerMTok +
		float64(cacheReadTok)/1_000_000*r.CacheReadPerMTok +
		float64(cacheWriteTok)/1_000_000*r.CacheWritePerMTok
	return cost
}
