package sandbox

import (
	contract "github.com/kandev/kandev/internal/common/sandbox"
)

func migrationRequestFixture(source *Revision) PolicyMigrationRequest {
	target := source.Policy
	target.Grants = contract.Grants{}
	target.Sources = nil
	target.PolicyV2 = &contract.PolicyV2{SchemaVersion: contract.PolicySchemaV2, StaticGrants: contract.PermissionsV2{
		Filesystem: source.Policy.Grants.Filesystem, EnvironmentKeys: source.Policy.Grants.EnvironmentKeys, KandevMCP: source.Policy.Grants.KandevMCP,
	}}
	return PolicyMigrationRequest{SourceDigest: source.Digest, ExpectedRevision: source.Number, Policy: target}
}
