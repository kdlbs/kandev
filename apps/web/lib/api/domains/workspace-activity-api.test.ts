import { describe, expect, it, vi } from "vitest";
import { fetchJson } from "../client";
import { readWorkspaceActivity } from "./workspace-activity-api";

vi.mock("../client", () => ({ fetchJson: vi.fn() }));

function mockEventTime(occurredAt: string) {
  const page = {
    events: [{ id: "task:one", kind: "task_created", occurred_at: occurredAt }],
    next_cursor: "",
  };
  vi.mocked(fetchJson).mockResolvedValueOnce(page);
  return page;
}

describe("recent workspace activity", () => {
  it.each(["0", "2026-02-30T12:00:00Z"])("rejects malformed timestamps (%s)", async (value) => {
    mockEventTime(value);
    await expect(readWorkspaceActivity("board", "", new AbortController().signal)).rejects.toThrow(
      "Unsupported workspace activity projection",
    );
  });

  it("accepts a valid RFC3339 timestamp with fractional seconds", async () => {
    const page = mockEventTime("2026-02-28T12:00:00.123456789Z");
    await expect(readWorkspaceActivity("board", "", new AbortController().signal)).resolves.toEqual(
      page,
    );
  });
});
