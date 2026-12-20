import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { PRStatsPanel } from "./pr-stats";

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "http://api.test" }),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.4
it("omits the range for Settings", async () => {
  const request = vi.fn().mockResolvedValue(
    Response.json({
      total_prs_created: 12,
      total_prs_reviewed: 3,
      total_comments: 5,
      ci_pass_rate: 1,
      approval_rate: 1,
      avg_time_to_merge_hours: 4,
      prs_by_day: [],
    }),
  );
  vi.stubGlobal("fetch", request);
  render(<PRStatsPanel workspaceId="ws-1" />);
  await screen.findByText("12");
  expect(request.mock.calls[0][0]).toBe("http://api.test/api/v1/github/stats?workspace_id=ws-1");
});
