// Package system composes the System-pages backend: a top-level
// Provide that constructs the info, disk, database, backups, logs,
// updates, and jobs sub-services and registers the corresponding
// HTTP route group under /api/v1/system.
//
// The existing internal/health package continues to own
// GET /api/v1/system/health independently — this composer does not
// replace it. The wiring layer (cmd/kandev) registers health alongside
// this package.
package system

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	"github.com/kandev/kandev/internal/system/backups"
	"github.com/kandev/kandev/internal/system/cleanup"
	"github.com/kandev/kandev/internal/system/database"
	"github.com/kandev/kandev/internal/system/dataretention"
	"github.com/kandev/kandev/internal/system/disk"
	"github.com/kandev/kandev/internal/system/frontenderrors"
	"github.com/kandev/kandev/internal/system/info"
	"github.com/kandev/kandev/internal/system/jobs"
	"github.com/kandev/kandev/internal/system/logbundle"
	"github.com/kandev/kandev/internal/system/maintenance"
	"github.com/kandev/kandev/internal/system/metrics"
	systempersistence "github.com/kandev/kandev/internal/system/persistence"
	"github.com/kandev/kandev/internal/system/queuesettings"
	"github.com/kandev/kandev/internal/system/restart"
	"github.com/kandev/kandev/internal/system/sessioncapacity"
	systemsettings "github.com/kandev/kandev/internal/system/settings"
	"github.com/kandev/kandev/internal/system/sleepinhibition"
	"github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/taskmemory"
	"github.com/kandev/kandev/internal/system/toolretention"
	"github.com/kandev/kandev/internal/system/updates"
	"github.com/kandev/kandev/internal/task/detailpacking"
	"go.uber.org/zap"
)

const e2eNPMRegistryURLEnv = "KANDEV_E2E_NPM_REGISTRY_URL"

// E2E backends must not contact real release feeds or emit unsolicited update
// notifications while tests are exercising unrelated UI.
func e2eDisablesUpdatesPoller() bool {
	return os.Getenv("KANDEV_E2E_MOCK") == "true"
}

// BuildInfo holds the ldflag-injected build metadata that cmd/kandev
// passes to Provide.
type BuildInfo struct {
	Version   string
	Commit    string
	BuildTime string
	BootID    string
}

// Wiring supplies the runtime hooks and repositories owned by the wider
// application. OrchestratorShutdown stops in-flight agent executions before
// destructive resets. DatabaseQuiesce stops database-backed workers before a
// factory reset mutates the shared schema. RestoreQuiesce stops the complete
// database-backed runtime before a SQLite restore closes the shared pool.
// TaskSessions is the authoritative session reader used by the install-wide
// sleep-inhibition service.
type Wiring struct {
	OrchestratorShutdown       func()
	DatabaseQuiesce            func() error
	RestoreQuiesce             func() error
	SystemSettings             *systemsettings.Store
	RequiredStores             *requiredstores.Tracker
	PersistenceHealth          *requiredstores.Health
	MessageQueue               queuesettings.Target
	MessageQueueConfig         queuesettings.Configuration
	SessionCapacity            sessioncapacity.Target
	SessionCapacityEnvironment sessioncapacity.Environment
	TaskMemory                 *taskmemory.Service
	TaskSessions               sleepinhibition.SessionReader
	ToolPayloadChanged         func(context.Context, []string)
	CleanupHistory             func(context.Context) error
	HistoryCompaction          toolretention.HistoryCompactor
	HistoryBackup              backups.RetentionSources
	CleanupCandidates          cleanup.CleanupCandidates
	DetailPackingRepository    detailpacking.Repository
	AgentRuntimeRecovery       AgentRuntimeRecoveryTarget
}

// AgentRuntimeRecoveryTarget owns retry admission and the boot, epoch, and
// revision fences for a local agent runtime replacement.
type AgentRuntimeRecoveryTarget interface {
	RetryAtRevision(context.Context, string, uint64, uint64, string) (agentruntime.AvailabilitySnapshot, error)
}

