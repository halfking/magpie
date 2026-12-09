package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/lastgood"
)

// namesHome sets up a scratch HOME with the settings' directory in it.
func namesHome(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	lastgood.Reset()
	t.Cleanup(lastgood.Reset)
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A settings file written before the provider first became the default
// (no namesSettled) stored the provider after the name as nothing, so one
// with no choice at all is read as the provider after the name: the new
// default never moves a user who never chose into it. A choice the file
// has is kept as it is, whichever way it went.
func TestOlderSettingsKeepTheProviderAfterTheName(t *testing.T) {
	for _, c := range []struct {
		file  string
		first bool
		last  bool
		plain bool
		ids   bool
	}{
		{`{"theme":"dark"}`, false, true, false, false},
		{`{}`, false, true, false, false},
		{`{"providerLast":true}`, false, true, false, false},
		{`{"providerFirst":true}`, true, false, false, false},
		{`{"plainNames":true}`, false, false, true, false},
		{`{"idNames":true}`, false, false, false, true},
	} {
		namesHome(t)
		if err := os.WriteFile(Path(), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := LoadChecked()
		if err != nil {
			t.Fatal(err)
		}
		if s.ProviderFirst != c.first || s.ProviderLast != c.last || s.PlainNames != c.plain || s.IDNames != c.ids || !s.NamesSettled {
			t.Fatalf("%s read as first %v last %v plain %v ids %v settled %v",
				c.file, s.ProviderFirst, s.ProviderLast, s.PlainNames, s.IDNames, s.NamesSettled)
		}
		// the file keeps what it said, and says which way it went from
		// now on, so the default that changes with it doesn't move it back
		if err := Save(s); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(Path())
		var w Settings
		if err := json.Unmarshal(b, &w); err != nil {
			t.Fatal(err)
		}
		if w.ProviderFirst != c.first || w.ProviderLast != c.last || !w.NamesSettled {
			t.Fatalf("%s written back as first %v last %v settled %v", c.file, w.ProviderFirst, w.ProviderLast, w.NamesSettled)
		}
	}
}

// A new install has no settings.json: the provider first is its default,
// and it is settled from the start, so the default that changes later
// doesn't move it either.
func TestNewInstallNamesTheProviderFirst(t *testing.T) {
	namesHome(t)
	s, err := LoadChecked()
	if err != nil {
		t.Fatal(err)
	}
	if !s.NamesSettled || s.ProviderFirst || s.ProviderLast {
		t.Fatalf("a new install: settled %v first %v last %v", s.NamesSettled, s.ProviderFirst, s.ProviderLast)
	}
	if d := Defaults(); !d.NamesSettled || d.ProviderFirst || d.ProviderLast {
		t.Fatalf("the defaults: settled %v first %v last %v", d.NamesSettled, d.ProviderFirst, d.ProviderLast)
	}
}

// The shared settings are built by themselves, not through LoadChecked: a
// new install has no settings.json there either, and it is settled the
// same way, so the default that changes later doesn't move it either.
func TestNewInstallSharedNamesTheProviderFirst(t *testing.T) {
	namesHome(t)
	s := Shared()
	if !s.NamesSettled || s.ProviderFirst || s.ProviderLast {
		t.Fatalf("a new install's shared settings: settled %v first %v last %v", s.NamesSettled, s.ProviderFirst, s.ProviderLast)
	}
	c, err := SharedChecked()
	if err != nil {
		t.Fatal(err)
	}
	if !c.NamesSettled || c.ProviderFirst || c.ProviderLast {
		t.Fatalf("a new install's shared settings, checked: settled %v first %v last %v", c.NamesSettled, c.ProviderFirst, c.ProviderLast)
	}
}
