package provider

import (
	"cmp"
	"strings"
)

// ViaMagpie ends the description an agent's model list gives each of
// magpie's models. It is how magpie tells the rows it wrote from the
// agent's own and the user's (Claude Code's modelPicker, Paseo's
// additionalModels), so it stays when the rest is cut (#8645).
const ViaMagpie = "via magpie"

// ViaNote is the description an agent's list gives e beside label, the
// name that list calls it (#8645, imty42): its provider's name, or a
// routing group's note on it (Entry.Note) or "routing group", unless
// the label says it already ("GLM-5 · Relay" under On, "relay/glm-5"
// under Model IDs as names), then ViaMagpie. A description that said the
// label over again ("codex/gpt-5.5 via magpie") said nothing.
func ViaNote(e Entry, label string, also ...string) string {
	if e.Group != "" {
		// the user's note on the group, where they wrote one
		return ViaNoteOf(label, "", cmp.Or(e.Note, "routing group"), also...)
	}
	if e.Provider == nil {
		return ViaNoteOf(label, "", "", also...)
	}
	// its vendor's name, not one the user gave it (Provider.Shown): Codex
	// writes a description into spawn_agent's, which goes to the vendor;
	// the provider's short name ("Vertex AI") stands for the vendor's
	name := e.Provider.Name
	if short := e.Provider.Short; short != "" {
		name = short
	}
	return ViaNoteOf(label, e.Provider.ID, name, also...)
}

// ViaNoteOf is ViaNote by the provider's id and name; also goes after
// the name, each one that isn't "".
func ViaNoteOf(label, id, name string, also ...string) string {
	var parts []string
	if name != "" && label != name && !saysProvider(label, name) && (id == "" || !strings.HasPrefix(label, id+"/")) {
		parts = append(parts, name)
	}
	for _, a := range also {
		if a != "" {
			parts = append(parts, a)
		}
	}
	return strings.Join(append(parts, ViaMagpie), " · ")
}

// saysProvider is whether the label carries the provider's name already,
// in either order: after it ("GLM-5 · Relay", Provider in model names On)
// or before it ("Relay · GLM-5", the default since 12-07). A label that
// says it is not said again in the description beside it. The provider's
// short name counts too: a label that carries it ("Vertex AI · Claude
// Sonnet 5" for "Google Vertex AI") says the provider as well.
func saysProvider(label, name string) bool {
	if name == "" {
		return false
	}
	if strings.Contains(label, " · "+name) || strings.HasPrefix(label, name+" · ") {
		return true
	}
	short := ShortNameOf(name)
	return short != "" && (strings.Contains(label, " · "+short) || strings.HasPrefix(label, short+" · "))
}

// ShortNameOf is the short name a provider of that name goes by, when it
// has one ("Vertex AI" for "Google Vertex AI"): the presets' own. A name
// that is not a preset's has none.
func ShortNameOf(name string) string {
	for _, pr := range presets {
		if pr.Name == name {
			return pr.Short
		}
	}
	return ""
}
