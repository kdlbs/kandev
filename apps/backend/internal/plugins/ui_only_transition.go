package plugins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"go.uber.org/zap"
)

type uiRequestBody struct {
	Installation, Digest, Operation, Handle string
	Revision                                uint64
}

type uiTrial struct {
	Request        uiRequestBody
	Actor, Session string
	Deadline       time.Time
	Read           bool
}

func (s *Service) parseUIManifest(raw []byte, d *uiDescriptor) (*manifest.Manifest, error) {
	m, err := manifest.Parse(raw)
	if err != nil || m.ValidateUIOnly(s.uiOnly.floor) != nil || m.CheckUIOnlyHost(s.uiHostVersion()) != nil {
		return nil, errUIConflict
	}
	if m.Version != d.Version || m.ID != d.ID || m.MinKandevVersion != d.Minimum || (d.DisplayName != "" && d.DisplayName != m.DisplayName) {
		return nil, errUIConflict
	}
	return m, nil
}

func (s *Service) uiBytes(root *os.Root, d *uiDescriptor) ([]byte, error) {
	if d == nil || s.uiOnly.blocked {
		return nil, errUIConflict
	}
	base := filepath.Join(uiDir, d.ID, "versions")
	version := filepath.Join(base, d.Version)
	for _, name := range []string{base, version, filepath.Join(version, "ui")} {
		fi, err := root.Lstat(name)
		if err != nil || !fi.IsDir() {
			return nil, errUIConflict
		}
	}
	raw, err := uiRead(root, filepath.Join(version, manifestFileName), pkgtar.MaxManifestSize)
	if err != nil || uiHash(raw) != d.ManifestHash {
		return nil, errUIConflict
	}
	m, err := s.parseUIManifest(raw, d)
	if err != nil {
		return nil, err
	}
	data, err := uiRead(root, filepath.Join(version, m.UI.Bundle), pkgtar.MaxPackageBytes)
	if err != nil || uiHash(data) != d.EntryHash {
		return nil, errUIConflict
	}
	return data, nil
}

func (s *Service) reviewedBytes(root *os.Root, r *uiRecord, d *uiDescriptor) ([]byte, error) {
	if d == nil {
		return nil, errUIConflict
	}
	dir := filepath.Join(uiDir, r.ID, "versions", d.Version)
	owner := uiOwned(root, dir, r.Installation, r.ID, d.Version)
	expected := *d
	expected.ApprovedAt = time.Time{}
	expected.ApprovedBy = ""
	if owner == nil || *owner != expected {
		return nil, errUIConflict
	}
	return s.uiBytes(root, d)
}

func (s *Service) uiActive(root *os.Root, r *uiRecord) ([]byte, error) {
	_, denied := s.uiOnly.denied.Load(r.ID)
	if denied || !r.Enabled || r.Removing || r.Current == nil || r.Current.ApprovedBy == "" || r.Current.ApprovedAt.IsZero() || s.uiCollision(r.ID) {
		return nil, errUIConflict
	}
	return s.reviewedBytes(root, r, r.Current)
}

func (r *uiRecord) target(digest string) *uiDescriptor {
	if r.Pending != nil {
		if r.Pending.Digest == digest {
			return r.Pending
		}
		return nil
	}
	if r.Previous != nil && r.Previous.Digest == digest {
		return r.Previous
	}
	if !r.Enabled && r.Current != nil && r.Current.Digest == digest {
		return r.Current
	}
	return nil
}

func (s *Service) uiAdmin(ctx context.Context, a authn.Identity) bool {
	if ctx.Err() != nil || a.UserID == "" || (!a.Synthetic && a.SessionID == "") {
		return false
	}
	if guard := s.ssoControlAuthorityGuard(); guard != nil {
		active, allowed, err := guard(ctx, a)
		if err != nil || active {
			return err == nil && allowed
		}
	}
	return a.IsAdmin()
}

