package provider

import (
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// A provider's short name goes before a model's name when the provider
// has one ("Vertex AI · Claude Sonnet 5" for "Google Vertex AI"), so the
// prefix doesn't push the model's own name out of the view. A provider
// with none keeps its own name, and a routing group is named "Routing
// group" either way.
func TestProviderShortNameGoesBeforeTheModels(t *testing.T) {
	prefsHome(t)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	for _, p := range []Provider{
		{ID: "a", Name: "Alpha Corp", Short: "Alpha", Catalog: "a", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"sol"}},
		{ID: "b", Name: "Beta Corp", Catalog: "b", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"sol"}},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := SetSuffixMode(SuffixFirst); err != nil {
		t.Fatal(err)
	}
	first := func() []string {
		var out []string
		for _, e := range Catalog() {
			out = append(out, e.ID+"="+e.firstLabel())
		}
		slices.Sort(out)
		return out
	}
	if got := first(); !slices.Equal(got, []string{"a/sol=Alpha · Sol", "auto/sol=Routing group · Sol", "b/sol=Beta Corp · Sol"}) {
		t.Fatalf("first: %q", got)
	}
	// the provider's own name is still the name the lists use with the
	// provider after the model
	if err := SetSuffixMode(SuffixOn); err != nil {
		t.Fatal(err)
	}
	var a Entry
	for _, e := range Catalog() {
		if e.ID == "a/sol" {
			a = e
		}
	}
	if a.Label() != "Sol · Alpha Corp" {
		t.Fatalf("on: %q", a.Label())
	}
	// a preset's short name reaches a provider that has none: one saved
	// before the field was there takes the preset's
	pr := Preset(VertexPreset)
	if pr == nil || pr.Short == "" {
		t.Skip("the preset has no short name")
	}
	if err := Save(Provider{ID: "v", Name: pr.Name, Preset: pr.ID, Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"sol"}}); err != nil {
		t.Fatal(err)
	}
	if err := SetSuffixMode(SuffixFirst); err != nil {
		t.Fatal(err)
	}
	for _, e := range Catalog() {
		if e.ID == "v/sol" {
			if !strings.HasPrefix(e.firstLabel(), pr.Short+" · ") {
				t.Fatalf("the preset's short name: %q", e.firstLabel())
			}
			return
		}
	}
	t.Fatal("the provider's model is not in the catalog")
}