// Service exposes the composed system sub-services. Each field is
// addressable so the cmd/kandev wiring can attach callbacks (Restart)
// after construction.
type Service struct {
	logger               *logger.Logger
	Info                 *info.Service
	Jobs                 *jobs.Tracker
	Disk                 *disk.Service
	Database             *database.Service
	Maintenance          *maintenance.Registry
	Backups              *backups.Service
	LogBundles           *logbundle.Service
	FrontendErrors       *frontenderrors.Service
	Metrics              *metrics.Service
	MessageQueue         *queuesettings.Service
	SessionCapacity      *sessioncapacity.Service
	TaskMemory           *taskmemory.Service
	SleepInhibition      *sleepinhibition.Service
	Updates              *updates.Service
	Restart              restart.Manager
	Storage              *storage.Handler
	ToolRetention        *toolretention.Service
	DataRetention        *dataretention.Service
	DetailPacking        *detailpacking.Worker
	Cleanup              *cleanup.Service
	AgentRuntimeRecovery AgentRuntimeRecoveryTarget
	// StorageRuntime owns the scheduler, reconciliation, and durable cleanup worker.
	StorageRuntime *storage.Runtime
	Persistence    *systempersistence.Handler
}

// Provide constructs the composed Service. The HTTP routes are
// registered separately via RegisterRoutes and the updates poller is
// started via StartBackground, so callers can opt out (in tests, in
// CLI subcommands).
func Provide(cfg *config.Config, log *logger.Logger, pool *db.Pool, eventBus bus.EventBus, build BuildInfo, wiring Wiring) *Service {
	tracker := jobs.NewTracker(eventBus, log)
	dataDir := cfg.ResolvedDataDir()
	homeDir := cfg.ResolvedHomeDir()
	databasePath := cfg.Database.Path
	if databasePath == "" {
		databasePath = filepath.Join(dataDir, "kandev.db")
	}

	resetDirs := database.ResetDirs{
		Worktrees: filepath.Join(homeDir, "worktrees"),
		Repos:     filepath.Join(homeDir, "repos"),
		Sessions:  filepath.Join(homeDir, "sessions"),
		Tasks:     filepath.Join(homeDir, "tasks"),
		QuickChat: filepath.Join(homeDir, "quick-chat"),
	}
	dbSvc := database.NewService(pool, databasePath, resetDirs, tracker, log)
	dbSvc.OrchestratorShutdown = wiring.OrchestratorShutdown
	if wiring.PersistenceHealth != nil {
		dbSvc.SetPersistenceHealthProbe(wiring.PersistenceHealth.Healthy)
	}
	markPersistenceUnavailable := func() {
		if wiring.PersistenceHealth != nil {
			wiring.PersistenceHealth.MarkUnavailable()
		}
	}
	dbSvc.PersistenceUnavailable = markPersistenceUnavailable

	backupsSvc := backups.NewService(databasePath, pool, tracker, log)
	backupsSvc.OrchestratorShutdown = wiring.OrchestratorShutdown
	backupsSvc.RetentionSources = wiring.HistoryBackup
	backupsSvc.PersistenceUnavailable = markPersistenceUnavailable
	retentionSvc := provideToolRetention(pool, backupsSvc, eventBus, log, wiring)
	dataRetentionSvc := provideDataRetention(pool, backupsSvc, eventBus, log, wiring)
	var detailPacking *detailpacking.Worker
	stopRetention := func() {
		// Every background detail worker shares maintenance admission, so a
		// destructive operation must stop them before it takes the writer.
		retentionSvc.Stop()
		dataRetentionSvc.Stop()
		if detailPacking != nil {
			detailPacking.Stop()
		}
	}
	var cleanupSvc *cleanup.Service
	stopCleanup := func() error {
		if cleanupSvc != nil {
			cleanupSvc.Stop()
			if err := cleanupSvc.InvalidateDatabase(); err != nil {
				return err
			}
		}
		return nil
	}
	dbSvc.DatabaseQuiesce = retentionQuiesce(func() error {
		stopRetention()
		return stopCleanup()
	}, wiring.DatabaseQuiesce)
	restoreQuiesce := wiring.RestoreQuiesce
	if restoreQuiesce == nil && wiring.OrchestratorShutdown != nil {
		restoreQuiesce = func() error { wiring.OrchestratorShutdown(); return nil }
	}
	backupsSvc.RestoreQuiesce = retentionQuiesce(func() error {
		stopRetention()
		return stopCleanup()
	}, func() error {
		dbSvc.InvalidateDatabase()
		if restoreQuiesce != nil {
			return restoreQuiesce()
		}
		return nil
	})

	settingsStore := wiring.SystemSettings
	if settingsStore == nil {
		var err error
		settingsStore, err = systemsettings.NewStore(pool)
		if err != nil {
			log.Error("Failed to initialize system settings store", zap.Error(err))
		}
	}
	var metricsSvc *metrics.Service
	var queueSettingsSvc *queuesettings.Service
	var sessionCapacitySvc *sessioncapacity.Service
	var sleepInhibitionSvc *sleepinhibition.Service
	updatesOpts := []updates.Option{updates.WithHomeDir(homeDir), updates.WithJobs(tracker)}
	if settingsStore != nil {
		metricsStore := metrics.NewStore(settingsStore)
		metricsSvc = metrics.NewService(metricsStore, metrics.NewCollector())
		if wiring.MessageQueue != nil {
			queueSettingsSvc = queuesettings.NewService(
				queuesettings.NewStore(settingsStore), wiring.MessageQueue, nil, log,
				wiring.MessageQueueConfig,
			)
		}
		if wiring.SessionCapacity != nil {
			sessionCapacitySvc = sessioncapacity.NewService(
				sessioncapacity.NewStore(settingsStore), wiring.SessionCapacity,
				wiring.SessionCapacityEnvironment, log,
			)
		}
		if wiring.TaskSessions != nil {
			sleepInhibitionSvc = sleepinhibition.NewService(
				sleepinhibition.NewStore(settingsStore),
				wiring.TaskSessions,
				sleepinhibition.NewPlatformInhibitor(),
				eventBus,
				log,
			)
		}
		updatesOpts = append(updatesOpts, updates.WithSettingsStore(settingsStore))
	}

	updatesSvc := updates.NewService(pool, build.Version, nil, log, updatesOpts...)
	if registryURL := e2eNPMRegistryURL(); registryURL != "" {
		updatesSvc.SetNightlyURL(registryURL)
	}
	cleanupSvc = cleanup.New(pool, cleanup.Options{
		Candidates: wiring.CleanupCandidates, Database: dbSvc,
		DatabasePath: databasePath, HomeDir: homeDir,
		CreateBackup: retentionBackupCreator(backupsSvc, log),
		VerifyBackup: retentionBackupVerifier(backupsSvc, log),
		Changed:      wiring.ToolPayloadChanged, HistoryCleanup: wiring.CleanupHistory,
		Vacuum: func(ctx context.Context, precheck func(context.Context) error) (cleanup.VacuumResult, error) {
			before, after, reclaimed, err := dbSvc.VacuumNow(ctx, precheck)
			return cleanup.VacuumResult{SizeBefore: before, SizeAfter: after, ReclaimedBytes: reclaimed}, err
		},
		BackupRequirement: func(ctx context.Context) (int64, error) {
			return cleanupBackupRequirement(ctx, databasePath, dataDir)
		},
		BackupContentBytes: backupContentBytes(wiring.HistoryBackup),
		ShrinkReserve:      64 << 20,
		Log: func(ctx context.Context, message string, err error) {
			if log != nil {
				log.Error(message, zap.Error(err))
			}
		},
	})
	dbSvc.OnStandaloneVacuum = cleanupSvc.InvalidateDatabase
	if wiring.DetailPackingRepository != nil {
		detailPacking = detailpacking.New(wiring.DetailPackingRepository, pool, detailpacking.Options{
			Logger: log,
			Paused: cleanupSvc.DetailPackingPaused,
		})
	}

	var persistenceHandler *systempersistence.Handler
	if wiring.RequiredStores != nil {
		persistenceHandler = systempersistence.NewHandler(
			wiring.RequiredStores, wiring.PersistenceHealth, pool.Writer().DriverName(),
		)
	}

	if cleanupSvc != nil {
		retentionSvc.SetAdoptionProbe(cleanupSvc.IsAdopted)
		dataRetentionSvc.SetAdoptionProbe(cleanupSvc.IsAdopted)
		retentionSvc.SetAdoptionProbeTx(cleanupSvc.IsAdoptedTx)
		dataRetentionSvc.SetAdoptionProbeTx(cleanupSvc.IsAdoptedTx)
	}
	maintenanceRegistry := maintenance.NewRegistry(time.Now)
	if eventBus != nil {
		maintenanceRegistry.SetOnChange(func() {
			event := bus.NewEvent(
				events.SystemDatabaseMaintenanceUpdated,
				"system-maintenance",
				map[string]any{},
			)
			if err := eventBus.Publish(
				context.Background(),
				events.SystemDatabaseMaintenanceUpdated,
				event,
			); err != nil && log != nil {
				log.Warn("failed to publish system.database.maintenance.updated", zap.Error(err))
			}
		})
	}
	return &Service{
		logger:        log,
		Info:          info.NewServiceWithBootID(build.Version, build.Commit, build.BuildTime, build.BootID),
		Jobs:          tracker,
		Disk:          disk.NewService(homeDir, tracker, log),
		Database:      dbSvc,
		Maintenance:   maintenanceRegistry,
		Backups:       backupsSvc,
		ToolRetention: retentionSvc,
		DataRetention: dataRetentionSvc,
		DetailPacking: detailPacking,
		Cleanup:       cleanupSvc,
		LogBundles: logbundle.New(logbundle.Config{
			HomeDir: homeDir, Version: build.Version, Commit: build.Commit,
			BuildTime: build.BuildTime, Log: log,
		}),
		FrontendErrors:       frontenderrors.New(log, nil),
		Metrics:              metricsSvc,
		MessageQueue:         queueSettingsSvc,
		SessionCapacity:      sessionCapacitySvc,
		TaskMemory:           wiring.TaskMemory,
		SleepInhibition:      sleepInhibitionSvc,
		Updates:              updatesSvc,
		Restart:              restart.NewManagerFromEnv(),
		Persistence:          persistenceHandler,
		AgentRuntimeRecovery: wiring.AgentRuntimeRecovery,
	}
}