func (s *Service) mutateUI(ctx context.Context, id, action string, q uiRequestBody) (any, error) {
	a, ok := authn.IdentityFromContext(ctx)
	if !ok || !uiID.MatchString(id) || uuid.Validate(q.Operation) != nil {
		return nil, errUIConflict
	}
	lock := s.lifecycleLocks.lockFor(id)
	lock.Lock()
	defer lock.Unlock()
	if !s.uiAdmin(ctx, a) || s.uiCollision(id) {
		return nil, errUIConflict
	}
	root, err := os.OpenRoot(s.pluginsDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	r, err := loadUI(root, id)
	if err != nil || q.Installation != r.Installation || q.Revision != r.Revision || r.Removing && action != uiActionRemove {
		return nil, errUIConflict
	}
	s.log.Info("UI-only operation", zap.String("actor", a.UserID), zap.String("plugin_id", id), zap.String("action", action), zap.Uint64("revision", r.Revision))
	if action == uiActionDisable || action == uiActionRemove || action == uiActionDiscard {
		return r, s.retireUI(ctx, root, r, action, q)
	}
	return s.applyUITrial(root, r, a, action, q)
}

func (s *Service) applyUITrial(root *os.Root, r *uiRecord, a authn.Identity, action string, q uiRequestBody) (any, error) {
	d := r.target(q.Digest)
	if d == nil {
		return nil, errUIConflict
	}
	if _, denied := s.uiOnly.denied.Load(r.ID); denied {
		return nil, errUIConflict
	}
	if action == "trial" || action == "rollback" {
		return s.beginUITrial(root, r, d, a, action, q)
	}
	trial, err := s.takeUITrial(r.ID, a, q)
	if err != nil {
		return nil, err
	}
	if action == "cancel" {
		s.uiOnly.trials.Delete(r.ID)
		return r, nil
	}
	return s.finishUITrial(root, r, d, a, action, q, trial)
}

func (s *Service) beginUITrial(root *os.Root, r *uiRecord, d *uiDescriptor, a authn.Identity, action string, q uiRequestBody) (any, error) {
	if (action == "rollback") != (d == r.Previous) {
		return nil, errUIConflict
	}
	if _, err := s.reviewedBytes(root, r, d); err != nil {
		return nil, err
	}
	q.Handle = uuid.NewString()
	s.uiOnly.trials.Store(r.ID, uiTrial{Request: q, Actor: a.UserID, Session: a.SessionID, Deadline: time.Now().Add(2 * time.Minute)})
	return map[string]string{"Handle": q.Handle}, nil
}

func (s *Service) takeUITrial(id string, a authn.Identity, q uiRequestBody) (uiTrial, error) {
	raw, _ := s.uiOnly.trials.Load(id)
	trial, ok := raw.(uiTrial)
	if ok && !time.Now().Before(trial.Deadline) {
		s.uiOnly.trials.Delete(id)
		return uiTrial{}, errUIConflict
	}
	if !ok || trial.Request != q || trial.Actor != a.UserID || trial.Session != a.SessionID {
		return uiTrial{}, errUIConflict
	}
	return trial, nil
}

func (s *Service) finishUITrial(root *os.Root, r *uiRecord, d *uiDescriptor, a authn.Identity, action string, q uiRequestBody, trial uiTrial) (any, error) {
	data, err := s.reviewedBytes(root, r, d)
	if err != nil {
		return nil, err
	}
	if action == "entry" && !trial.Read {
		trial.Read = true
		s.uiOnly.trials.Store(r.ID, trial)
		return data, nil
	}
	if action != uiActionPromote || !trial.Read {
		return nil, errUIConflict
	}
	s.uiOnly.trials.Delete(r.ID)
	return r, s.promoteUI(root, r, d, a.UserID, q.Operation)
}

func (s *Service) promoteUI(root *os.Root, r *uiRecord, d *uiDescriptor, actor, operation string) error {
	if d != r.Current {
		r.Previous = r.Current
	}
	r.Pending = nil
	r.Current = d
	r.Enabled = true
	d.ApprovedBy, d.ApprovedAt = actor, time.Now().UTC()
	if err := saveUI(root, r, operation, uiActionPromote); err != nil {
		return err
	}
	s.pruneUI(root, r)
	return nil
}

func (s *Service) deleteUIVersion(root *os.Root, r *uiRecord, d *uiDescriptor) error {
	if d == nil {
		return errUIConflict
	}
	dir := filepath.Join(uiDir, r.ID, "versions", d.Version)
	owner := uiOwned(root, dir, r.Installation, r.ID, d.Version)
	expected := *d
	expected.ApprovedAt = time.Time{}
	expected.ApprovedBy = ""
	if owner == nil || *owner != expected {
		return errUIConflict
	}
	return root.RemoveAll(dir)
}

func (s *Service) discardUI(root *os.Root, r *uiRecord, q uiRequestBody) error {
	d := r.Pending
	if d == nil || d.Digest != q.Digest {
		return errUIConflict
	}
	if (r.Current != nil && r.Current.Version == d.Version) || (r.Previous != nil && r.Previous.Version == d.Version) {
		return errUIConflict
	}
	s.uiOnly.trials.Delete(r.ID)
	dir := filepath.Join(uiDir, r.ID, "versions", d.Version)
	if _, err := root.Lstat(dir); !os.IsNotExist(err) {
		if err := s.deleteUIVersion(root, r, d); err != nil {
			return err
		}
	}
	r.Pending = nil
	return saveUI(root, r, q.Operation, uiActionDiscard)
}

func (s *Service) retireUI(ctx context.Context, root *os.Root, r *uiRecord, action string, q uiRequestBody) error {
	if action == uiActionDiscard {
		return s.discardUI(root, r, q)
	}
	target := r.Current
	if target == nil {
		target = r.Pending
	}
	if target != nil && target.Digest != q.Digest {
		return errUIConflict
	}
	s.uiOnly.trials.Delete(r.ID)
	r.Enabled = false
	r.Removing = action == uiActionRemove
	if err := saveUI(root, r, q.Operation, action); err != nil {
		s.uiOnly.denied.Store(r.ID, true)
		return err
	}
	s.uiOnly.denied.Delete(r.ID)
	if !r.Removing {
		return nil
	}
	if err := errors.Join(s.deletePluginSecrets(ctx, r.ID), s.deletePluginUserState(ctx, r.ID)); err != nil {
		return err
	}
	s.deletePluginState(r.ID)
	if err := removeOwnedUI(root, r); err != nil {
		return err
	}
	return finishUIRemoval(root, r.ID)
}
