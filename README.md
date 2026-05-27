# wordforge

**A fuzzing wordlist that learns the target's own naming grammar.**

Generic wordlists (SecLists, raft, etc.) are guesses about what *some* sites name things. They're huge and mostly miss. `wordforge` does the opposite: it reads the target's **own** public assets — HTML, JavaScript, `sitemap.xml`, `robots.txt` — infers the conventions that target actually uses (casing, API versioning, file extensions, vocabulary), and emits a small, tailored wordlist of paths and parameters that follow *that target's* grammar.

> Built for recon on targets you're authorized to test (bug bounty, your own attack surface). It only reads public assets.

---

## Why it's different

Existing tools each do one half of this:

- **cewl** crawls a site and dumps the *words on the page* — aimed at password lists, not API paths, and with no notion of endpoint structure.
- **LinkFinder / gau / waymore** *extract* the endpoints literally present in JS/archives. Useful, but they only give you what's already written down.

`wordforge` extracts **and generates**. The wedge is the generation step: once it knows a target writes `/api/v1/getUserProfile` in camelCase, it can predict `/api/v2/getUserProfile`, `/api/v1/getInvoiceProfile`, `getUserProfileId`, and so on — endpoints and params that *aren't linked anywhere* but follow the same rules. Undocumented `v2` of a documented `v1` API is exactly the kind of thing this surfaces.

## What it infers

From the assets it gathers, `wordforge` builds a profile of the target:

- **Casing** — `camelCase`, `snake_case`, `kebab-case`, `PascalCase`, or `lowercase`. (Single lowercase words are treated as ambiguous so they don't drown out the real convention.)
- **API prefix & versions** — whether paths sit under `/api/`, and which `/vN/` versions appear.
- **Extensions** — the file extensions the site actually serves (`.json`, `.aspx`, …).
- **Vocabulary** — a frequency-weighted set of word tokens, produced by splitting every compound identifier (`getUserID` → `get` · `user` · `id`).

## How candidates are generated

```
target assets ──► extract paths + params ──► infer naming profile
                                                     │
        ┌────────────────────────────────────────────┤
        │ observed (echoed, ranked highest)           │
        │ version spanning   /api/v1/x ──► /api/v2/x   │
        │ singular/plural    /users ◄──► /user         │
        │ extension swap     report.json ──► report.xml│
        │ recombination      {get,list}×{user,invoice} │  in the target's casing
        │ param synthesis    user+id ──► userId        │
        └────────────────────────────────────────────┘
                              │
                       score + rank ──► wordlist (paths / params)
```

Every candidate carries provenance and a score; observed entries and high-confidence derivations (version/extension variants) rank above speculative recombinations, so a truncated list (`--max`) keeps the best.

## Install

Requires Go 1.25+.

```sh
git clone https://github.com/manavdoshi-dev/wordforge
cd wordforge
go build -o wordforge ./cmd/wordforge
```

## Usage

Point it at a URL (it fetches the page, its same-origin JS, sitemap and robots):

```sh
wordforge gen https://target.example.com
```

Or run it offline against assets you've already collected:

```sh
wordforge gen ./recon/target/        # a directory of .html/.js/.xml/robots files
wordforge gen app.html bundle.js
```

Example (offline, against the bundled `testdata/`):

```
$ wordforge gen testdata --mode paths --max 12
inferred profile: casing=camelCase api=yes versions=[v1 v2] ext=[js json xml] vocab=37
emitting 12 path(s)
/dashboard
/reports/monthly.json
/settings/account
/api/v1/getUserProfile
/api/v1/listInvoices
/api/v2/getUserProfile
/api/v1/getDashboardStats
/api/v1/getInvoice
/api/v1/listCustomers
/api/v2/listInvoices      ◄─ generated: v1 endpoint spanned into v2
/api/v2/getInvoice        ◄─ generated
/api/v2/listCustomers     ◄─ generated
```

The wordlist goes to stdout (clean for piping into `ffuf`/`feroxbuster`); the inferred-profile summary goes to stderr.

```sh
wordforge gen https://target.example.com -o paths.txt
ffuf -w paths.txt -u https://target.example.com/FUZZ
```

### Flags

| Flag | Purpose |
|---|---|
| `--mode paths\|params\|both` | what to emit (default `paths`) |
| `-o, --out FILE` | write to a file instead of stdout |
| `--json` | emit JSON with per-candidate score and provenance |
| `--max N` | cap entries per kind (keeps the highest-ranked) |
| `--min-score N` | drop candidates below a score threshold |
| `--version-span N` | also probe `/v1`…`/vN` regardless of versions seen (default 3) |
| `--max-resources N` | cap distinct resource words used in recombination (default 30) |
| `--no-recombine` / `--no-plural` / `--no-ext-swap` | disable a generation strategy |
| `--rps`, `--workers`, `--timeout` | fetch politeness controls |
| `--no-js` | don't fetch same-origin JavaScript |

## Roadmap

- Parse JS with a real AST (not regex) to recover endpoints built by string concatenation.
- Learn path *templates* (`/api/v1/{verb}{Resource}`) and fill them, rather than recombining globally.
- Weight recombination by observed verb–resource co-occurrence.
- Emit ffuf config snippets directly.

## Disclaimer

For use against targets you own or are authorized to assess. `wordforge` only requests public assets, but fetching does send requests to the target — respect scope and rate limits.

## License

MIT (see `LICENSE`).
