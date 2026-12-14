package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/hostutility"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/common/npmresolution"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"go.uber.org/zap"
)

type runtimeActivationGuard func(context.Context, func() error) error

type AgentUpdateJob struct {
	RuntimeID        string
	Automatic        bool
	ManagedFallback  bool
	PreviousVersion  string
	activationGuard  runtimeActivationGuard
	beforeStart      func() error
	context          context.Context
	ID               string
	AgentName        string
	Package          string
	UpdateMode       dto.AgentUpdateMode
	Status           dto.AgentUpdateJobStatus
	Operation        managedruntime.Operation
	CurrentVersion   string
	DefaultVersion   string
	ActiveVersion    string
	EffectiveVersion string
	TargetVersion    string
	TargetFamily     managedruntime.OpenCodeFamily
	RuntimeRevision  uint64
	Migration        bool
	ExpectedRevision uint64
	UseDefault       bool
	NativeRuntime    bool
	GuardedManaged   bool
	Output           *ringBuffer
	StartedAt        time.Time
	FinishedAt       *time.Time
	Error            string
	RefreshError     string
}

type AgentUpdateJobStore struct {
	executionPolicy         *policy.Policy
	automaticWorkers        sync.WaitGroup
	mu                      sync.Mutex
	jobs                    map[string]*AgentUpdateJob
	activeByAgt             map[string]*AgentUpdateJob
	semaphore               chan struct{}
	hub                     JobBroadcaster
	log                     *zap.Logger
	updater                 RuntimeUpdater
	maintenance             *maintenanceCoordinator
	onRefresh               func()
	onFinished              func(dto.AgentUpdateJobDTO)
	selectionStore          managedruntime.SelectionStore
	onStatusInvalidated     func(RuntimeStatusInvalidation)
	openCodeSelectionReader managedruntime.OpenCodeSelectionReader
	openCodeSelections      managedruntime.OpenCodeSelectionWriter
	migrationGuard          OpenCodeMigrationGuard
}

func NewAgentUpdateJobStore(
	hub JobBroadcaster,
	log *zap.Logger,
	updater RuntimeUpdater,
	maintenance *maintenanceCoordinator,
	onRefresh func(),
	selectionStores ...managedruntime.SelectionStore,
) *AgentUpdateJobStore {
	if maintenance == nil {
		maintenance = newMaintenanceCoordinator()
	}
	var selectionStore managedruntime.SelectionStore
	if len(selectionStores) > 0 {
		selectionStore = selectionStores[0]
	}
	return &AgentUpdateJobStore{
		jobs:           make(map[string]*AgentUpdateJob),
		activeByAgt:    make(map[string]*AgentUpdateJob),
		semaphore:      make(chan struct{}, jobMaxParallel),
		hub:            hub,
		log:            log,
		updater:        updater,
		maintenance:    maintenance,
		onRefresh:      onRefresh,
		selectionStore: selectionStore,
	}
}

func (s *AgentUpdateJobStore) Enqueue(
	agentName string,
	spec agents.ManagedNPMRuntimeSpec,
	targetVersions ...string,
) (*AgentUpdateJob, error) {
	return s.enqueue(agentName, spec, false, nil, targetVersions...)
}

func (s *AgentUpdateJobStore) EnqueueDefault(
	agentName string,
	spec agents.ManagedNPMRuntimeSpec,
) (*AgentUpdateJob, error) {
	return s.enqueue(agentName, spec, true, nil)
}

func (s *AgentUpdateJobStore) enqueueAutomatic(ctx context.Context, name string, spec agents.ManagedNPMRuntimeSpec, target, previous, id, runtimeID string, guard runtimeActivationGuard) (*AgentUpdateJob, error) {
	return s.enqueue(name, spec, false, &AgentUpdateJob{ID: id, RuntimeID: runtimeID, Automatic: true, PreviousVersion: previous, context: ctx, activationGuard: guard}, target)
}

func (s *AgentUpdateJobStore) enqueueManual(name string, spec agents.ManagedNPMRuntimeSpec, useDefault bool, target string, fallback bool, beforeStart func() error) (*AgentUpdateJob, error) {
	return s.enqueue(name, spec, useDefault, &AgentUpdateJob{ManagedFallback: fallback, beforeStart: beforeStart}, target)
}

// enqueueReviewed admits a guarded managed-only update. The captured candidate
// can never switch to native preparation, and the guard rechecks the reviewed
// runtime before preparation and around selection activation.
func (s *AgentUpdateJobStore) enqueueReviewed(
	name string,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
	beforeStart func() error,
	guard runtimeActivationGuard,
) (*AgentUpdateJob, error) {
	return s.enqueue(name, spec, false, &AgentUpdateJob{
		GuardedManaged:  true,
		beforeStart:     beforeStart,
		activationGuard: guard,
	}, target)
}

func (s *AgentUpdateJobStore) enqueue(
	agentName string,
	spec agents.ManagedNPMRuntimeSpec,
	useDefault bool,
	options *AgentUpdateJob,
	targetVersions ...string,
) (*AgentUpdateJob, error) {
	return s.enqueueConfigured(agentName, spec, useDefault, false, 0, options, targetVersions...)
}

func (s *AgentUpdateJobStore) EnqueueOpenCodeMigration(
	agentName string,
	spec agents.ManagedNPMRuntimeSpec,
	targetVersion string,
	expectedRevision uint64,
) (*AgentUpdateJob, error) {
	return s.enqueueConfigured(agentName, spec, false, true, expectedRevision, nil, targetVersion)
}

