package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/marketplace"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/stretchr/testify/require"
)

func newUIOnlyTestService(t *testing.T) (*Service, *store.FSStore, *fakeRuntime) {
	t.Helper()
	s, fs, rt := newTestService(t)
	s.workbenchEnabled = true
	return s, fs, rt
}

func newUIOnlyTestServiceWithDir(t *testing.T) (*Service, string, *store.FSStore, *fakeRuntime) {
	t.Helper()
	s, dir, fs, rt := newTestServiceWithDir(t)
	s.workbenchEnabled = true
	return s, dir, fs, rt
}

// @covers AC-PLUGINS-UI-ONLY-002.1
func TestUIOnlyReservedID(t *testing.T) {
	s, dir, _, rt := newUIOnlyTestServiceWithDir(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".ui-only", "outline"), 0700))
	_, err := s.Install(t.Context(), testPackage(t, "outline", "1.0.0", false))
	require.Error(t, err)
	require.False(t, rt.Running("outline"))
}

func uiArchive(t *testing.T, v string) []byte {
	var b bytes.Buffer
	require.NoError(t, pkgtartest.WritePackage(&b, map[string][]byte{"manifest.yaml": []byte(fmt.Sprintf(`package_kind: ui-only
api_version: 2
id: outline
version: %s
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`, v)), "ui/index.js": []byte("export default '" + v + "'")}))
	return b.Bytes()
}

func TestUIOnlyInstallRequiresWorkbench(t *testing.T) {
	s, dir, _, _ := newTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	data := uiArchive(t, "1.0.0")
	normal, err := s.Install(ctx, testPackage(t, "normal", "1.0.0", false))
	require.NoError(t, err)
	require.Equal(t, "normal", normal.ID)

	_, err = s.Install(ctx, bytes.NewReader(data))
	require.Error(t, err)
	require.NoDirExists(t, filepath.Join(dir, uiDir))
	require.Len(t, s.registry.List(), 1)

	s.workbenchEnabled = true
	_, err = s.Install(ctx, bytes.NewReader(data))
	require.NoError(t, err)
	require.FileExists(t, filepath.Join(dir, uiDir, "outline", "versions", "1.0.0", "ui", "index.js"))
}

func TestUIOnlyStoredFilesSurviveDisabledStartup(t *testing.T) {
	s, dir, fs, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	entry := filepath.Join(dir, uiDir, "outline", "versions", "1.0.0", "ui", "index.js")
	contents, err := os.ReadFile(entry)
	require.NoError(t, err)

	off := NewService(fs, NewRegistry(), nil, testLogger(t))
	off.uiOnly.floor = "9.0.0"
	t.Cleanup(func() { _ = off.Close() })
	require.NoError(t, off.SetPluginsDir(dir))
	afterOff, err := os.ReadFile(entry)
	require.NoError(t, err)
	require.Equal(t, contents, afterOff)
	admin := operatorUI
	require.Equal(t, 404, uiRequest(uiRouter(off, &admin), "GET", "ui-only/v1/admin", nil).Code)

	on := NewService(fs, NewRegistry(), nil, testLogger(t))
	on.workbenchEnabled = true
	on.uiOnly.floor = "9.0.0"
	t.Cleanup(func() { _ = on.Close() })
	require.NoError(t, on.SetPluginsDir(dir))
	response := uiRequest(uiRouter(on, &admin), "GET", "ui-only/v1/admin", nil)
	require.Equal(t, 200, response.Code)
	require.Contains(t, response.Body.String(), `"ID":"outline"`)
}

var operatorUI = authn.Identity{UserID: "alice", SessionID: "session", Role: authn.RoleAdmin, Instance: true}

