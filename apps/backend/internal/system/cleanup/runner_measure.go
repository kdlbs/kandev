package cleanup

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

func (s *Service) measureVolumesFromDisk(ctx context.Context) (volumeMeasure, error) {
	now := time.Now().UTC()
	measured := volumeMeasure{}
	if s.opts.DatabasePath == "" {
		measured.Reason = "database_path_unknown"
		return measured, nil
	}
	databaseSize, ok := regularFileSize(s.opts.DatabasePath)
	if !ok {
		measured.Reason = "database_unavailable"
		return measured, nil
	}
	measured.Database = &databaseSize
	walSize, walOK := optionalWALSize(s.opts.DatabasePath + "-wal")
	if !walOK {
		measured.Reason = "wal_unavailable"
		return measured, nil
	}
	measured.WAL = &walSize
	s.fillMeasuredVolumes(ctx, now, &measured)
	if free, err := defaultFreeSpace(filepath.Dir(s.opts.DatabasePath)); err == nil {
		measured.DiskFree = &free
	}
	measured.Measured = measured.Database != nil && measured.WAL != nil &&
		measured.Backups != nil && measured.Recovery != nil && measured.DiskFree != nil
	if !measured.Measured && measured.Reason == "" {
		measured.Reason = "measurement_partial"
	}
	return measured, nil
}

func regularFileSize(path string) (int64, bool) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return 0, false
	}
	return info.Size(), true
}

func optionalWALSize(path string) (int64, bool) {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink == 0 && info.Mode().IsRegular() {
			return info.Size(), true
		}
		return 0, true
	}
	if os.IsNotExist(err) {
		return 0, true
	}
	return 0, false
}

func (s *Service) fillMeasuredVolumes(ctx context.Context, now time.Time, measured *volumeMeasure) {
	backups := s.measureBackups(ctx, now)
	if backups.SizeBytes != nil && backups.Status == sourceStatusMeasured {
		measured.Backups = cloneInt64(backups.SizeBytes)
	}
	recovery := s.measureRecovery(ctx, now)
	if recovery.SizeBytes != nil && recovery.Status == sourceStatusMeasured {
		measured.Recovery = cloneInt64(recovery.SizeBytes)
	}
}
