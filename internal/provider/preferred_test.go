package provider

import (
	"slices"
	"testing"
)

// The providers the user reaches for first are the ones a picker shows at
// the top, in full, and every other model follows them by its name, the
// digits in a name read as numbers ("GPT-9" before "GPT-10"); the routing
// groups keep their place in front (this fork's own user, 12-11: kaixuan
// and local's models first).
func TestPreferredFirst(t *testing.T) {
	releasedHome(t)
	kaixuan := &Provider{ID: "kaixuan", Name: "kaixuan"}
	local := &Provider{ID: "local", Name: "local"}
	other := &Provider{ID: "other", Name: "Other"}
	es := []Entry{
		{ID: "group/b", Name: "b", Group: "b", Provider: other},
		{ID: "other/zeta", Model: "zeta", Name: "Zeta", Provider: other},
		{ID: "kaixuan/gpt-10", Model: "gpt-10", Name: "GPT-10", Provider: kaixuan},
		{ID: "kaixuan/gpt-9", Model: "gpt-9", Name: "GPT-9", Provider: kaixuan},
		{ID: "local/alpha", Model: "alpha", Name: "Alpha", Provider: local},
		{ID: "other/beta", Model: "beta", Name: "Beta", Provider: other},
	}
	if err := SetPreferredProviders([]string{"kaixuan", "local"}); err != nil {
		t.Fatal(err)
	}
	got := entryIDs(PreferredFirst(es))
	want := []string{
		"group/b",
		"local/alpha", "kaixuan/gpt-9", "kaixuan/gpt-10",
		"other/beta", "other/zeta",
	}
	if !slices.Equal(got, want) {
		t.Errorf("PreferredFirst\n got %v\nwant %v", got, want)
	}
	// two models of one name keep the order the user listed their providers in
	twin := Entry{ID: "local/gpt-9", Model: "gpt-9", Name: "GPT-9", Provider: local}
	got = entryIDs(PreferredFirst(append(append([]Entry{}, es...), twin)))
	want = []string{
		"group/b",
		"local/alpha", "kaixuan/gpt-9", "local/gpt-9", "kaixuan/gpt-10",
		"other/beta", "other/zeta",
	}
	if !slices.Equal(got, want) {
		t.Errorf("PreferredFirst with a twin\n got %v\nwant %v", got, want)
	}
	if err := SetPreferredProviders([]string{"local", "kaixuan"}); err != nil {
		t.Fatal(err)
	}
	got = entryIDs(PreferredFirst(append(append([]Entry{}, es...), twin)))
	want = []string{
		"group/b",
		"local/alpha", "local/gpt-9", "kaixuan/gpt-9", "kaixuan/gpt-10",
		"other/beta", "other/zeta",
	}
	if !slices.Equal(got, want) {
		t.Errorf("PreferredFirst, the other order of the providers\n got %v\nwant %v", got, want)
	}
}

// The preferred providers are kept by their ids, as the user listed them,
// one listed twice kept once.
func TestSetPreferredProviders(t *testing.T) {
	releasedHome(t)
	if err := SetPreferredProviders([]string{" kaixuan ", "local", "kaixuan", ""}); err != nil {
		t.Fatal(err)
	}
	if got := PreferredProviders(); !slices.Equal(got, []string{"kaixuan", "local"}) {
		t.Errorf("PreferredProviders = %v, want kaixuan and local", got)
	}
	if err := SetPreferredProviders(nil); err != nil {
		t.Fatal(err)
	}
	if got := PreferredProviders(); len(got) != 0 {
		t.Errorf("PreferredProviders = %v, want none", got)
	}
}

// The pickers offer the models the newest release first, as they did, until
// the user has preferred providers: their models then come first, by their
// names. An order the user dragged is theirs and kept as it is.
func TestPickerOrder(t *testing.T) {
	releasedHome(t)
	relay := &Provider{ID: "relay", Name: "Relay"}
	es := []Entry{
		{ID: "relay/claude-opus-4-1", Model: "claude-opus-4-1", Provider: relay},
		{ID: "relay/claude-opus-5-5", Model: "claude-opus-5-5", Provider: relay},
	}
	if got := entryIDs(PickerOrder("claude", es)); !slices.Equal(got, []string{"relay/claude-opus-5-5", "relay/claude-opus-4-1"}) {
		t.Errorf("no preferred providers: %v, want the newest first", got)
	}
	if err := SetPreferredProviders([]string{"relay"}); err != nil {
		t.Fatal(err)
	}
	if got := entryIDs(PickerOrder("claude", es)); !slices.Equal(got, []string{"relay/claude-opus-4-1", "relay/claude-opus-5-5"}) {
		t.Errorf("a preferred provider: %v, want its models by their names", got)
	}
	if err := SetModelOrder("claude", []string{"relay/claude-opus-5-5", "relay/claude-opus-4-1"}); err != nil {
		t.Fatal(err)
	}
	// the list is in the user's own order, and is not sorted by the names
	newest := []Entry{es[1], es[0]}
	if got := entryIDs(PickerOrder("claude", newest)); !slices.Equal(got, []string{"relay/claude-opus-5-5", "relay/claude-opus-4-1"}) {
		t.Errorf("the user's own order: %v, want it kept", got)
	}
}
