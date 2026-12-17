import { describe, expect, it } from "vitest";
import { roleHintKey } from "./create-agent-dialog";

describe("roleHintKey", () => {
  it("prefers the assistant permissions note when an assistant is selected", () => {
    expect(roleHintKey("assistant", true)).toBe("office:assistantPermissionsNote");
  });

  it("shows the CEO notice only for non-assistant roles", () => {
    expect(roleHintKey("worker", true)).toBe("office:ceoAlreadyAssigned");
    expect(roleHintKey("worker", false)).toBe("office:ceoManagesOtherAgentsWorkersExecute");
  });
});