func (s *AgentUpdateJobStore) enqueueConfigured(
	agentName string,
	spec agents.ManagedNPMRuntimeSpec,
	useDefault bool,
	migration bool,
	expectedRevision uint64,
	options *AgentUpdateJob,
	targetVersions ...string,
) (*AgentUpdateJob, error) {
	s.mu.Lock()
	if existing, ok := s.activeByAgt[agentName]; ok {
		s.mu.Unlock()
		return existing, nil
	}
	job := &AgentUpdateJob{
		ID:               uuid.NewString(),
		UpdateMode:       dto.AgentUpdateModePinned,
		AgentName:        agentName,
		Package:          spec.Package,
		Status:           dto.AgentUpdateJobStatusQueued,
		Output:           newRingBuffer(jobOutputRingSize),
		StartedAt:        time.Now().UTC(),
		UseDefault:       useDefault,
		Migration:        migration,
		ExpectedRevision: expectedRevision,
	}
	if migration {
		job.Operation = managedruntime.OperationMigrate
		job.TargetFamily = managedruntime.OpenCodeFamilyV2
		job.RuntimeRevision = expectedRevision
	}
	if options != nil {
		if options.ID != "" {
			job.ID = options.ID
		}
		job.Automatic, job.PreviousVersion = options.Automatic, options.PreviousVersion
		job.ManagedFallback = options.ManagedFallback
		job.RuntimeID = options.RuntimeID
		job.GuardedManaged = options.GuardedManaged
		job.context, job.activationGuard = options.context, options.activationGuard
	}
	requestedTarget := ""
	if len(targetVersions) > 0 {
		requestedTarget = strings.TrimSpace(targetVersions[0])
		job.TargetVersion = requestedTarget
	}
	ref, claimed, err := s.maintenance.claim(agentName, MaintenanceKindUpdate, job.ID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if !claimed {
		existing := s.jobs[ref.JobID]
		s.mu.Unlock()
		return existing, nil
	}
	if options != nil && options.beforeStart != nil {
		if err := options.beforeStart(); err != nil {
			s.maintenance.release(agentName, ref)
			s.mu.Unlock()
			return nil, err
		}
	}
	s.jobs[job.ID] = job
	s.activeByAgt[agentName] = job
	s.mu.Unlock()

	s.broadcast(ws.ActionAgentUpdateStarted, job.snapshot())
	if job.Automatic {
		s.automaticWorkers.Add(1)
	}
	go func() {
		if job.Automatic {
			defer s.automaticWorkers.Done()
		}
		s.run(job, spec, requestedTarget, ref)
	}()
	return job, nil
}

// RuntimeStatusInvalidation identifies the cached status a terminal job made
// stale: the job's package for registry results and its agent for native
// check results.
type RuntimeStatusInvalidation struct {
	AgentName  string
	Package    string
	UpdateMode dto.AgentUpdateMode
}

// SetStatusInvalidator wires the process-local status cache invalidation used
// after terminal update jobs. It is optional for isolated stores and is
// always called without a job-store lock held.
func (s *AgentUpdateJobStore) SetStatusInvalidator(invalidator func(RuntimeStatusInvalidation)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onStatusInvalidated = invalidator
}

// invalidateHarnessStatus runs before a self_update job's terminal state or
// released claim becomes observable, so no later request can reuse or join a
// pre-job native check. Pinned jobs keep their post-publication invalidation.
func (s *AgentUpdateJobStore) invalidateHarnessStatus(job *AgentUpdateJob) {
	if job.UpdateMode != dto.AgentUpdateModeSelfUpdate {
		return
	}
	s.mu.Lock()
	invalidator := s.onStatusInvalidated
	s.mu.Unlock()
	if invalidator != nil {
		invalidator(RuntimeStatusInvalidation{AgentName: job.AgentName, Package: job.Package, UpdateMode: job.UpdateMode})
	}
}

func (s *AgentUpdateJobStore) SetOpenCodeSelections(writer managedruntime.OpenCodeSelectionWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openCodeSelections = writer
}

func (s *AgentUpdateJobStore) SetOpenCodeSelectionReader(reader managedruntime.OpenCodeSelectionReader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openCodeSelectionReader = reader
}

func (s *AgentUpdateJobStore) SetOpenCodeMigrationGuard(guard OpenCodeMigrationGuard) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.migrationGuard = guard
}

func (s *AgentUpdateJobStore) Get(jobID string) (*dto.AgentUpdateJobDTO, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[jobID]
	if !ok {
		return nil, false
	}
	snapshot := job.snapshot()
	return &snapshot, true
}

// GetActive returns the current queued or running update for an agent.
func (s *AgentUpdateJobStore) GetActive(agentName string) (*dto.AgentUpdateJobDTO, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.activeByAgt[agentName]
	if !ok {
		return nil, false
	}
	snapshot := job.snapshot()
	return &snapshot, true
}

func (s *AgentUpdateJobStore) ListAll() []dto.AgentUpdateJobDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]dto.AgentUpdateJobDTO, 0, len(s.jobs))
	for _, job := range s.jobs {
		out = append(out, job.snapshot())
	}
	return out
}

