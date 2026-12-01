package plugins

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/store"
)

const nativeRevisionsDir = ".native-revisions"

var ErrNativeApprovalRequired = errors.New("plugins: an operator must approve this exact native package revision")

func (s *Service) nativeApprovalRequired() bool { return s.authEnabled && s.organizationsEnabled }

func (s *Service) canAdmitNative(rec *store.Record) bool {
	return rec.PackageSHA256 != "" && (rec.NativeOperatorApproved || slices.Contains(s.nativeStartupApprovals, rec.PackageSHA256))
}

func (s *Service) canActivateInstalledRevision(rec *store.Record) bool {
	return !s.nativeApprovalRequired() || rec.NativeRevision != ""
}

func (s *Service) reviewNativeInstall(rec, previous *store.Record, candidate *catalogCandidate) error {
	if !s.nativeApprovalRequired() {
		return nil
	}
	if candidate != nil && candidate.reviewed {
		rec.NativeOperatorApproved = true
	}
	if s.canAdmitNative(rec) {
		return s.bindNativeRevision(rec)
	}
	if previous != nil || candidate != nil {
		return ErrNativeApprovalRequired
	}
	// A manual first install publishes no capabilities before approval.
	rec.Status = StatusDisabled
	return nil
}

// Called before the plugin service is exposed to the router or workers.
func (s *Service) reconcileNativeStartup() {
	if !s.nativeApprovalRequired() {
		return
	}
	for _, rec := range s.registry.List() {
		if err := s.reconcileNativeRecord(rec); err != nil {
			s.quarantineNative(rec)
			s.log.Warn("native plugin quarantined", zap.String("plugin_id", rec.ID), zap.Error(err))
		}
	}
}

func (s *Service) reconcileNativeRecord(rec *store.Record) error {
	if !s.canAdmitNative(rec) {
		return ErrNativeApprovalRequired
	}
	alreadyBound := rec.NativeRevision != ""
	if err := s.bindNativeRevision(rec); err != nil {
		return err
	}
	if !alreadyBound {
		if err := s.store.Save(rec); err != nil {
			return err
		}
	}
	s.registry.Add(rec)
	return nil
}

func (s *Service) prepareNativeActivation(rec *store.Record) error {
	if !s.nativeApprovalRequired() {
		return nil
	}
	if err := s.reconcileNativeRecord(rec); err != nil {
		s.quarantineNative(rec)
		return err
	}
	return nil
}

func (s *Service) quarantineNative(rec *store.Record) {
	s.registry.Add(&store.Record{
		Manifest: manifest.Manifest{ID: rec.ID, Version: rec.Version, DisplayName: rec.DisplayName, Categories: []string{}},
		Status:   StatusDisabled, Quarantined: true, PackageSHA256: rec.PackageSHA256,
		InstallationID: rec.InstallationID, AgentToolPolicyVersion: rec.AgentToolPolicyVersion,
		AutoUpdate: rec.AutoUpdate, InstalledAt: rec.InstalledAt, Signed: rec.Signed,
	})
}

// bindNativeRevision resolves activation and recovery through only one
// digest-addressed, host-owned tree. Recovery never reopens the staging path.
func (s *Service) bindNativeRevision(rec *store.Record) error {
	path, err := s.nativeRevisionPath(rec)
	if err != nil {
		return err
	}
	verified, err := s.readNativeManifest(rec, path)
	if err != nil {
		return fmt.Errorf("verify admitted revision: %w", err)
	}
	if verified.ID != rec.ID || verified.Version != rec.Version || !verified.IsManaged() {
		return ErrNativeApprovalRequired
	}
	rec.Manifest = *verified
	rec.InstallPath = path
	rec.NativeRevision = rec.PackageSHA256
	return nil
}

func (s *Service) readNativeManifest(rec *store.Record, target string) (*manifest.Manifest, error) {
	if rec.NativeRevision != "" {
		if rec.NativeRevision != rec.PackageSHA256 {
			return nil, ErrNativeApprovalRequired
		}
		return pkgtar.VerifyResident(target, rec.ChecksumsSHA256)
	}
	source := filepath.Join(s.pluginsDir, rec.ID, rec.Version)
	if filepath.Clean(rec.InstallPath) != source {
		return nil, ErrNativeApprovalRequired
	}
	return stageNativeRevision(source, target, rec.ChecksumsSHA256)
}

func (s *Service) nativeRevisionPath(rec *store.Record) (string, error) {
	if !filepath.IsLocal(rec.ID) || filepath.Base(rec.ID) != rec.ID || len(rec.PackageSHA256) != 64 {
		return "", ErrNativeApprovalRequired
	}
	if _, err := hex.DecodeString(rec.PackageSHA256); err != nil {
		return "", ErrNativeApprovalRequired
	}
	return filepath.Join(s.pluginsDir, nativeRevisionsDir, rec.ID, rec.PackageSHA256), nil
}

func stageNativeRevision(source, target, checksums string) (*manifest.Manifest, error) {
	if _, err := os.Lstat(target); err == nil {
		return pkgtar.VerifyResident(target, checksums)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if _, err := pkgtar.VerifyResident(source, checksums); err != nil {
		return nil, err
	}
	sourceRoot, err := os.OpenRoot(source)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sourceRoot.Close() }()
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(parent, ".stage-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := os.CopyFS(stage, sourceRoot.FS()); err != nil {
		return nil, err
	}
	verified, err := pkgtar.VerifyResident(stage, checksums)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(stage, target); err != nil {
		return nil, err
	}
	return verified, nil
}

func (s *Service) approveNativePackage(ctx context.Context, id, digest, installationRevision string) (*store.Record, error) {
	if !s.nativeApprovalRequired() || digest == "" || installationRevision == "" {
		return nil, ErrNativeApprovalRequired
	}
	s.agentToolInstallMu.Lock()
	defer s.agentToolInstallMu.Unlock()
	lifecycle := s.lifecycleLocks.lockFor(id)
	lifecycle.Lock()
	defer lifecycle.Unlock()
	formatter := s.formatterLifecycleLock(id)
	formatter.Lock()
	defer formatter.Unlock()
	dispatch := s.dispatchLocks.lockFor(id)
	dispatch.Lock()
	defer dispatch.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rec, err := s.store.Get(id)
	if err != nil {
		return nil, err
	}
	if rec.PackageSHA256 != digest || rec.AgentToolPolicyVersion != installationRevision {
		return nil, ErrNativeApprovalRequired
	}
	active, ok := s.registry.Get(id)
	if !ok || !active.Quarantined {
		return nil, ErrNativeApprovalRequired
	}
	if err := s.bindNativeRevision(rec); err != nil {
		return nil, err
	}
	if err := s.ensureOwnershipAvailable(&rec.Manifest); err != nil {
		return nil, err
	}
	rec.NativeOperatorApproved = true
	rec.Status = StatusDisabled
	if err := s.store.Save(rec); err != nil {
		return nil, err
	}
	s.registry.Add(rec)
	if err := s.activateBoundRecord(rec); err != nil {
		return nil, err
	}
	s.notifyDeliverer()
	s.notifyAgentToolCatalogChanged()
	return s.Get(id)
}