// @covers AC-PLUGINS-UI-ONLY-002.2
func TestUIOnlyPromotion(t *testing.T) {
	s, _, rt := newUIOnlyTestService(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	receipt, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	require.Empty(t, receipt.UI.Bundle)
	require.False(t, rt.Running("outline"))
	require.Empty(t, s.List())
	r := readUI(t, s)
	q := beginUI(t, s, r, "trial", r.Pending)
	stale := q
	q = beginUI(t, s, r, "trial", r.Pending)
	_, err = s.mutateUI(ctx, r.ID, "promote", stale)
	require.Error(t, err)
	raw, _ := s.uiOnly.trials.Load(r.ID)
	expired := raw.(uiTrial)
	expired.Deadline = time.Now().Add(-time.Minute)
	s.uiOnly.trials.Store(r.ID, expired)
	_, err = s.mutateUI(ctx, r.ID, "promote", q)
	require.Error(t, err)
	for _, v := range []string{"1.0.0", "2.0.0", "3.0.0"} {
		if v != "1.0.0" {
			_, err = s.Install(ctx, bytes.NewReader(uiArchive(t, v)))
			require.NoError(t, err)
		}
		r = readUI(t, s)
		q = beginUI(t, s, r, "trial", r.Pending)
		_, err = s.mutateUI(ctx, r.ID, "promote", q)
		require.NoError(t, err)
		_, err = s.mutateUI(ctx, r.ID, "promote", q)
		require.Error(t, err)
		got := readUI(t, s)
		require.Equal(t, q.Operation, got.Operation)
		require.Equal(t, q.Revision+1, got.Revision)
		require.Equal(t, v, got.Current.Version)
	}
	require.NoDirExists(t, filepath.Join(s.pluginsDir, uiDir, r.ID, "versions", "1.0.0"))
	r = readUI(t, s)
	q = beginUI(t, s, r, "rollback", r.Previous)
	_, err = s.mutateUI(ctx, r.ID, "promote", q)
	require.NoError(t, err)
	r = readUI(t, s)
	require.Equal(t, "2.0.0", r.Current.Version)
	require.Equal(t, receipt.InstallationID, r.Installation)
	q = beginUI(t, s, r, "rollback", r.Previous)
	_, err = s.mutateUI(ctx, r.ID, "disable", uiCommand(r, r.Current))
	require.NoError(t, err)
	_, err = s.mutateUI(ctx, r.ID, "promote", q)
	require.Error(t, err)
	require.Nil(t, s.uiItem(r.ID, false))
}

func readUI(t *testing.T, s *Service) *uiRecord {
	t.Helper()
	root, err := os.OpenRoot(s.pluginsDir)
	require.NoError(t, err)
	defer func() { _ = root.Close() }()
	r, err := loadUI(root, "outline")
	require.NoError(t, err)
	return r
}

func uiCommand(r *uiRecord, d *uiDescriptor) uiRequestBody {
	return uiRequestBody{Installation: r.Installation, Revision: r.Revision, Digest: d.Digest, Operation: uuid.NewString()}
}

func beginUI(t *testing.T, s *Service, r *uiRecord, action string, d *uiDescriptor) uiRequestBody {
	t.Helper()
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	q := uiCommand(r, d)
	out, err := s.mutateUI(ctx, r.ID, action, q)
	require.NoError(t, err)
	q.Handle = out.(map[string]string)["Handle"]
	data, err := s.mutateUI(ctx, r.ID, "entry", q)
	require.NoError(t, err)
	require.Equal(t, []byte("export default '"+d.Version+"'"), data)
	return q
}

// @covers AC-PLUGINS-UI-ONLY-002.3
func TestUIOnlyRecovery(t *testing.T) {
	dir := t.TempDir()
	reopen := func() *Service {
		s := NewService(store.NewFSStore(dir), NewRegistry(), nil, testLogger(t))
		s.workbenchEnabled = true
		t.Cleanup(func() { _ = s.Close() })
		require.NoError(t, s.SetPluginsDir(dir))
		s.uiOnly.floor = "9.0.0"
		s.SetKandevVersion("9.0.0")
		require.NoError(t, s.registry.Load(s.store))
		return s
	}
	s := reopen()
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	data := uiArchive(t, "1.0.0")
	_, err := s.Install(ctx, bytes.NewReader(data))
	require.NoError(t, err)
	r := readUI(t, s)
	q := beginUI(t, s, r, "trial", r.Pending)
	_, err = s.mutateUI(ctx, r.ID, "promote", q)
	require.NoError(t, err)
	for range 2 {
		s = reopen()
		require.NotNil(t, s.uiItem(r.ID, false))
		require.Empty(t, s.List())
	}
	entry := filepath.Join(dir, uiDir, r.ID, "versions", "1.0.0", "ui", "index.js")
	original, err := os.ReadFile(entry)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(entry, []byte("changed"), 0600))
	require.Nil(t, reopen().uiItem(r.ID, false))
	require.NoError(t, os.Remove(entry))
	require.Nil(t, reopen().uiItem(r.ID, false))
	require.NoError(t, os.WriteFile(entry, original, 0600))
	marker := filepath.Join(dir, uiDir, "DISABLED")
	require.NoError(t, os.WriteFile(marker, nil, 0600))
	s = reopen()
	require.Nil(t, s.uiItem(r.ID, false))
	require.NoError(t, os.Remove(marker))
	require.Nil(t, s.uiItem(r.ID, false))
	s = reopen()
	r = readUI(t, s)
	f := &fakeUserStateCleanup{deleteErr: errors.New("offline"), delete: func(_ context.Context, id string) error { require.Equal(t, "outline", id); return nil }}
	s.setUserStateCleanupStore(f)
	_, err = s.mutateUI(ctx, r.ID, "remove", uiCommand(r, r.Current))
	require.Error(t, err)
	require.Nil(t, reopen().uiItem(r.ID, false))
	_, err = s.Install(ctx, bytes.NewReader(data))
	require.Error(t, err)
	f.deleteErr = nil
	r = readUI(t, s)
	_, err = s.mutateUI(ctx, r.ID, "remove", uiCommand(r, r.Current))
	require.NoError(t, err)
	receipt, err := s.Install(ctx, bytes.NewReader(data))
	require.NoError(t, err)
	require.NotEqual(t, r.Installation, receipt.InstallationID)
}

