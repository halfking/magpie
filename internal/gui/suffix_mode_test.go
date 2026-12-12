package gui

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The page reads how the agents' lists name models from the settings the
// server sends (suffixMode), and the mode under the page's two over it
// (suffixModeBase: Model IDs as names, Provider before model names). The
// rule is the server's (provider.SuffixMode), and the page doesn't work it
// out a second way: it did, and its copy said a file that never chose
// something the server didn't.
//
// The fields are read from the payload the page gets, not from the Go
// fields: the contract is the JSON.
func TestSettingsStateSaysTheSuffixMode(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))

	says := func() (string, string) {
		b, err := json.Marshal(settingsState())
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		mode, _ := got["suffixMode"].(string)
		base, _ := got["suffixModeBase"].(string)
		return mode, base
	}

	// a new install: the provider before the name
	mode, base := says()
	if mode != provider.SuffixFirst {
		t.Fatalf("a new install's mode is %q, not %q", mode, provider.SuffixFirst)
	}
	if base != provider.SuffixFirst {
		t.Fatalf("a new install's mode under the page's two is %q, not %q", base, provider.SuffixFirst)
	}

	// each way the user can choose it, said as the server says it
	for _, want := range []string{provider.SuffixOn, provider.SuffixOwn, provider.SuffixOff, provider.SuffixID, provider.SuffixFirst} {
		if err := provider.SetSuffixMode(want); err != nil {
			t.Fatal(err)
		}
		if mode, _ := says(); mode != want {
			t.Fatalf("the mode after %q is %q", want, mode)
		}
	}

	// the mode under the page's two over it is the choice under them,
	// which the server keeps (provider.SetSuffixMode keeps plain and own)
	if err := provider.SetSuffixMode(provider.SuffixOwn); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetSuffixMode(provider.SuffixFirst); err != nil {
		t.Fatal(err)
	}
	mode, base = says()
	if mode != provider.SuffixFirst {
		t.Fatalf("the mode over the choice is %q, not %q", mode, provider.SuffixFirst)
	}
	if base != provider.SuffixOwn {
		t.Fatalf("the mode under it is %q, not %q", base, provider.SuffixOwn)
	}
}

// The state carries the mode too, and not only the settings read: the page
// reads the mode out of the settings the state carries (app.js:
// suffixMode(s = state.settings)), and a state read replaces the page's
// copy of the settings, so a mode only the settings read carries is lost as
// soon as the state comes in — the page fell back to the provider before
// the name, whatever the user chose.
//
// The fields are read from the payload the page gets, not from the Go
// fields: the contract is the JSON.
func TestStateCarriesTheSuffixMode(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))

	says := func() (string, string) {
		b, err := json.Marshal(state())
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		settings, _ := got["settings"].(map[string]any)
		mode, _ := settings["suffixMode"].(string)
		base, _ := settings["suffixModeBase"].(string)
		return mode, base
	}

	// a new install: the provider before the name
	mode, base := says()
	if mode != provider.SuffixFirst {
		t.Fatalf("a new install's mode in the state is %q, not %q", mode, provider.SuffixFirst)
	}
	if base != provider.SuffixFirst {
		t.Fatalf("a new install's mode under the page's two in the state is %q, not %q", base, provider.SuffixFirst)
	}

	// each way the user can choose it, said as the server says it
	for _, want := range []string{provider.SuffixOn, provider.SuffixOwn, provider.SuffixOff, provider.SuffixID, provider.SuffixFirst} {
		if err := provider.SetSuffixMode(want); err != nil {
			t.Fatal(err)
		}
		if mode, _ := says(); mode != want {
			t.Fatalf("the mode in the state after %q is %q", want, mode)
		}
	}
}
