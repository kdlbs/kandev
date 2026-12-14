package storeconformance

import (
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	testconformance "github.com/kdlbs/kandev/apps/backend/internal/testutil/storeconformance"
)

func orgSecretStore(s testconformance.ScenarioContext) (secrets.OrgSecretStore, error) {
	store, err := secretFactory(s)
	if err != nil {
		return nil, err
	}
	return store.(secrets.OrgSecretStore), nil
}
func orgSecretAction() apiAction {
	action := apiAction{name: "org-secrets"}
	action.create = func(s testconformance.ScenarioContext, id string) (any, error) {
		store, err := orgSecretStore(s)
		if err != nil {
			return nil, err
		}
		v := &secrets.SecretWithValue{Secret: secrets.Secret{ID: id, Name: "org-" + id, Scope: secrets.ScopeGlobal, OwnerKind: secrets.OwnerKindOrg, OrgID: "conformance-org", AccessPolicy: secrets.AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"conformance-workspace"}}, Value: "synthetic-org-value"}
		if err = store.CreateOrg(s.Context, v); err != nil {
			return nil, err
		}
		return &v.Secret, nil
	}
	action.read = func(s testconformance.ScenarioContext, id string) (any, error) {
		store, err := orgSecretStore(s)
		if err != nil {
			return nil, err
		}
		return store.GetOrg(s.Context, id, "conformance-org")
	}
	action.update = func(s testconformance.ScenarioContext, id string, _ any) error {
		store, err := orgSecretStore(s)
		if err != nil {
			return err
		}
		name := "updated-org-" + id
		_, err = store.UpdateOrg(s.Context, id, "conformance-org", &secrets.UpdateSecretRequest{Name: &name}, nil)
		return err
	}
	action.delete = func(s testconformance.ScenarioContext, id string) error {
		store, err := orgSecretStore(s)
		if err != nil {
			return err
		}
		return store.DeleteOrg(s.Context, id, "conformance-org")
	}
	action.conflict = func(s testconformance.ScenarioContext, id string, _ any) error {
		if _, err := action.create(s, id); err == nil {
			return fmt.Errorf("duplicate org secret succeeded")
		}
		return nil
	}
	action.transaction = func(s testconformance.ScenarioContext, id string) error { return transactionAPICheck(action, s, id) }
	return action
}
