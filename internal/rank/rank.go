// Package rank scores and orders candidates so the most promising entries —
// things actually observed in the target's assets, then high-confidence
// derivations like version and extension variants — sort to the top of the
// emitted wordlist.
package rank

import (
	"sort"
	"strings"

	"github.com/manavdoshi-dev/wordforge/internal/model"
)

var sourceWeight = map[model.Source]float64{
	model.SourceSitemap: 9,
	model.SourceRobots:  8,
	model.SourceHTML:    7,
	model.SourceJS:      7,
}

// Finalize assigns each candidate a score, drops those below minScore, and
// returns the set sorted best-first (score desc, observed-before-generated,
// then lexicographic for determinism).
func Finalize(cands []model.Candidate, minScore float64) []model.Candidate {
	out := make([]model.Candidate, 0, len(cands))
	for _, c := range cands {
		c.Score = score(c)
		if c.Score < minScore {
			continue
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].Observed != out[j].Observed {
			return out[i].Observed
		}
		return out[i].Value < out[j].Value
	})
	return out
}

func score(c model.Candidate) float64 {
	if c.Observed {
		best := 5.0
		for _, s := range c.Sources {
			if w := sourceWeight[s]; w > best {
				best = w
			}
		}
		if len(c.Sources) > 1 { // corroborated across multiple assets
			best++
		}
		return best
	}
	return reasonWeight(c.Reasons)
}

func reasonWeight(reasons []string) float64 {
	best := 0.0
	for _, r := range reasons {
		var w float64
		switch {
		case strings.HasPrefix(r, "version-variant"):
			w = 6
		case strings.HasPrefix(r, "ext-variant"):
			w = 5
		case strings.HasPrefix(r, "plural-variant"):
			w = 5
		case strings.HasPrefix(r, "param-common"):
			w = 4
		case strings.HasPrefix(r, "resource"):
			w = 4
		case strings.HasPrefix(r, "recombine"):
			w = 3
		case strings.HasPrefix(r, "param"):
			w = 3
		}
		if w > best {
			best = w
		}
	}
	return best
}