func e2eNPMRegistryURL() string {
	if os.Getenv("KANDEV_E2E_MOCK") != "true" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(e2eNPMRegistryURLEnv))
}

// RegisterRestoreRecoveryRoutes mounts proof-authorized restore operations.
func (s *Service) RegisterRestoreRecoveryRoutes(router *gin.Engine) {
	backups.RegisterRecoveryRoutes(router, s.Backups, s.Restart, s.Info.BootID)
}

// RegisterRoutes mounts every system endpoint under /api/v1/system.
// The health endpoint is mounted by internal/health.RegisterRoutes,
// not here, to keep the existing package's surface unchanged.
func (s *Service) RegisterRoutes(router *gin.Engine, log *logger.Logger) {
	g := router.Group("/api/v1/system")
	// Destructive install-wide mutations require a real instance/installation
	// admin role rather than a mapped organization-scoped SSO admin. With
	// authentication disabled the synthetic single-user identity is an admin,
	// so behavior is unchanged; with it enabled, members and mapped org admins
	// are read-only here.
	admin := g.Group("", authn.RequireAdmin())
	if s.AgentRuntimeRecovery != nil {
		admin.POST("/agent-runtime/retry", handleAgentRuntimeRetry(s.AgentRuntimeRecovery))
	}

	g.GET("/info", info.Handler(s.Info))
	if s.Storage != nil {
		storage.RegisterRoutes(g, admin, s.Storage)
	}
	systempersistence.RegisterRoutes(g, s.Persistence)

	g.GET("/disk-usage", disk.HandleGet(s.Disk))
	g.POST("/disk-usage/refresh", disk.HandleRefresh(s.Disk))
	admin.POST("/disk-usage/open", disk.HandleOpenFolder(s.Disk))

	g.GET("/database", database.HandleStats(s.Database))
	g.POST("/database/refresh", database.HandleRefreshStats(s.Database))
	g.GET("/database/maintenance", handleMaintenanceProgress(s.Maintenance, s.shrinkFileSpace()))
	admin.POST("/database/vacuum", database.HandleVacuum(s.Database))
	admin.POST("/database/optimize", database.HandleOptimize(s.Database))
	admin.POST("/database/reset", database.HandleReset(s.Database))

	backups.RegisterRoutes(g, admin, s.Backups)
	if s.ToolRetention != nil {
		toolretention.RegisterRoutes(g, admin, s.ToolRetention)
	}
	if s.DataRetention != nil {
		dataretention.RegisterRoutes(g, admin, s.DataRetention, retentionLogger(log))
	}
	if s.Cleanup != nil {
		cleanup.RegisterRoutes(g, admin, s.Cleanup, func(ctx context.Context, message string, err error) {
			if log != nil {
				log.Error(message, zap.Error(err))
			}
		})
	}

	if s.FrontendErrors != nil {
		g.POST("/logs/frontend-errors", frontenderrors.Handle(s.FrontendErrors))
	}
	if s.LogBundles != nil {
		logbundle.RegisterRoutes(g, s.LogBundles)
	}

	if s.Metrics != nil {
		metrics.RegisterRoutes(g, s.Metrics)
	}
	if s.MessageQueue != nil {
		queuesettings.RegisterRoutes(g, admin, s.MessageQueue)
	}
	if s.SessionCapacity != nil {
		sessioncapacity.RegisterRoutes(g, admin, s.SessionCapacity)
	}
	if s.TaskMemory != nil {
		taskmemory.RegisterRoutes(g, admin, s.TaskMemory)
	}
	if s.SleepInhibition != nil {
		sleepinhibition.RegisterRoutes(g, admin, s.SleepInhibition)
	}

	g.GET("/updates", updates.HandleGet(s.Updates))
	admin.POST("/updates/check", updates.HandleCheck(s.Updates))
	admin.PATCH("/updates/channel", updates.HandleSetChannel(s.Updates))
	admin.POST("/updates/apply", updates.HandleApply(s.Updates))
	g.GET("/restart-capability", restart.HandleCapability(s.Restart))
	admin.POST("/restart", restart.HandleRequest(s.Restart))

	g.GET("/jobs/:id", jobs.HandleGet(s.Jobs))

	log.Debug("Registered System routes (HTTP)")
}

