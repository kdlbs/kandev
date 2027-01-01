import { describe, expect, it } from "vitest";
import type { RunEvent } from "@/lib/api/domains/office-runs-api";
import { summarizeCommentRunActivity } from "./comment-run-activity";

function event(seq: number, event_type: string): RunEvent {
  return {
    seq,
    event_type,
    level: "info",
    payload: "untrusted diagnostic text",
    created_at: `2026-12-02T10:42:0${seq}Z`,
  };
}

describe("Office comment activity evidence", () => {
  it("uses launch evidence for details without treating a claim as agent activity", () => {
    const result = summarizeCommentRunActivity([event(1, "init"), event(2, "adapter.invoke")]);
    expect(result.lastActivityAt).toBeUndefined();
    expect(result.milestones.map((row) => row.seq)).toEqual([2, 1]);
  });

  it("uses the last verified agent action, retaining only readable recent evidence", () => {
    const result = summarizeCommentRunActivity([
      event(1, "init"),
      event(2, "adapter.invoke"),
      event(3, "runtime.action"),
      event(4, "step"),
      event(5, "unrecognized"),
      event(6, "checkout.contended"),
    ]);
    expect(result.lastActivityAt).toBe("2026-12-02T10:42:04Z");
    expect(result.milestones.map((row) => row.seq)).toEqual([6, 4, 3]);
    expect(JSON.stringify(result)).not.toContain("untrusted diagnostic text");
  });

  it("resets activity evidence at the latest claim after a requeue", () => {
    const result = summarizeCommentRunActivity([
      event(1, "init"),
      event(2, "runtime.action"),
      event(3, "error"),
      event(4, "init"),
    ]);

    expect(result.lastActivityAt).toBeUndefined();
    expect(result.milestones.map((row) => row.seq)).toEqual([4]);
  });

  it("omits malformed timestamps, including dates normalized by Date.parse", () => {
    const result = summarizeCommentRunActivity([
      event(1, "init"),
      { ...event(2, "runtime.action"), created_at: "0" },
      { ...event(3, "step"), created_at: "2026-02-30T12:00:00Z" },
    ]);
    expect(result.lastActivityAt).toBeUndefined();
    expect(result.milestones.map((row) => row.seq)).toEqual([1]);
  });
});
