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
      applyBindingChange([A, B], {
        kind: "set",
        key: "A",
        secretId: "s-x",
        previousBinding: A,
      }),
    ).toEqual([{ key: "A", secret_id: "s-x" }, B]);
    expect(applyBindingChange([A], { kind: "set", key: "C", secretId: "s-c" })).toEqual([
      A,
      { key: "C", secret_id: "s-c" },
    ]);
  });

  it("renames a binding in place and removes a key", () => {
    expect(
      applyBindingChange([A, B], {
        kind: "set",
        key: "Z",
        secretId: "s-a",
        previousBinding: A,
      }),
    ).toEqual([{ key: "Z", secret_id: "s-a" }, B]);
    expect(applyBindingChange([A, B], { kind: "remove", key: "A", previousBinding: A })).toEqual([
      B,
    ]);
  });

  it("never overwrites another binding when adding or renaming onto its key", () => {
    expect(applyBindingChange([A, B], { kind: "set", key: "B", secretId: "s-x" })).toEqual([
      A,
      B,
      { key: "B", secret_id: "s-x" },
    ]);
    expect(
      applyBindingChange([A, B], {
        kind: "set",
        key: "B",
        secretId: "s-a",
        previousBinding: A,
      }),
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
      { kind: "set", key: "A", secretId: "s-x", previousBinding: A },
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
      { kind: "remove", key: "A", previousBinding: A },
    );
    expect(result).toEqual({ ok: false, stale: true });
  });

  it("rejects an edit when the original key now refers to a different secret", async () => {
    const update = vi.fn();
    const change = {
      kind: "set" as const,
      key: "RENAMED",
      secretId: "s-new",
      previousBinding: A,
    };
    const result = await saveRepositoryBindings(
      {
        readLatest: async () => repository([{ key: "A", secret_id: "s-rotated" }, B]),
        update,
      },
      "repo-1",
      change,
    );

    expect(result).toEqual({ ok: false, stale: true });
    expect(update).not.toHaveBeenCalled();
  });

  it("rejects removal when the original binding was removed or replaced", async () => {
    const update = vi.fn();
    const change = { kind: "remove" as const, key: "A", previousBinding: A };
    const result = await saveRepositoryBindings(
      { readLatest: async () => repository([B]), update },
      "repo-1",
      change,
    );

    expect(result).toEqual({ ok: false, stale: true });
    expect(update).not.toHaveBeenCalled();
  });

  it("rejects an add when another client occupied its destination key", async () => {
    const update = vi.fn();
    const result = await saveRepositoryBindings(
      { readLatest: async () => repository([A, B, { key: "C", secret_id: "s-late" }]), update },
      "repo-1",
      { kind: "set", key: "C", secretId: "s-new" },
    );

    expect(result).toEqual({ ok: false, stale: true });
    expect(update).not.toHaveBeenCalled();
  });

  it("returns a retryable failure for a rejected update after confirming it did not land", async () => {
    const failure = Object.assign(new Error("boom"), { status: 409, body: { error: "x" } });
    const result = await saveRepositoryBindings(
      {
        readLatest: vi.fn().mockResolvedValue(repository()),
        update: vi.fn().mockRejectedValueOnce(failure),
      },
      "repo-1",
      { kind: "remove", key: "A", previousBinding: A },
    );

    expect(result).toEqual({ ok: false, failure: "save" });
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

describe("saveRepositoryBindings occupied destination", () => {
  it("reports a duplicate destination in the latest repository as stale", async () => {
    const update = vi.fn();
    const result = await saveRepositoryBindings(
      { readLatest: async () => repository(), update },
      "repo-1",
      { kind: "set", key: "B", secretId: "s-x" },
    );
    expect(result).toEqual({ ok: false, stale: true });
    expect(update).not.toHaveBeenCalled();
  });
});

describe("saveRepositoryBindings retry safety", () => {
  it("rejects a newly occupied destination even when it points to the requested secret", async () => {
    const update = vi.fn();
    const result = await saveRepositoryBindings(
      {
        readLatest: async () => repository([A, B, { key: "C", secret_id: "s-c" }]),
        update,
      },
      "repo-1",
      { kind: "set", key: "C", secretId: "s-c" },
    );

    expect(result).toEqual({ ok: false, stale: true });
    expect(update).not.toHaveBeenCalled();
  });

  it("reconciles a lost update response when the binding landed", async () => {
    const latest = repository([A, B, { key: "C", secret_id: "s-c" }]);
    const update = vi.fn().mockRejectedValue(new Error("connection lost"));
    const result = await saveRepositoryBindings(
      {
        readLatest: vi.fn().mockResolvedValueOnce(repository()).mockResolvedValueOnce(latest),
        update,
      },
      "repo-1",
      { kind: "set", key: "C", secretId: "s-c" },
    );

    expect(result).toMatchObject({ ok: true, repository: latest });
    expect(update).toHaveBeenCalledTimes(1);
  });

  it("returns a retryable failure when a rejected binding write did not land", async () => {
    const update = vi.fn().mockRejectedValue(new Error("offline"));
    const result = await saveRepositoryBindings(
      { readLatest: vi.fn().mockResolvedValue(repository()), update },
      "repo-1",
      { kind: "set", key: "C", secretId: "s-c" },
    );

    expect(result).toEqual({ ok: false, failure: "save" });
  });

  it("marks an unconfirmed binding write as uncertain when reconciliation cannot read", async () => {
    const update = vi.fn().mockRejectedValue(new Error("connection lost"));
    const result = await saveRepositoryBindings(
      {
        readLatest: vi
          .fn()
          .mockResolvedValueOnce(repository())
          .mockRejectedValueOnce(new Error("offline")),
        update,
      },
      "repo-1",
      { kind: "set", key: "C", secretId: "s-c" },
    );

    expect(result).toEqual({ ok: false, failure: "uncertain" });
  });
});
