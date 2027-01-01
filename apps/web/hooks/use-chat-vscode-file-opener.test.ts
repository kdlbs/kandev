import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { EditorOption } from "@/lib/types/http";

const fixtures = vi.hoisted(() => ({
  editors: [] as EditorOption[],
  supported: true as boolean | undefined,
  usesDesktopWorkbench: true,
  dockviewApi: {} as object | null,
  open: vi.fn(),
  client: { request: vi.fn() } as { request: ReturnType<typeof vi.fn> } | null,
}));

vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => fixtures.client }));

vi.mock("@/hooks/domains/settings/use-editors", () => ({
  useEditors: () => ({ editors: fixtures.editors, loaded: true, loading: false }),
}));

vi.mock("@/hooks/use-open-session-in-editor", () => ({
  useOpenSessionInEditor: () => ({ open: fixtures.open, status: "idle", isLoading: false }),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ usesDesktopWorkbench: fixtures.usesDesktopWorkbench }),
}));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: (selector: (state: { api: object | null }) => unknown) =>
    selector({ api: fixtures.dockviewApi }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ embeddedVscodeSupport: { bySessionId: { "session-1": fixtures.supported } } }),
}));

import { useChatVscodeFileOpener } from "./use-chat-vscode-file-opener";

const ADR_PATH = "catalog/docs/adr/0067.md";

const EMBEDDED: EditorOption = {
  id: "embedded",
  type: "internal_vscode",
  name: "VS Code (Embedded)",
  kind: "internal_vscode",
  installed: true,
  enabled: true,
};

const WORKTREES = [
  { id: "wt-catalog", path: "/tasks/t1/catalog" },
  { id: "wt-web", path: "/tasks/t1/web" },
];

function renderOpener(
  sessionId: string | null = "session-1",
  workspacePath: string | null = "/tasks/t1",
) {
  return renderHook(() =>
    useChatVscodeFileOpener({ sessionId, workspacePath, worktrees: WORKTREES }),
  ).result.current;
}

beforeEach(() => {
  fixtures.editors = [EMBEDDED];
  fixtures.supported = true;
  fixtures.usesDesktopWorkbench = true;
  fixtures.dockviewApi = {};
  fixtures.open.mockReset();
});

describe("useChatVscodeFileOpener availability", () => {
  it("offers an opener when embedded VS Code is enabled and supported on desktop", () => {
    expect(renderOpener()).toBeDefined();
  });

  it.each([
    ["no session", () => renderOpener(null)],
    [
      "unknown support",
      () => {
        fixtures.supported = undefined;
        return renderOpener();
      },
    ],
    [
      "unsupported executor",
      () => {
        fixtures.supported = false;
        return renderOpener();
      },
    ],
    [
      "disabled editor",
      () => {
        fixtures.editors = [{ ...EMBEDDED, enabled: false }];
        return renderOpener();
      },
    ],
    [
      "a layout without the desktop workbench",
      () => {
        fixtures.usesDesktopWorkbench = false;
        return renderOpener();
      },
    ],
    [
      "no mounted Dockview workbench",
      () => {
        fixtures.dockviewApi = null;
        return renderOpener();
      },
    ],
  ])("offers no opener with %s", (_label, run) => {
    expect(run()).toBeUndefined();
  });
});

describe("useChatVscodeFileOpener target mapping", () => {
  it("opens a workspace-root path in its worktree with the cursor target", () => {
    const opener = renderOpener()!;

    expect(opener.canOpen(ADR_PATH)).toBe(true);
    opener.open(ADR_PATH, 12, 3);

    expect(fixtures.open).toHaveBeenCalledWith({
      editorId: "embedded",
      filePath: "docs/adr/0067.md",
      worktreeId: "wt-catalog",
      worktreeDir: "catalog",
      line: 12,
      column: 3,
    });
  });

  it("opens a path from inside a single worktree root as-is", () => {
    const opener = renderOpener("session-1", "/tasks/t1/web")!;

    opener.open("src/app.ts", 0, 0);

    expect(fixtures.open).toHaveBeenCalledWith({
      editorId: "embedded",
      filePath: "src/app.ts",
      worktreeId: "wt-web",
      worktreeDir: undefined,
      line: undefined,
      column: undefined,
    });
  });

  it("rejects paths outside every worktree", () => {
    const opener = renderOpener()!;

    expect(opener.canOpen("notes/todo.md")).toBe(false);
    opener.open("notes/todo.md", 0, 0);
    expect(fixtures.open).not.toHaveBeenCalled();
  });
});

describe("useChatVscodeFileOpener existence", () => {
  it("checks the session's workspace listing for the file", async () => {
    fixtures.client = {
      request: vi.fn(async () => ({
        root: {
          name: "adr",
          path: "catalog/docs/adr",
          is_dir: true,
          children: [{ name: "0067.md", path: ADR_PATH, is_dir: false }],
        },
      })),
    };
    const opener = renderOpener()!;

    await expect(opener.exists(ADR_PATH)).resolves.toBe(true);
    await expect(opener.exists("catalog/docs/adr/0068.md")).resolves.toBe(false);
    expect(fixtures.client.request.mock.calls[0][1]).toMatchObject({
      session_id: "session-1",
      path: "catalog/docs/adr",
    });
  });

  it("reports missing without a connection", async () => {
    fixtures.client = null;

    await expect(renderOpener()!.exists(ADR_PATH)).resolves.toBe(false);
  });
});
