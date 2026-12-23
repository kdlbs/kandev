import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { EnvironmentKeptChip } from "./environment-kept-chip";

const ws = vi.hoisted(() => ({ request: vi.fn(), retry: vi.fn(async () => {}) }));

vi.mock("@/lib/ws/connection", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  getWebSocketClient: () => ({ request: ws.request }),
}));
vi.mock("@/lib/state/task-environment-freshness", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  retryTaskEnvironmentFreshness: ws.retry,
}));

const SESSION_ID = "session-1";

afterEach(cleanup);

function renderChip(kept: boolean) {
  render(
    <StateProvider
      initialState={
        {
          environmentFreshnessBySession: {
            [SESSION_ID]: {
              status: "ready",
              environment: true,
              recorded: true,
              keys: [{ key: "API_URL", change: "changed" }],
              identity: "environment-1:execution-1",
              lastKnownPending: true,
              revision: "rev-1",
              kept,
            },
          },
        } as never
      }
    >
      <EnvironmentKeptChip sessionId={SESSION_ID} />
    </StateProvider>,
  );
}

describe("EnvironmentKeptChip", () => {
  it("is absent until the user keeps old values", () => {
    renderChip(false);
    expect(screen.queryByTestId("env-kept-chip")).toBeNull();
  });

  it("names the state and brings the warning back", async () => {
    ws.request.mockResolvedValueOnce({ kept: false });
    renderChip(true);

    const chip = screen.getByRole("button", {
      name: "The agent uses old environment values. Show the warning.",
    });
    await act(async () => fireEvent.click(chip));

    expect(ws.request).toHaveBeenCalledWith("task.environment.keep", {
      session_id: SESSION_ID,
      revision: "rev-1",
      keep: false,
    });
    expect(screen.queryByTestId("env-kept-chip")).toBeNull();
    expect(ws.retry).toHaveBeenCalledWith(expect.anything(), SESSION_ID);
  });
});
