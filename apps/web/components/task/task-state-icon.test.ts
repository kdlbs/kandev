import { describe, expect, it } from "vitest";
import { getTaskStateIconLabelKey } from "./task-state-icon";

describe("getTaskStateIconLabelKey", () => {
  it("labels an idle in-progress task with its workflow state", () => {
    expect(
      getTaskStateIconLabelKey({
        state: "IN_PROGRESS",
        sessionState: "IDLE",
      }),
    ).toBe("common:taskStateInProgress");
  });
});
