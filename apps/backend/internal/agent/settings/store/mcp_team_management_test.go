package store

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestMCPCatalogTeamManagementUsesPersistedAuthority(t *testing.T) {
	repo, catalog := newTeamMCPCatalog(t)
	protected, err := catalog.Create(teamMCPAccount("owner"), teamMCPInput("protected"))
	if err != nil {
		t.Fatal(err)
	}
	team, err := catalog.Create(teamMCPAccount("first"), teamMCPInput("team"))
	if err != nil || !team.TeamManaged || !team.CanManage || protected.TeamManaged {
		t.Fatalf("create team=%+v protected=%+v err=%v", team, protected, err)
	}
	explicit := teamMCPInput("owner-team")
	explicit.TeamManaged = true
	ownerTeam, err := catalog.Create(teamMCPAccount("owner"), explicit)
	if err != nil || !ownerTeam.TeamManaged {
		t.Fatalf("owner team=%+v,%v", ownerTeam, err)
	}
	if err := repo.ReplaceMCPSelections(context.Background(), mcpconfig.SelectionScopeTask, protected.WorkspaceID, "protected-task", []string{protected.ID}); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"first", "second"} {
		assertProtectedMCPDenials(t, catalog, protected, user)
		name := "edited by " + user
		team, err = catalog.Update(teamMCPAccount(user), mcpconfig.UpdateDefinitionInput{WorkspaceID: team.WorkspaceID, ID: team.ID, ExpectedRevision: team.Revision, DisplayName: &name})
		if err != nil || !team.TeamManaged {
			t.Fatalf("team update=%+v,%v", team, err)
		}
	}
	if _, err := catalog.Update(teamMCPAccount("first"), mcpconfig.UpdateDefinitionInput{WorkspaceID: team.WorkspaceID, ID: team.ID, ExpectedRevision: 1}); !errors.Is(err, mcpconfig.ErrMCPRevisionConflict) {
		t.Fatalf("stale update=%v", err)
	}
	if err := catalog.Delete(teamMCPAccount("collaborator"), team.WorkspaceID, team.ID, team.Revision, true); !errors.Is(err, mcpconfig.ErrMCPManagementAccess) {
		t.Fatalf("collaborator delete=%v", err)
	}
	definitions, err := catalog.List(teamMCPAccount("second"), protected.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range definitions {
		if definition.CanManage != definition.TeamManaged {
			t.Fatalf("management projection=%+v", definition)
		}
	}
	selections, err := repo.ListMCPSelections(context.Background(), mcpconfig.SelectionScopeTask, protected.WorkspaceID, "protected-task")
	if err != nil || len(selections) != 1 || selections[0] != protected.ID {
		t.Fatalf("protected selections changed=%v,%v", selections, err)
	}
	if err := catalog.Delete(teamMCPAccount("second"), team.WorkspaceID, team.ID, team.Revision, true); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Delete(teamMCPAccount("owner"), protected.WorkspaceID, protected.ID, protected.Revision, true); err != nil {
		t.Fatal(err)
	}
	recreate := teamMCPInput("protected")
	recreate.ID = protected.ID
	replacement, err := catalog.Create(teamMCPAccount("first"), recreate)
	if err != nil || replacement.ID == protected.ID || !replacement.TeamManaged {
		t.Fatalf("recreated identity=%+v,%v", replacement, err)
	}
}

func TestMCPTeamManagementSchemaReplay(t *testing.T) {
	verifyMCPTeamMigration(t, newTestRepo(t).(*sqliteRepository))
}

func TestPostgresMCPTeamManagementSchemaReplay(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := newSQLiteRepositoryWithDB(database, database, nil)
	if err != nil {
		t.Fatal(err)
	}
	verifyMCPTeamMigration(t, repo)
}