func (s *AgentUpdateJobStore) run(
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	requestedTarget string,
	ref MaintenanceJobRef,
) {
	parent := job.context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, jobHardTimeout)
	defer cancel()
	select {
	case s.semaphore <- struct{}{}:
	case <-ctx.Done():
		s.finishFailed(job, ctx, ctx.Err(), ref)
		return
	}
	defer func() { <-s.semaphore }()
	ctx, release, policyErr := s.executionPolicy.AdmitLocalJob(ctx)
	if policyErr != nil {
		s.finishFailed(job, ctx, policyErr, ref)
		return
	}
	defer release()
	if job.activationGuard != nil {
		if err := job.activationGuard(ctx, func() error { return nil }); err != nil {
			s.finishFailed(job, ctx, err, ref)
			return
		}
	}
	s.setStatus(job, dto.AgentUpdateJobStatusResolving)

	var (
		target      string
		exactTarget bool
		err         error
	)
	if job.UseDefault {
		target = spec.DefaultVersionOrPinned()
		if _, parseErr := managedruntime.ParseStableVersion(target); parseErr != nil {
			err = fmt.Errorf("resolve default version: %w", parseErr)
		}
		exactTarget = true
	} else {
		target, exactTarget, err = s.resolveTarget(ctx, spec.Package, requestedTarget)
	}
	if err != nil {
		s.finishFailed(job, ctx, fmt.Errorf("resolve target version: %w", err), ref)
		return
	}
	if job.Migration {
		s.runOpenCodeMigration(ctx, job, spec, target, ref)
		return
	}
	activeVersion, nativeRuntime, selectionErr := s.activeRuntimeSelection(ctx, job, spec)
	defaultVersion := spec.DefaultVersionOrPinned()
	effectiveVersion := defaultVersion
	if activeVersion != "" {
		effectiveVersion = activeVersion
	}
	// A fallback observation depends on the effective version, which is unknown
	// when the selection cannot be read; a host observation does not.
	currentVersion := ""
	if selectionErr == nil || !job.ManagedFallback {
		currentVersion = managedCurrentVersion(ctx, s.updater, s.selectionStore, managedVersionState{
			agentName: job.AgentName, packageName: spec.Package, fallback: job.ManagedFallback,
			active: activeVersion, effective: effectiveVersion,
		})
	}
	s.mu.Lock()
	job.CurrentVersion = currentVersion
	s.mu.Unlock()
	if selectionErr != nil {
		s.finishFailed(job, ctx, selectionErr, ref)
		return
	}
	operation, err := managedruntime.ClassifyEffectiveOperation(
		job.UseDefault, activeVersion, effectiveVersion, currentVersion, target, defaultVersion,
	)
	if err != nil {
		s.finishFailed(job, ctx, fmt.Errorf("classify runtime operation: %w", err), ref)
		return
	}
	s.mu.Lock()
	job.TargetVersion = target
	job.Operation = operation
	job.DefaultVersion = defaultVersion
	job.ActiveVersion = activeVersion
	job.EffectiveVersion = effectiveVersion
	job.NativeRuntime = nativeRuntime
	s.mu.Unlock()
	if operation == managedruntime.OperationUpToDate ||
		(s.selectionStore == nil && currentVersion != "" && currentVersion == target) {
		s.finishAlreadyUpToDate(job, ref)
		return
	}
	if candidate, ok := s.updater.(RuntimeCandidateUpdater); ok && s.selectionStore != nil {
		s.runExactCandidate(ctx, job, spec, target, candidate, ref)
		return
	}

	s.setStatus(job, dto.AgentUpdateJobStatusUpdating)
	flusher := newUpdateOutputFlusher(s, job)
	useNative, sourceErr := s.useNativeRuntime(ctx, job, spec)
	if sourceErr != nil {
		s.finishFailed(job, ctx, fmt.Errorf("resolve OpenCode runtime source: %w", sourceErr), ref)
		return
	}
	prepareCommand := spec.CacheUpdateCommand()
	if exactTarget {
		prepareCommand = spec.CacheUpdateCommand(target)
	}
	if useNative {
		prepareCommand = spec.NativeUpdateCommand(target)
	}
	packageSpec := ""
	if !useNative {
		if exactTarget {
			packageSpec = spec.PackageSpec(target)
		} else {
			packageSpec = spec.PackageSpec("")
		}
	}
	err = runManagedRuntimeUpdate(ctx, s.updater, prepareCommand, packageSpec, flusher)
	if err != nil && !useNative {
		if isManagedRuntimeNpmPolicyError(err) {
			s.finishFailed(job, ctx, err, ref)
			return
		}
		flusher.append("managed runtime cache appears stale; repairing execution cache\n")
		flusher.flush()
		if repairErr := s.updater.InvalidateExecutionCache(ctx, spec.Package); repairErr != nil {
			s.finishFailed(job, ctx, fmt.Errorf("repair runtime execution cache: %w", repairErr), ref)
			return
		}
		flusher.append("retrying managed runtime update\n")
		flusher.flush()
		err = runManagedRuntimeUpdate(ctx, s.updater, prepareCommand, packageSpec, flusher)
		if err != nil {
			s.finishFailed(job, ctx, fmt.Errorf("update runtime after cache repair: %w", err), ref)
			return
		}
	}

	s.setStatus(job, dto.AgentUpdateJobStatusRefreshing)
	caps, refreshErr := s.updater.Refresh(ctx, job.AgentName, spec.RefreshCommand(target))
	s.finishRefresh(job, ctx, caps, refreshErr, ref)
}

