package agent

import (
	"os"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// The four agents whose model lists magpie writes whole name each model
// with its provider before it, "DeepSeek · GLM-4.6", and a provider whose
// name is long goes by its short name, so the prefix doesn't push the
// model's own name out of the view.
func TestTheFourAgentsNameModelsByTheirProviderFirst(t *testing.T) {
	syncHome(t)
	os.WriteFile(catalog.CachePath(), []byte(`{"zai":{"models":{"glm-4.6":{"id":"glm-4.6","name":"GLM-4.6"}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	for _, p := range []provider.Provider{
		{ID: "relay", Name: "Relay", Catalog: "zai", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6"}},
		{ID: "vertex", Name: "Google Vertex AI", Short: "Vertex AI", Catalog: "zai", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-4.6"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, agent := range []string{"claude", "codex", "opencode", "cursor"} {
		labels := listLabels(agent)
		if got := labels["relay/glm-4.6"]; got != "Relay · GLM-4.6" {
			t.Errorf("%s: %q", agent, got)
		}
		if got := labels["vertex/glm-4.6"]; got != "Vertex AI · GLM-4.6" {
			t.Errorf("%s: the long provider's short name: %q", agent, got)
		}
	}
	// the models the agents are handed carry the same name
	for _, m := range magpieModels("claude") {
		switch m.Name {
		case "Relay · GLM-4.6", "Vertex AI · GLM-4.6", "Routing group · GLM-4.6":
		default:
			t.Errorf("claude's model %s: %q", m.ID, m.Name)
		}
	}
	// and the description beside it doesn't say the provider again
	e := entryNamed(t, "relay/glm-4.6")
	if got := provider.ViaNote(e, "Relay · GLM-4.6"); strings.Contains(got, "Relay") {
		t.Errorf("the provider said twice: %q", got)
	}
}

// entryNamed is the catalog's entry of that id.
func entryNamed(t *testing.T, id string) provider.Entry {
	t.Helper()
	for _, e := range provider.Catalog() {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("no %s in the catalog", id)
	return provider.Entry{}
}