// StartBackground starts the System-owned pollers and reconciliation loops.
// They stop when the application cleanup path calls StopBackground.
func (s *Service) StartBackground(ctx context.Context) {
	if s.Cleanup != nil && s.Cleanup.Supported() {
		if err := s.Cleanup.AdoptLegacy(ctx); err != nil && s.logger != nil {
			if errors.Is(err, cleanup.ErrAdoptionBlocked) {
				s.logger.Warn("database cleanup policy adoption blocked", zap.Error(err))
			} else {
				s.logger.Error("database cleanup policy adoption failed", zap.Error(err))
			}
		}
	}
	if s.ToolRetention != nil {
		s.ToolRetention.Start(ctx)
	}
	if s.DataRetention != nil {
		s.DataRetention.Start(ctx)
	}
	if s.Cleanup != nil {
		s.Cleanup.StartBackground(ctx)
	}
	if s.DetailPacking != nil {
		if err := s.DetailPacking.Start(ctx); err != nil && ctx.Err() == nil && s.logger != nil {
			s.logger.Warn("failed to start detail packing worker", zap.Error(err))
		}
	}
	if s.LogBundles != nil {
		s.LogBundles.Start(ctx)
	}
	if s.Updates != nil && !e2eDisablesUpdatesPoller() {
		s.Updates.StartPoller(ctx)
	}
	if s.StorageRuntime != nil {
		_ = s.StorageRuntime.Start(ctx)
	}
	if s.SleepInhibition != nil {
		if err := s.SleepInhibition.Start(ctx); err != nil {
			if s.logger != nil {
				s.logger.Warn("failed to start sleep inhibition service", zap.Error(err))
			}
		}
	}
	if s.Metrics != nil {
		s.Metrics.StartBackground(ctx)
	}
}

