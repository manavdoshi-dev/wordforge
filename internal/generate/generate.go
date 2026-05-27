// Package generate turns observations plus an inferred Profile into wordlist
// candidates. Beyond echoing what was literally seen, it synthesises plausible
// unseen endpoints and parameters that follow the target's own naming grammar:
// version spanning (/api/v1 -> /api/v2), singular/plural variants, extension
// swaps among the extensions the target actually uses, and action x resource
// recombination rendered in the target's dominant casing.
package generate

import (
	"regexp"
	"sort"
	"strings"

	"github.com/manavdoshi-dev/wordforge/internal/convention"
	"github.com/manavdoshi-dev/wordforge/internal/model"
)

// Options controls how aggressively candidates are synthesised.
type Options struct {
	Recombine    bool // action x resource path + param generation
	VersionSpan  int  // also probe v1..vN regardless of which versions were seen
	MaxResources int  // cap on distinct resource words used in recombination
	NoPlural     bool
	NoExtSwap    bool
}

// DefaultOptions is a sensible starting point for `wordforge gen`.
func DefaultOptions() Options {
	return Options{Recombine: true, VersionSpan: 3, MaxResources: 30}
}

var versionSeg = regexp.MustCompile(`^v\d+$`)

var verbs = map[string]bool{
	"get": true, "set": true, "list": true, "create": true, "update": true,
	"delete": true, "fetch": true, "add": true, "remove": true, "edit": true,
	"save": true, "load": true, "find": true, "search": true, "upload": true,
	"download": true, "send": true, "view": true, "show": true, "count": true,
	"export": true, "import": true, "reset": true, "verify": true,
}

var paramSuffixes = []string{
	"id", "ids", "name", "key", "token", "type", "status", "page", "limit",
	"offset", "sort", "order", "filter", "format", "query", "search",
}

var commonParams = []string{
	"id", "page", "limit", "offset", "sort", "order", "filter", "q", "query",
	"search", "type", "status", "format", "token", "key", "callback", "redirect",
}

var stop = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "www": true,
	"http": true, "https": true, "com": true, "org": true, "net": true,
	"html": true, "css": true, "js": true, "json": true, "xml": true,
	"var": true, "let": true, "const": true, "function": true, "return": true,
	"null": true, "true": true, "false": true, "undefined": true, "new": true,
	"this": true, "self": true, "main": true, "index": true, "img": true,
	"images": true, "static": true, "assets": true, "fonts": true,
}

// Candidates synthesises the full candidate set from raw observations.
func Candidates(items []model.Item, p convention.Profile, opts Options) []model.Candidate {
	b := newBuilder()

	var paths []string
	seenPath := map[string]bool{}
	for _, it := range items {
		switch it.Kind {
		case model.KindPath:
			b.add(model.KindPath, it.Value, true, it.Source, "observed")
			if !seenPath[it.Value] {
				seenPath[it.Value] = true
				paths = append(paths, it.Value)
			}
		case model.KindParam:
			b.add(model.KindParam, it.Value, true, it.Source, "observed")
		}
	}

	// 1. Version spanning across observed API paths.
	versions := desiredVersions(p, opts.VersionSpan)
	for _, pth := range paths {
		for _, v := range versions {
			if np, changed := swapVersion(pth, v); changed {
				b.add(model.KindPath, np, false, model.SourceGenerated, "version-variant("+v+")")
			}
		}
	}

	// 2. Singular/plural of the terminal resource segment.
	if !opts.NoPlural {
		for _, pth := range paths {
			if np, ok := flipPlural(pth); ok {
				b.add(model.KindPath, np, false, model.SourceGenerated, "plural-variant")
			}
		}
	}

	// 3. Extension swap among extensions the target actually uses.
	if !opts.NoExtSwap && len(p.Extensions) > 1 {
		for _, pth := range paths {
			for _, ext := range p.Extensions {
				if np, ok := swapExt(pth, ext); ok {
					b.add(model.KindPath, np, false, model.SourceGenerated, "ext-variant(."+ext+")")
				}
			}
		}
	}

	// 4. Action x resource recombination, rendered in the target's casing.
	if opts.Recombine {
		actions, resources := partitionVocab(p.Vocab, opts.MaxResources)
		prefix := apiPrefix(p, versions)

		for _, r := range resources {
			b.add(model.KindPath, prefix+convention.Render([]string{r}, p.Casing), false, model.SourceGenerated, "resource("+r+")")
			for _, a := range actions {
				name := convention.Render([]string{a, r}, p.Casing)
				b.add(model.KindPath, prefix+name, false, model.SourceGenerated, "recombine("+a+"+"+r+")")
			}
		}

		// 5. Parameter synthesis: resource+suffix in the target's casing, plus
		// the universal usual-suspect parameter names.
		for _, r := range resources {
			for _, suf := range paramSuffixes {
				b.add(model.KindParam, convention.Render([]string{r, suf}, p.Casing), false, model.SourceGenerated, "param("+r+"+"+suf+")")
			}
		}
		for _, cp := range commonParams {
			b.add(model.KindParam, cp, false, model.SourceGenerated, "param-common("+cp+")")
		}
	}

	return b.collect()
}

