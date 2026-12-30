package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/system/storage/databasestore"
)

const storageMeasureTimeout = 5 * time.Second

type storageCacheEntry struct {
	status     StorageStatus
	measuredAt time.Time
	generation uint64
}

var precompactRecoveryPattern = regexp.MustCompile(`^\d{8}T\d{6}\.\d{9}Z\.bak$`)
var recoveryDirPattern = regexp.MustCompile(`^kandev-recovery-\d{8}$`)

func (s *Service) invalidateStorageCache() {
	s.storageMu.Lock()
	s.storageCache = nil
	s.storageMu.Unlock()
}

func (s *Service) storageStatus(ctx context.Context, admin bool) StorageStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	generation := s.currentGeneration()
	s.storageMu.Lock()
	cached := s.storageCache
	if cached != nil && cached.generation == generation &&
		s.now().Sub(cached.measuredAt) < s.opts.StorageCacheTTL {
		status := cloneStorageStatus(cached.status)
		s.storageMu.Unlock()
		return sanitizeStorage(status, admin)
	}
	s.storageMu.Unlock()
	status := s.measureStorage(ctx, generation)
	if s.currentGeneration() != generation {
		status = s.measureStorage(ctx, s.currentGeneration())
	}
	return sanitizeStorage(status, admin)
}

func (s *Service) measureStorage(ctx context.Context, generation uint64) StorageStatus {
	measureCtx, cancel := context.WithTimeout(ctx, storageMeasureTimeout)
	defer cancel()
	now := s.now()
	status := StorageStatus{LogicalOnly: true}
	s.fillDatabaseStorage(measureCtx, now, &status)
	status.PhysicalBreakdownAvailable = s.probePhysicalBreakdown(measureCtx)
	if s.opts.DatabasePath != "" && (s.opts.Database == nil || s.databaseIsSQLite(measureCtx)) {
		status.Sources = append(status.Sources, s.measureBackups(measureCtx, now))
		status.Sources = append(status.Sources, s.measureRecovery(measureCtx, now))
	} else {
		status.Sources = append(status.Sources, SourceMeasurement{Key: "backups", Status: "unavailable", Reason: errorCodeUnsupported})
		status.Sources = append(status.Sources, SourceMeasurement{Key: "recovery", Status: "unavailable", Reason: errorCodeUnsupported})
	}
	status.Sources = orderedSources(status.Sources)
	s.fillReviewCapacity(measureCtx, &status)
	// A caller that left says nothing about the storage, so its result is not shared.
	if ctx.Err() == nil && s.currentGeneration() == generation {
		s.storageMu.Lock()
		s.storageCache = &storageCacheEntry{
			status: cloneStorageStatus(status), measuredAt: now, generation: generation,
		}
		s.storageMu.Unlock()
	}
	return status
}

func (s *Service) fillDatabaseStorage(ctx context.Context, now time.Time, status *StorageStatus) {
	if s.opts.Database == nil {
		status.Sources = append(status.Sources, SourceMeasurement{Key: "database", Status: "unavailable", Reason: errorCodeUnsupported})
		status.Sources = append(status.Sources, SourceMeasurement{Key: "wal", Status: "unavailable", Reason: errorCodeUnsupported})
		return
	}
	stats, err := s.opts.Database.StatsContext(ctx)
	if err != nil {
		status.Database = nil
		status.Sources = append(status.Sources, SourceMeasurement{Key: "database", Status: "unavailable", Reason: "measurement_failed", MeasuredAt: &now})
		status.Sources = append(status.Sources, SourceMeasurement{Key: "wal", Status: "unavailable", Reason: "measurement_failed", MeasuredAt: &now})
		status.LogicalOnly = true
		s.logFailure(ctx, "database cleanup storage measurement failed", err)
		return
	}
	status.Database = &stats
	status.Driver = stats.Driver
	status.Growth = stats.Growth
	status.ReusableBytes = stats.ReusableBytes
	status.PageSize = stats.PageSize
	status.FreelistCount = stats.FreelistCount
	status.SampledAt = stats.SampledAt
	status.LogicalOnly = stats.PageSize == 0 || stats.Driver != "sqlite"
	for _, key := range []string{"database", "wal"} {
		source, exists := stats.Sources[key]
		if !exists {
			continue
		}
		status.Sources = append(status.Sources, SourceMeasurement{
			Key: key, Status: source.Status, SizeBytes: source.SizeBytes,
			MeasuredAt: source.MeasuredAt, Reason: source.Reason,
		})
	}
}