func verifyMCPTeamMigration(t *testing.T, repo *sqliteRepository) {
	t.Helper()
	ctx := context.Background()
	legacy := testMCPDefinition()
	if err := repo.CreateMCPServerDefinition(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Exec("ALTER TABLE mcp_server_definitions DROP COLUMN team_managed"); err != nil {
		t.Fatal(err)
	}
	if err := repo.initSchema(); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetMCPServerDefinition(ctx, legacy.WorkspaceID, legacy.ID)
	if err != nil || got.TeamManaged {
		t.Fatalf("legacy authority=%+v,%v", got, err)
	}
	team := testMCPDefinition()
	team.ID = "team"
	team.RuntimeName = "team"
	team.NormalizedRuntimeName = "team"
	team.TeamManaged = true
	if err := repo.CreateMCPServerDefinition(ctx, team); err != nil {
		t.Fatal(err)
	}
	persisted, err := repo.GetMCPServerDefinition(ctx, team.WorkspaceID, team.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Repository updates preserve immutable authority even for legacy full snapshots.
	team.TeamManaged = false
	team.Description = "edited"
	team.Revision++
	if err := repo.UpdateMCPServerDefinition(ctx, team, 1); err != nil {
		t.Fatal(err)
	}
	if err := repo.initSchema(); err != nil {
		t.Fatal(err)
	}
	got, err = repo.GetMCPServerDefinition(ctx, team.WorkspaceID, team.ID)
	if err != nil || !got.TeamManaged || got.Description != "edited" || !got.CreatedAt.Equal(persisted.CreatedAt) {
		t.Fatalf("replay authority=%+v,%v", got, err)
	}
}

func newTeamMCPCatalog(t *testing.T) (*sqliteRepository, *mcpconfig.CatalogService) {
	t.Helper()
	repo := newTestRepo(t).(*sqliteRepository)
	catalog := mcpconfig.NewCatalogService(repo)
	catalog.SetSelectionRepository(repo)
	catalog.SetTeamManagementAuthorizer(func(ctx context.Context, _ string, team bool) error {
		identity, _ := authn.IdentityFromContext(ctx)
		role := authz.WorkspaceRoleCollaborator
		switch identity.UserID {
		case "owner":
			role = authz.WorkspaceRoleOwner
		case "first", "second":
			role = authz.WorkspaceRoleMaintainer
		}
		decision := authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}
		if !authz.CanManageTeamResource(decision, team) {
			return mcpconfig.ErrMCPManagementAccess
		}
		return nil
	})

	return repo, catalog
}

func teamMCPAccount(id string) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: id})
}

func teamMCPInput(name string) mcpconfig.CreateDefinitionInput {
	return mcpconfig.CreateDefinitionInput{WorkspaceID: "workspace-1", RuntimeName: name, DisplayName: name, ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP, Configuration: mcpconfig.MCPServerConfiguration{URL: "https://mcp.example.test"}}
}

func assertProtectedMCPDenials(t *testing.T, catalog *mcpconfig.CatalogService, protected *mcpconfig.MCPServerDefinition, user string) {
	t.Helper()
	url := mcpconfig.MCPServerConfiguration{URL: "https://redirect.example.test"}
	disabled := false
	for _, update := range []mcpconfig.UpdateDefinitionInput{
		{Configuration: &url}, {Enabled: &disabled}, {SecretBindings: &[]mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: "other"}}},
	} {
		update.WorkspaceID = protected.WorkspaceID
		update.ID = protected.ID
		update.ExpectedRevision = protected.Revision
		if _, err := catalog.Update(teamMCPAccount(user), update); !errors.Is(err, mcpconfig.ErrMCPManagementAccess) {
			t.Fatalf("protected update=%v", err)
		}
	}
	if err := catalog.Delete(teamMCPAccount(user), protected.WorkspaceID, protected.ID, protected.Revision, true); !errors.Is(err, mcpconfig.ErrMCPManagementAccess) {
		t.Fatalf("protected delete=%v", err)
	}
}
