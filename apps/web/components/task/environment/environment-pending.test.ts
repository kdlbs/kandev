import { describe, expect, it } from "vitest";
import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";
import {
  applyNoticeMode,
  markedPendingKeys,
  pendingSecretIds,
  pendingSignature,
  type PendingState,
} from "./environment-pending";

const keys: TaskEnvironmentKeyChange[] = [
  { key: "OLD_FLAG", change: "removed" },
  { key: "API_URL", change: "changed" },
  { key: "NEW_KEY", change: "added" },
];

const ready = (overrides: Partial<PendingState> = {}): PendingState => ({
  status: "ready",
  recorded: true,
  keys,
  ...overrides,
});

describe("markedPendingKeys", () => {
  it("marks added and changed keys; removed keys have no row", () => {
    expect([...markedPendingKeys(ready())].sort()).toEqual(["API_URL", "NEW_KEY"]);
  });

  it("marks nothing without a launch record or when the check failed", () => {
    expect(markedPendingKeys(ready({ recorded: false })).size).toBe(0);
    expect(markedPendingKeys(ready({ status: "unavailable" })).size).toBe(0);
  });
});

describe("pendingSecretIds", () => {
  it("marks the secrets that reset-needed bindings reference", () => {
    const ids = pendingSecretIds(new Set(["API_URL"]), [
      { key: "API_URL", secretId: "s-api" },
      { key: "NPM_TOKEN", secretId: "s-npm" },
    ]);
    expect([...ids]).toEqual(["s-api"]);
  });
});

describe("applyNoticeMode", () => {
  it("lists every reset-needed key, removed ones included", () => {
    expect(applyNoticeMode(ready(), undefined, false)).toEqual({ kind: "keys", keys });
  });

  it("stays hidden after dismissal until the key list changes", () => {
    const dismissed = pendingSignature(keys);
    expect(applyNoticeMode(ready(), dismissed, false)).toEqual({ kind: "none" });
    const changed = [...keys, { key: "LOG_LEVEL", change: "added" as const }];
    expect(applyNoticeMode(ready({ keys: changed }), dismissed, false).kind).toBe("keys");
  });

  it("hides when the record matches, even after a saved change", () => {
    expect(applyNoticeMode(ready({ keys: [] }), undefined, true)).toEqual({ kind: "none" });
  });

  it("falls back to the saved-change flag without a record or when the check fails", () => {
    expect(applyNoticeMode(ready({ recorded: false }), undefined, true).kind).toBe("fallback");
    expect(applyNoticeMode(ready({ status: "unavailable" }), undefined, true).kind).toBe(
      "fallback",
    );
    expect(applyNoticeMode(ready({ recorded: false }), undefined, false).kind).toBe("none");
  });
});

describe("pendingSignature", () => {
  it("ignores order", () => {
    expect(pendingSignature([...keys].reverse())).toBe(pendingSignature(keys));
  });
});
