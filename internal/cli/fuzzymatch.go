// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"regexp"
	"strings"
)

// noise words that appear in nearly every product name across sources — strip them
// before computing token overlap so they don't inflate similarity scores.
var noiseWords = map[string]bool{
	"pokemon": true, "tcg": true, "scarlet": true, "violet": true,
	"sv": true, "the": true, "a": true, "an": true, "of": true,
	"and": true, "perfect": true, "order": true, "set": true,
	"pack": true, // "pack" alone is too generic; "booster pack" stays useful
}

var rePunct       = regexp.MustCompile(`[&:\-.,/()]+`)
var reLimit       = regexp.MustCompile(`\blimit\s+\d+\s+per\s+customer\b`)
var reWhitespace  = regexp.MustCompile(`\s+`)

func normalizeTokens(name string) []string {
	s := strings.ToLower(name)
	s = reLimit.ReplaceAllString(s, " ")
	s = rePunct.ReplaceAllString(s, " ")
	s = reWhitespace.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)

	raw := strings.Fields(s)
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		if !noiseWords[t] && len(t) > 1 {
			out = append(out, t)
		}
	}
	return out
}

func tokenSet(tokens []string) map[string]bool {
	m := make(map[string]bool, len(tokens))
	for _, t := range tokens {
		m[t] = true
	}
	return m
}

func jaccardSimilarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	sa, sb := tokenSet(a), tokenSet(b)
	var inter, union int
	for t := range sa {
		if sb[t] {
			inter++
		}
	}
	for t := range sa {
		union++
		_ = t
	}
	for t := range sb {
		if !sa[t] {
			union++
		}
		_ = t
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

const matchThreshold = 0.50

// bestMatch returns the candidate with the highest Jaccard similarity to name,
// or ("", 0) if nothing exceeds matchThreshold.
func bestMatch(name string, candidates []string) (string, float64) {
	toks := normalizeTokens(name)
	best, bestScore := "", 0.0
	for _, c := range candidates {
		score := jaccardSimilarity(toks, normalizeTokens(c))
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	if bestScore < matchThreshold {
		return "", 0
	}
	return best, bestScore
}