// @covers AC-PLUGINS-UI-ONLY-002.3
func TestUIOnlyCollisionAfterDowngrade(t *testing.T) {
	s, dir, fs, _ := newUIOnlyTestServiceWithDir(t)
	legacy := installTestPlugin(t, s, "outline")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, uiDir, legacy.ID), 0700))
	again := NewService(fs, NewRegistry(), nil, testLogger(t))
	again.workbenchEnabled = true
	t.Cleanup(func() { _ = again.Close() })
	require.NoError(t, again.registry.Load(fs))
	require.NoError(t, again.SetPluginsDir(dir))
	require.Empty(t, again.List())
	require.Error(t, again.Uninstall(t.Context(), legacy.ID))
	_, err := fs.Get(legacy.ID)
	require.NoError(t, err)
	require.DirExists(t, legacy.InstallPath)
}

// @covers AC-PLUGINS-UI-ONLY-002.1
func TestUIOnlyDropAndPoller(t *testing.T) {
	s, dir, _, rt := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	body := uiArchive(t, "1.0.0")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer server.Close()
	_, err := s.installMarketplaceUpdate(ctx, marketplace.CatalogEntry{IndexEntry: marketplace.IndexEntry{ID: "legacy", PackageURL: server.URL}})
	require.Error(t, err)
	drop := filepath.Join(dir, "outline.tar.gz")
	require.NoError(t, os.WriteFile(drop, body, 0600))
	s.bootScan(ctx)
	require.FileExists(t, drop)
	res, err := s.Sync(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"outline"}, res.Installed)
	require.NoFileExists(t, drop)
	require.Empty(t, s.autoUpdateCandidates(true))
	require.Error(t, s.Enable("outline"))
	require.False(t, rt.Running("outline"))
}

// @covers AC-PLUGINS-UI-ONLY-002.2
func TestUIOnlyInterruptedPromotion(t *testing.T) {
	s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	before := readUI(t, s)
	working := readUI(t, s)
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	require.NoError(t, root.Close())
	require.Error(t, s.promoteUI(root, working, working.Pending, "alice", uuid.NewString()))
	require.Equal(t, before, readUI(t, s))
	require.Nil(t, s.uiItem("outline", false))
}

