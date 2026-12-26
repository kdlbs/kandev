import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { renderSessionOrLoadState } from "./file-browser-load-state";

const RAW_SESSION_ERROR = "raw environment preparation failure";
const ENDED_TEST_ID = "file-tree-ended";
const WAITING_TEST_ID = "file-tree-waiting";

afterEach(cleanup);

describe("renderSessionOrLoadState", () => {
  it.each(["loading", "waiting", "manual"])(
    "does not replace a usable tree during %s",
    (loadState) => {
      expect(
        renderSessionOrLoadState({
          isSessionFailed: false,
          sessionError: null,
          loadState,
          isLoadingTree: false,
          tree: {
            name: "",
            path: "",
            is_dir: true,
            children: [{ name: "ready.ts", path: "ready.ts", is_dir: false }],
          },
          loadError: "temporarily unavailable",
          onRetry: () => {},
        }),
      ).toBeNull();
    },
  );

  it("keeps a live task file tree visible when the selected session tab is failed", () => {
    expect(
      renderSessionOrLoadState({
        isSessionFailed: true,
        sessionError: RAW_SESSION_ERROR,
        loadState: "ready",
        isLoadingTree: false,
        tree: {
          name: "",
          path: "",
          is_dir: true,
          children: [{ name: "shared.ts", path: "shared.ts", is_dir: false }],
        },
        loadError: null,
        onRetry: () => {},
      }),
    ).toBeNull();
  });

  it("uses the compact workspace failure state for failed sessions", () => {
    const result = renderSessionOrLoadState({
      isSessionFailed: true,
      sessionError: RAW_SESSION_ERROR,
      loadState: "idle",
      isLoadingTree: false,
      tree: null,
      loadError: null,
      onRetry: () => {},
    });

    render(<>{result}</>);

    expect(screen.getByTestId("workspace-unavailable")).toBeTruthy();
    expect(screen.getByText("Workspace unavailable")).toBeTruthy();
    expect(screen.getByText("Technical details")).toBeTruthy();
    expect(screen.getByText(RAW_SESSION_ERROR)).toBeTruthy();
    expect(screen.queryByText("Session failed")).toBeNull();
  });
});

describe("renderSessionOrLoadState shared workspace readiness", () => {
  it.each(["loading", "waiting"])(
    "shows %s for a failed session when the shared environment has a live sibling",
    (loadState) => {
      const result = renderSessionOrLoadState({
        isSessionFailed: true,
        sharedAgentctlReady: true,
        sessionError: RAW_SESSION_ERROR,
        loadState,
        isLoadingTree: loadState === "loading",
        tree: null,
        loadError: null,
        onRetry: () => {},
      });

      render(<>{result}</>);

      expect(screen.queryByTestId("workspace-unavailable")).toBeNull();
      if (loadState === "waiting") {
        expect(screen.getByTestId(WAITING_TEST_ID)).toBeTruthy();
      }
    },
  );

  it("surfaces workspace restoration failures instead of waiting forever", () => {
    const onRestoreWorkspace = () => {};
    const result = renderSessionOrLoadState({
      isSessionFailed: false,
      sessionError: null,
      loadState: "waiting",
      isLoadingTree: true,
      tree: null,
      loadError: null,
      environmentEnded: true,
      onRetry: () => {},
      workspaceRestoration: {
        taskId: "task-1",
        sessionId: "session-1",
        environmentId: "environment-1",
        revision: 1,
        status: "error",
        details: "workspace restore failed",
      },
      onRestoreWorkspace,
    });

    render(<>{result}</>);

    expect(screen.getByText("Couldn't reconnect to this task's workspace.")).toBeTruthy();
    expect(screen.queryByTestId(WAITING_TEST_ID)).toBeNull();
    expect(screen.getByTestId("workspace-retry")).toBeTruthy();
    expect(screen.queryByTestId(ENDED_TEST_ID)).toBeNull();
  });
});

describe("renderSessionOrLoadState for an ended setup environment", () => {
  it("keeps the normal loading state when only session completion is known", () => {
    const result = renderSessionOrLoadState({
      isSessionFailed: false,
      sessionError: null,
      loadState: "waiting",
      isLoadingTree: false,
      tree: null,
      loadError: null,
      onRetry: () => {},
    });

    render(<>{result}</>);

    expect(screen.getByTestId(WAITING_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId(ENDED_TEST_ID)).toBeNull();
  });

  it("preserves a loaded tree while its load state is idle", () => {
    const result = renderSessionOrLoadState({
      isSessionFailed: false,
      sessionError: null,
      loadState: "idle",
      isLoadingTree: false,
      tree: { name: "", path: "", is_dir: true, children: [] },
      loadError: null,
      onRetry: () => {},
    });

    expect(result).toBeNull();
  });

  it("shows the ended state for a released setup task without a loaded tree", () => {
    const result = renderSessionOrLoadState({
      isSessionFailed: false,
      sessionError: null,
      loadState: "idle",
      isLoadingTree: false,
      tree: null,
      loadError: null,
      environmentEnded: true,
      onRetry: () => {},
    });

    render(<>{result}</>);

    expect(screen.getByTestId(ENDED_TEST_ID)).toBeTruthy();
    expect(screen.getByText("This workspace has ended; files are unavailable.")).toBeTruthy();
  });

  it("keeps a loaded tree when a setup environment has ended", () => {
    const result = renderSessionOrLoadState({
      isSessionFailed: false,
      sessionError: null,
      loadState: "idle",
      isLoadingTree: false,
      tree: { name: "", path: "", is_dir: true, children: [] },
      loadError: null,
      environmentEnded: true,
      onRetry: () => {},
    });

    expect(result).toBeNull();
  });

  it("does not show ended while workspace restoration is ready", () => {
    const result = renderSessionOrLoadState({
      isSessionFailed: false,
      sessionError: null,
      loadState: "waiting",
      isLoadingTree: false,
      tree: null,
      loadError: null,
      environmentEnded: true,
      onRetry: () => {},
      workspaceRestoration: {
        taskId: "task-1",
        sessionId: "session-1",
        environmentId: "environment-1",
        revision: 1,
        status: "ready",
      },
    });

    render(<>{result}</>);

    expect(screen.getByTestId(WAITING_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId(ENDED_TEST_ID)).toBeNull();
  });
});
