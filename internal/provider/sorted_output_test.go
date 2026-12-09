package provider

import (
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// The list a model list is printed in: the routing groups first, then
// the providers by their names, and each provider's models the newest
// release first, the pickers' own order.
func TestSortedForOutput(t *testing.T) {
	prefsHome(t)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	for _, p := range []Provider{
		{ID: "zeta", Name: "Zeta", Catalog: "zeta", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"old", "new"}},
		{ID: "alpha", Name: "Alpha", Catalog: "alpha", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"one"}},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	// the models' release dates, which the order follows
	dated := map[string]string{"zeta/old": "2024-01-01", "zeta/new": "2026-05-01"}
	entries := Catalog()
	for i, e := range entries {
		if d, ok := dated[e.ID]; ok {
			e.Released = d
			entries[i] = e
		}
	}
	got := []string{}
	for _, e := range SortedForOutput(entries) {
		got = append(got, e.ID)
	}
	// the groups first, then the providers by their names: A before Z, and
	// Zeta's models the newest release first
	want := []string{"auto/sol", "a/sol", "alpha/one", "b/sol", "zeta/new", "zeta/old"}
	if !slices.Equal(got, want) {
		t.Fatalf("sorted: %q, want %q", got, want)
	}
}