// @covers AC-PLUGINS-UI-ONLY-002.2
func TestUIOnlyCleanupBoundaries(t *testing.T) {
	s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	r := readUI(t, s)
	sentinel := filepath.Join(t.TempDir(), "keep")
	require.NoError(t, os.WriteFile(sentinel, []byte("external"), 0600))
	link := filepath.Join(dir, uiDir, r.ID, "versions", "0.1.0")
	if err := os.Symlink(filepath.Dir(sentinel), link); err != nil {
		t.Skip(err)
	}
	inflight := filepath.Join(dir, uiDir, ".stage-"+uuid.NewString())
	require.NoError(t, os.Mkdir(inflight, 0700))
	q := beginUI(t, s, r, "trial", r.Pending)
	_, err = s.mutateUI(ctx, r.ID, "promote", q)
	require.NoError(t, err)
	require.FileExists(t, sentinel)
	require.DirExists(t, inflight)
	r = readUI(t, s)
	_, err = s.mutateUI(ctx, r.ID, "remove", uiCommand(r, r.Current))
	require.Error(t, err)
	require.FileExists(t, sentinel)
	require.True(t, readUI(t, s).Removing)
}

// @covers AC-PLUGINS-UI-ONLY-002.1
func TestUIOnlyURLAndLocalOperator(t *testing.T) {
	s, _, rt := newUIOnlyTestService(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	data := uiArchive(t, "1.0.0")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) }))
	defer server.Close()
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "local", Role: authn.RoleAdmin, Synthetic: true})
	_, err := s.InstallFromURL(ctx, server.URL+"/package?secret=hidden")
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", readUI(t, s).Pending.Source)
	require.False(t, rt.Running("outline"))
}

// @covers AC-PLUGINS-UI-ONLY-002.3
func TestUIOnlyFinalRemovalRetry(t *testing.T) {
	s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	r := readUI(t, s)
	_, err = s.mutateUI(ctx, r.ID, "promote", beginUI(t, s, r, "trial", r.Pending))
	require.NoError(t, err)
	r = readUI(t, s)
	old := uiCommand(r, r.Current)
	base := filepath.Join(dir, uiDir, r.ID)
	keep := filepath.Join(base, "keep.txt")
	require.NoError(t, os.WriteFile(keep, []byte("operator note"), 0600))
	_, err = s.mutateUI(ctx, r.ID, "remove", old)
	require.Error(t, err)
	require.FileExists(t, keep)
	require.Nil(t, s.uiItem(r.ID, false))
	blocked := readUI(t, s)
	require.True(t, blocked.Removing)
	require.Equal(t, r.Installation, blocked.Installation)
	require.NoError(t, os.Rename(filepath.Join(base, uiRecordFile), filepath.Join(dir, uiRemovalPath(r.ID))))
	again, _, _ := newUIOnlyTestService(t)
	again.uiOnly.floor = "9.0.0"
	again.SetKandevVersion("9.0.0")
	require.NoError(t, again.SetPluginsDir(dir))
	require.Nil(t, again.uiItem(r.ID, false))
	require.NotNil(t, again.uiItem(r.ID, true))
	_, err = again.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.ErrorIs(t, err, errUIConflict)
	_, err = again.mutateUI(ctx, r.ID, "remove", old)
	require.ErrorIs(t, err, errUIConflict)
	require.NoError(t, os.Remove(keep))
	_, err = again.mutateUI(ctx, r.ID, "remove", uiCommand(readUI(t, again), blocked.Current))
	require.NoError(t, err)
	require.NoDirExists(t, base)
	require.NoFileExists(t, filepath.Join(dir, uiRemovalPath(r.ID)))
	_, err = again.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	require.NotEqual(t, r.Installation, readUI(t, again).Installation)
}

// @covers AC-PLUGINS-UI-ONLY-002.3
func TestUIOnlyInvalidRootPreservesLegacy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, path string)
	}{
		{"file", func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, []byte("not-a-dir"), 0600))
		}},
		{"symlink", func(t *testing.T, path string) {
			if err := os.Symlink(t.TempDir(), path); err != nil {
				t.Skip(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, dir, fs, _ := newUIOnlyTestServiceWithDir(t)
			legacy := installTestPlugin(t, s, "outline")
			tc.setup(t, filepath.Join(dir, uiDir))
			for _, floor := range []string{"", "9.0.0"} {
				again := NewService(fs, NewRegistry(), nil, testLogger(t))
				again.workbenchEnabled = true
				t.Cleanup(func() { _ = again.Close() })
				again.uiOnly.floor = floor
				again.SetKandevVersion(floor)
				require.NoError(t, again.registry.Load(fs))
				require.NoError(t, again.SetPluginsDir(dir))
				require.True(t, again.uiOnly.blocked)
				got, ok := again.registry.Get(legacy.ID)
				require.True(t, ok)
				require.Equal(t, legacy.ID, got.ID)
			}
		})
	}
}

