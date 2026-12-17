package plugins

import (
	"bytes"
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
	version := root + theme.ID + "?version=" + theme.Version
	path := version + "&installation_id=" + theme.InstallationID
	if r := doRequest(member, http.MethodDelete, path, "", nil); r.Code != http.StatusForbidden {
		t.Errorf("member removal: %d", r.Code)
	}
	for target, want := range map[string]int{
		root + theme.ID:                    http.StatusBadRequest,
		version:                            http.StatusBadRequest,
		version + "&installation_id=stale": http.StatusConflict,
		root + theme.ID + "?version=9.0.0&installation_id=" + theme.InstallationID:                    http.StatusConflict,
		root + plugin.ID + "?version=" + plugin.Version + "&installation_id=" + plugin.InstallationID: http.StatusConflict,
		root + "missing?version=1.0.0&installation_id=missing":                                        http.StatusNotFound,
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

func TestThemeRemovalRejectsSameVersionReinstallation(t *testing.T) {
	svc, _, _ := newTestService(t)
	admin := registerAdminPluginRoutes(t, svc)
	first, err := svc.Install(t.Context(), testThemeArchive(t))
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/plugins/themes/" + first.ID + "?version=" + first.Version + "&installation_id=" + first.InstallationID
	if r := doRequest(admin, http.MethodDelete, path, "", nil); r.Code != http.StatusOK {
		t.Fatalf("first removal: %d", r.Code)
	}
	next, err := svc.Install(t.Context(), testThemeArchive(t))
	if err != nil {
		t.Fatal(err)
	}
	if r := doRequest(admin, http.MethodDelete, path, "", nil); r.Code != http.StatusConflict {
		t.Fatalf("stale removal: %d", r.Code)
	}
	got, err := svc.Get(first.ID)
	if err != nil || got.InstallationID != next.InstallationID || len(svc.ThemeInventory().Themes) != 1 {
		t.Fatalf("replacement changed: %v %v", got, err)
	}
}

func TestThemeMarketplaceCommitRequiresAbsentPackage(t *testing.T) {
	for _, when := range []string{"before preparation", "after preparation"} {
		t.Run(when, func(t *testing.T) {
			svc, _, _ := newTestService(t)
			admin := registerAdminPluginRoutes(t, svc)
			const id = "sample-themes"
			installOther := func() {
				if _, err := svc.Install(t.Context(), bytes.NewReader(themeUpdateArchive(t, id, "2.0.0"))); err != nil {
					t.Fatal(err)
				}
			}
			if when == "before preparation" {
				installOther()
			}
			review, err := svc.PrepareTheme(themeAdmin("admin-1"), themeUpdateArchive(t, id, "1.0.0"), "")
			if err != nil {
				t.Fatal(err)
			}
			if when == "after preparation" {
				installOther()
			}
			r := doRequest(admin, http.MethodPost, "/api/plugins/themes/commit", `{"id":"`+review.ID+`","create_only":true}`, nil)
			if r.Code != http.StatusConflict {
				t.Fatalf("expected conflict, got %d: %s", r.Code, r.Body.String())
			}
			got, err := svc.Get(id)
			if err != nil || got.Version != "2.0.0" {
				t.Fatalf("unexpected replacement: %v %v", got, err)
			}
		})
	}
}
