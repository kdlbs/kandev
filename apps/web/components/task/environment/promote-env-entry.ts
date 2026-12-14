import {
  validateRepositorySecretBindings,
  type RepositorySecretBindingValidation,
} from "@/components/settings/repository-secret-bindings";
import type { Repository, RepositorySecretBinding } from "@/lib/types/http";
import type { SecretListItem, SharedSecretUsePolicy } from "@/lib/types/http-secrets";
import { applyBindingChange } from "./save-repository-bindings";

export type PromoteRequest = {
  workspaceId: string;
  repositoryId: string;
  key: string;
  value: string;
  secretName: string;
  ownerKind: "user" | "workspace";
  usePolicy?: SharedSecretUsePolicy;
  removeFromFile: boolean;
};

export type PromoteDeps = {
  readRepository: (repositoryId: string) => Promise<Repository>;
  createSecret: (request: PromoteRequest) => Promise<SecretListItem>;
  deleteSecret: (secretId: string) => Promise<void>;
  updateBindings: (
    repositoryId: string,
    bindings: RepositorySecretBinding[],
  ) => Promise<Repository>;
  /** Removes the key from the env file; resolves false when the file edit fails. */
  removeFromFile: () => Promise<boolean>;
};

export type PromoteResult =
  | { status: "done"; repository: Repository }
  | { status: "file_failed"; repository: Repository }
  | { status: "already_bound" }
  | { status: "invalid"; validation: NonNullable<RepositorySecretBindingValidation> }
  | { status: "binding_failed" };

/**
 * Moves an env file entry into a Workspace secret bound on the file's
 * repository. Secret creation and binding are separate writes, so a failed
 * binding deletes the secret it created before reporting.
 */
export async function promoteEnvEntry(
  deps: PromoteDeps,
  request: PromoteRequest,
): Promise<PromoteResult> {
  const repository = await deps.readRepository(request.repositoryId);
  const current = repository.secret_bindings ?? [];
  if (current.some((binding) => binding.key === request.key)) return { status: "already_bound" };
  const validation = validateRepositorySecretBindings([
    ...current,
    { key: request.key, secret_id: "pending" },
  ]);
  if (validation) return { status: "invalid", validation };

  const secret = await deps.createSecret(request);
  let updated: Repository;
  try {
    updated = await deps.updateBindings(
      request.repositoryId,
      applyBindingChange(current, { kind: "set", key: request.key, secretId: secret.id }),
    );
  } catch {
    await deps.deleteSecret(secret.id).catch(() => undefined);
    return { status: "binding_failed" };
  }
  if (request.removeFromFile && !(await deps.removeFromFile())) {
    return { status: "file_failed", repository: updated };
  }
  return { status: "done", repository: updated };
}
