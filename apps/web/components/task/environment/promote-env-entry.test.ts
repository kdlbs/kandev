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
      async () => ({ id: "repo-1", secret_bindings: [] }) as unknown as Repository,
    ),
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
    expect(d.updateBindings).toHaveBeenCalledWith("repo-1", [
      { key: "API_KEY", secret_id: "s-new" },
    ]);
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

  it("deletes the new secret when the binding save fails", async () => {
    const d = deps({ updateBindings: vi.fn(async () => Promise.reject(new Error("403"))) });
    expect(await promoteEnvEntry(d, REQUEST)).toEqual({ status: "binding_failed" });
    expect(d.deleteSecret).toHaveBeenCalledWith("s-new");
    expect(d.removeFromFile).not.toHaveBeenCalled();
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
});
