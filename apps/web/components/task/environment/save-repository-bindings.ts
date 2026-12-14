import {
  validateRepositorySecretBindings,
  type RepositorySecretBindingValidation,
} from "@/components/settings/repository-secret-bindings";
import type { Repository, RepositorySecretBinding } from "@/lib/types/http";

export type BindingChange =
  | { kind: "set"; key: string; secretId: string; previousKey?: string }
  | { kind: "remove"; key: string };

/** The repository's complete binding set after one change, keeping row order. */
export function applyBindingChange(
  current: RepositorySecretBinding[],
  change: BindingChange,
): RepositorySecretBinding[] {
  if (change.kind === "remove") return current.filter((binding) => binding.key !== change.key);
  const target = change.previousKey ?? change.key;
  const next: RepositorySecretBinding = { key: change.key, secret_id: change.secretId };
  const index = current.findIndex((binding) => binding.key === target);
  const others = current.filter((binding) => binding.key !== target && binding.key !== change.key);
  if (index === -1) return [...others, next];
  const position = current.slice(0, index).filter((binding) => binding.key !== change.key).length;
  return [...others.slice(0, position), next, ...others.slice(position)];
}

export type SaveBindingsDeps = {
  readLatest: (repositoryId: string) => Promise<Repository>;
  update: (repositoryId: string, bindings: RepositorySecretBinding[]) => Promise<Repository>;
};

export type SaveBindingsResult =
  | { ok: true; repository: Repository }
  | { ok: false; validation: NonNullable<RepositorySecretBindingValidation> };

/**
 * Binding writes replace the repository's complete set, so the set is rebuilt
 * from the latest repository read immediately before the write.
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
  return { ok: true, repository: await deps.update(repositoryId, bindings) };
}
