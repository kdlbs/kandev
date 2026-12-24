import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { renderSessionOrLoadState } from "./file-browser-load-state";

const RAW_SESSION_ERROR = "raw environment preparation failure";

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
        expect(screen.getByTestId("file-tree-waiting")).toBeTruthy();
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
    expect(screen.queryByTestId("file-tree-waiting")).toBeNull();
    expect(screen.getByTestId("workspace-retry")).toBeTruthy();
  });
});
