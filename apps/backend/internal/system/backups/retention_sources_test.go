package backups

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3
func TestRetentionBackupFailureLeavesNoFiles(t *testing.T) {
	s, _ := newTestService(t)
	for name, sources := range map[string]*fakeRetentionSources{
		"source check": {checkErr: errors.New("unreadable repository")},
		"publication":  {publishErr: errors.New("pack failed")},
		"verification": {verifyErr: errors.New("pack is incomplete")},
	} {
		s.RetentionSources = sources
		if _, err := s.CreateForRetention(context.Background()); err == nil {
			t.Fatalf("%s: failed backup reported success", name)
		}
		entries, err := os.ReadDir(s.backupsDir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("%s: backups folder kept %v", name, entries)
		}
		if name == "source check" && len(sources.published) != 0 {
			t.Fatalf("%s: database was copied before the check", name)
		}
	}
}

type fakeRetentionSources struct {
	published []string
	verified  []string
	restored  []string
	has       bool

	unavailable          int
	publishErr, checkErr error
	verifyErr            error
}

func (f *fakeRetentionSources) PublishRetentionBackup(ctx context.Context, snapshotPath, _ string) (int, error) {
	f.published = append(f.published, snapshotPath)
	f.has = true
	if f.publishErr == nil {
		return f.unavailable, nil
	}
	// Reading the snapshot creates SQLite side files before publication fails.
	reader, err := openSnapshotReader(snapshotPath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = reader.Close() }()
	var tables int
	if err := reader.GetContext(ctx, &tables, "SELECT COUNT(*) FROM sqlite_master"); err != nil {
		return 0, err
	}
	return 0, f.publishErr
}

func (f *fakeRetentionSources) CheckRetentionSources(context.Context) error { return f.checkErr }

func (f *fakeRetentionSources) RetentionContentBytes(context.Context) (int64, error) { return 0, nil }

func (f *fakeRetentionSources) VerifyRetentionBackup(_ context.Context, snapshotPath, _ string) error {
	f.verified = append(f.verified, snapshotPath)
	return f.verifyErr
}

func (f *fakeRetentionSources) RestoreRetentionBackup(_ context.Context, snapshotPath string) error {
	f.restored = append(f.restored, snapshotPath)
	return nil
}

func (f *fakeRetentionSources) HasRetentionBackup(string) bool { return f.has }

func TestRetentionPreparationPublishesAndVerifiesCheckpointSources(t *testing.T) {
	s, _ := newTestService(t)
	sources := &fakeRetentionSources{}
	s.RetentionSources = sources
	receipt, err := s.CreateForRetention(context.Background())
	if err != nil {
		t.Fatalf("create retention backup: %v", err)
	}
	if len(sources.published) != 1 {
		t.Fatalf("retention preparation published %d checkpoint sources, want one", len(sources.published))
	}
	if len(sources.verified) != 1 {
		t.Fatalf("sidecar was verified %d times before publication, want one", len(sources.verified))
	}
	if err := s.VerifyRetentionBackupWithSources(context.Background(), receipt); err != nil {
		t.Fatalf("verify combined retention backup: %v", err)
	}
	if len(sources.verified) != 2 {
		t.Fatalf("combined verification checked %d checkpoint sidecars, want two", len(sources.verified))
	}
	// A later failed check stops cleanup but keeps the published backup.
	sources.verifyErr = errors.New("pack changed")
	if err := s.VerifyRetentionBackupWithSources(context.Background(), receipt); err == nil {
		t.Fatal("changed sidecar passed the recheck")
	}
	if _, err := os.Stat(filepath.Join(s.backupsDir(), receipt.Name)); err != nil {
		t.Fatalf("recheck removed a published backup: %v", err)
	}
}

func TestOrdinaryBackupAlsoPublishesCheckpointSources(t *testing.T) {
	s, _ := newTestService(t)
	sources := &fakeRetentionSources{}
	s.RetentionSources = sources
	if _, err := s.createSnapshot(context.Background(), true); err != nil {
		t.Fatalf("create ordinary backup: %v", err)
	}
	if len(sources.published) != 1 {
		t.Fatalf("ordinary backup published %d checkpoint sidecars, want one complete artifact", len(sources.published))
	}
}

func TestRestoreRetentionSourcesSkipsMissingSidecar(t *testing.T) {
	service := &Service{RetentionSources: &fakeRetentionSources{}}
	if err := service.restoreRetentionSources(context.Background(), "snapshot.db"); err != nil {
		t.Fatalf("restore sidecar-free snapshot: %v", err)
	}
	sources := service.RetentionSources.(*fakeRetentionSources)
	if len(sources.verified) != 0 || len(sources.restored) != 0 {
		t.Fatalf("sidecar-free restore verified=%d restored=%d", len(sources.verified), len(sources.restored))
	}
}

func TestRestoreRetentionSourcesVerifiesPublishedSidecar(t *testing.T) {
	sources := &fakeRetentionSources{has: true}
	service := &Service{RetentionSources: sources}
	if err := service.restoreRetentionSources(context.Background(), "snapshot.db"); err != nil {
		t.Fatalf("restore published sidecar: %v", err)
	}
	if len(sources.verified) != 1 || len(sources.restored) != 1 {
		t.Fatalf("published restore verified=%d restored=%d", len(sources.verified), len(sources.restored))
	}
}
