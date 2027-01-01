import { describe, expect, it } from "vitest";
import { sessionId, taskId } from "@/lib/types/ids";
import { resolveDefaultSessionId } from "./default-session";

const primary = {
  id: sessionId("old"),
  task_id: taskId("task"),
  default_session_id: sessionId("new"),
};
const target = { id: sessionId("new"), task_id: taskId("task") };

describe("resolveDefaultSessionId", () => {
  it("uses the backend destination only while it belongs to the task", () => {
    expect(resolveDefaultSessionId([primary, target], primary.id)).toBe(target.id);
    expect(resolveDefaultSessionId([primary], primary.id)).toBe(primary.id);
    expect(
      resolveDefaultSessionId([primary, { ...target, task_id: taskId("other") }], primary.id),
    ).toBe(primary.id);
  });

  it("keeps the selection when the summary has no destination", () => {
    expect(resolveDefaultSessionId([target], target.id)).toBe(target.id);
    expect(resolveDefaultSessionId([target], "missing")).toBe("missing");
    expect(resolveDefaultSessionId([target], null)).toBeNull();
  });
});
