package secrets

import "context"

func (s *UserVisibleStore) orgStorage() (OrgSecretStore, error) {
	store, ok := s.store.(OrgSecretStore)
	if !ok {
		return nil, ErrNotFound
	}
	return store, nil
}
func (s *UserVisibleStore) CreateOrg(ctx context.Context, v *SecretWithValue, validate ...func(context.Context) error) error {
	if v != nil && IsInternalID(v.ID) {
		return ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return err
	}
	return store.CreateOrg(ctx, v, validate...)
}
func (s *UserVisibleStore) GetOrg(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) (*Secret, error) {
	if IsInternalID(id) {
		return nil, ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return nil, err
	}
	return store.GetOrg(ctx, id, orgID, checks...)
}
func (s *UserVisibleStore) RevealOrg(ctx context.Context, id, orgID string) (string, error) {
	if IsInternalID(id) {
		return "", ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return "", err
	}
	return store.RevealOrg(ctx, id, orgID)
}
func (s *UserVisibleStore) UpdateOrg(ctx context.Context, id, orgID string, req *UpdateSecretRequest, merge func(context.Context, []string) ([]string, error), checks ...func(context.Context, *Secret) error) (*Secret, error) {
	if IsInternalID(id) {
		return nil, ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return nil, err
	}
	return store.UpdateOrg(ctx, id, orgID, req, merge, checks...)
}
func (s *UserVisibleStore) DeleteOrg(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) error {
	if IsInternalID(id) {
		return ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return err
	}
	return store.DeleteOrg(ctx, id, orgID, checks...)
}
func (s *UserVisibleStore) ListOrg(ctx context.Context, orgID string) ([]*SecretListItem, error) {
	store, err := s.orgStorage()
	if err != nil {
		return nil, err
	}
	rows, err := store.ListOrg(ctx, orgID)
	return filterInternalSecretItems(rows), err
}
func (s *UserVisibleStore) AssignOrgSecretsWithoutOrg(ctx context.Context, orgID string) (int64, error) {
	store, err := s.orgStorage()
	if err != nil {
		return 0, err
	}
	return store.AssignOrgSecretsWithoutOrg(ctx, orgID)
}
func (s *UserVisibleStore) DeleteOrgSecrets(ctx context.Context, orgID string) error {
	store, err := s.orgStorage()
	if err != nil {
		return err
	}
	return store.DeleteOrgSecrets(ctx, orgID)
}

func (s *UserVisibleStore) RevealOrgSnapshot(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) (*Secret, string, string, error) {
	if IsInternalID(id) {
		return nil, "", "", ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return nil, "", "", err
	}
	return store.RevealOrgSnapshot(ctx, id, orgID, checks...)
}

func (s *UserVisibleStore) OrgSecretRevision(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) (string, error) {
	if IsInternalID(id) {
		return "", ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return "", err
	}
	return store.OrgSecretRevision(ctx, id, orgID, checks...)
}

func (s *UserVisibleStore) ListOrgUses(ctx context.Context, id, orgID string, limit int) ([]*SharedSecretUse, error) {
	if IsInternalID(id) {
		return nil, ErrNotFound
	}
	store, err := s.orgStorage()
	if err != nil {
		return nil, err
	}
	return store.ListOrgUses(ctx, id, orgID, limit)
}
