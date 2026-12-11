package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// A magpie whose catalog is empty for a moment (no provider read yet, a
// read that failed, another magpie running beside this one with none of its
// own) must not leave Codex with a model list it can't start with: Codex
// loads no config at all with a list that holds no models ("model_catalog_json
// path ... must contain at least one model", codex 0.175), so the CLI and the
// app both stop there. The key naming the list goes instead, and Codex reads
// its own catalog.
func TestCodexEmptyCatalogLeavesCodexStartable(t *testing.T) {
	home, read := codexHome(t, "", "")
	dir := filepath.Join(home, ".codex")
	list := filepath.Join(dir, "magpie-models.json")
	// the config as magpie wrote it, with the list another magpie left
	// empty
	writeFile(t, filepath.Join(dir, "config.toml"), `model = "fake/m1"
model_provider = "magpie"
model_catalog_json = "`+list+`"

[model_providers.magpie]
name = "magpie"
base_url = "http://127.0.0.1:3425/v1"
wire_api = "responses"
experimental_bearer_token = "magpie"
`)
	writeFile(t, list, "{\n \"models\": []\n}")
	// no provider of magpie's own: its catalog is empty
	if err := provider.Delete("fake"); err != nil {
		t.Fatal(err)
	}
	if err := codex(home).Sync(); err != nil {
		t.Fatal(err)
	}
	if cfg := read(); strings.Contains(cfg, "model_catalog_json") {
		t.Fatalf("the config still names a list Codex can't read:\n%s", cfg)
	}
	// the list stays as it was, empty: magpie has no models to put in it
	if got := readFile(list); !strings.Contains(got, `"models"`) {
		t.Fatalf("the list was written over:\n%s", got)
	}
}

// The list Codex has stands while magpie's catalog is empty: magpie writes
// no list of its own over one that has models in it, so the models Codex
// offers stay, and the key naming it stays too.
func TestCodexEmptyCatalogKeepsTheListCodexHas(t *testing.T) {
	home, read := codexHome(t, "", "")
	dir := filepath.Join(home, ".codex")
	list := filepath.Join(dir, "magpie-models.json")
	writeFile(t, filepath.Join(dir, "config.toml"), `model = "fake/m1"
model_provider = "magpie"
model_catalog_json = "`+list+`"

[model_providers.magpie]
name = "magpie"
base_url = "http://127.0.0.1:3425/v1"
wire_api = "responses"
experimental_bearer_token = "magpie"
`)
	writeFile(t, list, `{"models":[{"slug":"fake/m1","display_name":"Fake"}]}`)
	if err := provider.Delete("fake"); err != nil {
		t.Fatal(err)
	}
	if err := codex(home).Sync(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(list); !strings.Contains(got, "fake/m1") {
		t.Fatalf("the list Codex had was written over:\n%s", got)
	}
	if cfg := read(); !strings.Contains(cfg, "model_catalog_json") {
		t.Fatalf("the key naming the list went:\n%s", cfg)
	}
}

// The profile wiring names the list the same way: a list with no models in
// it is not left named (codex -p magpie loads the same config).
func TestCodexProfileEmptyCatalogLeavesCodexStartable(t *testing.T) {
	home, _ := codexHome(t, "", "")
	dir := filepath.Join(home, ".codex")
	list := filepath.Join(dir, "magpie-models.json")
	cx := codex(home)
	if err := cx.Field("scope").Set("profile"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, list, "{\n \"models\": []\n}")
	writeFile(t, filepath.Join(dir, "magpie.config.toml"), `model = "fake/m1"
model_provider = "magpie"
model_catalog_json = "magpie-models.json"

[model_providers.magpie]
name = "magpie"
base_url = "http://127.0.0.1:3425/v1"
wire_api = "responses"
experimental_bearer_token = "magpie"
`)
	if err := provider.Delete("fake"); err != nil {
		t.Fatal(err)
	}
	if err := codex(home).Sync(); err != nil {
		t.Fatal(err)
	}
	prof, err := os.ReadFile(filepath.Join(dir, "magpie.config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(prof), "model_catalog_json") {
		t.Fatalf("the profile still names a list Codex can't read:\n%s", prof)
	}
}