func (s *AgentUpdateJobStore) runOpenCodeMigration(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
	ref MaintenanceJobRef,
) {
	selection, candidate, err := s.validateOpenCodeMigration(ctx, job, spec)
	if err != nil {
		s.finishFailed(job, ctx, err, ref)
		return
	}
	s.setStatus(job, dto.AgentUpdateJobStatusUpdating)
	flusher := newUpdateOutputFlusher(s, job)
	if err := s.stageOpenCodeMigration(ctx, spec, target, flusher); err != nil {
		s.finishFailed(job, ctx, err, ref)
		return
	}
	s.setStatus(job, dto.AgentUpdateJobStatusProbing)
	caps, err := candidate.ProbeIsolated(ctx, job.AgentName, spec.ACPCommand(target))
	if err != nil {
		s.finishFailed(job, ctx, fmt.Errorf("probe isolated OpenCode v2 candidate: %w", err), ref)
		return
	}
	if caps.Status != hostutility.StatusOK {
		s.finishFailed(job, ctx, errors.New(capabilityRefreshError(caps)), ref)
		return
	}
	newSelection, err := s.activateOpenCodeMigration(ctx, job, spec, target, selection)
	if err != nil {
		s.finishFailed(job, ctx, err, ref)
		return
	}
	s.mu.Lock()
	job.RuntimeRevision = newSelection.Revision
	job.ActiveVersion = target
	job.EffectiveVersion = target
	s.mu.Unlock()
	refreshed, refreshErr := s.updater.Refresh(ctx, job.AgentName, spec.ACPCommand(target))
	if refreshErr == nil && refreshed.Status != hostutility.StatusOK {
		refreshErr = errors.New(capabilityRefreshError(refreshed))
	}
	if refreshErr != nil {
		s.finishActivatedWithRefreshError(job, target, refreshErr.Error(), ref)
		return
	}
	s.finishActivated(job, target, ref)
}

func (s *AgentUpdateJobStore) validateOpenCodeMigration(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
) (managedruntime.OpenCodeSelection, IsolatedRuntimeCandidateUpdater, error) {
	reader, ok := s.selectionStore.(managedruntime.OpenCodeSelectionReader)
	if !ok || s.openCodeSelections == nil {
		return managedruntime.OpenCodeSelection{}, nil, errors.New("OpenCode selection persistence is unavailable")
	}
	candidate, ok := s.updater.(IsolatedRuntimeCandidateUpdater)
	if !ok {
		return managedruntime.OpenCodeSelection{}, nil, errors.New("isolated OpenCode candidate probe is unavailable")
	}
	selection, found, err := reader.GetOpenCodeSelection(ctx)
	if err != nil {
		return managedruntime.OpenCodeSelection{}, nil, fmt.Errorf("read OpenCode runtime selection: %w", err)
	}
	if !found || selection.Revision != job.ExpectedRevision || selection.Family != managedruntime.OpenCodeFamilyV1 {
		return managedruntime.OpenCodeSelection{}, nil, managedruntime.ErrOpenCodeSelectionRevisionConflict
	}
	if spec.Package != managedruntime.OpenCodeV2Package || job.TargetFamily != managedruntime.OpenCodeFamilyV2 {
		return managedruntime.OpenCodeSelection{}, nil, errors.New("unsupported OpenCode migration target")
	}
	if err := ctx.Err(); err != nil {
		return managedruntime.OpenCodeSelection{}, nil, err
	}
	return selection, candidate, nil
}

func (s *AgentUpdateJobStore) stageOpenCodeMigration(
	ctx context.Context,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
	flusher *updateOutputFlusher,
) error {
	packageSpec := spec.PackageSpec(target)
	err := runManagedRuntimeUpdate(ctx, s.updater, spec.CacheUpdateCommand(target), packageSpec, flusher)
	if err == nil || isManagedRuntimeNpmPolicyError(err) {
		return err
	}
	flusher.append("managed runtime cache appears stale; repairing exact execution cache\n")
	flusher.flush()
	invalidator, ok := s.updater.(ExactRuntimeCacheInvalidator)
	if !ok {
		return fmt.Errorf("repair exact OpenCode runtime cache: %w", err)
	}
	if repairErr := invalidator.InvalidateExecutionCacheVersion(ctx, spec.Package, target); repairErr != nil {
		return fmt.Errorf("repair exact OpenCode runtime cache: %w", repairErr)
	}
	flusher.append("retrying managed runtime update\n")
	flusher.flush()
	if retryErr := runManagedRuntimeUpdate(ctx, s.updater, spec.CacheUpdateCommand(target), packageSpec, flusher); retryErr != nil {
		return fmt.Errorf("stage OpenCode v2 runtime: %w", retryErr)
	}
	return nil
}

func (s *AgentUpdateJobStore) activateOpenCodeMigration(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
	selection managedruntime.OpenCodeSelection,
) (managedruntime.OpenCodeSelection, error) {
	s.mu.Lock()
	guard := s.migrationGuard
	s.mu.Unlock()
	if guard == nil {
		return managedruntime.OpenCodeSelection{}, errors.New("OpenCode migration admission is unavailable")
	}
	activationCtx, release, err := guard(ctx)
	if err != nil {
		return managedruntime.OpenCodeSelection{}, fmt.Errorf("%w: %v", ErrRuntimeMigrationBlocked, err)
	}
	defer release()
	s.setStatus(job, dto.AgentUpdateJobStatusSaving)
	if activationCtx.Err() != nil || ctx.Err() != nil {
		return managedruntime.OpenCodeSelection{}, errors.New("OpenCode migration was interrupted before activation")
	}
	newSelection := managedruntime.OpenCodeSelection{
		SchemaVersion:         selection.SchemaVersion,
		Family:                managedruntime.OpenCodeFamilyV2,
		Source:                managedruntime.OpenCodeSourceManaged,
		Package:               spec.Package,
		SelectedVersion:       target,
		AppliedDefaultVersion: spec.DefaultVersionOrPinned(),
		Revision:              selection.Revision + 1,
	}
	err = s.openCodeSelections.SaveOpenCodeSelection(activationCtx, job.ExpectedRevision, newSelection)
	if err != nil {
		return managedruntime.OpenCodeSelection{}, fmt.Errorf("activate OpenCode v2 selection: %w", err)
	}
	if invalidator, ok := s.updater.(RuntimeCapabilityInvalidator); ok {
		invalidator.InvalidateCapabilities(job.AgentName)
	}
	return newSelection, nil
}

