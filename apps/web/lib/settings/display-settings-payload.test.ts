import { describe, expect, it } from "vitest";
import { enqueueSettingsSave, resetSettingsSaveQueueForTest } from "./settings-save-queue";
import { createDefaultUserSettings } from "@/lib/ssr/user-settings";
import {
  buildSettingsUpdatePayload,
  buildQueuedSettingsPayload,
  guardPendingSave,
  keepQueuedFields,
} from "./display-settings-payload";

describe("display settings payload", () => {
  it("sends the set and the derived legacy value", () => {
    const base = { ...createDefaultUserSettings(), workspaceId: "w" };
    expect(buildSettingsUpdatePayload({ ...base, workflowFilterIds: ["a"] })).toMatchObject({
      workflow_filter_ids: ["a"],
      workflow_filter_id: "a",
    });
    expect(buildSettingsUpdatePayload({ ...base, workflowFilterIds: ["a", "b"] })).toMatchObject({
      workflow_filter_ids: ["a", "b"],
      workflow_filter_id: "",
    });
  });

  it("echo guard keeps local queue fields and applies the rest", () => {
    const local = {
      ...createDefaultUserSettings(),
      workflowFilterIds: ["b"],
      repositoryIds: ["r"],
    };
    const incoming = {
      ...createDefaultUserSettings(),
      workflowFilterIds: ["a"],
      repositoryIds: [],
      preferredShell: "zsh",
    };
    const merged = keepQueuedFields(incoming, local);
    expect(merged.workflowFilterIds).toEqual(["b"]);
    expect(merged.repositoryIds).toEqual(["r"]);
    expect(merged.preferredShell).toBe("zsh");
  });

  it("queues no payload before settings have loaded", () => {
    expect(
      buildQueuedSettingsPayload({ ...createDefaultUserSettings(), loaded: false }),
    ).toBeNull();
    expect(
      buildQueuedSettingsPayload({ ...createDefaultUserSettings(), loaded: true }),
    ).not.toBeNull();
  });
});

describe("guardPendingSave", () => {
  it("holds queued fields back from fetched settings only while a save is pending", async () => {
    const local = { ...createDefaultUserSettings(), workflowFilterIds: ["mine"] };
    const fetched = { ...createDefaultUserSettings(), workflowFilterIds: ["theirs"] };
    expect(guardPendingSave(fetched, local).workflowFilterIds).toEqual(["theirs"]);

    let release: () => void = () => {};
    resetSettingsSaveQueueForTest(
      () =>
        new Promise<void>((resolve) => {
          release = resolve;
        }),
    );
    enqueueSettingsSave(() => ({ x: 1 }));
    expect(guardPendingSave(fetched, local).workflowFilterIds).toEqual(["mine"]);
    release();
    resetSettingsSaveQueueForTest();
  });
});
