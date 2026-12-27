import { afterEach, describe, expect, it } from "vitest";
import {
  enqueueSettingsSave,
  isSettingsSavePending,
  resetSettingsSaveQueueForTest,
} from "./settings-save-queue";

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("settings save queue", () => {
  afterEach(() => resetSettingsSaveQueueForTest());

  it("keeps one request in flight and coalesces later changes into the latest state", async () => {
    const sent: unknown[] = [];
    const gates: Array<() => void> = [];
    resetSettingsSaveQueueForTest(
      (payload) =>
        new Promise((resolve) => {
          sent.push(payload);
          gates.push(() => resolve(undefined));
        }),
    );
    let state = 1;
    const build = () => ({ v: state });
    enqueueSettingsSave(build);
    state = 2;
    enqueueSettingsSave(build);
    state = 3;
    enqueueSettingsSave(build);
    await tick();
    expect(sent).toEqual([{ v: 1 }]);
    expect(isSettingsSavePending()).toBe(true);
    gates[0]();
    await tick();
    expect(sent).toEqual([{ v: 1 }, { v: 3 }]);
    gates[1]();
    await tick();
    expect(isSettingsSavePending()).toBe(false);
  });

  it("a failed save does not block the next one", async () => {
    const sent: unknown[] = [];
    let fail = true;
    resetSettingsSaveQueueForTest(async (payload) => {
      sent.push(payload);
      if (fail) throw new Error("x");
    });
    enqueueSettingsSave(() => ({ v: 1 }));
    await tick();
    fail = false;
    enqueueSettingsSave(() => ({ v: 2 }));
    await tick();
    expect(sent).toEqual([{ v: 1 }, { v: 2 }]);
    expect(isSettingsSavePending()).toBe(false);
  });
});