func (s *AgentUpdateJobStore) activeRuntimeSelection(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
) (string, bool, error) {
	if s.openCodeSelectionReader != nil && isOpenCodeRuntimePackage(spec.Package) {
		return s.openCodeActiveRuntimeSelection(ctx, spec.Package)
	}
	if s.selectionStore == nil {
		return "", false, nil
	}
	selection, found, err := s.selectionStore.Get(ctx, job.AgentName, spec.Package)
	if err != nil {
		return "", false, fmt.Errorf("read active runtime version: %w", err)
	}
	if !found {
		return "", false, nil
	}
	return selection.Version, false, nil
}

func (s *AgentUpdateJobStore) openCodeActiveRuntimeSelection(
	ctx context.Context,
	packageName string,
) (string, bool, error) {
	selection, found, err := s.openCodeSelectionReader.GetOpenCodeSelection(ctx)
	if err != nil {
		return "", false, fmt.Errorf("read OpenCode runtime selection: %w", err)
	}
	if !found || selection.Package != packageName {
		return "", false, nil
	}
	return selection.SelectedVersion, selection.Source == managedruntime.OpenCodeSourceNative, nil
}

func (s *AgentUpdateJobStore) runtimeCandidateProbeCommand(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
) agents.Command {
	refreshCommand := spec.RefreshCommand(target)
	if s.openCodeSelectionReader == nil || !isOpenCodeRuntimePackage(spec.Package) {
		return refreshCommand
	}
	selection, found, err := s.openCodeSelectionReader.GetOpenCodeSelection(ctx)
	if err == nil && found && selection.Package == spec.Package &&
		selection.Source == managedruntime.OpenCodeSourceManaged {
		return spec.ACPCommand(target)
	}
	return refreshCommand
}

func (s *AgentUpdateJobStore) persistRuntimeSelection(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
) error {
	if s.openCodeSelectionReader != nil && s.openCodeSelections != nil && isOpenCodeRuntimePackage(spec.Package) {
		return s.persistOpenCodeRuntimeSelection(ctx, job, spec, target)
	}
	if job.UseDefault {
		if err := s.selectionStore.Delete(ctx, job.AgentName, spec.Package); err != nil {
			return fmt.Errorf("clear active runtime version: %w", err)
		}
		return nil
	}
	if err := s.selectionStore.Save(ctx, job.AgentName, spec.Package, target); err != nil {
		return fmt.Errorf("persist active runtime version: %w", err)
	}
	return nil
}

func (s *AgentUpdateJobStore) persistOpenCodeRuntimeSelection(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
) error {
	selection, found, err := s.openCodeSelectionReader.GetOpenCodeSelection(ctx)
	if err != nil || !found || selection.Package != spec.Package {
		if err == nil {
			err = errors.New("OpenCode runtime selection changed before update activation")
		}
		return fmt.Errorf("read OpenCode runtime selection before activation: %w", err)
	}
	if selection.Source == managedruntime.OpenCodeSourceNative {
		s.mu.Lock()
		job.RuntimeRevision = selection.Revision
		s.mu.Unlock()
		return nil
	}
	expectedRevision := selection.Revision
	selection.Revision++
	selection.AppliedDefaultVersion = spec.DefaultVersionOrPinned()
	if job.UseDefault {
		selection.SelectedVersion = ""
	} else {
		selection.SelectedVersion = target
	}
	if err := s.openCodeSelections.SaveOpenCodeSelection(ctx, expectedRevision, selection); err != nil {
		return fmt.Errorf("persist OpenCode runtime selection: %w", err)
	}
	s.mu.Lock()
	job.RuntimeRevision = selection.Revision
	s.mu.Unlock()
	return nil
}

func isOpenCodeRuntimePackage(packageName string) bool {
	return packageName == managedruntime.OpenCodeV1Package || packageName == managedruntime.OpenCodeV2Package
}

func (s *AgentUpdateJobStore) resolveTarget(
	ctx context.Context,
	packageName string,
	requestedTarget string,
) (string, bool, error) {
	if resolver, ok := s.updater.(RuntimeVersionResolver); ok {
		return s.resolveTargetFromMetadata(ctx, resolver, packageName, requestedTarget)
	}
	if requestedTarget != "" {
		if _, err := managedruntime.ParseStableVersion(requestedTarget); err != nil {
			return "", true, fmt.Errorf("%w: %v", ErrRuntimeUpdateTargetInvalid, err)
		}
		return requestedTarget, true, nil
	}
	target, err := s.updater.ResolveTarget(ctx, packageName)
	return target, false, err
}

func (s *AgentUpdateJobStore) resolveTargetFromMetadata(
	ctx context.Context,
	resolver RuntimeVersionResolver,
	packageName string,
	requestedTarget string,
) (string, bool, error) {
	requestedTarget = strings.TrimSpace(requestedTarget)
	if requestedTarget != "" {
		// EnqueueAgentUpdate already checked this exact target against the
		// package catalogue. The worker only needs to preserve that target,
		// avoiding a second registry round-trip after the job is queued.
		if _, err := managedruntime.ParseStableVersion(requestedTarget); err != nil {
			return "", true, fmt.Errorf("%w: %v", ErrRuntimeUpdateTargetInvalid, err)
		}
		return requestedTarget, true, nil
	}
	metadata, err := resolver.ResolveVersions(ctx, packageName)
	if err != nil {
		return "", true, err
	}
	catalogue, err := managedruntime.BuildCatalogueForPackage(packageName, metadata.Versions, metadata.Latest)
	if err != nil {
		return "", true, err
	}
	return catalogue.Latest, true, nil
}

