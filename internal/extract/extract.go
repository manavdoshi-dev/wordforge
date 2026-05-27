// Package extract pulls raw observations — URL paths and parameter names — out
// of a target's public assets. Each asset type (HTML, JavaScript, sitemap,
// robots.txt) has its own extractor; together they feed the convention
// inference and generation stages downstream.
package extract

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/manavdoshi-dev/wordforge/internal/model"
)

var (
	// A quoted string that looks like a URL path: starts with "/" (but not "//"
	// protocol-relative) or contains an "/api/"-style segment.
	jsPathRe = regexp.MustCompile(`["'` + "`" + `](/[A-Za-z0-9_\-./]{1,120})["'` + "`" + `]`)
	// fetch("...") / axios.get('...') / url: "..." style call arguments.
	jsCallRe = regexp.MustCompile(`(?:fetch|axios(?:\.\w+)?|\.(?:get|post|put|delete|patch)|url|endpoint|path)\s*[:(]\s*["'` + "`" + `]([^"'` + "`" + `]{1,160})["'` + "`" + `]`)
	// Query-string fragments, to harvest parameter names.
	queryRe = regexp.MustCompile(`[?&]([A-Za-z_][A-Za-z0-9_\-]{0,40})=`)
	// Bare path-ish tokens for sitemap/robots cleanup.
	wsRe = regexp.MustCompile(`\s+`)
)

// FromHTML extracts paths (links, asset srcs, form actions) and parameter names
// (form field names) from an HTML document. Inline <script> contents are routed
// through the JS extractor as well.
func FromHTML(body []byte) []model.Item {
	var items []model.Item
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return items
	}

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "a", "link", "area":
				items = appendPath(items, attr(n, "href"), model.SourceHTML)
			case "script", "img", "iframe", "source", "embed", "audio", "video":
				items = appendPath(items, attr(n, "src"), model.SourceHTML)
				if n.Data == "script" && n.FirstChild != nil {
					items = append(items, FromJS([]byte(textContent(n)))...)
				}
			case "form":
				items = appendPath(items, attr(n, "action"), model.SourceHTML)
			case "input", "select", "textarea", "button":
				items = appendParam(items, attr(n, "name"), model.SourceHTML)
				items = appendParam(items, attr(n, "id"), model.SourceHTML)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return items
}

// FromJS extracts path-like string literals, framework call URLs, and query
// parameter names from JavaScript source.
func FromJS(body []byte) []model.Item {
	src := string(body)
	var items []model.Item

	for _, m := range jsPathRe.FindAllStringSubmatch(src, -1) {
		items = appendPath(items, m[1], model.SourceJS)
	}
	for _, m := range jsCallRe.FindAllStringSubmatch(src, -1) {
		items = appendPath(items, m[1], model.SourceJS)
	}
	for _, m := range queryRe.FindAllStringSubmatch(src, -1) {
		items = appendParam(items, m[1], model.SourceJS)
	}
	return items
}

// FromSitemap extracts the path component of every <loc> URL in a sitemap.
func FromSitemap(body []byte) []model.Item {
	var items []model.Item
	src := string(body)
	const open, close = "<loc>", "</loc>"
	for {
		i := strings.Index(src, open)
		if i < 0 {
			break
		}
		j := strings.Index(src[i:], close)
		if j < 0 {
			break
		}
		loc := strings.TrimSpace(src[i+len(open) : i+j])
		loc = wsRe.ReplaceAllString(loc, "")
		items = appendPath(items, loc, model.SourceSitemap)
		src = src[i+j+len(close):]
	}
	return items
}

// FromRobots extracts the paths named in Allow:/Disallow: directives.
func FromRobots(body []byte) []model.Item {
	var items []model.Item
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "disallow:") || strings.HasPrefix(lower, "allow:") {
			p := strings.TrimSpace(line[strings.Index(line, ":")+1:])
			p = strings.TrimSuffix(p, "*")
			items = appendPath(items, p, model.SourceRobots)
		}
	}
	return items
}

// appendPath normalises a raw href/src/loc into a clean path and appends it
// (plus each of its directory segments) as path observations.
func appendPath(items []model.Item, raw string, src model.Source) []model.Item {
	p := cleanPath(raw)
	if p == "" {
		return items
	}
	items = append(items, model.Item{Value: p, Kind: model.KindPath, Source: src})

	// Harvest any query parameters carried on the raw value.
	if q := strings.IndexAny(raw, "?"); q >= 0 {
		for _, m := range queryRe.FindAllStringSubmatch(raw[q:], -1) {
			items = appendParam(items, m[1], src)
		}
	}
	return items
}

func appendParam(items []model.Item, name string, src model.Source) []model.Item {
	name = strings.TrimSpace(name)
	if !validParam(name) {
		return items
	}
	return append(items, model.Item{Value: name, Kind: model.KindParam, Source: src})
}

// cleanPath reduces a raw URL or href to a bare, leading-slash path with no
// host, query, or fragment. Off-site absolute URLs keep only their path. Empty,
// anchor, mailto/tel/js, and data URIs are rejected.
func cleanPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return ""
	}
	lower := strings.ToLower(raw)
	for _, bad := range []string{"mailto:", "tel:", "javascript:", "data:"} {
		if strings.HasPrefix(lower, bad) {
			return ""
		}
	}
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		raw = u.Path
	} else if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" || raw == "/" {
		return ""
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	// Drop trailing slash except on root.
	if len(raw) > 1 {
		raw = strings.TrimRight(raw, "/")
	}
	if raw == "" {
		return ""
	}
	return raw
}

func validParam(s string) bool {
	if len(s) == 0 || len(s) > 40 {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case r == '_' || r == '-':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func textContent(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}
