import { describe, expect, it } from "vitest";
import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";
import {
  applyNoticeMode,
  markedPendingKeys,
  pendingSecretIds,
  pendingSignature,
  isDismissalStale,
  type PendingState,
} from "./environment-pending";

const keys: TaskEnvironmentKeyChange[] = [
  { key: "OLD_FLAG", change: "removed" },
  { key: "API_URL", change: "changed" },
  { key: "NEW_KEY", change: "added" },
];

const ready = (overrides: Partial<PendingState> = {}): PendingState => ({
  status: "ready",
  environment: true,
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
  const references = [
    { key: "API_URL", secretId: "s-api" },
    { key: "NEW_KEY", secretId: "s-new" },
    { key: "NPM_TOKEN", secretId: "s-npm" },
  ];

  it("marks a secret only when its value changed behind a reset-needed key", () => {
    const state = ready({
      keys: [
        { key: "API_URL", change: "changed", cause: "secret_value" },
        { key: "NEW_KEY", change: "added" },
      ],
    });
    expect([...pendingSecretIds(state, references)]).toEqual(["s-api"]);
  });

  it("does not mark a secret whose reference changed", () => {
    const state = ready({ keys: [{ key: "API_URL", change: "changed", cause: "definition" }] });
    expect(pendingSecretIds(state, references).size).toBe(0);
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

describe("applyNoticeMode without a task environment", () => {
  const fresh = ready({ environment: false, recorded: false, keys: [] });

  it("offers no reset, even after a saved change", () => {
    expect(applyNoticeMode(fresh, undefined, true)).toEqual({ kind: "fresh" });
    expect(applyNoticeMode(fresh, undefined, false)).toEqual({ kind: "fresh" });
  });

  it("marks nothing", () => {
    expect(markedPendingKeys(fresh).size).toBe(0);
  });
});

describe("pendingSignature", () => {
  it("ignores order", () => {
    expect(pendingSignature([...keys].reverse())).toBe(pendingSignature(keys));
  });
});

describe("isDismissalStale", () => {
  const dismissed = pendingSignature(keys);

  it("keeps a dismissal while the check still reports the same keys", () => {
    expect(isDismissalStale(ready(), dismissed)).toBe(false);
  });

  it("expires a dismissal once the reset-needed list changes or empties", () => {
    expect(isDismissalStale(ready({ keys: [] }), dismissed)).toBe(true);
    expect(isDismissalStale(ready({ keys: keys.slice(1) }), dismissed)).toBe(true);
  });

  it("keeps the dismissal while the check has no answer", () => {
    expect(isDismissalStale(ready({ status: "loading" }), dismissed)).toBe(false);
    expect(isDismissalStale(ready({ status: "unavailable" }), dismissed)).toBe(false);
    expect(isDismissalStale(ready({ keys: [] }), undefined)).toBe(false);
  });

  it("shows the same keys again after they cleared and returned", () => {
    expect(isDismissalStale(ready({ keys: [] }), dismissed)).toBe(true);
    expect(applyNoticeMode(ready(), undefined, false)).toEqual({ kind: "keys", keys });
  });
});
