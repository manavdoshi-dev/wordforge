// Package model holds the shared types that flow through wordforge's pipeline:
// raw observations extracted from a target's public assets, and the ranked
// candidates emitted into the final wordlist.
package model

// Source records where an observation or candidate originated.
type Source string

const (
	SourceHTML      Source = "html"      // links, form fields, attributes in HTML
	SourceJS        Source = "js"        // string literals / URLs in JavaScript
	SourceSitemap   Source = "sitemap"   // <loc> entries in sitemap.xml
	SourceRobots    Source = "robots"    // Allow/Disallow paths in robots.txt
	SourceGenerated Source = "generated" // synthesised by wordforge, not observed
)

// Kind distinguishes a path/endpoint candidate from a parameter-name candidate.
type Kind string

const (
	KindPath  Kind = "path"
	KindParam Kind = "param"
)

// Casing is a naming convention wordforge can detect and reproduce.
type Casing string

const (
	CasingLower   Casing = "lowercase"  // userprofile
	CasingCamel   Casing = "camelCase"  // userProfile
	CasingPascal  Casing = "PascalCase" // UserProfile
	CasingSnake   Casing = "snake_case" // user_profile
	CasingKebab   Casing = "kebab-case" // user-profile
	CasingUnknown Casing = "unknown"
)

// Item is a single raw observation pulled out of a target asset before any
// convention inference or generation has happened.
type Item struct {
	Value  string // a path like "/api/v1/getUser" or a param name like "user_id"
	Kind   Kind
	Source Source
}

// Candidate is a finished wordlist entry: a value plus the provenance and score
// that explain why wordforge thinks it's worth fuzzing.
type Candidate struct {
	Value    string   `json:"value"`
	Kind     Kind     `json:"kind"`
	Score    float64  `json:"score"`
	Observed bool     `json:"observed"` // true if literally seen in the target's assets
	Sources  []Source `json:"sources"`
	Reasons  []string `json:"reasons,omitempty"` // how the candidate was derived
}
