package plugins

import (
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/kandev/kandev/internal/plugins/store"
)

func TestThemeRoutesAdminAndInventory(t *testing.T) {
	svc, _, _ := newTestService(t)
	member := registerMemberPluginRoutes(t, svc)
	for _, path := range []string{"/api/plugins/themes/prepare", "/api/plugins/themes/commit"} {
		response := doRequest(member, http.MethodPost, path, `{}`, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s: %d", path, response.Code)
		}
	}
	admin := registerAdminPluginRoutes(t, svc)
	response := doRequest(admin, http.MethodGet, "/api/plugins/themes", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("inventory: %d %s", response.Code, response.Body.String())
	}
}

func TestThemeRemovalGuards(t *testing.T) {
	svc, _, _ := newTestService(t)
	plugin := installTestPlugin(t, svc, "ordinary")
	theme, err := svc.Install(t.Context(), testThemeArchive(t))
	if err != nil {
		t.Fatal(err)
	}
	admin := registerAdminPluginRoutes(t, svc)
	member := registerMemberPluginRoutes(t, svc)
	const root = "/api/plugins/themes/"
	path := root + theme.ID + "?version=" + theme.Version
	if r := doRequest(member, http.MethodDelete, path, "", nil); r.Code != http.StatusForbidden {
		t.Errorf("member removal: %d", r.Code)
	}
	for target, want := range map[string]int{
		root + theme.ID:                                 http.StatusBadRequest,
		root + theme.ID + "?version=9.0.0":              http.StatusConflict,
		root + plugin.ID + "?version=" + plugin.Version: http.StatusConflict,
		root + "missing?version=1.0.0":                  http.StatusNotFound,
	} {
		if r := doRequest(admin, http.MethodDelete, target, "", nil); r.Code != want {
			t.Errorf("%s: got %d, want %d", target, r.Code, want)
		}
	}
	for _, rec := range []*store.Record{plugin, theme} {
		if _, err := svc.Get(rec.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(rec.InstallPath); err != nil {
			t.Fatal(err)
		}
	}
	if len(svc.ThemeInventory().Themes) != 1 {
		t.Fatal("rejected removal changed inventory")
	}
	if r := doRequest(admin, http.MethodDelete, path, "", nil); r.Code != http.StatusOK {
		t.Fatalf("uninstall: %d %s", r.Code, r.Body.String())
	}
	if _, err := svc.Get(theme.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("theme still installed: %v", err)
	}
	if _, err := os.Stat(theme.InstallPath); !os.IsNotExist(err) || len(svc.ThemeInventory().Themes) != 0 {
		t.Fatalf("theme not removed: %v", err)
	}
}
