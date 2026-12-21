import { describe, expect, it } from "vitest";
import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";
import {
  chatFreshnessNoticeMode,
  hasRecord,
  markedPendingKeys,
  pendingPanelStatus,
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
  untracked: false,
  keys,
  identity: "environment-1:execution-1",
  lastKnownPending: false,
  ...overrides,
});

// @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1
describe("verified pending keys", () => {
  it("marks added and changed keys; removed keys have no row", () => {
    expect(hasRecord(ready())).toBe(true);
    expect([...markedPendingKeys(ready())].sort()).toEqual(["API_URL", "NEW_KEY"]);
  });

  it("does not mark keys without a trustworthy record or after a failed check", () => {
    expect(hasRecord(ready({ recorded: false }))).toBe(false);
    expect(markedPendingKeys(ready({ recorded: false })).size).toBe(0);
    expect(markedPendingKeys(ready({ status: "unavailable" })).size).toBe(0);
  });
});

// @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.3
describe("pending panel status", () => {
  it("distinguishes checking, verified current, pending changes, no environment, untracked and unknown", () => {
    expect(pendingPanelStatus(ready({ status: "loading" }))).toBe("checking");
    expect(pendingPanelStatus(ready({ keys: [] }))).toBe("current");
    expect(pendingPanelStatus(ready())).toBe("pending");
    expect(pendingPanelStatus(ready({ environment: false, recorded: false, keys: [] }))).toBe(
      "no_environment",
    );
    expect(pendingPanelStatus(ready({ status: "unavailable" }))).toBe("unknown");
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.5
  it("reports a session without a usable baseline as untracked, not unknown", () => {
    expect(pendingPanelStatus(ready({ recorded: false, untracked: true, keys: [] }))).toBe(
      "untracked",
    );
    expect(pendingPanelStatus(ready({ status: "unavailable", recorded: false }))).toBe("unknown");
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.3
  it("keeps a comparison that can change on retry unknown", () => {
    expect(pendingPanelStatus(ready({ recorded: false, keys: [] }))).toBe("unknown");
  });
});

// @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.2
describe("generic chat freshness notice", () => {
  it("shows a warning for verified changes and never lists key names", () => {
    expect(chatFreshnessNoticeMode(ready(), false)).toBe("pending");
  });

  it("retains the warning as unverified while the same identity recovers", () => {
    expect(
      chatFreshnessNoticeMode(ready({ status: "unavailable", lastKnownPending: true }), false),
    ).toBe("unverified");
    expect(
      chatFreshnessNoticeMode(ready({ status: "loading", lastKnownPending: true }), false),
    ).toBe("unverified");
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  it("uses the save signal only until the query verifies current or no environment", () => {
    expect(chatFreshnessNoticeMode(ready({ status: "unavailable" }), true)).toBe("saved");
    expect(chatFreshnessNoticeMode(ready({ recorded: false, keys: [] }), true)).toBe("saved");
    expect(chatFreshnessNoticeMode(ready({ status: "loading" }), true)).toBe("saved");
    expect(chatFreshnessNoticeMode(ready({ keys: [] }), true)).toBe("none");
    expect(
      chatFreshnessNoticeMode(ready({ environment: false, recorded: false, keys: [] }), true),
    ).toBe("none");
  });

  it("keeps a previously verified warning unverified, not saved, after a save", () => {
    expect(
      chatFreshnessNoticeMode(ready({ status: "unavailable", lastKnownPending: true }), true),
    ).toBe("unverified");
    expect(chatFreshnessNoticeMode(ready(), true)).toBe("pending");
  });
});
