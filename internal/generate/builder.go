package generate

import (
	"strings"

	"github.com/manavdoshi-dev/wordforge/internal/model"
)

// builder accumulates candidates, deduplicating by (kind,value) while merging
// provenance: an observed sighting always wins over a generated one, and
// sources/reasons are unioned. Insertion order is preserved so the ranker
// receives a stable input.
type builder struct {
	byKey map[string]*model.Candidate
	order []string
}

func newBuilder() *builder {
	return &builder{byKey: map[string]*model.Candidate{}}
}

func (b *builder) add(kind model.Kind, value string, observed bool, src model.Source, reason string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	key := string(kind) + "\x00" + value
	c, ok := b.byKey[key]
	if !ok {
		c = &model.Candidate{Value: value, Kind: kind}
		b.byKey[key] = c
		b.order = append(b.order, key)
	}
	c.Observed = c.Observed || observed
	c.Sources = addUnique(c.Sources, src)
	if reason != "" {
		c.Reasons = addUniqueStr(c.Reasons, reason)
	}
}

func (b *builder) collect() []model.Candidate {
	out := make([]model.Candidate, 0, len(b.order))
	for _, k := range b.order {
		out = append(out, *b.byKey[k])
	}
	return out
}

func addUnique(xs []model.Source, x model.Source) []model.Source {
	for _, e := range xs {
		if e == x {
			return xs
		}
	}
	return append(xs, x)
}

func addUniqueStr(xs []string, x string) []string {
	for _, e := range xs {
		if e == x {
			return xs
		}
	}
	return append(xs, x)
}
