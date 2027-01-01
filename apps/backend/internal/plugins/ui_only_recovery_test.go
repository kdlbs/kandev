package plugins

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/stretchr/testify/require"
)

func TestUIOnlyPromotionPrunesPreviousWithMissingOwner(t *testing.T) {
	s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	for _, version := range []string{"1.0.0", "2.0.0", "3.0.0"} {
		_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, version)))
		require.NoError(t, err)
		r := readUI(t, s)
		if version == "3.0.0" {
			checkUIFailedPromotionKeepsRollback(t, s, r)
		}
		q := beginUI(t, s, r, "trial", r.Pending)
		_, err = s.mutateUI(ctx, r.ID, "promote", q)
		require.NoError(t, err)
		if version == "1.0.0" {
			require.NoError(t, os.Remove(filepath.Join(dir, uiDir, r.ID, "versions", version, ownerFile)))
		}
	}
	r := readUI(t, s)
	require.Equal(t, "2.0.0", r.Previous.Version)
	require.DirExists(t, filepath.Join(dir, uiDir, r.ID, "versions", r.Previous.Version))
	_, err := s.mutateUI(ctx, r.ID, "remove", uiCommand(r, r.Current))
	require.NoError(t, err)
	require.NoDirExists(t, filepath.Join(dir, uiDir, r.ID))
	receipt, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	require.NotEqual(t, r.Installation, receipt.InstallationID)
}

func checkUIFailedPromotionKeepsRollback(t *testing.T, s *Service, before *uiRecord) {
	t.Helper()
	root, err := os.OpenRoot(s.pluginsDir)
	require.NoError(t, err)
	defer func() { _ = root.Close() }()
	working := readUI(t, s)
	base := filepath.Join(uiDir, working.ID)
	record := filepath.Join(base, uiRecordFile)
	// Force the temporary record rename to fail after ownership repair.
	require.NoError(t, root.Rename(record, record+".bak"))
	require.NoError(t, root.Mkdir(record, 0700))
	require.Error(t, s.promoteUI(root, working, working.Pending, operatorUI.UserID, uuid.NewString()))
	require.NoError(t, root.Remove(record))
	require.NoError(t, root.Rename(record+".bak", record))
	require.Equal(t, before, readUI(t, s))
	previous := filepath.Join(base, "versions", before.Previous.Version)
	require.NotNil(t, uiOwned(root, previous, before.Installation, before.ID, before.Previous.Version))
	require.FileExists(t, filepath.Join(s.pluginsDir, previous, "ui", "index.js"))
}

func TestUIOnlyStartupReapsOwnedStaging(t *testing.T) {
	s, dir, fs, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	installed := readUI(t, s)

	makeStage := func() string {
		stage := filepath.Join(dir, uiDir, ".stage-"+uuid.NewString())
		require.NoError(t, os.Mkdir(stage, 0700))
		return stage
	}
	mark := func(stage, attempt string) {
		data, err := json.Marshal(map[string]string{
			"Attempt": attempt, "ID": installed.ID, "Version": "2.0.0", "Bundle": "index.js",
		})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(stage, ".stage.json"), data, 0600))
	}
	partial := func(stage string) {
		payload := filepath.Join(stage, ".payload")
		require.NoError(t, os.Mkdir(payload, 0700))
		require.NoError(t, os.WriteFile(filepath.Join(payload, manifestFileName), []byte("partial"), 0600))
	}

	staging, assembling, untouched, mismatch, extra, linked := makeStage(), makeStage(), makeStage(), makeStage(), makeStage(), makeStage()
	for _, stage := range []string{staging, assembling, extra, linked} {
		mark(stage, filepath.Base(stage))
	}
	partial(staging)
	partial(untouched)
	partial(mismatch)
	mark(mismatch, filepath.Base(staging))
	base := filepath.Join(assembling, installed.ID)
	require.NoError(t, os.MkdirAll(filepath.Join(base, "versions", "2.0.0"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(base, uiRecordFile), []byte("partial"), 0600))
	partial(extra)
	sentinel := filepath.Join(extra, ".payload", "note.txt")
	require.NoError(t, os.WriteFile(sentinel, []byte("keep"), 0600))
	linkedPayload := filepath.Join(linked, ".payload")
	if err := os.Symlink(filepath.Join(untouched, ".payload"), linkedPayload); err != nil {
		t.Skip(err)
	}
	outerLink := filepath.Join(dir, uiDir, ".stage-"+uuid.NewString())
	require.NoError(t, os.Symlink(untouched, outerLink))

	again := NewService(fs, NewRegistry(), nil, testLogger(t))
	again.workbenchEnabled = true
	t.Cleanup(func() { _ = again.Close() })
	again.uiOnly.floor = "9.0.0"
	require.NoError(t, again.SetPluginsDir(dir))
	require.NoDirExists(t, staging)
	require.NoDirExists(t, assembling)
	for _, stage := range []string{untouched, mismatch, extra, linked} {
		require.DirExists(t, stage)
	}
	target, err := os.Readlink(outerLink)
	require.NoError(t, err)
	require.Equal(t, untouched, target)
	target, err = os.Readlink(linkedPayload)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(untouched, ".payload"), target)
	require.FileExists(t, sentinel)
	require.Equal(t, installed, readUI(t, again))
}

func TestUIOnlyOwnerRestorationAcceptsUppercaseDigests(t *testing.T) {
	s, dir, _, _ := newUIOnlyTestServiceWithDir(t)
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctx := authn.WithIdentity(t.Context(), operatorUI)
	_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, "1.0.0")))
	require.NoError(t, err)
	r := readUI(t, s)
	version := filepath.Join(dir, uiDir, r.ID, "versions", r.Pending.Version)
	require.NoError(t, os.Remove(filepath.Join(version, ownerFile)))
	checksums := filepath.Join(version, uiChecksumsFile)
	data, err := os.ReadFile(checksums)
	require.NoError(t, err)
	upper := strings.NewReplacer(
		r.Pending.ManifestHash, strings.ToUpper(r.Pending.ManifestHash),
		r.Pending.EntryHash, strings.ToUpper(r.Pending.EntryHash),
	).Replace(string(data))
	require.NotEqual(t, string(data), upper)
	wrongPath := strings.Replace(upper, "ui/index.js", "ui/Index.js", 1)
	require.NoError(t, os.WriteFile(checksums, []byte(wrongPath), 0600))
	_, err = s.mutateUI(ctx, r.ID, "discard", uiCommand(r, r.Pending))
	require.ErrorIs(t, err, errUIConflict)
	require.DirExists(t, version)
	require.NoError(t, os.WriteFile(checksums, []byte(upper), 0600))
	_, err = s.mutateUI(ctx, r.ID, "discard", uiCommand(r, r.Pending))
	require.NoError(t, err)
	require.NoDirExists(t, version)
}
