import { describe, expect, it, vi } from "vitest";
import type { Repository } from "@/lib/types/http";
import { applyBindingChange, saveRepositoryBindings } from "./save-repository-bindings";

const A = { key: "A", secret_id: "s-a" };
const B = { key: "B", secret_id: "s-b" };

function repository(bindings = [A, B]): Repository {
  return { id: "repo-1", secret_bindings: bindings, updated_at: "v1" } as Repository;
}

describe("applyBindingChange", () => {
  it("replaces a key in place and appends a new key", () => {
    expect(
      applyBindingChange([A, B], { kind: "set", key: "A", secretId: "s-x", previousKey: "A" }),
    ).toEqual([{ key: "A", secret_id: "s-x" }, B]);
    expect(applyBindingChange([A], { kind: "set", key: "C", secretId: "s-c" })).toEqual([
      A,
      { key: "C", secret_id: "s-c" },
    ]);
  });

  it("renames a binding in place and removes a key", () => {
    expect(
      applyBindingChange([A, B], { kind: "set", key: "Z", secretId: "s-a", previousKey: "A" }),
    ).toEqual([{ key: "Z", secret_id: "s-a" }, B]);
    expect(applyBindingChange([A, B], { kind: "remove", key: "A" })).toEqual([B]);
  });

  it("never overwrites another binding when adding or renaming onto its key", () => {
    expect(applyBindingChange([A, B], { kind: "set", key: "B", secretId: "s-x" })).toEqual([
      A,
      B,
      { key: "B", secret_id: "s-x" },
    ]);
    expect(
      applyBindingChange([A, B], { kind: "set", key: "B", secretId: "s-a", previousKey: "A" }),
    ).toEqual([{ key: "B", secret_id: "s-a" }, B]);
  });
});

describe("saveRepositoryBindings", () => {
  it("rebuilds from the latest repository so other bindings survive", async () => {
    const latest = repository([A, B, { key: "LATE", secret_id: "s-late" }]);
    const update = vi.fn(async (_id: string, bindings: Repository["secret_bindings"]) =>
      repository(bindings),
    );
    const result = await saveRepositoryBindings(
      { readLatest: async () => latest, update },
      "repo-1",
      { kind: "set", key: "A", secretId: "s-x", previousKey: "A" },
    );
    expect(update).toHaveBeenCalledWith(
      "repo-1",
      [{ key: "A", secret_id: "s-x" }, B, { key: "LATE", secret_id: "s-late" }],
      "v1",
    );
    expect(result.ok).toBe(true);
  });

  it("reports a stale repository instead of overwriting a concurrent change", async () => {
    const conflict = Object.assign(new Error("changed"), {
      status: 409,
      body: { error_code: "repository_version_conflict" },
    });
    const result = await saveRepositoryBindings(
      { readLatest: async () => repository(), update: vi.fn().mockRejectedValueOnce(conflict) },
      "repo-1",
      { kind: "remove", key: "A" },
    );
    expect(result).toEqual({ ok: false, stale: true });
  });

  it("rethrows other update failures", async () => {
    const failure = Object.assign(new Error("boom"), { status: 409, body: { error: "x" } });
    await expect(
      saveRepositoryBindings(
        { readLatest: async () => repository(), update: vi.fn().mockRejectedValueOnce(failure) },
        "repo-1",
        { kind: "remove", key: "A" },
      ),
    ).rejects.toBe(failure);
  });

  it("rejects an invalid set without writing", async () => {
    const update = vi.fn();
    const result = await saveRepositoryBindings(
      { readLatest: async () => repository(), update },
      "repo-1",
      { kind: "set", key: "KANDEV_TOKEN", secretId: "s-x" },
    );
    expect(result).toEqual({ ok: false, validation: { kind: "reserved", key: "KANDEV_TOKEN" } });
    expect(update).not.toHaveBeenCalled();
  });
});

describe("saveRepositoryBindings duplicates", () => {
  it("rejects adding a key that another binding already uses", async () => {
    const update = vi.fn();
    const result = await saveRepositoryBindings(
      { readLatest: async () => repository(), update },
      "repo-1",
      { kind: "set", key: "B", secretId: "s-x" },
    );
    expect(result).toEqual({ ok: false, validation: { kind: "duplicate", key: "B" } });
    expect(update).not.toHaveBeenCalled();
  });
});
