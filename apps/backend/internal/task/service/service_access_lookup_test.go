package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type failingMemberLookup struct {
	repository.WorkspaceRepository
}

func (failingMemberLookup) GetWorkspaceMember(context.Context, string, string) (*models.WorkspaceMember, error) {
	return nil, errors.New("member table unavailable")
}

// A storage failure while resolving member or unit reach still denies the
// task read with the not-found mapping and text, but stays distinguishable
// from a genuine denial for callers that must not treat it as one.
func TestAuthorizeTaskAccessReportsAccessLookupFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		inject func(*Service)
	}{
		{name: "membership lookup", inject: func(s *Service) {
			s.workspaces = failingMemberLookup{WorkspaceRepository: s.workspaces}
		}},
		{name: "unit reach lookup", inject: func(s *Service) {
			s.SetUnitReach(&failingUnitReach{failOn: 1})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, repo := createTestService(t)
			seedTeamWorkspace(t, repo, true)
			tc.inject(svc)

			err := svc.AuthorizeTaskAccess(ctxAsRole("user-bruno", authn.RoleMember), "task-team")

			if !errors.Is(err, repoerrors.ErrTaskNotFound) {
				t.Fatalf("lookup failure must keep the not-found mapping: %v", err)
			}
			if !errors.Is(err, ErrAccessLookupUnavailable) {
				t.Fatalf("lookup failure must be distinguishable from a denial: %v", err)
			}
			if err.Error() != repoerrors.ErrTaskNotFound.Error() {
				t.Fatalf("lookup failure must not add error text: %q", err.Error())
			}
		})
	}
}

func TestAuthorizeTaskAccessDenialIsNotLookupFailure(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedTeamWorkspace(t, repo, false)

	err := svc.AuthorizeTaskAccess(ctxAsRole("user-bruno", authn.RoleMember), "task-team")

	if !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("non-member must be denied as not found: %v", err)
	}
	if errors.Is(err, ErrAccessLookupUnavailable) {
		t.Fatalf("a genuine denial must not report a lookup failure: %v", err)
	}
}