func desiredVersions(p convention.Profile, span int) []string {
	set := map[string]bool{}
	for _, v := range p.Versions {
		set[v] = true
	}
	for i := 1; i <= span; i++ {
		set["v"+itoa(i)] = true
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func swapVersion(path, v string) (string, bool) {
	segs := strings.Split(path, "/")
	changed := false
	for i, s := range segs {
		if versionSeg.MatchString(s) {
			if s != v {
				segs[i] = v
				changed = true
			} else {
				return path, false
			}
		}
	}
	if !changed {
		return path, false
	}
	return strings.Join(segs, "/"), true
}

// flipPlural toggles the terminal segment between singular and plural using
// light English heuristics (s / ies / y).
func flipPlural(path string) (string, bool) {
	i := strings.LastIndex(path, "/")
	if i < 0 || i == len(path)-1 {
		return "", false
	}
	last := path[i+1:]
	// keep extension out of the way
	ext := ""
	if d := strings.LastIndex(last, "."); d > 0 {
		ext = last[d:]
		last = last[:d]
	}
	if last == "" {
		return "", false
	}

	var flipped string
	switch {
	case strings.HasSuffix(last, "ies") && len(last) > 3:
		flipped = last[:len(last)-3] + "y"
	case strings.HasSuffix(last, "s") && !strings.HasSuffix(last, "ss"):
		flipped = last[:len(last)-1]
	case strings.HasSuffix(last, "y") && len(last) > 1 && !isVowel(last[len(last)-2]):
		flipped = last[:len(last)-1] + "ies"
	default:
		flipped = last + "s"
	}
	return path[:i+1] + flipped + ext, true
}

func swapExt(path, ext string) (string, bool) {
	i := strings.LastIndex(path, "/")
	last := path[i+1:]
	d := strings.LastIndex(last, ".")
	if d <= 0 {
		return "", false // no existing extension to swap
	}
	if strings.EqualFold(last[d+1:], ext) {
		return "", false
	}
	return path[:i+1] + last[:d+1] + ext, true
}

// partitionVocab splits the vocabulary into action words (known verbs) and
// resource words (everything else worth recombining), capping resources to the
// most frequent maxResources.
func partitionVocab(vocab map[string]int, maxResources int) (actions, resources []string) {
	type wc struct {
		w string
		n int
	}
	var res []wc
	for w, n := range vocab {
		if verbs[w] {
			actions = append(actions, w)
			continue
		}
		if len(w) < 2 || stop[w] {
			continue
		}
		res = append(res, wc{w, n})
	}
	sort.Strings(actions)
	sort.Slice(res, func(i, j int) bool {
		if res[i].n != res[j].n {
			return res[i].n > res[j].n
		}
		return res[i].w < res[j].w
	})
	if maxResources > 0 && len(res) > maxResources {
		res = res[:maxResources]
	}
	for _, r := range res {
		resources = append(resources, r.w)
	}
	return actions, resources
}

func apiPrefix(p convention.Profile, versions []string) string {
	if !p.HasAPIPrefix {
		return "/"
	}
	if len(p.Versions) > 0 {
		// use the highest observed version as the most likely live prefix
		v := p.Versions[len(p.Versions)-1]
		return "/api/" + v + "/"
	}
	return "/api/"
}

func isVowel(b byte) bool {
	switch b {
	case 'a', 'e', 'i', 'o', 'u', 'A', 'E', 'I', 'O', 'U':
		return true
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