// StopBackground joins owned storage background workers.
func (s *Service) StopBackground() {
	if s.Database != nil {
		s.Database.StopBackground()
	}
	if s.ToolRetention != nil {
		s.ToolRetention.Stop()
	}
	if s.DataRetention != nil {
		s.DataRetention.Stop()
	}
	if s.Cleanup != nil {
		s.Cleanup.StopBackground()
	}
	if s.DetailPacking != nil {
		s.DetailPacking.Stop()
	}
	if s.SleepInhibition != nil {
		s.SleepInhibition.Stop()
	}
	if s.LogBundles != nil {
		s.LogBundles.Stop()
	}
	if s.StorageRuntime != nil {
		s.StorageRuntime.Stop()
	}
	if s.Metrics != nil {
		s.Metrics.StopBackground()
	}
}

// shrinkFileSpace reads SQLite file space for the shrink suggestion. A nil
// database service leaves the suggestion unavailable.
func (s *Service) shrinkFileSpace() fileSpaceReader {
	if s.Database == nil {
		return nil
	}
	return s.Database.SQLiteFileSpace
}

// handleMaintenanceProgress serves the in-memory progress of every registered
// database maintenance operation in registration order. The shrink suggestion
// reads the file space only after a long run has finished.
func handleMaintenanceProgress(registry *maintenance.Registry, read fileSpaceReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		var shrink any
		if suggestion := readShrinkSuggestion(c.Request.Context(), registry, read); suggestion != nil {
			shrink = suggestion
		}
		c.JSON(http.StatusOK, gin.H{"operations": registry.Statuses(), "shrink": shrink})
	}
}

