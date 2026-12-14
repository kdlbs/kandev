package storeconformance

import (
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	testconformance "github.com/kdlbs/kandev/apps/backend/internal/testutil/storeconformance"
)

const profileBindingKind = "agent"

func profileBindingRepo(s testconformance.ScenarioContext) *tasksqlite.Repository {
	return tasksqlite.NewWithInitializedDB(s.DB, s.DB, nil)
}

func profileBindingAction() apiAction {
	action := apiAction{name: "workspace-profile-secret-bindings"}
	action.create = func(s testconformance.ScenarioContext, id string) (any, error) {
		repo := profileBindingRepo(s)
		if _, err := repo.GetWorkspace(s.Context, id); err != nil {
			if err := repo.CreateWorkspace(s.Context, &models.Workspace{ID: id, Name: id}); err != nil {
				return nil, err
			}
		}
		rows, err := repo.PatchProfileSecretBindings(s.Context, id, []models.ProfileSecretBindingPatch{{SlotID: id, ProfileKind: profileBindingKind, ProfileID: id, SecretID: "synthetic-secret"}})
		if err != nil {
			return nil, err
		}
		return &rows[0], nil
	}
	action.read = func(s testconformance.ScenarioContext, id string) (any, error) {
		return profileBindingRepo(s).GetProfileSecretBinding(s.Context, id, id)
	}
	action.update = func(s testconformance.ScenarioContext, id string, record any) error {
		before := record.(*models.ProfileSecretBinding)
		_, err := profileBindingRepo(s).PatchProfileSecretBindings(s.Context, id, []models.ProfileSecretBindingPatch{{SlotID: id, ProfileKind: profileBindingKind, ProfileID: id, SecretID: "replacement-secret", ExpectedRevision: before.Revision}})
		return err
	}
	action.assertUpdated = func(before, after any, _ string) error {
		old, current := before.(*models.ProfileSecretBinding), after.(*models.ProfileSecretBinding)
		if current.SecretID != "replacement-secret" || current.Revision != old.Revision+1 {
			return fmt.Errorf("binding replacement did not advance revision")
		}
		return nil
	}
	action.delete = func(s testconformance.ScenarioContext, id string) error {
		return profileBindingRepo(s).DeleteProfileSecretBindingsByProfile(s.Context, profileBindingKind, id)
	}
	action.assertDeleted = func(s testconformance.ScenarioContext, id string, _ any) error {
		row, err := profileBindingRepo(s).GetProfileSecretBinding(s.Context, id, id)
		if err != nil {
			return err
		}
		if row != nil {
			return fmt.Errorf("binding retained after profile deletion")
		}
		return nil
	}
	action.conflict = func(s testconformance.ScenarioContext, id string, _ any) error {
		if _, err := action.create(s, id); !errors.Is(err, models.ErrProfileSecretBindingConflict) {
			return fmt.Errorf("expected stale binding conflict, got %v", err)
		}
		return nil
	}
	action.transaction = func(s testconformance.ScenarioContext, id string) error { return transactionAPICheck(action, s, id) }
	return action
}