// @covers AC-PLUGINS-UI-ONLY-002.2
func TestUIOnlyDiscardOwnershipAndRetry(t *testing.T) {
	for _, mode := range []string{"corrupt", "marker", "empty-floor", "old-host"} {
		t.Run(mode, func(t *testing.T) {
			s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
			s.uiOnly.floor = "9.0.0"
			s.SetKandevVersion("9.0.0")
			ctx := authn.WithIdentity(t.Context(), operatorUI)
			archive := uiArchive(t, "1.0.0")
			_, err := s.Install(ctx, bytes.NewReader(archive))
			require.NoError(t, err)
			r := readUI(t, s)
			switch mode {
			case "corrupt":
				require.NoError(t, os.WriteFile(filepath.Join(dir, uiDir, r.ID, "versions", "1.0.0", "ui", "index.js"), []byte("corrupt"), 0600))
			case "marker":
				s.uiOnly.blocked = true
			case "empty-floor":
				s.uiOnly.floor = ""
			case "old-host":
				s.SetKandevVersion("8.0.0")
			}
			_, err = s.mutateUI(ctx, r.ID, "discard", uiCommand(r, r.Pending))
			require.NoError(t, err)
			require.Nil(t, readUI(t, s).Pending)
			require.NoDirExists(t, filepath.Join(dir, uiDir, r.ID, "versions", "1.0.0"))
			s.uiOnly.blocked = false
			s.uiOnly.floor = "9.0.0"
			s.SetKandevVersion("9.0.0")
			_, err = s.Install(ctx, bytes.NewReader(archive))
			require.NoError(t, err)
			require.NotNil(t, readUI(t, s).Pending)
		})
	}
	t.Run("missing-owner-with-unowned-data-retains-pending", func(t *testing.T) {
		s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
		s.uiOnly.floor = "9.0.0"
		s.SetKandevVersion("9.0.0")
		ctx := authn.WithIdentity(t.Context(), operatorUI)
		_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
		require.NoError(t, err)
		r := readUI(t, s)
		ownerPath := filepath.Join(dir, uiDir, r.ID, "versions", "1.0.0", ownerFile)
		savedOwner, err := os.ReadFile(ownerPath)
		require.NoError(t, err)
		require.NoError(t, os.Remove(ownerPath))
		note := filepath.Join(filepath.Dir(ownerPath), "note.txt")
		require.NoError(t, os.WriteFile(note, []byte("keep"), 0600))
		_, err = s.mutateUI(ctx, r.ID, "discard", uiCommand(r, r.Pending))
		require.Error(t, err)
		require.NotNil(t, readUI(t, s).Pending)
		require.FileExists(t, note)
		require.NoError(t, os.Remove(note))
		require.NoError(t, os.WriteFile(ownerPath, savedOwner, 0600))
		_, err = s.mutateUI(ctx, r.ID, "discard", uiCommand(readUI(t, s), r.Pending))
		require.NoError(t, err)
		require.Nil(t, readUI(t, s).Pending)
	})
}

