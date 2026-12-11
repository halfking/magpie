package gateway

import (
	"testing"
	"time"
)

// A sign-in the backend calls revoked, with no list of its own from before
// and no models of magpie's own: the list the Codex app reads is not known,
// and the file the app reads it from stays as it was. A list with no models
// in it is one Codex can't start with ("model_catalog_json path ... must
// contain at least one model", codex 0.175), so none is written.
func TestCodexDesktopCatalogEmptyIsNotKnown(t *testing.T) {
	codexSignedIn(t)
	codexDeskReset(t)
	who := codexDeskWho()
	codexDesk.Lock()
	// the backend called the sign-in revoked, and no list of its own is
	// kept: the ask is not started again, so the state stands
	codexDesk.body, codexDesk.revoked, codexDesk.failed = nil, true, false
	codexDesk.who, codexDesk.want, codexDesk.asked = who, who, who
	codexDesk.tried = time.Now()
	codexDesk.Unlock()

	if b, ok := CodexDesktopCatalog(); ok {
		t.Fatalf("an empty list was handed over: %s", b)
	}
}
