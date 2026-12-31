import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { SystemJob } from "@/lib/types/system";

const mocks = vi.hoisted(() => ({
  useTrackedSystemJob: vi.fn(),
  useSystemJobs: vi.fn(),
}));

vi.mock("@/hooks/domains/system/use-system-jobs", () => ({
  useTrackedSystemJob: mocks.useTrackedSystemJob,
  useSystemJobs: mocks.useSystemJobs,
}));

import { JobProgressIndicator } from "./job-progress-indicator";

const pinnedJobID = "job-42";
const indicatorTestID = "system-job-self-update";

function job(overrides: Partial<SystemJob> = {}): SystemJob {
  return {
    id: "job-1",
    kind: "self-update",
    state: "succeeded",
    started_at: "2026-05-30T00:00:00.000Z",
    ...overrides,
  };
}

describe("JobProgressIndicator", () => {
  beforeEach(() => {
    mocks.useTrackedSystemJob.mockReset();
    mocks.useSystemJobs.mockReset();
  });

  afterEach(() => {
    cleanup();
  });

  it("renders a pinned job tracked by its owner when the websocket list missed it", () => {
    mocks.useTrackedSystemJob.mockReturnValue(job({ id: pinnedJobID }));
    mocks.useSystemJobs.mockReturnValue([]);

    render(<JobProgressIndicator kind="self-update" jobId={pinnedJobID} />);

    const indicator = screen.getByTestId(indicatorTestID);
    expect(indicator.getAttribute("data-state")).toBe("succeeded");
    expect(indicator.textContent).toContain("Done");
  });

  it("falls back to the latest kind-matched job when no id is pinned", () => {
    mocks.useTrackedSystemJob.mockReturnValue(undefined);
    mocks.useSystemJobs.mockReturnValue([job({ id: "job-2", state: "failed" })]);

    render(<JobProgressIndicator kind="self-update" />);

    expect(screen.getByTestId(indicatorTestID).getAttribute("data-state")).toBe("failed");
  });

  it("renders a cancelled job as a terminal state", () => {
    mocks.useTrackedSystemJob.mockReturnValue(job({ id: pinnedJobID, state: "cancelled" }));
    mocks.useSystemJobs.mockReturnValue([]);

    render(<JobProgressIndicator kind="self-update" jobId={pinnedJobID} />);

    expect(screen.getByTestId(indicatorTestID).getAttribute("data-state")).toBe("cancelled");
    expect(screen.getByTestId(indicatorTestID).textContent).toContain("Cancelled");
  });

  it("allows a flow-specific success label", () => {
    mocks.useTrackedSystemJob.mockReturnValue(job({ id: pinnedJobID, state: "succeeded" }));
    mocks.useSystemJobs.mockReturnValue([]);

    render(
      <JobProgressIndicator
        kind="self-update"
        jobId={pinnedJobID}
        successLabel="Restarting service"
      />,
    );

    expect(screen.getByText("Restarting service")).not.toBeNull();
    expect(screen.queryByText("Done")).toBeNull();
  });
});
