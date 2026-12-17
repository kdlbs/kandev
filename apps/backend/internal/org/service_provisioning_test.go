package org

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type provisioningData struct{ DataMigrator }

func (provisioningData) AssignWorkspacesWithoutOrg(context.Context, string) (int64, error) {
	return 0, nil
}

func (provisioningData) DropCrossOrgWorkspaceMembers(context.Context) (int64, error) {
	return 0, nil
}

func (provisioningData) DeleteOrgData(context.Context, string) error { return nil }

type provisioningInvites struct {
	orgID string
	moved int64
}

func (p *provisioningInvites) AssignInvitesWithoutOrg(_ context.Context, orgID string) (int64, error) {
	p.orgID = orgID
	return p.moved, nil
}

type provisioningSecrets struct {
	SecretLifecycle
	deleting func()
}

func (p provisioningSecrets) DeleteOrgSecrets(context.Context, string) error {
	p.deleting()
	return nil
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.4
func TestFirstAdminProvisioningSerializedWithDeletion(t *testing.T) {
	for _, first := range []string{"provision", "delete"} {
		t.Run(first, func(t *testing.T) {
			raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "provision.db"))
			require.NoError(t, err)
			database := sqlx.NewDb(raw, "sqlite3")
			t.Cleanup(func() { require.NoError(t, database.Close()) })
			store, err := NewStore(db.NewPool(database, database))
			require.NoError(t, err)
			accounts, closeAccounts, err := userstore.Provide(database, database)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, closeAccounts()) })
			log, err := logger.NewFromZap(zap.NewNop())
			require.NoError(t, err)
			service := NewService(store, accounts, provisioningData{}, true, log)
			_, err = service.Create(t.Context(), "Kept", "kept")
			require.NoError(t, err)
			doomed, err := service.Create(t.Context(), "Doomed", "doomed")
			require.NoError(t, err)
			synctest.Test(t, func(t *testing.T) {
				entered := make(chan struct{})
				release := make(chan struct{})
				var once sync.Once
				unblock := func() { once.Do(func() { close(release) }) }
				defer unblock()
				provisioned := make(chan struct{}, 1)
				deleting := make(chan struct{}, 1)
				service.SetFirstAdminCreator(func(ctx context.Context, orgID, _, _, _ string) error {
					if first == "provision" {
						close(entered)
						<-release
					}
					provisioned <- struct{}{}
					return accounts.CreateUser(ctx, &usermodels.User{ID: "new-admin", Email: "admin@test.invalid", Role: "admin", Status: "active", OrgID: orgID})
				})
				service.SetSecretLifecycle(provisioningSecrets{deleting: func() {
					deleting <- struct{}{}
					if first == "delete" {
						close(entered)
						<-release
					}
				}})
				createDone, deleteDone := make(chan error, 1), make(chan error, 1)
				create := func() {
					createDone <- service.CreateFirstAdmin(t.Context(), doomed.ID, "admin@test.invalid", "", "Admin")
				}
				remove := func() { deleteDone <- service.Delete(t.Context(), doomed.ID, doomed.Slug) }
				if first == "provision" {
					go create()
				} else {
					go remove()
				}
				<-entered
				if first == "provision" {
					go remove()
				} else {
					go create()
				}
				synctest.Wait()
				if first == "provision" {
					require.Empty(t, deleting, "deletion must wait for admitted provisioning")
				} else {
					require.Empty(t, provisioned, "provisioning must wait until deletion removes the org")
				}
				unblock()
				createErr, deleteErr := <-createDone, <-deleteDone
				require.NoError(t, deleteErr)
				if first == "provision" {
					require.NoError(t, createErr)
				} else {
					require.ErrorIs(t, createErr, ErrOrgNotFound)
				}
				_, err := accounts.GetUser(t.Context(), "new-admin")
				require.Error(t, err, "deletion must not leave a late active administrator")
			})
		})
	}
}

func TestEnsureDefaultOrgAssignsUnscopedInvites(t *testing.T) {
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "invite-migration.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	store, err := NewStore(db.NewPool(database, database))
	require.NoError(t, err)
	accounts, closeAccounts, err := userstore.Provide(database, database)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeAccounts()) })
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	service := NewService(store, accounts, provisioningData{}, true, log)
	invites := &provisioningInvites{moved: 2}
	service.SetInviteLifecycle(invites)

	defaultOrg, err := service.EnsureDefaultOrg(t.Context(), "Default organization")
	require.NoError(t, err)
	require.NotNil(t, defaultOrg)
	require.Equal(t, defaultOrg.ID, invites.orgID)
}