func provideToolRetention(pool *db.Pool, snapshots *backups.Service, eventBus bus.EventBus, log *logger.Logger, wiring Wiring) *toolretention.Service {
	return toolretention.New(pool, toolretention.Options{
		CreateBackup: retentionBackupCreator(snapshots, log),
		VerifyBackup: retentionBackupVerifier(snapshots, log),
		Changed:      wiring.ToolPayloadChanged,
		History:      wiring.HistoryCompaction,
		Report:       func(ctx context.Context, op *toolretention.Operation) { reportToolRetention(ctx, eventBus, log, op) },
		Log:          retentionLogger(log),
	})
}

// provideDataRetention shares the tool payload retention preparation: the same
// pre-mutation backup and the same receipt verification, so a verified receipt
// means the same thing whichever policy holds it.
func provideDataRetention(pool *db.Pool, snapshots *backups.Service, eventBus bus.EventBus, log *logger.Logger, wiring Wiring) *dataretention.Service {
	return dataretention.New(pool, dataretention.Options{
		CreateBackup: retentionBackupCreator(snapshots, log),
		VerifyBackup: retentionBackupVerifier(snapshots, log),
		Changed:      wiring.ToolPayloadChanged,
		Report:       func(ctx context.Context, op *dataretention.Operation) { reportDataRetention(ctx, eventBus, log, op) },
		Log:          retentionLogger(log),
	})
}

func backupContentBytes(sources backups.RetentionSources) func(context.Context) (int64, error) {
	if sources == nil {
		return nil
	}
	return sources.RetentionContentBytes
}

func cleanupBackupRequirement(ctx context.Context, databasePath, dataDir string) (int64, error) {
	total, err := cleanupDatabaseBytes(databasePath)
	if err != nil {
		return 0, err
	}
	historyBytes, err := cleanupHistoryBytes(ctx, dataDir)
	if err != nil {
		return 0, err
	}
	return total + 2*historyBytes + 16<<20, nil
}

func cleanupDatabaseBytes(databasePath string) (int64, error) {
	total := int64(0)
	for _, path := range []string{databasePath, databasePath + "-wal"} {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return 0, errors.New("database file is not a regular file")
		}
		total += info.Size()
	}
	return total, nil
}