func (s *Service) fillReviewCapacity(ctx context.Context, status *StorageStatus) {
	s.fillBackupLocation(status)
	if free, err := s.availableSpace(); err == nil {
		status.FreeBytes = &free
	} else {
		status.FreeReason = "available_space_unknown"
	}
	before, databaseBytes := s.volumeBefore(status)
	s.fillStorageRequirements(ctx, status, before, databaseBytes)
}

func (s *Service) fillBackupLocation(status *StorageStatus) {
	if status.Database != nil && status.Database.BackupDirectory != "" {
		status.BackupDirectory = status.Database.BackupDirectory
	} else if s.opts.DatabasePath != "" {
		status.BackupDirectory = filepath.Join(filepath.Dir(s.opts.DatabasePath), "backups")
	}
}

func (s *Service) volumeBefore(status *StorageStatus) (volumeMeasure, int64) {
	var before volumeMeasure
	var databaseBytes int64
	for _, source := range status.Sources {
		if source.Status != sourceStatusMeasured || source.SizeBytes == nil {
			continue
		}
		size := *source.SizeBytes
		switch source.Key {
		case "database":
			databaseBytes = size
			before.Database = &size
		case "wal":
			before.WAL = &size
		}
	}
	if databaseBytes == 0 && s.opts.DatabasePath != "" {
		if info, err := os.Lstat(s.opts.DatabasePath); err == nil &&
			info.Mode()&os.ModeSymlink == 0 && info.Mode().IsRegular() {
			databaseBytes = info.Size()
			size := databaseBytes
			before.Database = &size
		}
	}
	return before, databaseBytes
}

func (s *Service) fillStorageRequirements(ctx context.Context, status *StorageStatus, before volumeMeasure, databaseBytes int64) {
	if before.Database != nil && before.WAL == nil {
		before.WAL = new(int64)
	}
	if requirement, err := s.backupRequirement(ctx, before); err == nil {
		status.BackupRequirementBytes = &requirement
	} else {
		status.BackupRequirementReason = "backup_requirement_unknown"
	}
	if databaseBytes > 0 {
		requirement := 2*databaseBytes + s.opts.ShrinkReserve
		status.ShrinkRequirementBytes = &requirement
	}
}

func (s *Service) databaseIsSQLite(ctx context.Context) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if s.opts.Database != nil {
		stats, err := s.opts.Database.StatsContext(ctx)
		if err == nil {
			return stats.Driver == "sqlite" || stats.Driver == ""
		}
	}
	return true
}

func (s *Service) probePhysicalBreakdown(ctx context.Context) bool {
	if !s.supported() {
		return false
	}
	var count int
	query := `SELECT COUNT(*) FROM (SELECT 1 FROM dbstat LIMIT 1)`
	if err := s.pool.Reader().QueryRowxContext(ctx, query).Scan(&count); err != nil {
		return false
	}
	return true
}

func (s *Service) measureBackups(ctx context.Context, now time.Time) SourceMeasurement {
	provider := databasestore.New(databasestore.Config{Driver: "sqlite", DatabasePath: s.opts.DatabasePath})
	measurement, err := provider.AnalyzeBackups(ctx, nil)
	status := SourceMeasurement{Key: "backups", Status: string(measurement.Status)}
	if measurement.SizeBytes != nil {
		status.SizeBytes = measurement.SizeBytes
	}
	if measurement.Reason != "" {
		status.Reason = measurement.Reason
	}
	if measurement.Warning != "" {
		status.Warning = measurement.Warning
	}
	if measurement.Status == databasestore.StatusMeasured {
		status.MeasuredAt = &now
	}
	if err != nil && status.Status == string(databasestore.StatusMeasured) {
		status.Status = string(databasestore.StatusUnavailable)
		status.Reason = "measurement_failed"
		status.MeasuredAt = nil
	}
	return status
}

func (s *Service) measureRecovery(ctx context.Context, now time.Time) SourceMeasurement {
	if ctx == nil {
		ctx = context.Background()
	}
	status := SourceMeasurement{Key: "recovery", Status: sourceStatusMeasured}
	total, ok := s.recoveryDatabaseBytes(ctx)
	if !ok {
		return recoveryUnavailable(now)
	}
	if s.opts.HomeDir != "" {
		homeTotal, homeOK := recoveryHomeBytes(ctx, s.opts.HomeDir)
		if !homeOK {
			return recoveryUnavailable(now)
		}
		total += homeTotal
	}
	status.SizeBytes = &total
	status.MeasuredAt = &now
	return status
}

