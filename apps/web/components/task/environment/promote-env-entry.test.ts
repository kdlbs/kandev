import { describe, expect, it, vi } from "vitest";
import type { Repository } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { promoteEnvEntry, type PromoteDeps, type PromoteRequest } from "./promote-env-entry";

const REQUEST: PromoteRequest = {
  workspaceId: "ws-1",
  repositoryId: "repo-1",
  key: "API_KEY",
  value: "v",
  secretName: "api-key",
  ownerKind: "user",
  removeFromFile: true,
};

function deps(overrides: Partial<PromoteDeps> = {}): PromoteDeps {
  return {
    readRepository: vi.fn(
      async () =>
        ({ id: "repo-1", secret_bindings: [], updated_at: "v1" }) as unknown as Repository,
    ),
    conflictOrigins: vi.fn(async () => []),
    createSecret: vi.fn(async () => ({ id: "s-new" }) as SecretListItem),
    deleteSecret: vi.fn(async () => undefined),
    updateBindings: vi.fn(async () => ({ id: "repo-1" }) as Repository),
    removeFromFile: vi.fn(async () => true),
    ...overrides,
  };
}

describe("promoteEnvEntry", () => {
  it("creates the secret, binds the key, and removes the entry", async () => {
    const d = deps();
    const result = await promoteEnvEntry(d, REQUEST);
    expect(result).toEqual({ status: "done", repository: { id: "repo-1" } });
    expect(d.updateBindings).toHaveBeenCalledWith(
      "repo-1",
      [{ key: "API_KEY", secret_id: "s-new" }],
      "v1",
    );
    expect(d.removeFromFile).toHaveBeenCalled();
  });

  it("refuses before creating a secret when the key is already bound", async () => {
    const d = deps({
      readRepository: vi.fn(
        async () =>
          ({
            id: "repo-1",
            secret_bindings: [{ key: "API_KEY", secret_id: "s-old" }],
          }) as Repository,
      ),
    });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({ status: "already_bound" });
    expect(d.createSecret).not.toHaveBeenCalled();
  });
});

describe("promoteEnvEntry binding failures", () => {
  it("deletes the new secret when the binding save fails", async () => {
    const d = deps({ updateBindings: vi.fn(async () => Promise.reject(new Error("403"))) });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({
      status: "binding_failed",
      stale: false,
      orphanedSecretId: null,
    });
    expect(d.deleteSecret).toHaveBeenCalledWith("s-new");
    expect(d.removeFromFile).not.toHaveBeenCalled();
  });

  it("reports a stale repository and a secret the rollback could not delete", async () => {
    const conflict = Object.assign(new Error("changed"), {
      status: 409,
      body: { error_code: "repository_version_conflict" },
    });
    const d = deps({
      updateBindings: vi.fn().mockRejectedValueOnce(conflict),
      deleteSecret: vi.fn().mockRejectedValueOnce(new Error("500")),
    });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({
      status: "binding_failed",
      stale: true,
      orphanedSecretId: "s-new",
    });
  });

  it("stops before any write when the new binding conflicts, unless accepted", async () => {
    const origins = [{ kind: "executor_profile" as const, name: "Local" }];
    const d = deps({ conflictOrigins: vi.fn(async () => origins) });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({ status: "conflict", origins });
    expect(d.conflictOrigins).toHaveBeenCalledWith(
      "repo-1",
      [{ key: "API_KEY", secret_id: "pending" }],
      "API_KEY",
    );
    expect(d.createSecret).not.toHaveBeenCalled();
    expect((await promoteEnvEntry(d, { ...REQUEST, acceptConflicts: true })).status).toBe("done");
  });

  it("reports partial success when only the file update fails", async () => {
    const d = deps({ removeFromFile: vi.fn(async () => false) });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({
      status: "file_failed",
      repository: { id: "repo-1" },
    });
    expect(d.deleteSecret).not.toHaveBeenCalled();
  });

  it("keeps the file untouched when removal is not selected", async () => {
    const d = deps();
    await promoteEnvEntry(d, { ...REQUEST, removeFromFile: false });
    expect(d.removeFromFile).not.toHaveBeenCalled();
  });

  it("keeps going when a failed binding save actually landed", async () => {
    const landed = {
      id: "repo-1",
      secret_bindings: [{ key: "API_KEY", secret_id: "s-new" }],
      updated_at: "v2",
    } as Repository;
    const readRepository = vi
      .fn()
      .mockResolvedValueOnce({ id: "repo-1", secret_bindings: [], updated_at: "v1" })
      .mockResolvedValueOnce(landed);
    const d = deps({
      readRepository,
      updateBindings: vi.fn().mockRejectedValueOnce(new Error("lost")),
    });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({ status: "done", repository: landed });
    expect(d.deleteSecret).not.toHaveBeenCalled();
    expect(d.removeFromFile).toHaveBeenCalled();
  });

  it("keeps the secret when the outcome of a failed binding save is unknown", async () => {
    const readRepository = vi
      .fn()
      .mockResolvedValueOnce({ id: "repo-1", secret_bindings: [], updated_at: "v1" })
      .mockRejectedValueOnce(new Error("offline"));
    const d = deps({
      readRepository,
      updateBindings: vi.fn().mockRejectedValueOnce(new Error("lost")),
    });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({ status: "binding_unconfirmed" });
    expect(d.deleteSecret).not.toHaveBeenCalled();
    expect(d.removeFromFile).not.toHaveBeenCalled();
  });
});
