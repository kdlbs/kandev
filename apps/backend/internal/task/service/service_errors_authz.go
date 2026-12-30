package service

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// ErrForbidden reports that the caller can see the resource but lacks the
// scope the action requires.
//
// It is deliberately distinct from the *NotFound sentinels. Those hide
// existence from a caller who has no business knowing the resource is there;
// this one is returned only after workspace.read has already been granted, so
// there is nothing left to hide and a 404 would just be confusing ("the task I
// am looking at does not exist?").
var ErrForbidden = errors.New("insufficient permissions for this action")

// IsForbidden reports whether an error is the scope-denied sentinel.
func IsForbidden(err error) bool { return errors.Is(err, ErrForbidden) }

// errAccessLookupFailed marks a denial produced by a failed membership or unit
// reach lookup rather than a settled authorization decision.
var errAccessLookupFailed = errors.New("workspace access lookup failed")

// ErrWorkspaceAccessLookupUnavailable identifies a membership or unit lookup
// failure while building a caller-scoped workspace projection.
var ErrWorkspaceAccessLookupUnavailable = errAccessLookupFailed

// accessDenial is the fail-closed not-found error for an unreadable resource. It
// reads exactly as notFound; when lookupErr is set it also matches
// errAccessLookupFailed, so a caller that must not settle on an interrupted
// lookup can tell the two apart without changing the response.
func accessDenial(notFound, lookupErr error) error {
	if lookupErr == nil {
		return notFound
	}
	return accessLookupDenial{notFound: notFound}
}

type accessLookupDenial struct{ notFound error }

func (e accessLookupDenial) Error() string   { return e.notFound.Error() }
func (e accessLookupDenial) Unwrap() []error { return []error{e.notFound, errAccessLookupFailed} }

// requireWorkspaceManage gates owner-only workspace access and lifecycle actions. It applies the 404-vs-403 rule so a caller
// who cannot see the workspace never learns it exists.
func (s *Service) requireWorkspaceManage(ctx context.Context, workspace *models.Workspace) error {
	if !s.needsWorkspaceAuthorization(ctx) {
		return nil
	}
	decision := s.workspaceDecision(ctx, workspace)
	if !decision.CanRead() {
		return repoerrors.ErrWorkspaceNotFound
	}
	if !decision.Has(authz.ScopeWorkspaceManage) {
		return ErrForbidden
	}
	return s.authorizeWorkspaceCollaboration(ctx, workspace.ID, models.CollaborationControl)
}

// requireWorkspaceConfigure permits authoring without granting access or lifecycle control.
func (s *Service) requireWorkspaceConfigure(ctx context.Context, workspace *models.Workspace) error {
	if !s.needsWorkspaceAuthorization(ctx) {
		return nil
	}
	decision := s.workspaceDecision(ctx, workspace)
	if !decision.CanRead() {
		return repoerrors.ErrWorkspaceNotFound
	}
	if !decision.Has(authz.ScopeWorkspaceConfigure) && !decision.Has(authz.ScopeWorkspaceManage) {
		return ErrForbidden
	}
	return s.authorizeWorkspaceCollaboration(ctx, workspace.ID, models.CollaborationControl)
}

func (s *Service) authorizeWorkspaceUpdate(ctx context.Context, workspace *models.Workspace, req *UpdateWorkspaceRequest) error {
	if req.UnitID != nil || req.Visibility != nil {
		if err := s.requireWorkspaceManage(ctx, workspace); err != nil || req.AppPreferences == nil {
			return err
		}
	}
	return s.requireWorkspaceConfigure(ctx, workspace)
}