func recoveryUnavailable(now time.Time) SourceMeasurement {
	return SourceMeasurement{Key: "recovery", Status: "unavailable", Reason: "measurement_failed", MeasuredAt: &now}
}

func (s *Service) recoveryDatabaseBytes(ctx context.Context) (int64, bool) {
	if ctx.Err() != nil {
		return 0, false
	}
	databaseDir := filepath.Dir(s.opts.DatabasePath)
	databaseBase := filepath.Base(s.opts.DatabasePath)
	prefix := databaseBase + ".pre-compact-"
	entries, err := os.ReadDir(databaseDir)
	if err != nil {
		return 0, false
	}
	total := int64(0)
	for _, entry := range entries {
		if ctx.Err() != nil {
			return 0, false
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !precompactRecoveryPattern.MatchString(strings.TrimPrefix(name, prefix)) {
			continue
		}
		info, infoErr := os.Lstat(filepath.Join(databaseDir, name))
		if infoErr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		total += info.Size()
	}
	return total, true
}

func recoveryHomeBytes(ctx context.Context, homeDir string) (int64, bool) {
	if ctx.Err() != nil {
		return 0, false
	}
	recoveryRoot := filepath.Join(homeDir, "recovery")
	dirs, err := os.ReadDir(recoveryRoot)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, false
	}
	total := int64(0)
	for _, dir := range dirs {
		if ctx.Err() != nil {
			return 0, false
		}
		if !recoveryDirPattern.MatchString(dir.Name()) || dir.Type()&os.ModeSymlink != 0 || !dir.IsDir() {
			continue
		}
		info, infoErr := os.Lstat(filepath.Join(recoveryRoot, dir.Name(), "kandev-before-offline-repair.db"))
		if errors.Is(infoErr, os.ErrNotExist) {
			continue
		}
		if infoErr != nil {
			return 0, false
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		total += info.Size()
	}
	return total, true
}

func orderedSources(sources []SourceMeasurement) []SourceMeasurement {
	order := map[string]int{"database": 0, "wal": 1, "backups": 2, "recovery": 3}
	sort.SliceStable(sources, func(i, j int) bool {
		left, lok := order[sources[i].Key]
		right, rok := order[sources[j].Key]
		if lok && rok {
			return left < right
		}
		if lok != rok {
			return lok
		}
		return sources[i].Key < sources[j].Key
	})
	return sources
}

func cloneStorageStatus(status StorageStatus) StorageStatus {
	copy := status
	copy.Sources = append([]SourceMeasurement(nil), status.Sources...)
	if status.FreeBytes != nil {
		value := *status.FreeBytes
		copy.FreeBytes = &value
	}
	if status.BackupRequirementBytes != nil {
		value := *status.BackupRequirementBytes
		copy.BackupRequirementBytes = &value
	}
	if status.ShrinkRequirementBytes != nil {
		value := *status.ShrinkRequirementBytes
		copy.ShrinkRequirementBytes = &value
	}
	if status.Database != nil {
		databaseCopy := *status.Database
		if status.Growth != nil {
			growthCopy := *status.Growth
			databaseCopy.Growth = &growthCopy
		}
		if status.Database.Growth != nil {
			growthCopy := *status.Database.Growth
			databaseCopy.Growth = &growthCopy
		}
		if status.Database.SampledAt != nil {
			at := *status.Database.SampledAt
			databaseCopy.SampledAt = &at
		}
		copy.Database = &databaseCopy
	}
	if status.Growth != nil {
		growthCopy := *status.Growth
		copy.Growth = &growthCopy
	}
	return copy
}

func sanitizeStorage(status StorageStatus, admin bool) StorageStatus {
	if admin {
		return status
	}
	status.Database = nil
	status.BackupDirectory = ""
	status.FreeBytes = nil
	status.FreeReason = ""
	status.BackupRequirementBytes = nil
	status.BackupRequirementReason = ""
	status.ShrinkRequirementBytes = nil
	for index := range status.Sources {
		status.Sources[index].Warning = ""
	}
	if status.SampledAt != nil {
		at := *status.SampledAt
		status.SampledAt = &at
	}
	if status.ReusableBytes != nil {
		value := *status.ReusableBytes
		status.ReusableBytes = &value
	}
	return status
}
