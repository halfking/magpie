package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// The providers whose models the agents' pickers show first are set on
// their own route (settings.PreferredProviders), and a save of the
// Settings page keeps them: the page sends only its own choices.
func TestPreferredProvidersSetting(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	handler := Handler(nil, nil)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings/preferred-providers", strings.NewReader(`{"providers":["kaixuan","local"]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("saving the preferred providers: %d %s", rec.Code, rec.Body)
	}
	if got := settings.Load().PreferredProviders; !slices.Equal(got, []string{"kaixuan", "local"}) {
		t.Fatalf("the preferred providers = %v, want kaixuan and local", got)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"theme":"dark"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("saving the theme: %d %s", rec.Code, rec.Body)
	}
	if got := settings.Load().PreferredProviders; !slices.Equal(got, []string{"kaixuan", "local"}) {
		t.Errorf("the preferred providers did not survive the Settings page's save: %v", got)
	}
}
