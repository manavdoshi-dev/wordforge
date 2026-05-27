// Package convention turns raw observations into a Profile of how a target
// names things: its dominant casing style, the file extensions and API version
// prefixes it uses, and a frequency-weighted vocabulary of the word tokens that
// appear in its paths and parameters. It also provides the primitives — split a
// compound identifier into words, detect a token's casing, render words back in
// a chosen casing — that the generator uses to synthesise new candidates that
// follow the target's own grammar.
package convention

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/manavdoshi-dev/wordforge/internal/model"
)

var versionSeg = regexp.MustCompile(`^v\d+$`)

// Profile is everything wordforge has inferred about a target's naming style.
type Profile struct {
	Casing       model.Casing         // dominant casing across observed segments/params
	CasingVotes  map[model.Casing]int // raw vote counts (for --json / debugging)
	Extensions   []string             // file extensions seen, most frequent first
	extCounts    map[string]int
	HasAPIPrefix bool     // an "api" path segment was observed
	Versions     []string // version segments seen, e.g. v1, v2
	Vocab        map[string]int
}

// SplitIdentifier breaks a compound identifier into lowercase word tokens,
// handling camelCase, PascalCase, snake_case, kebab-case, dotted and slashed
// names, and acronym runs (e.g. "APIKey" -> ["api","key"], "getUserID" ->
// ["get","user","id"]). Pure-numeric fragments are dropped.
func SplitIdentifier(s string) []string {
	var words []string
	var cur strings.Builder
	runes := []rune(s)

	flush := func() {
		if cur.Len() == 0 {
			return
		}
		w := strings.ToLower(cur.String())
		cur.Reset()
		if w == "" || isAllDigits(w) {
			return
		}
		words = append(words, w)
	}

	for i, r := range runes {
		switch {
		case r == '_' || r == '-' || r == ' ' || r == '.' || r == '/' || r == ':':
			flush()
		case unicode.IsUpper(r):
			if i > 0 {
				prev := runes[i-1]
				switch {
				case unicode.IsLower(prev) || unicode.IsDigit(prev):
					// camelCase boundary: ...rU... -> split before U
					flush()
				case unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1]):
					// acronym->word boundary: "APIKey" -> split before K
					flush()
				}
			}
			cur.WriteRune(r)
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return words
}

// DetectCasing classifies the casing of a single identifier (no separators
// other than _ or -). Multi-word lowercase runs with no separator read as
// lowercase; ALLCAPS reads as unknown (ambiguous).
func DetectCasing(s string) model.Casing {
	if s == "" {
		return model.CasingUnknown
	}
	if strings.Contains(s, "_") {
		return model.CasingSnake
	}
	if strings.Contains(s, "-") {
		return model.CasingKebab
	}
	hasUpper := strings.IndexFunc(s, unicode.IsUpper) >= 0
	hasLower := strings.IndexFunc(s, unicode.IsLower) >= 0
	switch {
	case hasUpper && hasLower:
		if unicode.IsUpper([]rune(s)[0]) {
			return model.CasingPascal
		}
		return model.CasingCamel
	case hasLower && !hasUpper:
		return model.CasingLower
	default:
		return model.CasingUnknown
	}
}

// Render joins lowercase word tokens into a single identifier in the given
// casing.
func Render(words []string, c model.Casing) string {
	switch len(words) {
	case 0:
		return ""
	}
	switch c {
	case model.CasingSnake:
		return strings.Join(words, "_")
	case model.CasingKebab:
		return strings.Join(words, "-")
	case model.CasingCamel:
		out := words[0]
		for _, w := range words[1:] {
			out += title(w)
		}
		return out
	case model.CasingPascal:
		var b strings.Builder
		for _, w := range words {
			b.WriteString(title(w))
		}
		return b.String()
	default: // lowercase, unknown
		return strings.Join(words, "")
	}
}

// Build infers a Profile from the full set of raw observations.
func Build(items []model.Item) Profile {
	p := Profile{
		CasingVotes: map[model.Casing]int{},
		extCounts:   map[string]int{},
		Vocab:       map[string]int{},
	}
	versionSet := map[string]bool{}

	addToken := func(tok string) {
		if tok == "" {
			return
		}
		// Only definitive styles vote. A single all-lowercase word is
		// indistinguishable from camelCase/PascalCase rendered for one word, so
		// counting it as "lowercase" would wrongly outvote the real convention.
		if c := DetectCasing(tok); c != model.CasingUnknown && c != model.CasingLower {
			p.CasingVotes[c]++
		}
		for _, w := range SplitIdentifier(tok) {
			p.Vocab[w]++
		}
	}

	for _, it := range items {
		switch it.Kind {
		case model.KindParam:
			addToken(it.Value)
		case model.KindPath:
			for _, seg := range strings.Split(it.Value, "/") {
				if seg == "" {
					continue
				}
				if seg == "api" {
					p.HasAPIPrefix = true
				}
				if versionSeg.MatchString(seg) {
					versionSet[seg] = true
					continue // structural, not vocabulary
				}
				if ext := extOf(seg); ext != "" {
					p.extCounts[ext]++
					seg = strings.TrimSuffix(seg, "."+ext)
				}
				addToken(seg)
			}
		}
	}

	p.Casing = dominantCasing(p.CasingVotes)
	p.Extensions = sortByCount(p.extCounts)
	p.Versions = sortedKeys(versionSet)
	return p
}

func dominantCasing(votes map[model.Casing]int) model.Casing {
	best, bestN := model.CasingLower, -1
	// stable preference order on ties: more specific styles win over lowercase
	order := []model.Casing{model.CasingSnake, model.CasingKebab, model.CasingCamel, model.CasingPascal, model.CasingLower}
	for _, c := range order {
		if votes[c] > bestN {
			best, bestN = c, votes[c]
		}
	}
	if bestN <= 0 {
		return model.CasingLower
	}
	return best
}

func extOf(seg string) string {
	i := strings.LastIndex(seg, ".")
	if i <= 0 || i == len(seg)-1 {
		return ""
	}
	ext := strings.ToLower(seg[i+1:])
	if len(ext) > 5 || !isAlnum(ext) {
		return ""
	}
	return ext
}

func sortByCount(m map[string]int) []string {
	type kv struct {
		k string
		n int
	}
	kvs := make([]kv, 0, len(m))
	for k, n := range m {
		kvs = append(kvs, kv{k, n})
	}
	sort.Slice(kvs, func(i, j int) bool {
		if kvs[i].n != kvs[j].n {
			return kvs[i].n > kvs[j].n
		}
		return kvs[i].k < kvs[j].k
	})
	out := make([]string, len(kvs))
	for i, kv := range kvs {
		out[i] = kv.k
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func title(w string) string {
	if w == "" {
		return ""
	}
	r := []rune(w)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

func isAlnum(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}
