import {
  validateRepositorySecretBindings,
  type RepositorySecretBindingValidation,
} from "@/components/settings/repository-secret-bindings";
import type { Repository, RepositorySecretBinding } from "@/lib/types/http";
import type { SecretListItem, SharedSecretUsePolicy } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflictOrigin } from "@/lib/types/task-environment";
import {
  applyBindingChange,
  isRepositoryVersionConflict,
  type UpdateBindings,
} from "./save-repository-bindings";

export type PromoteRequest = {
  workspaceId: string;
  repositoryId: string;
  key: string;
  value: string;
  secretName: string;
  ownerKind: "user" | "workspace";
  usePolicy?: SharedSecretUsePolicy;
  removeFromFile: boolean;
  /** Proceed even though the new binding conflicts with another source of the key. */
  acceptConflicts?: boolean;
};

export type PromoteDeps = {
  readRepository: (repositoryId: string) => Promise<Repository>;
  /** Sources the key would conflict with at the next launch if `bindings` were saved. */
  conflictOrigins: (
    repositoryId: string,
    bindings: RepositorySecretBinding[],
    key: string,
  ) => Promise<TaskEnvironmentConflictOrigin[]>;
  createSecret: (request: PromoteRequest) => Promise<SecretListItem>;
  deleteSecret: (secretId: string) => Promise<void>;
  updateBindings: UpdateBindings;
  /** Removes the key from the env file; resolves false when the file edit fails. */
  removeFromFile: () => Promise<boolean>;
};

export type PromoteResult =
  | { status: "done"; repository: Repository }
  | { status: "file_failed"; repository: Repository }
  | { status: "already_bound" }
  | { status: "invalid"; validation: NonNullable<RepositorySecretBindingValidation> }
  | { status: "conflict"; origins: TaskEnvironmentConflictOrigin[] }
  /** The binding save failed ambiguously and the repository could not be re-read; the secret was kept. */
  | { status: "binding_unconfirmed" }
  | {
      status: "binding_failed";
      /** The repository changed after it was read. */
      stale: boolean;
      /** Set when the secret created for the binding could not be deleted. */
      orphanedSecretId: string | null;
    };

/**
 * Moves an env file entry into a Workspace secret bound on the file's
 * repository. Every check runs before the first write. Secret creation and
 * binding are separate writes, so a failed binding deletes the secret it
 * created and reports when that deletion also fails.
 */
export async function promoteEnvEntry(
  deps: PromoteDeps,
  request: PromoteRequest,
): Promise<PromoteResult> {
  const repository = await deps.readRepository(request.repositoryId);
  const current = repository.secret_bindings ?? [];
  if (current.some((binding) => binding.key === request.key)) return { status: "already_bound" };
  const draft = applyBindingChange(current, { kind: "set", key: request.key, secretId: "pending" });
  const validation = validateRepositorySecretBindings(draft);
  if (validation) return { status: "invalid", validation };
  if (!request.acceptConflicts) {
    const origins = await deps.conflictOrigins(request.repositoryId, draft, request.key);
    if (origins.length > 0) return { status: "conflict", origins };
  }

  const secret = await deps.createSecret(request);
  const bound = await bindPromotedSecret(deps, request, repository, secret.id);
  if ("status" in bound) return bound;
  const updated = bound.repository;
  if (request.removeFromFile && !(await deps.removeFromFile())) {
    return { status: "file_failed", repository: updated };
  }
  return { status: "done", repository: updated };
}

/**
 * Saves the binding for a new secret. A failed save is checked against a fresh
 * read, since a lost response can hide a write that landed: the secret is
 * deleted only when the binding is known to be absent.
 */
async function bindPromotedSecret(
  deps: PromoteDeps,
  request: PromoteRequest,
  repository: Repository,
  secretId: string,
): Promise<{ repository: Repository } | PromoteResult> {
  const change = { kind: "set" as const, key: request.key, secretId };
  try {
    return {
      repository: await deps.updateBindings(
        request.repositoryId,
        applyBindingChange(repository.secret_bindings ?? [], change),
        repository.updated_at,
      ),
    };
  } catch (error) {
    const stale = isRepositoryVersionConflict(error);
    if (!stale) {
      const latest = await deps.readRepository(request.repositoryId).catch(() => null);
      if (!latest) return { status: "binding_unconfirmed" };
      const landed = latest.secret_bindings?.some(
        (binding) => binding.key === request.key && binding.secret_id === secretId,
      );
      if (landed) return { repository: latest };
    }
    const orphanedSecretId = await deps.deleteSecret(secretId).then(
      () => null,
      () => secretId,
    );
    return { status: "binding_failed", stale, orphanedSecretId };
  }
}
