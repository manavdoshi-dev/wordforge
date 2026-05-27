// Package fetch gathers a target's public assets in a self-contained, polite
// way: the page itself, the same-origin JavaScript it references, and the
// origin's sitemap.xml and robots.txt. It does not crawl the wider site — the
// goal is to harvest enough of the target's own surface to infer its naming
// grammar, not to mirror it.
package fetch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/sync/errgroup"
	"golang.org/x/time/rate"

	"github.com/manavdoshi-dev/wordforge/internal/model"
)

const (
	maxBody    = 4 << 20 // 4 MiB per asset
	userAgent  = "wordforge"
	maxScripts = 60
)

// Doc is a fetched asset tagged with the kind of extractor it should feed.
type Doc struct {
	URL    string
	Body   []byte
	Source model.Source
}

// Options tunes politeness and concurrency.
type Options struct {
	RPS      float64
	Workers  int
	Timeout  time.Duration
	FetchJS  bool
	MaxBytes int64
}

// DefaultOptions is a conservative, polite default.
func DefaultOptions() Options {
	return Options{RPS: 5, Workers: 6, Timeout: 20 * time.Second, FetchJS: true, MaxBytes: maxBody}
}

// Client fetches assets under a shared rate limit.
type Client struct {
	http    *http.Client
	limiter *rate.Limiter
	opts    Options
}

// New builds a fetch client.
func New(opts Options) *Client {
	if opts.RPS <= 0 {
		opts.RPS = 5
	}
	if opts.Workers <= 0 {
		opts.Workers = 6
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 20 * time.Second
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = maxBody
	}
	return &Client{
		http:    &http.Client{Timeout: opts.Timeout},
		limiter: rate.NewLimiter(rate.Limit(opts.RPS), 1),
		opts:    opts,
	}
}

// Gather fetches the target page plus its same-origin JS, sitemap, and robots.
func (c *Client) Gather(ctx context.Context, rawurl string) ([]Doc, error) {
	base, err := normalizeURL(rawurl)
	if err != nil {
		return nil, err
	}

	body, err := c.get(ctx, base.String())
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", base, err)
	}
	docs := []Doc{{URL: base.String(), Body: body, Source: model.SourceHTML}}

	// sitemap + robots at the origin (best-effort).
	origin := base.Scheme + "://" + base.Host
	for _, sd := range []struct {
		path string
		src  model.Source
	}{
		{"/sitemap.xml", model.SourceSitemap},
		{"/robots.txt", model.SourceRobots},
	} {
		if b, err := c.get(ctx, origin+sd.path); err == nil && len(b) > 0 {
			docs = append(docs, Doc{URL: origin + sd.path, Body: b, Source: sd.src})
		}
	}

	if c.opts.FetchJS {
		jsURLs := sameOriginScripts(body, base)
		jsDocs, err := c.fetchAll(ctx, jsURLs, model.SourceJS)
		if err != nil {
			return nil, err
		}
		docs = append(docs, jsDocs...)
	}
	return docs, nil
}

func (c *Client) fetchAll(ctx context.Context, urls []string, src model.Source) ([]Doc, error) {
	var (
		mu   sync.Mutex
		docs []Doc
	)
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(c.opts.Workers)
	for _, u := range urls {
		u := u
		g.Go(func() error {
			b, err := c.get(ctx, u)
			if err != nil {
				return nil // a single missing asset is not fatal
			}
			mu.Lock()
			docs = append(docs, Doc{URL: u, Body: b, Source: src})
			mu.Unlock()
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return docs, err
	}
	return docs, nil
}

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, c.opts.MaxBytes))
}

// sameOriginScripts pulls <script src> URLs that resolve to the same origin.
func sameOriginScripts(body []byte, base *url.URL) []string {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" {
			for _, a := range n.Attr {
				if a.Key != "src" || a.Val == "" {
					continue
				}
				ref, err := base.Parse(a.Val)
				if err != nil || ref.Host != base.Host {
					continue
				}
				s := ref.String()
				if !seen[s] && len(out) < maxScripts {
					seen[s] = true
					out = append(out, s)
				}
			}
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(doc)
	return out
}

func normalizeURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Host == "" {
		return nil, fmt.Errorf("no host in %q", raw)
	}
	return u, nil
}
