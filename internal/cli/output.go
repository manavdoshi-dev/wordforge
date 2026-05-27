package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/manavdoshi-dev/wordforge/internal/convention"
	"github.com/manavdoshi-dev/wordforge/internal/model"
)

// renderWordlist writes a plain, ffuf-ready wordlist (one entry per line) to w,
// and a short summary of the inferred profile to errOut so the wordlist on
// stdout stays clean for piping.
func renderWordlist(w, errOut io.Writer, p convention.Profile, mode string, paths, params []model.Candidate) error {
	summarizeProfile(errOut, p, mode, len(paths), len(params))

	switch mode {
	case "paths":
		writeValues(w, paths)
	case "params":
		writeValues(w, params)
	case "both":
		// Two labelled sections so the output is still usable as a single file.
		fmt.Fprintln(w, "# paths")
		writeValues(w, paths)
		fmt.Fprintln(w, "# params")
		writeValues(w, params)
	}
	return nil
}

func writeValues(w io.Writer, cands []model.Candidate) {
	for _, c := range cands {
		fmt.Fprintln(w, c.Value)
	}
}

func summarizeProfile(errOut io.Writer, p convention.Profile, mode string, nPaths, nParams int) {
	fmt.Fprintf(errOut, "inferred profile: casing=%s", p.Casing)
	if p.HasAPIPrefix {
		fmt.Fprint(errOut, " api=yes")
	}
	if len(p.Versions) > 0 {
		fmt.Fprintf(errOut, " versions=%v", p.Versions)
	}
	if len(p.Extensions) > 0 {
		fmt.Fprintf(errOut, " ext=%v", p.Extensions)
	}
	fmt.Fprintf(errOut, " vocab=%d\n", len(p.Vocab))

	switch mode {
	case "paths":
		fmt.Fprintf(errOut, "emitting %d path(s)\n", nPaths)
	case "params":
		fmt.Fprintf(errOut, "emitting %d param(s)\n", nParams)
	default:
		fmt.Fprintf(errOut, "emitting %d path(s), %d param(s)\n", nPaths, nParams)
	}
}

type jsonReport struct {
	Profile    profileJSON       `json:"profile"`
	Candidates []model.Candidate `json:"candidates"`
}

type profileJSON struct {
	Casing       model.Casing `json:"casing"`
	HasAPIPrefix bool         `json:"has_api_prefix"`
	Versions     []string     `json:"versions"`
	Extensions   []string     `json:"extensions"`
	VocabSize    int          `json:"vocab_size"`
}

func renderJSON(w io.Writer, p convention.Profile, cands []model.Candidate) error {
	rep := jsonReport{
		Profile: profileJSON{
			Casing:       p.Casing,
			HasAPIPrefix: p.HasAPIPrefix,
			Versions:     p.Versions,
			Extensions:   p.Extensions,
			VocabSize:    len(p.Vocab),
		},
		Candidates: cands,
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}
