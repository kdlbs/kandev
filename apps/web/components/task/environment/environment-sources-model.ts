import type { ProfileEnvVar, Repository, RepositorySecretBinding } from "@/lib/types/http";
import type { SecretListItem, SecretScope } from "@/lib/types/http-secrets";
import type {
  TaskEnvironmentConflict,
  TaskEnvironmentConflictOrigin,
  TaskEnvironmentSource,
  TaskEnvironmentSourceDisposition,
} from "@/lib/types/task-environment";

export type SecretMetadataStatus = "loading" | "ready" | "not_visible";

/** One attached repository as the environment panel needs it. */
export type EnvironmentRepositoryRoot = {
  repositoryId: string;
  repositoryName: string;
};

export type BindingRow = {
  key: string;
  secretId: string;
  secretName?: string;
  scope?: SecretScope;
  ownerKind?: SecretListItem["owner_kind"];
  missing: boolean;
  referenceStatus: SecretMetadataStatus | "missing";
  conflict?: TaskEnvironmentConflictOrigin[];
  disposition?: TaskEnvironmentSourceDisposition;
};

export type RepositoryBindingGroup = {
  repositoryId: string;
  repositoryName: string;
  /** True when repository data is not loaded or not visible to the user. */
  unavailable: boolean;
  status: "loading" | "ready" | "unavailable";
  bindings: RepositorySecretBinding[];
  rows: BindingRow[];
};

export type ProfileRow = {
  key: string;
  source: "literal" | "secret" | "workspace_slot";
  secretName?: string;
  secretStatus?: SecretMetadataStatus | "missing";
  conflict?: TaskEnvironmentConflictOrigin[];
  disposition?: TaskEnvironmentSourceDisposition;
};

function conflictFor(
  conflicts: TaskEnvironmentConflict[],
  key: string,
  matches: (origin: TaskEnvironmentConflictOrigin) => boolean,
): TaskEnvironmentConflictOrigin[] | undefined {
  const conflict = conflicts.find((candidate) => candidate.key === key);
  if (!conflict || !conflict.origins.some(matches)) return undefined;
  return conflict.origins;
}

function dispositionFor(
  sources: TaskEnvironmentSource[],
  key: string,
  matches: (origin: TaskEnvironmentConflictOrigin) => boolean,
): TaskEnvironmentSourceDisposition | undefined {
  return sources.find((source) => source.key === key && matches(source.origin))?.disposition;
}

function conflictsFromSources(
  sources: TaskEnvironmentSource[],
  key: string,
  matches: (origin: TaskEnvironmentConflictOrigin) => boolean,
): TaskEnvironmentConflictOrigin[] | undefined {
  const origins = sources
    .filter(
      (source) =>
        source.key === key && source.disposition === "conflicting" && matches(source.origin),
    )
    .map((source) => source.origin);
  return origins.length > 0 ? origins : undefined;
}

function uniqueRoots(roots: EnvironmentRepositoryRoot[]): EnvironmentRepositoryRoot[] {
  const seen = new Set<string>();
  return roots.filter((root) => {
    if (seen.has(root.repositoryId)) return false;
    seen.add(root.repositoryId);
    return true;
  });
}

function repositoryGroupStatus(
  repository: Repository | undefined,
  repositoriesLoaded: boolean,
): RepositoryBindingGroup["status"] {
  if (repository) return "ready";
  return repositoriesLoaded ? "unavailable" : "loading";
}

function secretReferenceStatus(
  secret: SecretListItem | undefined,
  secretStatus: SecretMetadataStatus,
): BindingRow["referenceStatus"] {
  if (secret) return "ready";
  return secretStatus === "ready" ? "missing" : secretStatus;
}

type RepositoryBindingGroupOptions = {
  secretStatus?: SecretMetadataStatus;
  repositoriesLoaded?: boolean;
  sources?: TaskEnvironmentSource[];
};

/** Repository bindings of every attached repository, in attachment order. */
export function buildRepositoryBindingGroups(
  roots: EnvironmentRepositoryRoot[],
  repositories: Repository[],
  secrets: SecretListItem[],
  conflicts: TaskEnvironmentConflict[],
  options: RepositoryBindingGroupOptions = {},
): RepositoryBindingGroup[] {
  const { secretStatus = "ready", repositoriesLoaded = true, sources = [] } = options;
  const secretsById = new Map(secrets.map((secret) => [secret.id, secret]));
  return uniqueRoots(roots).map((root) => {
    const repository = repositories.find((candidate) => candidate.id === root.repositoryId);
    const status = repositoryGroupStatus(repository, repositoriesLoaded);
    const bindings = repository?.secret_bindings ?? [];
    const rows = bindings.map((binding): BindingRow => {
      const secret = secretsById.get(binding.secret_id);
      const matches = (origin: TaskEnvironmentConflictOrigin) =>
        origin.kind === "repository" && origin.name === root.repositoryName;
      const conflict =
        conflictFor(conflicts, binding.key, matches) ??
        conflictsFromSources(sources, binding.key, matches);
      const disposition = dispositionFor(sources, binding.key, matches);
      return {
        key: binding.key,
        secretId: binding.secret_id,
        secretName: secret?.name,
        scope: secret?.scope,
        ownerKind: secret?.owner_kind,
        missing: !secret && secretStatus === "ready",
        referenceStatus: secretReferenceStatus(secret, secretStatus),
        ...(conflict ? { conflict } : {}),
        ...(disposition ? { disposition } : {}),
      };
    });
    return {
      repositoryId: root.repositoryId,
      repositoryName: repository?.name ?? root.repositoryName,
      unavailable: status !== "ready",
      status,
      bindings,
      rows,
    };
  });
}

type ProfileRowsOptions = {
  secretStatus?: SecretMetadataStatus;
  sources?: TaskEnvironmentSource[];
};

/** Read-only rows for executor or agent profile environment entries. */
export function buildProfileRows(
  envVars: ProfileEnvVar[],
  secrets: SecretListItem[],
  conflicts: TaskEnvironmentConflict[],
  origin: "executor_profile" | "agent_profile",
  options: ProfileRowsOptions = {},
): ProfileRow[] {
  const { secretStatus = "ready", sources = [] } = options;
  const secretsById = new Map(secrets.map((secret) => [secret.id, secret]));
  return envVars.map((envVar): ProfileRow => {
    const matches = (candidate: TaskEnvironmentConflictOrigin) => candidate.kind === origin;
    const conflict =
      conflictFor(conflicts, envVar.key, matches) ??
      conflictsFromSources(sources, envVar.key, matches);
    const disposition = dispositionFor(sources, envVar.key, matches);
    const base = {
      key: envVar.key,
      ...(conflict ? { conflict } : {}),
      ...(disposition ? { disposition } : {}),
    };
    if (envVar.secret_id) {
      const secret = secretsById.get(envVar.secret_id);
      return {
        ...base,
        source: "secret",
        ...(secret?.name ? { secretName: secret.name } : {}),
        secretStatus: secretReferenceStatus(secret, secretStatus),
      };
    }
    if (envVar.workspace_secret_slot_id) return { ...base, source: "workspace_slot" };
    return { ...base, source: "literal" };
  });
}