func TestUIOnlyCleanupInterruptedAcrossRestart(t *testing.T) {
	for _, mode := range []string{"missing", "empty", "truncated", "partial-payload", "marker-last"} {
		t.Run(mode, func(t *testing.T) {
			s, dir, fs, _ := newUIOnlyTestServiceWithDir(t)
			s.uiOnly.floor = "9.0.0"
			s.SetKandevVersion("9.0.0")
			ctx := authn.WithIdentity(t.Context(), operatorUI)
			_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
			require.NoError(t, err)
			r := readUI(t, s)
			base := filepath.Join(dir, uiDir, r.ID, "versions")
			version := filepath.Join(base, r.Pending.Version)
			ownerPath := filepath.Join(version, ownerFile)
			switch mode {
			case "missing":
				require.NoError(t, os.Remove(ownerPath))
			case "empty":
				require.NoError(t, os.WriteFile(ownerPath, nil, 0600))
			case "truncated":
				require.NoError(t, os.WriteFile(ownerPath, []byte(`{"Installation":`), 0600))
			case "partial-payload":
				require.NoError(t, os.Remove(filepath.Join(version, "ui", "index.js")))
			case "marker-last":
				require.NoError(t, os.Remove(filepath.Join(version, "ui", "index.js")))
				require.NoError(t, os.Remove(filepath.Join(version, "ui")))
				require.NoError(t, os.Remove(filepath.Join(version, "checksums.txt")))
				require.NoError(t, os.Remove(filepath.Join(version, manifestFileName)))
				require.NoError(t, os.Rename(ownerPath, filepath.Join(base, ".cleanup-"+r.Pending.Version)))
			}
			again := NewService(fs, NewRegistry(), nil, testLogger(t))
			again.workbenchEnabled = true
			t.Cleanup(func() { _ = again.Close() })
			again.uiOnly.floor = "9.0.0"
			again.SetKandevVersion("9.0.0")
			require.NoError(t, again.SetPluginsDir(dir))
			_, err = again.mutateUI(ctx, r.ID, "discard", uiCommand(r, r.Pending))
			require.NoError(t, err)
			require.Nil(t, readUI(t, again).Pending)
			require.NoDirExists(t, version)
			require.NoFileExists(t, filepath.Join(base, ".cleanup-"+r.Pending.Version))
		})
	}
}

func TestUIOnlyUninstallRetryPreservesUnownedVersionFile(t *testing.T) {
	s, dir, fs, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	r := readUI(t, s)
	version := filepath.Join(dir, uiDir, r.ID, "versions", r.Pending.Version)
	note := filepath.Join(version, "ui", "note.txt")
	require.NoError(t, os.WriteFile(note, []byte("keep"), 0600))
	_, err = s.mutateUI(ctx, r.ID, "remove", uiCommand(r, r.Pending))
	require.ErrorIs(t, err, errUIConflict)
	require.FileExists(t, filepath.Join(version, ownerFile))
	// Simulate an interruption after unlinking one owned file.
	require.NoError(t, os.Remove(filepath.Join(version, "ui", "index.js")))

	again := NewService(fs, NewRegistry(), nil, testLogger(t))
	again.workbenchEnabled = true
	t.Cleanup(func() { _ = again.Close() })
	again.uiOnly.floor = "9.0.0"
	again.SetKandevVersion("9.0.0")
	require.NoError(t, again.SetPluginsDir(dir))
	record := readUI(t, again)
	require.True(t, record.Removing)
	require.Equal(t, r.Installation, record.Installation)
	_, err = again.mutateUI(ctx, r.ID, "remove", uiCommand(record, record.Pending))
	require.ErrorIs(t, err, errUIConflict)
	data, err := os.ReadFile(note)
	require.NoError(t, err)
	require.Equal(t, "keep", string(data))
	require.NoError(t, os.Remove(note))

	record = readUI(t, again)
	_, err = again.mutateUI(ctx, r.ID, "remove", uiCommand(record, record.Pending))
	require.NoError(t, err)
	require.NoDirExists(t, filepath.Join(dir, uiDir, r.ID))
}

// @covers AC-PLUGINS-UI-ONLY-002.2
func TestUIOnlyExpiredTrialRemoved(t *testing.T) {
	s, _, _ := newUIOnlyTestService(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	r := readUI(t, s)
	q := beginUI(t, s, r, "trial", r.Pending)
	raw, ok := s.uiOnly.trials.Load(r.ID)
	require.True(t, ok)
	expired := raw.(uiTrial)
	expired.Deadline = time.Now().Add(-time.Minute)
	s.uiOnly.trials.Store(r.ID, expired)
	_, err = s.mutateUI(ctx, r.ID, "promote", q)
	require.ErrorIs(t, err, errUIConflict)
	_, loaded := s.uiOnly.trials.Load(r.ID)
	require.False(t, loaded)
}
