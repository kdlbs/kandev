import { describe, expect, it } from "vitest";
import { retainedCronSchedule, validateScheduleDraft, type CronDraft } from "./cron-reconcile";
import type { RoutineTrigger } from "@/lib/state/slices/office/types";

function trigger(patch: Partial<RoutineTrigger>): RoutineTrigger {
  return {
    id: "trigger-1",
    routineId: "routine-1",
    kind: "cron",
    cronExpression: "0 9 * * 1",
    timezone: "UTC",
    enabled: true,
    createdAt: "",
    ...patch,
  } as RoutineTrigger;
}

const UNSUPPORTED = "unsupported-kind";

const cached: CronDraft = {
  triggerKind: "cron",
  cronExpression: "0 9 * * 1",
  timezone: "UTC",
};

describe("validateScheduleDraft", () => {
  it("keeps a valid replacement schedule", () => {
    expect(validateScheduleDraft({ ...cached, cronExpression: "0 10 * * 1" }, [trigger({})])).toBe(
      null,
    );
  });

  it("rejects a blank replacement of an existing cron schedule", () => {
    expect(validateScheduleDraft({ ...cached, cronExpression: "  " }, [trigger({})])).toBe(
      "missing-expression",
    );
  });

  it("allows a routine without a schedule to save unrelated edits", () => {
    expect(validateScheduleDraft({ ...cached, cronExpression: "" }, [])).toBe(null);
  });

  it("rejects creating or converting to webhook", () => {
    expect(validateScheduleDraft({ ...cached, triggerKind: "webhook" }, [trigger({})])).toBe(
      UNSUPPORTED,
    );
    expect(validateScheduleDraft({ ...cached, triggerKind: "webhook" }, [])).toBe(UNSUPPORTED);
  });

  it("keeps reading an existing webhook routine", () => {
    expect(
      validateScheduleDraft({ ...cached, triggerKind: "webhook" }, [
        trigger({ kind: "webhook", cronExpression: "" }),
      ]),
    ).toBe(null);
  });

  it("rejects converting between existing trigger kinds", () => {
    expect(
      validateScheduleDraft({ ...cached, triggerKind: "webhook" }, [
        trigger({}),
        trigger({ id: "trigger-2", kind: "webhook", cronExpression: "" }),
      ]),
    ).toBe(UNSUPPORTED);
    expect(validateScheduleDraft(cached, [trigger({ kind: "webhook", cronExpression: "" })])).toBe(
      UNSUPPORTED,
    );
  });
});

describe("retainedCronSchedule", () => {
  it("names the active expression and timezone", () => {
    expect(retainedCronSchedule([trigger({ timezone: "Europe/Lisbon" })])).toBe(
      "0 9 * * 1 (Europe/Lisbon)",
    );
  });

  it("returns null when there is no cron schedule", () => {
    expect(retainedCronSchedule([])).toBe(null);
  });
});
