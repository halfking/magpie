package agent

import (
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The providers the user reaches for first are the ones an agent's model
// picker shows at the top, in full, and every other model follows them by
// its name; every row is named with the provider's after it, so the models
// of two providers are told apart in a list sorted by the names (this
// fork's own user, 12-11: kaixuan and local's models first).
func TestPreferredProvidersComeFirstInThePicker(t *testing.T) {
	syncHome(t)
	for _, p := range []provider.Provider{
		{ID: "kaixuan", Name: "kaixuan", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"claude-opus-5-5", "gpt-6-luna"}},
		{ID: "local", Name: "local", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"claude-sonnet-5-5", "glm-5.3"}},
		{ID: "other", Name: "Other", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"zeta", "alpha"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SetSuffixMode(provider.SuffixOn); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetPreferredProviders([]string{"kaixuan", "local"}); err != nil {
		t.Fatal(err)
	}
	var refs, labels []string
	flat := true
	for _, o := range viaMagpie("opencode", "") {
		refs = append(refs, o.Ref)
		labels = append(labels, o.Label)
		flat = flat && o.Flat
	}
	want := []string{
		"kaixuan/claude-opus-5-5", "local/claude-sonnet-5-5", "local/glm-5.3", "kaixuan/gpt-6-luna",
		"other/alpha", "relay/glm-4.6", "other/zeta",
	}
	if !slices.Equal(refs, want) {
		t.Errorf("the picker's models\n got %v\nwant %v", refs, want)
	}
	wantLabels := []string{
		"Claude Opus 5.5 · kaixuan", "Claude Sonnet 5.5 · local", "glm-5.3 · local", "GPT-6 Luna · kaixuan",
		"alpha · Other", "GLM-4.6 · Relay", "zeta · Other",
	}
	if !slices.Equal(labels, wantLabels) {
		t.Errorf("the picker's names\n got %v\nwant %v", labels, wantLabels)
	}
	if !flat {
		t.Error("the picker's rows are not flat: the list would draw a header for every provider")
	}
}

// Without preferred providers the picker keeps what it offered: each
// provider's models the newest release first, and every row's name as
// Provider in model names says it.
func TestPickerWithoutPreferredProviders(t *testing.T) {
	syncHome(t)
	if err := provider.Save(provider.Provider{ID: "other", Name: "Other", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"zeta", "alpha"}}); err != nil {
		t.Fatal(err)
	}
	var refs, labels []string
	flat := true
	for _, o := range viaMagpie("opencode", "") {
		refs = append(refs, o.Ref)
		labels = append(labels, o.Label)
		flat = flat && o.Flat
	}
	if want := []string{"relay/glm-4.6", "other/zeta", "other/alpha"}; !slices.Equal(refs, want) {
		t.Errorf("the picker's models\n got %v\nwant %v", refs, want)
	}
	if want := []string{"Relay · GLM-4.6", "Other · zeta", "Other · alpha"}; !slices.Equal(labels, want) {
		t.Errorf("the picker's names\n got %v\nwant %v", labels, want)
	}
	if flat {
		t.Error("the picker's rows are flat: the list draws a header for every provider")
	}
}
