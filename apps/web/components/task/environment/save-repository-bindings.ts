import {
  validateRepositorySecretBindings,
  type RepositorySecretBindingValidation,
} from "@/components/settings/repository-secret-bindings";
import type { Repository, RepositorySecretBinding } from "@/lib/types/http";

export type BindingChange =
  | {
      kind: "set";
      key: string;
      secretId: string;
      previousBinding?: RepositorySecretBinding;
    }
  | { kind: "remove"; key: string; previousBinding: RepositorySecretBinding };

/**
 * The repository's complete binding set after one change, keeping row order.
 * A set without `previousBinding` adds a binding; validation rejects an
 * invalid proposed set after the latest binding identity has been checked.
 */
export function applyBindingChange(
  current: RepositorySecretBinding[],
  change: BindingChange,
): RepositorySecretBinding[] {
  if (change.kind === "remove") return current.filter((binding) => binding.key !== change.key);
  const next: RepositorySecretBinding = { key: change.key, secret_id: change.secretId };
  const index =
    change.previousBinding === undefined
      ? -1
      : current.findIndex((binding) => binding.key === change.previousBinding?.key);
  if (index === -1) return [...current, next];
  return current.map((binding, position) => (position === index ? next : binding));
}

function originalBindingIsCurrent(
  bindings: RepositorySecretBinding[],
  original: RepositorySecretBinding,
): boolean {
  const sameKey = bindings.filter((binding) => binding.key === original.key);
  return sameKey.length === 1 && sameKey[0].secret_id === original.secret_id;
}

function destinationIsOccupied(bindings: RepositorySecretBinding[], change: BindingChange) {
  return (
    change.kind === "set" &&
    bindings.some(
      (binding) => binding.key === change.key && binding.key !== change.previousBinding?.key,
    )
  );
}

/** True when a previously submitted binding change is already present. */
export function isBindingChangeApplied(
  bindings: RepositorySecretBinding[],
  change: BindingChange,
): boolean {
  if (change.kind === "remove") return !bindings.some((binding) => binding.key === change.key);
  const destination = bindings.filter((binding) => binding.key === change.key);
  if (destination.length !== 1 || destination[0].secret_id !== change.secretId) return false;
  return (
    change.previousBinding === undefined ||
    change.previousBinding.key === change.key ||
    !bindings.some((binding) => binding.key === change.previousBinding?.key)
  );
}

function originalBindingIsCurrentForChange(
  bindings: RepositorySecretBinding[],
  change: BindingChange,
): boolean {
  if (change.kind === "remove") {
    return (
      change.key === change.previousBinding.key &&
      originalBindingIsCurrent(bindings, change.previousBinding)
    );
  }
  return (
    change.previousBinding === undefined ||
    originalBindingIsCurrent(bindings, change.previousBinding)
  );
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
  | { ok: false; stale: true }
  | { ok: false; failure: "save" | "uncertain" };

export type PrepareBindingChangeResult =
  | { ok: true; bindings: RepositorySecretBinding[] }
  | { ok: false; validation: NonNullable<RepositorySecretBindingValidation> }
  | { ok: false; stale: true };

/** Merges one reviewed change into the latest binding set without writing it. */
export function prepareBindingChange(
  latestBindings: RepositorySecretBinding[],
  change: BindingChange,
): PrepareBindingChangeResult {
  if (!originalBindingIsCurrentForChange(latestBindings, change)) {
    return { ok: false, stale: true };
  }
  if (destinationIsOccupied(latestBindings, change)) return { ok: false, stale: true };
  const bindings = applyBindingChange(latestBindings, change);
  const validation = validateRepositorySecretBindings(bindings);
  if (validation) return { ok: false, validation };
  return { ok: true, bindings };
}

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
  const latestBindings = latest.secret_bindings ?? [];
  const prepared = prepareBindingChange(latestBindings, change);
  if (!prepared.ok) return prepared;
  try {
    return {
      ok: true,
      repository: await deps.update(repositoryId, prepared.bindings, latest.updated_at),
    };
  } catch (error) {
    if (isRepositoryVersionConflict(error)) return { ok: false, stale: true };
    let reconciled: Repository;
    try {
      reconciled = await deps.readLatest(repositoryId);
    } catch {
      return { ok: false, failure: "uncertain" };
    }
    if (isBindingChangeApplied(reconciled.secret_bindings ?? [], change)) {
      return { ok: true, repository: reconciled };
    }
    return { ok: false, failure: "save" };
  }
}
