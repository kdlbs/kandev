import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AppState } from "@/lib/state/store";

const mocks = vi.hoisted(() => ({
  list: vi.fn(),
  setTaskSession: vi.fn(),
  state: {} as AppState,
}));

vi.mock("@/lib/api", () => ({
  listSessionRouteEvents: (...args: unknown[]) => mocks.list(...args),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: <T,>(selector: (state: AppState) => T) => selector(mocks.state),
  useAppStoreApi: () => ({ getState: () => mocks.state }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

import { RouteEventHistory } from "./route-event-history";

function stateFor(options: {
  dynamicRouting: boolean;
  routeGeneration?: number;
  routeEvents?: Array<{
    id: string;
    execution_profile_id: string;
    route_generation: number;
    reason: string;
    created_at: string;
  }>;
}): AppState {
  return {
    features: { dynamicAgentRouting: options.dynamicRouting },
    agentProfiles: { items: [] },
    taskSessions: {
      items: {
        "session-1": {
          id: "session-1",
          route_generation: options.routeGeneration,
          route_events: options.routeEvents,
        },
      },
    },
    setTaskSession: mocks.setTaskSession,
  } as unknown as AppState;
}

beforeEach(() => {
  mocks.list.mockReset();
  mocks.setTaskSession.mockReset();
  mocks.list.mockResolvedValue({
    events: [
      {
        id: "candidate-1:2",
        execution_profile_id: "candidate-1",
        route_generation: 2,
        reason: "candidate_order",
        created_at: "2026-12-30T00:00:00Z",
      },
    ],
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("RouteEventHistory loading", () => {
  it("does not fetch route events while dynamic routing is off", async () => {
    mocks.state = stateFor({ dynamicRouting: false, routeGeneration: 2 });
    render(<RouteEventHistory sessionId="session-1" />);
    await act(async () => {});
    expect(mocks.list).not.toHaveBeenCalled();
  });

  it("does not fetch route events for a non-dynamic session", async () => {
    mocks.state = stateFor({ dynamicRouting: true });
    render(<RouteEventHistory sessionId="session-1" />);
    await act(async () => {});
    expect(mocks.list).not.toHaveBeenCalled();
  });

  it("merges a live route row with its durable history row for the same candidate and generation", async () => {
    mocks.list.mockResolvedValue({
      events: [
        {
          id: "candidate-1:2:0",
          execution_profile_id: "candidate-1",
          route_generation: 2,
          reason: "candidate_order",
          created_at: "2026-12-30T00:00:00Z",
        },
      ],
    });
    mocks.state = stateFor({
      dynamicRouting: true,
      routeGeneration: 2,
      routeEvents: [
        {
          id: "candidate-1:2",
          execution_profile_id: "candidate-1",
          route_generation: 2,
          reason: "candidate_order",
          created_at: "2026-12-30T00:00:00Z",
        },
      ],
    });
    render(<RouteEventHistory sessionId="session-1" />);
    await waitFor(() => expect(mocks.setTaskSession).toHaveBeenCalled());
    const updated = mocks.setTaskSession.mock.calls[0][0] as {
      route_events: Array<{ id: string }>;
    };
    expect(updated.route_events).toHaveLength(1);
  });

  it("hydrates durable route rows for a dynamic session", async () => {
    mocks.state = stateFor({ dynamicRouting: true, routeGeneration: 2 });
    render(<RouteEventHistory sessionId="session-1" />);
    await waitFor(() => expect(mocks.list).toHaveBeenCalledWith("session-1"));
    expect(mocks.setTaskSession).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "session-1",
        route_events: [
          expect.objectContaining({
            id: "candidate-1:2",
            route_generation: 2,
          }),
        ],
      }),
    );
  });
});

describe("RouteEventHistory rows", () => {
  const renderEvents = async (...reasons: string[]) => {
    mocks.state = stateFor({
      dynamicRouting: true,
      routeGeneration: reasons.length,
      routeEvents: reasons.map((reason, index) => ({
        id: `candidate-${index + 1}:${index + 1}`,
        execution_profile_id: `candidate-${index + 1}`,
        route_generation: index + 1,
        reason,
        created_at: `2026-12-30T00:0${index}:00Z`,
      })),
    });
    render(<RouteEventHistory sessionId="session-1" />);
    await act(async () => {});
    return screen.queryAllByTestId("route-event-row").map((row) => row.dataset.routeGeneration);
  };

  it("does not show the initial selection as a change", async () => {
    expect(await renderEvents("candidate_order")).toEqual([]);
    expect(screen.queryByTestId("route-event-history")).toBeNull();
  });

  it("shows a change after the initial selection", async () => {
    expect(await renderEvents("candidate_order", "quota_limited")).toEqual(["2"]);
  });

  it("keeps a first generation that records another reason", async () => {
    expect(await renderEvents("no_eligible_candidate")).toEqual(["1"]);
  });
});
