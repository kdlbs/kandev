import {
  validateRepositorySecretBindings,
  type RepositorySecretBindingValidation,
} from "@/components/settings/repository-secret-bindings";
import type { Repository, RepositorySecretBinding } from "@/lib/types/http";

export type BindingChange =
  | { kind: "set"; key: string; secretId: string; previousKey?: string }
  | { kind: "remove"; key: string };

/**
 * The repository's complete binding set after one change, keeping row order.
 * A set without `previousKey` adds a binding; adding or renaming onto a key
 * that is already bound yields a duplicate that validation rejects.
 */
export function applyBindingChange(
  current: RepositorySecretBinding[],
  change: BindingChange,
): RepositorySecretBinding[] {
  if (change.kind === "remove") return current.filter((binding) => binding.key !== change.key);
  const next: RepositorySecretBinding = { key: change.key, secret_id: change.secretId };
  const index =
    change.previousKey === undefined
      ? -1
      : current.findIndex((binding) => binding.key === change.previousKey);
  if (index === -1) return [...current, next];
  return current.map((binding, position) => (position === index ? next : binding));
}

/**
 * Writes a complete binding set only if the repository still carries
 * `expectedUpdatedAt`; rejects with a repository version conflict otherwise.
 */
export type UpdateBindings = (
  repositoryId: string,
  bindings: RepositorySecretBinding[],
  expectedUpdatedAt: string,
) => Promise<Repository>;

export type SaveBindingsDeps = {
  readLatest: (repositoryId: string) => Promise<Repository>;
  update: UpdateBindings;
};

export type SaveBindingsResult =
  | { ok: true; repository: Repository }
  | { ok: false; validation: NonNullable<RepositorySecretBindingValidation> }
  | { ok: false; stale: true };

const REPOSITORY_VERSION_CONFLICT = "repository_version_conflict";

/** True when a repository update was rejected because the repository changed after it was read. */
export function isRepositoryVersionConflict(error: unknown): boolean {
  if (!error || typeof error !== "object") return false;
  const { status, body } = error as { status?: unknown; body?: unknown };
  return (
    status === 409 &&
    !!body &&
    typeof body === "object" &&
    (body as { error_code?: unknown }).error_code === REPOSITORY_VERSION_CONFLICT
  );
}

/**
 * Binding writes replace the repository's complete set, so the set is rebuilt
 * from the latest repository read and written only if that read is still current.
 */
export async function saveRepositoryBindings(
  deps: SaveBindingsDeps,
  repositoryId: string,
  change: BindingChange,
): Promise<SaveBindingsResult> {
  const latest = await deps.readLatest(repositoryId);
  const bindings = applyBindingChange(latest.secret_bindings ?? [], change);
  const validation = validateRepositorySecretBindings(bindings);
  if (validation) return { ok: false, validation };
  try {
    return { ok: true, repository: await deps.update(repositoryId, bindings, latest.updated_at) };
  } catch (error) {
    if (isRepositoryVersionConflict(error)) return { ok: false, stale: true };
    throw error;
  }
}
