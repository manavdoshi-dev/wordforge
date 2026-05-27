package convention

import (
	"reflect"
	"testing"

	"github.com/manavdoshi-dev/wordforge/internal/model"
)

func TestSplitIdentifier(t *testing.T) {
	cases := map[string][]string{
		"getUserProfile": {"get", "user", "profile"},
		"user_id":        {"user", "id"},
		"user-profile":   {"user", "profile"},
		"APIKey":         {"api", "key"},
		"getUserID":      {"get", "user", "id"},
		"v2/getOrders":   {"v2", "get", "orders"}, // only pure-digit fragments are dropped
		"oauth2Token":    {"oauth2", "token"},
		"123":            nil, // pure-digit fragment dropped
		"":               nil,
	}
	for in, want := range cases {
		got := SplitIdentifier(in)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("SplitIdentifier(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestDetectCasing(t *testing.T) {
	cases := map[string]model.Casing{
		"userprofile":  model.CasingLower,
		"userProfile":  model.CasingCamel,
		"UserProfile":  model.CasingPascal,
		"user_profile": model.CasingSnake,
		"user-profile": model.CasingKebab,
		"API":          model.CasingUnknown,
		"":             model.CasingUnknown,
	}
	for in, want := range cases {
		if got := DetectCasing(in); got != want {
			t.Errorf("DetectCasing(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRenderRoundTrip(t *testing.T) {
	words := []string{"get", "user", "profile"}
	cases := map[model.Casing]string{
		model.CasingCamel:  "getUserProfile",
		model.CasingPascal: "GetUserProfile",
		model.CasingSnake:  "get_user_profile",
		model.CasingKebab:  "get-user-profile",
		model.CasingLower:  "getuserprofile",
	}
	for c, want := range cases {
		if got := Render(words, c); got != want {
			t.Errorf("Render(%v, %v) = %q, want %q", words, c, got, want)
		}
	}
}

func TestBuildProfile(t *testing.T) {
	items := []model.Item{
		{Value: "/api/v1/getUser", Kind: model.KindPath, Source: model.SourceJS},
		{Value: "/api/v1/getOrders", Kind: model.KindPath, Source: model.SourceJS},
		{Value: "/api/v2/listItems.json", Kind: model.KindPath, Source: model.SourceSitemap},
		{Value: "userId", Kind: model.KindParam, Source: model.SourceHTML},
	}
	p := Build(items)

	if p.Casing != model.CasingCamel {
		t.Errorf("dominant casing = %v, want camelCase", p.Casing)
	}
	if !p.HasAPIPrefix {
		t.Error("expected HasAPIPrefix = true")
	}
	if !reflect.DeepEqual(p.Versions, []string{"v1", "v2"}) {
		t.Errorf("versions = %v, want [v1 v2]", p.Versions)
	}
	if len(p.Extensions) == 0 || p.Extensions[0] != "json" {
		t.Errorf("extensions = %v, want json first", p.Extensions)
	}
	if p.Vocab["user"] < 2 { // getUser + userId
		t.Errorf("vocab[user] = %d, want >= 2", p.Vocab["user"])
	}
}
