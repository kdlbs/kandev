import { describe, expect, it } from "vitest";
import { environmentAgentctlReady } from "./use-session-agentctl";

const ENVIRONMENT_ID = "env-1";
const FAILED_SESSION_ID = "failed-sibling";
const SELECTED_SESSION_ID = "session-1";

describe("environmentAgentctlReady session readiness", () => {
  it("recognizes the selected session's ready execution", () => {
    expect(
      environmentAgentctlReady(
        {
          environmentIdBySessionId: { [SELECTED_SESSION_ID]: ENVIRONMENT_ID },
          taskSessions: {
            items: {
              [SELECTED_SESSION_ID]: { id: SELECTED_SESSION_ID, state: "WAITING_FOR_INPUT" },
            },
          },
          sessionAgentctl: {
            itemsBySessionId: { [SELECTED_SESSION_ID]: { status: "ready" } },
          },
        },
        SELECTED_SESSION_ID,
      ),
    ).toBe(true);
  });

  it("derives selected readiness from its live state on a cold boot", () => {
    expect(
      environmentAgentctlReady(
        {
          environmentIdBySessionId: { [SELECTED_SESSION_ID]: ENVIRONMENT_ID },
          taskSessions: {
            items: {
              [SELECTED_SESSION_ID]: { id: SELECTED_SESSION_ID, state: "WAITING_FOR_INPUT" },
            },
          },
          sessionAgentctl: { itemsBySessionId: {} },
        },
        SELECTED_SESSION_ID,
      ),
    ).toBe(true);
  });

  it("lets an explicit starting status win over a live session state", () => {
    expect(
      environmentAgentctlReady(
        {
          environmentIdBySessionId: { [SELECTED_SESSION_ID]: ENVIRONMENT_ID },
          taskSessions: {
            items: {
              [SELECTED_SESSION_ID]: { id: SELECTED_SESSION_ID, state: "WAITING_FOR_INPUT" },
            },
          },
          sessionAgentctl: {
            itemsBySessionId: { [SELECTED_SESSION_ID]: { status: "starting" } },
          },
        },
        SELECTED_SESSION_ID,
      ),
    ).toBe(false);
  });
});

describe("environmentAgentctlReady shared sibling readiness", () => {
  it("derives readiness from a live sibling in the same environment on a cold boot", () => {
    expect(
      environmentAgentctlReady(
        {
          environmentIdBySessionId: {
            [FAILED_SESSION_ID]: ENVIRONMENT_ID,
            "live-sibling": ENVIRONMENT_ID,
          },
          taskSessions: {
            items: {
              [FAILED_SESSION_ID]: {
                id: FAILED_SESSION_ID,
                state: "FAILED",
                task_environment_id: ENVIRONMENT_ID,
              },
              "live-sibling": {
                id: "live-sibling",
                state: "WAITING_FOR_INPUT",
                task_environment_id: ENVIRONMENT_ID,
              },
            },
          },
          sessionAgentctl: { itemsBySessionId: {} },
        },
        FAILED_SESSION_ID,
      ),
    ).toBe(true);
  });

  it("requires a live sibling and ignores stale self status for failed sessions", () => {
    const state = {
      environmentIdBySessionId: { [FAILED_SESSION_ID]: ENVIRONMENT_ID },
      taskSessions: {
        items: {
          [FAILED_SESSION_ID]: {
            id: FAILED_SESSION_ID,
            state: "FAILED" as const,
            task_environment_id: ENVIRONMENT_ID,
          },
        },
      },
      sessionAgentctl: {
        itemsBySessionId: { [FAILED_SESSION_ID]: { status: "ready" } },
      },
    };
    expect(environmentAgentctlReady(state, FAILED_SESSION_ID)).toBe(true);
    expect(
      environmentAgentctlReady(state, FAILED_SESSION_ID, undefined, { requireSibling: true }),
    ).toBe(false);
  });

  it("keeps failed sessions unavailable without a live sibling in their environment", () => {
    expect(
      environmentAgentctlReady(
        {
          environmentIdBySessionId: {
            [FAILED_SESSION_ID]: ENVIRONMENT_ID,
            "foreign-live": "env-2",
          },
          taskSessions: {
            items: {
              [FAILED_SESSION_ID]: {
                id: FAILED_SESSION_ID,
                state: "FAILED",
                task_environment_id: ENVIRONMENT_ID,
              },
              "foreign-live": {
                id: "foreign-live",
                state: "WAITING_FOR_INPUT",
                task_environment_id: "env-2",
              },
            },
          },
          sessionAgentctl: { itemsBySessionId: {} },
        },
        FAILED_SESSION_ID,
      ),
    ).toBe(false);
  });
});
