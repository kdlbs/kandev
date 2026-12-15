import type { ProfileEnvVar, Repository, RepositorySecretBinding } from "@/lib/types/http";
import type { SecretListItem, SecretScope } from "@/lib/types/http-secrets";
import type {
  EnvFile,
  EnvFileKind,
  TaskEnvironmentConflict,
  TaskEnvironmentConflictOrigin,
} from "@/lib/types/task-environment";

/** One attached repository as the environment panel needs it. */
export type EnvironmentRepositoryRoot = {
  repositoryId: string;
  repositoryName: string;
  /** Repository name agentctl uses for multi-repository workspaces. */
  trackerName: string;
};

export type BindingRow = {
  key: string;
  secretId: string;
  secretName?: string;
  scope?: SecretScope;
  ownerKind?: SecretListItem["owner_kind"];
  missing: boolean;
  conflict?: TaskEnvironmentConflictOrigin[];
};

export type RepositoryBindingGroup = {
  repositoryId: string;
  repositoryName: string;
  /** True when repository data is not loaded or not visible to the user. */
  unavailable: boolean;
  bindings: RepositorySecretBinding[];
  rows: BindingRow[];
};

export type EnvFileGroup = {
  repositoryId: string | null;
  repositoryName: string;
  file: EnvFile;
};

export type ProfileRow = {
  key: string;
  source: "literal" | "secret" | "workspace_slot";
  secretId?: string;
  secretName?: string;
  conflict?: TaskEnvironmentConflictOrigin[];
};

export type EnvFileImpact = {
  kind: EnvFileKind;
  tracked: boolean;
  editable: boolean;
  requiresConfirmation: boolean;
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

function uniqueRoots(roots: EnvironmentRepositoryRoot[]): EnvironmentRepositoryRoot[] {
  const seen = new Set<string>();
  return roots.filter((root) => {
    if (seen.has(root.repositoryId)) return false;
    seen.add(root.repositoryId);
    return true;
  });
}

/** Repository bindings of every attached repository, in attachment order. */
export function buildRepositoryBindingGroups(
  roots: EnvironmentRepositoryRoot[],
  repositories: Repository[],
  secrets: SecretListItem[],
  conflicts: TaskEnvironmentConflict[],
): RepositoryBindingGroup[] {
  const secretsById = new Map(secrets.map((secret) => [secret.id, secret]));
  return uniqueRoots(roots).map((root) => {
    const repository = repositories.find((candidate) => candidate.id === root.repositoryId);
    const bindings = repository?.secret_bindings ?? [];
    const rows = bindings.map((binding): BindingRow => {
      const secret = secretsById.get(binding.secret_id);
      const conflict = conflictFor(
        conflicts,
        binding.key,
        (origin) => origin.kind === "repository" && origin.name === root.repositoryName,
      );
      return {
        key: binding.key,
        secretId: binding.secret_id,
        secretName: secret?.name,
        scope: secret?.scope,
        ownerKind: secret?.owner_kind,
        missing: !secret,
        ...(conflict ? { conflict } : {}),
      };
    });
    return {
      repositoryId: root.repositoryId,
      repositoryName: repository?.name ?? root.repositoryName,
      unavailable: !repository,
      bindings,
      rows,
    };
  });
}

function rootForEnvFile(
  name: string,
  roots: EnvironmentRepositoryRoot[],
): EnvironmentRepositoryRoot | undefined {
  if (name !== "") {
    return roots.find((root) => root.trackerName === name || root.repositoryName === name);
  }
  const repos = uniqueRoots(roots);
  return repos.length === 1 ? repos[0] : undefined;
}

/** Env files labelled with the attached repository agentctl discovered them in. */
export function buildEnvFileGroups(
  files: EnvFile[],
  roots: EnvironmentRepositoryRoot[],
): EnvFileGroup[] {
  return files.map((file) => {
    const name = file.repository_name ?? "";
    const root = rootForEnvFile(name, roots);
    return {
      repositoryId: root?.repositoryId ?? null,
      repositoryName: root?.repositoryName ?? name,
      file,
    };
  });
}

export function envFileImpact(file: Pick<EnvFile, "kind" | "tracked">): EnvFileImpact {
  return {
    kind: file.kind,
    tracked: file.tracked,
    editable: file.kind !== "external",
    requiresConfirmation: file.kind === "shared",
  };
}

/** Read-only rows for executor or agent profile environment entries. */
export function buildProfileRows(
  envVars: ProfileEnvVar[],
  secrets: SecretListItem[],
  conflicts: TaskEnvironmentConflict[],
  origin: "executor_profile" | "agent_profile",
): ProfileRow[] {
  const secretsById = new Map(secrets.map((secret) => [secret.id, secret]));
  return envVars.map((envVar): ProfileRow => {
    const conflict = conflictFor(conflicts, envVar.key, (candidate) => candidate.kind === origin);
    const base = conflict ? { key: envVar.key, conflict } : { key: envVar.key };
    if (envVar.secret_id) {
      const secretName = secretsById.get(envVar.secret_id)?.name;
      return {
        ...base,
        source: "secret",
        secretId: envVar.secret_id,
        ...(secretName ? { secretName } : {}),
      };
    }
    if (envVar.workspace_secret_slot_id) return { ...base, source: "workspace_slot" };
    return { ...base, source: "literal" };
  });
}

/** Secret values must be 1 to 10,000 characters, so only such entries can be promoted. */
export const SECRET_VALUE_MAX_LENGTH = 10_000;

export function canPromoteValue(value: string): boolean {
  return value.length > 0 && value.length <= SECRET_VALUE_MAX_LENGTH;
}
