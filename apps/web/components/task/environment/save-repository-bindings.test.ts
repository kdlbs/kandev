import { describe, expect, it, vi } from "vitest";
import type { Repository } from "@/lib/types/http";
import { applyBindingChange, saveRepositoryBindings } from "./save-repository-bindings";

const A = { key: "A", secret_id: "s-a" };
const B = { key: "B", secret_id: "s-b" };

function repository(bindings = [A, B]): Repository {
  return { id: "repo-1", secret_bindings: bindings } as Repository;
}

describe("applyBindingChange", () => {
  it("replaces a key in place and appends a new key", () => {
    expect(applyBindingChange([A, B], { kind: "set", key: "A", secretId: "s-x" })).toEqual([
      { key: "A", secret_id: "s-x" },
      B,
    ]);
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
      { kind: "set", key: "A", secretId: "s-x" },
    );
    expect(update).toHaveBeenCalledWith("repo-1", [
      { key: "A", secret_id: "s-x" },
      B,
      { key: "LATE", secret_id: "s-late" },
    ]);
    expect(result.ok).toBe(true);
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