func (s *AgentUpdateJobStore) runExactCandidate(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
	target string,
	candidate RuntimeCandidateUpdater,
	ref MaintenanceJobRef,
) {
	s.setStatus(job, dto.AgentUpdateJobStatusUpdating)
	flusher := newUpdateOutputFlusher(s, job)
	useNative, sourceErr := s.useNativeRuntime(ctx, job, spec)
	if sourceErr != nil {
		s.finishFailed(job, ctx, fmt.Errorf("resolve OpenCode runtime source: %w", sourceErr), ref)
		return
	}
	prepareCommand := spec.CacheUpdateCommand(target)
	if useNative {
		prepareCommand = spec.NativeUpdateCommand(target)
	}
	packageSpec := ""
	if !useNative {
		packageSpec = spec.PackageSpec(target)
	}
	err := runManagedRuntimeUpdate(ctx, s.updater, prepareCommand, packageSpec, flusher)
	if err != nil && !useNative {
		if isManagedRuntimeNpmPolicyError(err) {
			s.finishFailed(job, ctx, err, ref)
			return
		}
		flusher.append("managed runtime cache appears stale; repairing exact execution cache\n")
		flusher.flush()
		var repairErr error
		if invalidator, ok := s.updater.(ExactRuntimeCacheInvalidator); ok {
			repairErr = invalidator.InvalidateExecutionCacheVersion(ctx, spec.Package, target)
		} else {
			repairErr = s.updater.InvalidateExecutionCache(ctx, spec.Package)
		}
		if repairErr != nil {
			s.finishFailed(job, ctx, fmt.Errorf("repair runtime execution cache: %w", repairErr), ref)
			return
		}
		flusher.append("retrying managed runtime update\n")
		flusher.flush()
		err = runManagedRuntimeUpdate(ctx, s.updater, prepareCommand, packageSpec, flusher)
		if err != nil {
			s.finishFailed(job, ctx, fmt.Errorf("update runtime after cache repair: %w", err), ref)
			return
		}
	}

	s.setStatus(job, dto.AgentUpdateJobStatusRefreshing)
	probeCommand := s.runtimeCandidateProbeCommand(ctx, job, spec, target)
	caps, probeErr := candidate.Probe(ctx, job.AgentName, probeCommand)
	if probeErr != nil {
		s.finishFailed(job, ctx, fmt.Errorf("probe runtime candidate: %w", probeErr), ref)
		return
	}
	if caps.Status != hostutility.StatusOK {
		s.finishFailed(job, ctx, errors.New(capabilityRefreshError(caps)), ref)
		return
	}
	activate := func() error {
		if err := s.persistRuntimeSelection(ctx, job, spec, target); err != nil {
			return err
		}
		if !job.ManagedFallback {
			candidate.PublishCapabilities(job.AgentName, caps)
		}
		return nil
	}
	if job.activationGuard != nil {
		err = job.activationGuard(ctx, activate)
	} else {
		err = activate()
	}
	if err != nil {
		s.finishFailed(job, ctx, err, ref)
		return
	}
	s.mu.Lock()
	job.CurrentVersion = caps.AgentVersion
	if job.UseDefault {
		job.ActiveVersion = ""
		job.EffectiveVersion = job.DefaultVersion
	} else {
		job.ActiveVersion = target
		job.EffectiveVersion = target
	}
	s.mu.Unlock()
	if job.ManagedFallback {
		s.recordValidatedFallback(ctx, job.AgentName, spec.Package, target)
	}
	s.finishActivated(job, target, ref)
}

// recordValidatedFallback persists the version a fallback activation probed.
// It records the exact target because that is the effective version after
// activation, which managedCurrentVersion compares the record against. The
// activation has already committed, so a failed write leaves the version
// unknown rather than failing the job.
func (s *AgentUpdateJobStore) recordValidatedFallback(ctx context.Context, agentName, packageName, version string) {
	records, ok := s.selectionStore.(managedruntime.ValidatedVersionStore)
	if !ok {
		return
	}
	if err := records.SaveValidated(ctx, agentName, packageName, version); err != nil {
		s.log.Warn("record validated managed fallback version",
			zap.String("agent", agentName), zap.String("package", packageName),
			zap.String("version", version), zap.Error(err))
	}
}

func (s *AgentUpdateJobStore) useNativeRuntime(
	ctx context.Context,
	job *AgentUpdateJob,
	spec agents.ManagedNPMRuntimeSpec,
) (bool, error) {
	if job.GuardedManaged {
		// A reviewed bulk candidate is always the captured managed package.
		// A later native source switch cannot redirect preparation.
		return false, nil
	}
	if s.openCodeSelectionReader == nil || (spec.Package != managedruntime.OpenCodeV1Package && spec.Package != managedruntime.OpenCodeV2Package) {
		return spec.NativeBinaryOnPath(), nil
	}
	selection, found, err := s.openCodeSelectionReader.GetOpenCodeSelection(ctx)
	if err != nil {
		return false, err
	}
	if !found || selection.Package != spec.Package {
		return spec.NativeBinaryOnPath(), nil
	}
	return selection.Source == managedruntime.OpenCodeSourceNative, nil
}

const managedRuntimeUpdateDiagnosticLimit = 64 * 1024

