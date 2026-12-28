package sqlite

import (
	"context"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/gitlocator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	transferSourceTypeProvider = "provider"
	transferColumnGitHubHost   = "github_host"
	transferColumnGitLabHost   = "host"
	transferColumnProjectPath  = "project_path"
	transferGitHubPathExpr     = "owner || '/' || repo"
)

// transferProviderConnectionRelation stores the provider host a workspace is
// connected to, one row per workspace.
type transferProviderConnectionRelation struct {
	table      string
	provider   string
	hostColumn string
	// usable is an SQL expression for a connection that can issue credentials.
	usable string
}

func (r *Repository) presentTransferProviderConnections(ctx context.Context) ([]transferProviderConnectionRelation, error) {
	var present []transferProviderConnectionRelation
	for _, connection := range []transferProviderConnectionRelation{
		{"github_workspace_connections", models.RemoteContributionProviderGitHub, transferColumnGitHubHost, "status = 'active'"},
		{"gitlab_configs", models.RemoteContributionProviderGitLab, transferColumnGitLabHost, "1 = 1"},
	} {
		ok, err := r.relationHasColumns(ctx, connection.table, "workspace_id", connection.hostColumn)
		if err != nil {
			return nil, err
		}
		if ok {
			present = append(present, connection)
		}
	}
	return present, nil
}

func (r *Repository) readTransferProviderConnections(
	ctx context.Context, q sqlx.QueryerContext, relations []transferProviderConnectionRelation, workspaceID string,
) ([]models.TaskTransferProviderConnection, error) {
	var connections []models.TaskTransferProviderConnection
	for _, relation := range relations {
		var rows []struct {
			Host   string `db:"host"`
			Usable bool   `db:"usable"`
		}
		if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(
			`SELECT `+relation.hostColumn+` AS host, (`+relation.usable+`) AS usable FROM `+relation.table+
				` WHERE workspace_id = ?`), workspaceID); err != nil {
			return nil, err
		}
		for _, row := range rows {
			connections = append(connections, models.TaskTransferProviderConnection{
				Provider: relation.provider, Host: row.Host, Usable: row.Usable})
		}
	}
	return connections, nil
}

// validateTransferProviderRecords requires every provider observation to stay
// valid under its destination registration and connection. A confirmed
// different resource is never remapped. Everything else a person can correct in
// the destination, so it leaves the move retryable.
func validateTransferProviderRecords(
	catalog transferRepositoryCatalog, current *models.TaskTransferRepositorySnapshot, mapping map[string]string,
) error {
	providers := map[string]string{}
	for _, relation := range catalog.remap {
		if relation.providerRecord {
			providers[relation.table] = relation.provider
		}
	}
	registrations := map[string]models.TaskTransferRepositoryRegistration{}
	for _, registration := range append(append([]models.TaskTransferRepositoryRegistration{}, current.Registrations...), current.Candidates...) {
		registrations[registration.ID] = registration
	}
	for _, reference := range current.References {
		provider, observed := providers[reference.Relation]
		if !observed {
			continue
		}
		source := transferObservedRegistration(registrations[reference.RepositoryID], provider)
		destination := transferObservedRegistration(registrations[mapping[reference.RepositoryID]], provider)
		switch models.CompareTaskTransferProviderIdentity(source, destination) {
		case models.TaskTransferIdentityMatch:
		case models.TaskTransferIdentityMismatch:
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "provider resource identity differs in the destination")
		default:
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "provider resource identity is not proved")
		}
		if !transferObservationKeepsPath(reference, source, destination) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "provider record names another repository path")
		}
		if !transferObservationKeepsHost(reference, destination, current.Connections) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "destination is not connected to the provider host")
		}
	}
	for _, observation := range current.UnboundObservations {
		observed := models.TaskTransferRepositoryRegistration{Provider: providers[observation.Relation], ProviderHost: observation.ProviderHost}
		if !transferObservationKeepsHost(observation, observed, current.Connections) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "destination is not connected to the provider host")
		}
	}
	for _, target := range mapping {
		if !transferSelfHostedIsConnected(registrations[target], current.Connections) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "destination is not connected to the provider host")
		}
	}
	return nil
}

// transferSelfHostedIsConnected requires a usable connection for a registration
// that can only be cloned through one. Local checkouts and public hosts need
// none.
func transferSelfHostedIsConnected(
	registration models.TaskTransferRepositoryRegistration, connections []models.TaskTransferProviderConnection,
) bool {
	if registration.SourceType != transferSourceTypeProvider {
		return true
	}
	switch strings.ToLower(registration.Provider) {
	case models.RemoteContributionProviderGitHub, models.RemoteContributionProviderGitLab:
	default:
		return true
	}
	if models.TaskTransferProviderHost(registration.Provider, registration.ProviderHost) ==
		models.TaskTransferProviderHost(registration.Provider, "") {
		return true
	}
	return transferObservationKeepsHost(models.TaskTransferRepositoryReference{}, registration, connections)
}

// transferObservedRegistration completes a registration that names no provider,
// as local checkouts of self-hosted projects do, from its remote URL. A
// registration with an identity of its own is never overridden.
func transferObservedRegistration(
	registration models.TaskTransferRepositoryRegistration, provider string,
) models.TaskTransferRepositoryRegistration {
	if registration.Provider != "" || registration.ProviderRepoID != "" || registration.ProviderName != "" {
		return registration
	}
	origin, path := gitlocator.ParseRemoteIdentity(registration.RemoteURL)
	separator := strings.LastIndex(path, "/")
	if separator <= 0 {
		return registration
	}
	registration.Provider = provider
	registration.ProviderHost = strings.Replace(origin, "ssh://", "https://", 1)
	registration.ProviderOwner, registration.ProviderName = path[:separator], path[separator+1:]
	return registration
}

// transferObservationKeepsPath compares the path a record observes with the
// destination registration. A GitHub pull request can live in another
// repository than its registration, such as the parent of a fork; it keeps
// that relation. GitLab polling requires the registration's own path.
func transferObservationKeepsPath(
	reference models.TaskTransferRepositoryReference, source, destination models.TaskTransferRepositoryRegistration,
) bool {
	if sameTransferProviderPath(reference.ProviderPath, destination) {
		return true
	}
	return strings.EqualFold(source.Provider, models.RemoteContributionProviderGitHub) &&
		!sameTransferProviderPath(reference.ProviderPath, source)
}

func sameTransferProviderPath(path string, registration models.TaskTransferRepositoryRegistration) bool {
	return registration.ProviderOwner != "" && registration.ProviderName != "" &&
		strings.EqualFold(strings.Trim(path, "/"), registration.ProviderOwner+"/"+registration.ProviderName)
}

// transferObservationKeepsHost requires the destination connection to reach the
// provider host of the record. GitHub works without a workspace connection on
// its public host; GitLab always needs one.
func transferObservationKeepsHost(
	reference models.TaskTransferRepositoryReference,
	destination models.TaskTransferRepositoryRegistration,
	connections []models.TaskTransferProviderConnection,
) bool {
	host := models.TaskTransferProviderHost(destination.Provider, destination.ProviderHost)
	if reference.ProviderHost != "" && models.TaskTransferProviderHost(destination.Provider, reference.ProviderHost) != host {
		return false
	}
	for _, connection := range connections {
		if strings.EqualFold(connection.Provider, destination.Provider) {
			return connection.Usable && models.TaskTransferProviderHost(connection.Provider, connection.Host) == host
		}
	}
	return strings.EqualFold(destination.Provider, models.RemoteContributionProviderGitHub) &&
		host == models.TaskTransferProviderHost(destination.Provider, "")
}
