package remotemachines

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"go.uber.org/zap"
)

var (
	// ErrClaimRejected covers unknown, inactive, and wrong-secret claims alike.
	ErrClaimRejected = errors.New(wire.RejectedCode)
	ErrClaimConflict = errors.New("remote_machines_claim_conflict")
	ErrRateLimited   = errors.New("remote_machines_rate_limited")
)

const (
	maxHostnameLength   = 255
	maxLocalUserLength  = 128
	maxProjectDirLength = 4096
	maxVersionLength    = 64
	maxSecretLength     = 64
)

type claimOutcome string

const (
	claimAccepted    claimOutcome = "accepted"
	claimDuplicate   claimOutcome = "duplicate"
	claimRejected    claimOutcome = "rejected"
	claimRateLimited claimOutcome = "rate_limited"
)

func validateClaim(req *wire.ClaimRequest) error {
	if _, err := uuid.Parse(req.ClaimID); err != nil {
		return ErrInvalid
	}
	if _, err := wire.DecodePublicKey(req.PublicKey); err != nil {
		return ErrInvalid
	}
	if !wire.IsSupportedPlatform(req.OS, req.Arch) || !validCode(req.Code) || len(req.Secret) > maxSecretLength {
		return ErrInvalid
	}
	limits := []struct {
		value string
		max   int
	}{{req.Hostname, maxHostnameLength}, {req.LocalUser, maxLocalUserLength}, {req.ProjectDir, maxProjectDirLength}, {req.HelperVersion, maxVersionLength}}
	for _, l := range limits {
		if !utf8.ValidString(l.value) || len(l.value) > l.max {
			return ErrInvalid
		}
	}
	return nil
}

// Claim records one machine's enrollment request. Every refused claim returns
// ErrClaimRejected, writes nothing, publishes nothing, and counts toward the
// rate limit. A retry with the same claim ID and key returns the same receipt.
func (s *Service) Claim(ctx context.Context, source string, req wire.ClaimRequest) (wire.ClaimResponse, error) {
	req.Code = normalizeCode(req.Code)
	if s.limiter.blocked(source, req.Code) {
		s.logClaim(claimRateLimited, source, "", "")
		return wire.ClaimResponse{}, ErrRateLimited
	}
	if err := validateClaim(&req); err != nil {
		s.limiter.reject(source, req.Code)
		s.logClaim(claimRejected, source, "", "")
		return wire.ClaimResponse{}, err
	}
	resp, outcome, err := s.recordClaim(ctx, req)
	switch {
	case errors.Is(err, ErrClaimRejected):
		s.limiter.reject(source, req.Code)
		s.logClaim(claimRejected, source, "", "")
		return wire.ClaimResponse{}, err
	case err != nil:
		return wire.ClaimResponse{}, err
	}
	s.logClaim(outcome, source, resp.MachineID, resp.Fingerprint)
	if outcome == claimAccepted {
		s.changed(ctx)
	}
	return resp, nil
}

func (s *Service) logClaim(outcome claimOutcome, source, machineID, fingerprint string) {
	if outcome == claimRejected || outcome == claimRateLimited {
		s.log.Debug("remote machine claim refused", zap.String("outcome", string(outcome)), zap.String("source", source))
		return
	}
	s.log.Info("remote machine claim", zap.String("outcome", string(outcome)), zap.String("machine_id", machineID), zap.String("fingerprint", fingerprint))
}

func (s *Service) recordClaim(ctx context.Context, req wire.ClaimRequest) (wire.ClaimResponse, claimOutcome, error) {
	public, _ := wire.DecodePublicKey(req.PublicKey)
	var resp wire.ClaimResponse
	outcome := claimDuplicate
	err := s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		link, found, err := linkByLiveCode(ctx, tx, req.Code)
		if err != nil {
			return err
		}
		if !found || !link.active(s.now()) {
			return ErrClaimRejected
		}
		secret, err := s.store.openSecret(link.SecretSealed)
		if err != nil {
			return fmt.Errorf("link %s: %w", link.ID, err)
		}
		if !secretMatches(secret, req.Secret) {
			return ErrClaimRejected
		}
		now, active, err := lockActiveLink(ctx, tx, link.ID, s.now)
		if err != nil {
			return err
		}
		if !active {
			return ErrClaimRejected
		}
		row := machineRow{
			ID: uuid.NewString(), LinkID: link.ID, ClaimID: req.ClaimID, PublicKey: req.PublicKey,
			Fingerprint: wire.Fingerprint(public), Hostname: req.Hostname, OS: req.OS, Arch: req.Arch,
			LocalUser: req.LocalUser, ProjectDir: req.ProjectDir, HelperVersion: req.HelperVersion,
			Status: StatusPending, CreatedAt: now.UnixMilli(),
		}
		inserted, err := insertMachineIfAbsent(ctx, tx, row)
		if err != nil {
			return err
		}
		if inserted {
			outcome = claimAccepted
		}
		existing, err := machineByClaim(ctx, tx, req.ClaimID)
		if errors.Is(err, ErrNotFound) || (err == nil && (existing.PublicKey != req.PublicKey || existing.LinkID != link.ID)) {
			return ErrClaimConflict
		}
		if err != nil {
			return err
		}
		// A retry gets the same receipt as the first claim. The decision is
		// told only over the signed control connection.
		resp = wire.ClaimResponse{MachineID: existing.ID, Fingerprint: existing.Fingerprint, State: StatusPending, ControlURL: link.ControlURL}
		return nil
	})
	return resp, outcome, err
}

// insertMachineIfAbsent ignores any unique conflict (claim ID or public key);
// the caller then reads by claim ID to tell a retry from a conflict.
func insertMachineIfAbsent(ctx context.Context, tx *sqlx.Tx, r machineRow) (bool, error) {
	res, err := tx.NamedExecContext(ctx, `INSERT INTO remote_machines
		(id, link_id, claim_id, public_key, fingerprint, hostname, os, arch, local_user, project_dir, helper_version, status, created_at)
		VALUES (:id, :link_id, :claim_id, :public_key, :fingerprint, :hostname, :os, :arch, :local_user, :project_dir, :helper_version, :status, :created_at)
		ON CONFLICT DO NOTHING`, r)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func machineByClaim(ctx context.Context, tx *sqlx.Tx, claimID string) (machineWithLink, error) {
	var r machineWithLink
	err := tx.GetContext(ctx, &r, tx.Rebind(machineSelect+` WHERE m.claim_id=?`), claimID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}