type managedRuntimeNpmPolicyError struct {
	packageSpec string
}

func (e *managedRuntimeNpmPolicyError) Error() string {
	return fmt.Sprintf(
		"managed runtime package %s blocked by npm release-age policy (%s)",
		e.packageSpec,
		npmresolution.ReleaseDateMarker,
	)
}

func isManagedRuntimeNpmPolicyError(err error) bool {
	var policyErr *managedRuntimeNpmPolicyError
	return errors.As(err, &policyErr)
}

func runManagedRuntimeUpdate(
	ctx context.Context,
	updater RuntimeUpdater,
	command agents.Command,
	packageSpec string,
	flusher *updateOutputFlusher,
) error {
	diagnostic := newRingBuffer(managedRuntimeUpdateDiagnosticLimit)
	err := updater.RunUpdate(ctx, command, func(chunk string) {
		_, _ = diagnostic.Write([]byte(chunk))
		flusher.append(chunk)
	})
	flusher.flush()
	if err != nil && packageSpec != "" &&
		npmresolution.MatchesRawReleaseAgePolicy(diagnostic.String(), packageSpec) {
		return &managedRuntimeNpmPolicyError{packageSpec: packageSpec}
	}
	return err
}

func (s *AgentUpdateJobStore) setStatus(job *AgentUpdateJob, status dto.AgentUpdateJobStatus) {
	s.mu.Lock()
	job.Status = status
	snapshot := job.snapshot()
	s.mu.Unlock()
	// A single in-progress action carries every queued-to-active transition so
	// clients can upsert one job snapshot without subscribing to phase-specific
	// actions. Terminal states use ActionAgentUpdateFinished below.
	s.broadcast(ws.ActionAgentUpdateStarted, snapshot)
}

func (s *AgentUpdateJobStore) finishFailed(
	job *AgentUpdateJob,
	ctx context.Context,
	err error,
	ref MaintenanceJobRef,
) {
	// A failed harness updater can still have changed the installation.
	s.invalidateHarnessStatus(job)
	s.mu.Lock()
	job.Status = dto.AgentUpdateJobStatusFailed
	job.Error = formatUpdateJobError(ctx, err)
	// Release the shared claim while the local active entry is still present.
	// That makes same-agent retries atomic from the perspective of Enqueue.
	s.maintenance.release(job.AgentName, ref)
	s.finishLocked(job)
	snapshot := job.snapshot()
	s.mu.Unlock()
	s.complete(snapshot)
	s.broadcast(ws.ActionAgentUpdateFinished, snapshot)
	s.scheduleEviction(job.ID)
}

func (s *AgentUpdateJobStore) finishAlreadyUpToDate(job *AgentUpdateJob, ref MaintenanceJobRef) {
	s.mu.Lock()
	job.Status = dto.AgentUpdateJobStatusSucceeded
	_, _ = job.Output.Write([]byte("Runtime already up to date.\n"))
	s.maintenance.release(job.AgentName, ref)
	s.finishLocked(job)
	snapshot := job.snapshot()
	s.mu.Unlock()
	s.complete(snapshot)
	s.broadcast(ws.ActionAgentUpdateFinished, snapshot)
	s.scheduleEviction(job.ID)
}

func (s *AgentUpdateJobStore) finishActivated(
	job *AgentUpdateJob,
	target string,
	ref MaintenanceJobRef,
) {
	s.finishActivatedWithRefreshError(job, target, "", ref)
}

func (s *AgentUpdateJobStore) finishActivatedWithRefreshError(
	job *AgentUpdateJob,
	target string,
	refreshError string,
	ref MaintenanceJobRef,
) {
	s.mu.Lock()
	job.Status = dto.AgentUpdateJobStatusSucceeded
	job.RefreshError = refreshError
	switch {
	case job.NativeRuntime:
		job.ActiveVersion = ""
		job.EffectiveVersion = job.CurrentVersion
	case !job.UseDefault:
		job.ActiveVersion = target
		job.EffectiveVersion = target
	default:
		job.ActiveVersion = ""
		job.EffectiveVersion = job.DefaultVersion
	}
	s.maintenance.release(job.AgentName, ref)
	s.finishLocked(job)
	snapshot := job.snapshot()
	statusInvalidator := s.onStatusInvalidated
	invalidation := RuntimeStatusInvalidation{AgentName: job.AgentName, Package: job.Package, UpdateMode: job.UpdateMode}
	s.mu.Unlock()
	s.complete(snapshot)
	if statusInvalidator != nil && invalidation.Package != "" {
		statusInvalidator(invalidation)
	}
	if s.onRefresh != nil {
		s.onRefresh()
	}
	s.broadcast(ws.ActionAgentUpdateFinished, snapshot)
	s.scheduleEviction(job.ID)
}

