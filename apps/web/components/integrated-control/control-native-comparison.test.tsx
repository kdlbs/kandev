import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { ApiError } from "@/lib/api/client";
import { formatDateTime, formatNumber } from "@/lib/i18n/formats";
import type { NativeDashboard } from "@/lib/types/control-native";
import { ControlNativeComparison } from "./control-native-comparison";

const api = vi.hoisted(() => ({ native: vi.fn() }));
vi.mock("@/lib/api/domains/control-native-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/control-native-api")>()),
  readNativeDashboard: api.native,
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: vi.fn() }),
}));

const workspace = {
  id: "alpha",
  name: "Alpha",
  owner_id: "owner",
  created_at: "2026-01-01",
  updated_at: "2026-01-01",
  scopes: ["workspace.read"],
};

const dashboard: NativeDashboard = {
  workspace_id: "alpha",
  generated_at: "2026-11-09T12:00:00Z",
  since: "2026-11-08T12:00:00Z",
  basis: "recorded_task_session_queue_transition_state",
  inference_state: "unknown",
  tasks: { IN_PROGRESS: 1234 },
  task_stages: [
    {
      state: "IN_PROGRESS",
      step_id: "work-1",
      step_name: "Build",
      stage_type: "work",
      count: 1234,
    },
  ],
  sessions: { RUNNING: 2345, FAILED: 3456 },
  waiting_input_tasks: 4567,
  queued_messages: 5678,
  transitions_24h: 6789,
  completed_tasks_24h: 7890,
};

beforeEach(() => {
  api.native.mockReset().mockResolvedValue(dashboard);
});
afterEach(cleanup);

describe("ControlNativeComparison formatting", () => {
  it("formats counts and retained timestamps for the active locale", async () => {
    const revision = {};
    const { rerender } = render(
      <StateProvider>
        <ControlNativeComparison workspaces={[workspace]} revision={revision} />
      </StateProvider>,
    );

    await waitFor(() => expect(screen.getByText(`Build: ${formatNumber(1234)}`)).toBeTruthy());
    for (const count of [1234, 2345, 3456, 4567, 5678, 6789, 7890]) {
      expect(screen.getAllByText(formatNumber(count)).length).toBeGreaterThan(0);
    }

    api.native.mockRejectedValueOnce(new ApiError("temporary", 503, {}));
    rerender(
      <StateProvider>
        <ControlNativeComparison workspaces={[workspace]} revision={{}} />
      </StateProvider>,
    );

    const alert = await screen.findByRole("alert");
    const match = alert.textContent?.match(/showing values from (.+)$/);
    expect(match).toBeTruthy();
    expect(match?.[1]).not.toMatch(/^\d{4}-\d{2}-\d{2}T/);
    expect(match?.[1]).toBe(formatDateTime(new Date().toISOString()));
  });
});
