package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/manavdoshi-dev/wordforge/internal/convention"
	"github.com/manavdoshi-dev/wordforge/internal/extract"
	"github.com/manavdoshi-dev/wordforge/internal/fetch"
	"github.com/manavdoshi-dev/wordforge/internal/generate"
	"github.com/manavdoshi-dev/wordforge/internal/model"
	"github.com/manavdoshi-dev/wordforge/internal/rank"
)

type genFlags struct {
	mode        string
	out         string
	jsonOut     bool
	max         int
	minScore    float64
	noRecombine bool
	noPlural    bool
	noExtSwap   bool
	versionSpan int
	maxResource int
	rps         float64
	workers     int
	timeout     time.Duration
	noJS        bool
}

func newGenCmd() *cobra.Command {
	var f genFlags
	cmd := &cobra.Command{
		Use:   "gen [target ...]",
		Short: "Generate a wordlist from one or more targets (URLs or local files)",
		Long: "Each target is either a URL to fetch (its page, same-origin JS, sitemap and\n" +
			"robots.txt are gathered) or a path to a local .html/.js/.xml/robots file or\n" +
			"directory to read offline.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGen(cmd, args, f)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.mode, "mode", "paths", "what to emit: paths | params | both")
	fl.StringVarP(&f.out, "out", "o", "", "write wordlist to file (default: stdout)")
	fl.BoolVar(&f.jsonOut, "json", false, "emit JSON with scores and provenance")
	fl.IntVar(&f.max, "max", 0, "cap entries per kind (0 = no cap)")
	fl.Float64Var(&f.minScore, "min-score", 1, "drop candidates scoring below this")
	fl.BoolVar(&f.noRecombine, "no-recombine", false, "disable action x resource synthesis")
	fl.BoolVar(&f.noPlural, "no-plural", false, "disable singular/plural variants")
	fl.BoolVar(&f.noExtSwap, "no-ext-swap", false, "disable extension-swap variants")
	fl.IntVar(&f.versionSpan, "version-span", 3, "also probe /v1../vN regardless of versions seen")
	fl.IntVar(&f.maxResource, "max-resources", 30, "max distinct resource words used in recombination")
	fl.Float64Var(&f.rps, "rps", 5, "max requests per second when fetching URLs")
	fl.IntVar(&f.workers, "workers", 6, "concurrent fetch workers")
	fl.DurationVar(&f.timeout, "timeout", 20*time.Second, "per-request timeout when fetching URLs")
	fl.BoolVar(&f.noJS, "no-js", false, "do not fetch same-origin JavaScript")
	return cmd
}

func runGen(cmd *cobra.Command, targets []string, f genFlags) error {
	mode := strings.ToLower(f.mode)
	switch mode {
	case "paths", "params", "both":
	default:
		return fmt.Errorf("invalid --mode %q (want paths|params|both)", f.mode)
	}

	ctx := cmd.Context()
	errOut := cmd.ErrOrStderr()

	fopts := fetch.DefaultOptions()
	fopts.RPS, fopts.Workers, fopts.Timeout = f.rps, f.workers, f.timeout
	fopts.FetchJS = !f.noJS
	client := fetch.New(fopts)

	var items []model.Item
	for _, t := range targets {
		docs, err := gather(ctx, client, t, errOut)
		if err != nil {
			fmt.Fprintf(errOut, "warning: %s: %v\n", t, err)
			continue
		}
		for _, d := range docs {
			items = append(items, extractDoc(d)...)
		}
	}
	if len(items) == 0 {
		return fmt.Errorf("no observations gathered from %d target(s)", len(targets))
	}

	profile := convention.Build(items)

	gopts := generate.DefaultOptions()
	gopts.Recombine = !f.noRecombine
	gopts.NoPlural = f.noPlural
	gopts.NoExtSwap = f.noExtSwap
	gopts.VersionSpan = f.versionSpan
	gopts.MaxResources = f.maxResource

	cands := rank.Finalize(generate.Candidates(items, profile, gopts), f.minScore)
	paths, params := splitByKind(cands, mode, f.max)

	w := cmd.OutOrStdout()
	if f.out != "" {
		fh, err := os.Create(f.out)
		if err != nil {
			return err
		}
		defer fh.Close()
		w = fh
	}

	if f.jsonOut {
		return renderJSON(w, profile, append(paths, params...))
	}
	return renderWordlist(w, errOut, profile, mode, paths, params)
}

// gather fetches a URL target, or reads a local file/dir target offline.
func gather(ctx context.Context, client *fetch.Client, target string, errOut io.Writer) ([]fetch.Doc, error) {
	if isLocal(target) {
		return readLocal(target)
	}
	return client.Gather(ctx, target)
}

func isLocal(target string) bool {
	if strings.Contains(target, "://") {
		return false
	}
	_, err := os.Stat(target)
	return err == nil
}

func readLocal(target string) ([]fetch.Doc, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	var files []string
	if info.IsDir() {
		entries, err := os.ReadDir(target)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				files = append(files, filepath.Join(target, e.Name()))
			}
		}
	} else {
		files = []string{target}
	}

	var docs []fetch.Doc
	for _, fp := range files {
		b, err := os.ReadFile(fp)
		if err != nil {
			continue
		}
		docs = append(docs, fetch.Doc{URL: fp, Body: b, Source: localSource(fp)})
	}
	return docs, nil
}

func localSource(path string) model.Source {
	name := strings.ToLower(filepath.Base(path))
	switch {
	case strings.HasPrefix(name, "robots"):
		return model.SourceRobots
	case strings.HasPrefix(name, "sitemap") || strings.HasSuffix(name, ".xml"):
		return model.SourceSitemap
	case strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".mjs") || strings.HasSuffix(name, ".ts"):
		return model.SourceJS
	default:
		return model.SourceHTML
	}
}

func extractDoc(d fetch.Doc) []model.Item {
	switch d.Source {
	case model.SourceJS:
		return extract.FromJS(d.Body)
	case model.SourceSitemap:
		return extract.FromSitemap(d.Body)
	case model.SourceRobots:
		return extract.FromRobots(d.Body)
	default:
		return extract.FromHTML(d.Body)
	}
}

func splitByKind(cands []model.Candidate, mode string, max int) (paths, params []model.Candidate) {
	for _, c := range cands {
		switch c.Kind {
		case model.KindPath:
			if mode == "paths" || mode == "both" {
				paths = append(paths, c)
			}
		case model.KindParam:
			if mode == "params" || mode == "both" {
				params = append(params, c)
			}
		}
	}
	if max > 0 {
		if len(paths) > max {
			paths = paths[:max]
		}
		if len(params) > max {
			params = params[:max]
		}
	}
	return paths, params
}