func cleanupHistoryBytes(ctx context.Context, dataDir string) (int64, error) {
	historyDir := filepath.Join(dataDir, "turn-history")
	info, err := os.Stat(historyDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 0, nil
	}
	historyBytes := int64(0)
	if err := filepath.WalkDir(historyDir, walkHistoryEntry(ctx, &historyBytes)); err != nil {
		return 0, err
	}
	return historyBytes, nil
}

func walkHistoryEntry(ctx context.Context, total *int64) fs.WalkDirFunc {
	return func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		fileInfo, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		*total += fileInfo.Size()
		return nil
	}
}

func retentionBackupCreator(snapshots *backups.Service, log *logger.Logger) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		receipt, err := snapshots.CreateForRetention(ctx)
		if err != nil {
			if log != nil {
				log.Error("retention backup preparation failed", zap.Error(err))
			}
			return "", err
		}
		encoded, err := json.Marshal(receipt)
		return string(encoded), err
	}
}

func retentionBackupVerifier(snapshots *backups.Service, log *logger.Logger) func(context.Context, string) error {
	return func(ctx context.Context, raw string) error {
		var receipt backups.RetentionReceipt
		if err := json.Unmarshal([]byte(raw), &receipt); err != nil {
			return err
		}
		err := snapshots.VerifyRetentionBackupWithSources(ctx, receipt)
		if err != nil && log != nil {
			log.Error("retention backup verification failed", zap.Error(err))
		}
		return err
	}
}

func retentionLogger(log *logger.Logger) func(context.Context, string, error) {
	return func(_ context.Context, message string, err error) {
		if log != nil {
			log.Error(message, zap.Error(err))
		}
	}
}

func retentionQuiesce(stop func() error, next func() error) func() error {
	return func() error {
		// Stop cancels pending admission before joining the worker. Restore/reset
		// already owns maintenance admission when this callback runs.
		if err := stop(); err != nil {
			return err
		}
		if next != nil {
			return next()
		}
		return nil
	}
}

func reportDataRetention(ctx context.Context, eventBus bus.EventBus, log *logger.Logger, op *dataretention.Operation) {
	if eventBus == nil || op == nil {
		return
	}
	state := jobs.State(op.State)
	switch op.State {
	case "cancelled":
		state = jobs.StateCancelled
	case "partial":
		state = jobs.StateFailed
	}
	job := &jobs.Job{ID: op.ID, Kind: "archived-data-retention-" + op.Kind, State: state, StartedAt: op.StartedAt,
		Result: map[string]interface{}{"state": op.State, "targets": op.Targets, "results": op.Results}}
	if op.FinishedAt != nil {
		job.EndedAt = *op.FinishedAt
	}
	if err := eventBus.Publish(ctx, events.SystemJobUpdate, bus.NewEvent(events.SystemJobUpdate, "archived-data-retention", job)); err != nil && log != nil {
		log.Warn("failed to publish archived data retention progress", zap.Error(err))
	}
}

func reportToolRetention(ctx context.Context, eventBus bus.EventBus, log *logger.Logger, op *toolretention.Operation) {
	if eventBus == nil || op == nil {
		return
	}
	state := jobs.State(op.State)
	if op.State == "cancelled" {
		state = jobs.StateCancelled
	}
	job := &jobs.Job{ID: op.ID, Kind: "tool-payload-retention-" + op.Kind, State: state, StartedAt: op.StartedAt,
		Result: map[string]interface{}{"scanned": op.Scanned, "eligible_tasks": op.EligibleTasks, "eligible_messages": op.EligibleMessages, "removed_messages": op.RemovedMessages, "payload_bytes": op.PayloadBytes, "state": op.State}}
	if op.FinishedAt != nil {
		job.EndedAt = *op.FinishedAt
	}
	if err := eventBus.Publish(ctx, events.SystemJobUpdate, bus.NewEvent(events.SystemJobUpdate, "tool-payload-retention", job)); err != nil && log != nil {
		log.Warn("failed to publish tool payload retention progress", zap.Error(err))
	}
}