func (s *AgentUpdateJobStore) finishRefresh(
	job *AgentUpdateJob,
	ctx context.Context,
	caps hostutility.AgentCapabilities,
	err error,
	ref MaintenanceJobRef,
) {
	refreshed := false
	s.invalidateHarnessStatus(job)
	s.mu.Lock()
	switch {
	case err != nil:
		job.Status = dto.AgentUpdateJobStatusFailed
		job.Error = formatUpdateJobError(ctx, fmt.Errorf("refresh capabilities: %w", err))
	case caps.Status == hostutility.StatusOK:
		job.Status = dto.AgentUpdateJobStatusSucceeded
		job.CurrentVersion = caps.AgentVersion
		refreshed = true
	case caps.Status == hostutility.StatusAuthRequired:
		job.Status = dto.AgentUpdateJobStatusSucceeded
		job.RefreshError = caps.Error
		if job.RefreshError == "" {
			job.RefreshError = "authentication required"
		}
	default:
		job.Status = dto.AgentUpdateJobStatusFailed
		job.Error = capabilityRefreshError(caps)
	}
	// See finishFailed: a retry must not see a stale shared claim after the
	// local active entry has been removed.
	s.maintenance.release(job.AgentName, ref)
	s.finishLocked(job)
	snapshot := job.snapshot()
	statusInvalidator := s.onStatusInvalidated
	invalidation := RuntimeStatusInvalidation{AgentName: job.AgentName, Package: job.Package, UpdateMode: job.UpdateMode}
	s.mu.Unlock()
	s.complete(snapshot)
	if refreshed && job.UpdateMode != dto.AgentUpdateModeSelfUpdate && statusInvalidator != nil && invalidation.Package != "" {
		statusInvalidator(invalidation)
	}
	if refreshed && s.onRefresh != nil {
		s.onRefresh()
	}
	s.broadcast(ws.ActionAgentUpdateFinished, snapshot)
	s.scheduleEviction(job.ID)
}

func (s *AgentUpdateJobStore) finishLocked(job *AgentUpdateJob) {
	now := time.Now().UTC()
	job.FinishedAt = &now
	if !job.Automatic {
		delete(s.activeByAgt, job.AgentName)
	}
}

func capabilityRefreshError(caps hostutility.AgentCapabilities) string {
	if caps.Error != "" {
		return "refresh capabilities: " + caps.Error
	}
	return "refresh capabilities failed with status " + string(caps.Status)
}

func formatUpdateJobError(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Sprintf("update timed out after %s", jobHardTimeout)
	}
	return err.Error()
}

func (s *AgentUpdateJobStore) scheduleEviction(jobID string) {
	time.AfterFunc(jobRetention, func() {
		s.mu.Lock()
		delete(s.jobs, jobID)
		s.mu.Unlock()
	})
}

func (s *AgentUpdateJobStore) complete(payload dto.AgentUpdateJobDTO) {
	if s.onFinished != nil {
		s.onFinished(payload)
	}
	if payload.Automatic {
		// Keep the attempt active until its durable outcome has been retained.
		s.mu.Lock()
		if active := s.activeByAgt[payload.AgentName]; active != nil && active.ID == payload.JobID {
			delete(s.activeByAgt, payload.AgentName)
		}
		s.mu.Unlock()
	}
}

func (s *AgentUpdateJobStore) broadcast(action string, payload dto.AgentUpdateJobDTO) {
	if s.hub == nil {
		return
	}
	message, _ := ws.NewNotification(action, payload)
	//ws:global Managed runtime updates are host-wide Settings state.
	s.hub.Broadcast(message)
}

func (j *AgentUpdateJob) snapshot() dto.AgentUpdateJobDTO {
	snapshot := dto.AgentUpdateJobDTO{
		UpdateMode:       j.UpdateMode,
		RuntimeID:        j.RuntimeID,
		JobID:            j.ID,
		Automatic:        j.Automatic,
		PreviousVersion:  j.PreviousVersion,
		AgentName:        j.AgentName,
		Status:           j.Status,
		Operation:        string(j.Operation),
		CurrentVersion:   j.CurrentVersion,
		DefaultVersion:   j.DefaultVersion,
		ActiveVersion:    j.ActiveVersion,
		EffectiveVersion: j.EffectiveVersion,
		TargetVersion:    j.TargetVersion,
		TargetFamily:     string(j.TargetFamily),
		RuntimeRevision:  j.RuntimeRevision,
		Migration:        j.Migration,
		Output:           j.Output.String(),
		Error:            j.Error,
		RefreshError:     j.RefreshError,
		StartedAt:        j.StartedAt,
	}
	if j.FinishedAt != nil {
		finished := *j.FinishedAt
		snapshot.FinishedAt = &finished
	}
	return snapshot
}

type updateOutputFlusher struct {
	store *AgentUpdateJobStore
	job   *AgentUpdateJob
	mu    sync.Mutex
	buf   bytes.Buffer
	timer *time.Timer
}

func newUpdateOutputFlusher(store *AgentUpdateJobStore, job *AgentUpdateJob) *updateOutputFlusher {
	return &updateOutputFlusher{store: store, job: job}
}

func (f *updateOutputFlusher) append(chunk string) {
	if chunk == "" {
		return
	}
	f.mu.Lock()
	f.buf.WriteString(chunk)
	_, _ = f.job.Output.Write([]byte(chunk))
	size := f.buf.Len()
	if size >= outputFlushMaxSize {
		f.mu.Unlock()
		f.flush()
		return
	}
	if f.timer == nil {
		f.timer = time.AfterFunc(outputFlushPeriod, f.flush)
	}
	f.mu.Unlock()
}

func (f *updateOutputFlusher) flush() {
	f.mu.Lock()
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	if f.buf.Len() == 0 {
		f.mu.Unlock()
		return
	}
	chunk := f.buf.String()
	f.buf.Reset()
	f.mu.Unlock()

	if f.store.hub == nil {
		return
	}
	payload := struct {
		JobID     string `json:"job_id"`
		AgentName string `json:"agent_name"`
		Chunk     string `json:"chunk"`
	}{JobID: f.job.ID, AgentName: f.job.AgentName, Chunk: chunk}
	message, _ := ws.NewNotification(ws.ActionAgentUpdateOutput, payload)
	//ws:global Managed runtime update output is host-wide Settings state.
	f.store.hub.Broadcast(message)
}
