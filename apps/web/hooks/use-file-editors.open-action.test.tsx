import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { FileContentResponse } from "@/lib/types/backend";
import type { FileEditorState } from "@/lib/state/dockview-store";

const mocks = vi.hoisted(() => {
  const fakeClient = {};
  const appStore = {
    getState: () => ({
      environmentIdBySessionId: {},
      userSettings: { markdownPreviewByDefault: mocks.markdownPreviewByDefault },
    }),
  };
  const toast = vi.fn();
  const requestFileContent = vi.fn();
  const addFileEditorPanel = vi.fn();
  const promotePreviewToPinned = vi.fn();

  type MockFileState = {
    instanceId?: symbol;
    path: string;
    repo?: string;
    name: string;
    content: string;
    originalContent: string;
    originalHash: string;
    isDirty: boolean;
    isBinary?: boolean;
    renderedPreview?: boolean;
  };

  type DockState = {
    api: null;
    openFiles: Map<string, MockFileState>;
    isRestoringLayout: boolean;
    setFileState: (key: string, state: MockFileState) => void;
    updateFileState: (key: string, updates: Partial<MockFileState>) => void;
    removeFileState: (key: string) => void;
    clearFileStates: () => void;
    addFileEditorPanel: ReturnType<typeof vi.fn>;
    promotePreviewToPinned: ReturnType<typeof vi.fn>;
  };

  let dockState: DockState;

  const resetDockState = () => {
    dockState = {
      api: null,
      openFiles: new Map(),
      isRestoringLayout: false,
      setFileState: vi.fn((key: string, state: MockFileState) => {
        dockState.openFiles.set(key, { ...state, instanceId: Symbol() });
      }),
      updateFileState: vi.fn((key: string, updates: Partial<MockFileState>) => {
        const current = dockState.openFiles.get(key);
        if (current) dockState.openFiles.set(key, { ...current, ...updates });
      }),
      removeFileState: vi.fn((key: string) => {
        dockState.openFiles.delete(key);
      }),
      clearFileStates: vi.fn(() => {
        dockState.openFiles.clear();
      }),
      addFileEditorPanel,
      promotePreviewToPinned,
    };
  };

  resetDockState();

  return {
    markdownPreviewByDefault: true,
    savedTabs: [] as Array<{ path: string; name: string }>,
    sessionId: "sess-1",
    fakeClient,
    appStore,
    toast,
    requestFileContent,
    addFileEditorPanel,
    promotePreviewToPinned,
    getDockState: () => dockState,
    resetDockState,
  };
});

vi.mock("@/components/editors/monaco/monaco-init", () => ({
  getMonacoInstance: () => null,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { tasks: { activeSessionId: string } }) => unknown) =>
    selector({ tasks: { activeSessionId: mocks.sessionId } }),
  useAppStoreApi: () => mocks.appStore,
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));

vi.mock("@/hooks/domains/session/use-session-git-status", () => ({
  useSessionGitStatus: () => null,
}));

vi.mock("@/lib/local-storage", () => ({
  getOpenFileTabs: () => mocks.savedTabs,
  setOpenFileTabs: vi.fn(),
  getActiveTabForSession: () => "chat",
  setActiveTabForSession: vi.fn(),
}));

vi.mock("@/lib/state/dockview-store", () => {
  const useDockviewStore = Object.assign(
    (selector: (state: ReturnType<typeof mocks.getDockState>) => unknown) =>
      selector(mocks.getDockState()),
    {
      getState: () => mocks.getDockState(),
      subscribe: vi.fn(() => vi.fn()),
    },
  );
  return { useDockviewStore };
});

vi.mock("@/lib/utils/file-diff", () => ({
  calculateHash: async (content: string) => `h:${content.length}`,
  generateUnifiedDiff: vi.fn(),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => mocks.fakeClient,
}));

vi.mock("@/lib/ws/workspace-files", () => ({
  requestFileContent: (...args: unknown[]) => mocks.requestFileContent(...args),
  updateFileContent: vi.fn(),
  deleteFile: vi.fn(),
}));

vi.mock("./file-editors-sync", () => ({
  useOpenFileWorkspaceSync: vi.fn(),
}));

import { useFileEditors } from "./use-file-editors";

const FIRST_PATH = "src/first.ts";
const SECOND_PATH = "src/second.ts";

function defer<T>() {
  let resolve: (value: T) => void = () => undefined;
  const promise = new Promise<T>((innerResolve) => {
    resolve = innerResolve;
  });
  return { promise, resolve };
}

function fileState(path: string, content: string): FileEditorState {
  return {
    path,
    name: path.split("/").pop() ?? path,
    content,
    originalContent: content,
    originalHash: `h:${content.length}`,
    isDirty: false,
  };
}

function fileResponse(path: string, content: string): FileContentResponse {
  return {
    path,
    content,
    is_binary: false,
  } as FileContentResponse;
}

describe("useFileEditors open actions", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.resetDockState();
    mocks.markdownPreviewByDefault = true;
  });

  it("opens ordinary Markdown in Preview by default", async () => {
    mocks.requestFileContent.mockResolvedValueOnce(fileResponse("README.md", "# Read me"));
    const { result } = renderHook(() => useFileEditors());
    await act(async () => result.current.openFile("README.md"));
    expect(mocks.getDockState().openFiles.get("README.md")?.renderedPreview).toBe(true);
  });

  it.each([
    ["README.md", false, false, false],
    ["README.mdx", true, false, true],
    ["image.md", true, true, false],
    ["index.html", true, false, false],
  ])("opens %s with default %s and binary %s", async (path, enabled, binary, expected) => {
    mocks.markdownPreviewByDefault = enabled;
    mocks.requestFileContent.mockResolvedValueOnce({
      ...fileResponse(path, "content"),
      is_binary: binary,
    });
    const { result } = renderHook(() => useFileEditors());
    await act(async () => result.current.openFile(path));
    expect(mocks.getDockState().openFiles.get(path)?.renderedPreview).toBe(expected);
  });

  it("preserves a buffer loaded while the ordinary open request is pending", async () => {
    const pending = defer<FileContentResponse>();
    mocks.requestFileContent.mockReturnValueOnce(pending.promise);
    const { result } = renderHook(() => useFileEditors());
    const opening = result.current.openFile("README.md");
    const buffer = {
      ...fileState("README.md", "user edit"),
      renderedPreview: false,
      isDirty: true,
    };
    mocks.getDockState().openFiles.set("README.md", buffer);
    await act(async () => {
      pending.resolve(fileResponse("README.md", "disk"));
      await opening;
    });
    expect(mocks.getDockState().openFiles.get("README.md")).toBe(buffer);
  });

  it("keeps a pending file open request alive when focusing an already-open file", async () => {
    const first = defer<FileContentResponse>();
    mocks.requestFileContent.mockReturnValueOnce(first.promise);
    const { result } = renderHook(() => useFileEditors());

    mocks.getDockState().openFiles.set(SECOND_PATH, fileState(SECOND_PATH, "second"));

    const pendingOpen = result.current.openFile(FIRST_PATH);
    await waitFor(() => expect(mocks.requestFileContent).toHaveBeenCalledTimes(1));

    await result.current.openFile(SECOND_PATH);

    first.resolve(fileResponse(FIRST_PATH, "first"));
    await pendingOpen;

    expect(mocks.getDockState().openFiles.get(FIRST_PATH)?.content).toBe("first");
    expect(mocks.addFileEditorPanel).toHaveBeenCalledWith(FIRST_PATH, "first.ts", {
      repo: undefined,
    });
  });

  // @covers AC-UI-FILE-EDITOR-MUTATION-002.1
  it("selects an existing repo-scoped buffer when Files uses the workspace path", async () => {
    const { result } = renderHook(() => useFileEditors());
    const existing = { ...fileState("src/renamed.ts", "dirty"), repo: "frontend", isDirty: true };
    mocks.getDockState().openFiles.set("frontend:src/renamed.ts", existing);
    await result.current.openFile("frontend/src/renamed.ts");
    expect(mocks.requestFileContent).not.toHaveBeenCalled();
    expect(mocks.addFileEditorPanel).toHaveBeenCalledWith("src/renamed.ts", "renamed.ts", {
      repo: "frontend",
    });
    expect(mocks.getDockState().openFiles.get("frontend:src/renamed.ts")).toBe(existing);
  });

  it("keeps a pending markdown preview request alive when focusing an already-open file", async () => {
    const first = defer<FileContentResponse>();
    mocks.requestFileContent.mockReturnValueOnce(first.promise);
    const { result } = renderHook(() => useFileEditors());

    mocks.getDockState().openFiles.set(SECOND_PATH, fileState(SECOND_PATH, "second"));

    const pendingOpen = result.current.openFileInMarkdownPreview(FIRST_PATH);
    await waitFor(() => expect(mocks.requestFileContent).toHaveBeenCalledTimes(1));

    await result.current.openFileInMarkdownPreview(SECOND_PATH);

    first.resolve(fileResponse(FIRST_PATH, "first"));
    await pendingOpen;

    expect(mocks.getDockState().openFiles.get(FIRST_PATH)).toMatchObject({
      content: "first",
      renderedPreview: true,
    });
    expect(mocks.addFileEditorPanel).toHaveBeenCalledWith(FIRST_PATH, "first.ts", {
      repo: undefined,
    });
  });
});

it.each(["current", "replaced"])(
  "restores four files concurrently with %s session ownership",
  async (ownership) => {
    mocks.requestFileContent.mockReset();
    mocks.resetDockState();
    mocks.sessionId = `restore-concurrency-${ownership}`;
    mocks.savedTabs = Array.from({ length: 6 }, (_, index) => ({
      path: `restored-${index}.ts`,
      name: `restored-${index}.ts`,
    }));
    const pending = mocks.savedTabs.map(() => defer<FileContentResponse>());
    mocks.requestFileContent.mockImplementation(
      (_client, _session, path) => pending[Number(path.match(/\d+/)[0])].promise,
    );
    const view = renderHook(() => useFileEditors());
    const started = mocks.requestFileContent.mock.calls.length;
    const saved = [...mocks.savedTabs];
    if (ownership === "replaced") {
      mocks.savedTabs = [];
      mocks.sessionId = "replacement-session";
      view.rerender();
    }
    await act(async () => {
      pending.forEach((read, index) =>
        read.resolve(fileResponse(saved[index].path, "old session")),
      );
    });
    expect(started).toBe(4);
    if (ownership === "replaced") {
      expect(mocks.requestFileContent).toHaveBeenCalledTimes(4);
      expect(mocks.getDockState().openFiles.size).toBe(0);
    } else {
      expect(mocks.requestFileContent).toHaveBeenCalledTimes(6);
      expect([...mocks.getDockState().openFiles.values()].map((file) => file.content)).toEqual(
        Array(6).fill("old session"),
      );
    }
    view.unmount();
    mocks.savedTabs = [];
    mocks.sessionId = "sess-1";
  },
);
it("restores a discovery preview when a non-source file cannot be read", async () => {
  mocks.requestFileContent.mockReset();
  mocks.resetDockState();
  mocks.sessionId = "restore-preview-fallback";
  mocks.savedTabs = [{ path: "model.obj", name: "model.obj" }];
  mocks.requestFileContent.mockRejectedValue(Error("read limit"));
  const view = renderHook(() => useFileEditors());
  try {
    await waitFor(() =>
      expect(mocks.getDockState().openFiles.get("model.obj")).toMatchObject({
        previewOnly: true,
        content: "",
      }),
    );
  } finally {
    view.unmount();
    mocks.savedTabs = [];
    mocks.sessionId = "sess-1";
  }
});

it.each(["success", "failure", "reopen"])(
  "preserves newer edits after an earlier visit's read ends in %s",
  async (outcome) => {
    const { pluginRegistry } = await import("@/lib/plugins/registry");
    const path = "visits.csv";
    const session = "restore-visits-" + outcome;
    const first = Promise.withResolvers<FileContentResponse>();
    pluginRegistry.setDeclaredFileViewers("visits", [
      { id: "visits", title: "CSV viewer", extensions: ["csv"] },
    ]);
    pluginRegistry.forPlugin("visits").registerFileViewer({ id: "visits", Component: () => null });
    pluginRegistry.markPluginReady("visits", 1);
    mocks.resetDockState();
    mocks.sessionId = session;
    mocks.savedTabs = [{ path, name: path }];
    mocks.requestFileContent
      .mockReset()
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce(fileResponse(path, "second"));
    const view = renderHook(() => useFileEditors());
    try {
      if (outcome !== "reopen") {
        mocks.sessionId = "other";
        mocks.savedTabs = [];
        view.rerender();
        mocks.sessionId = session;
        mocks.savedTabs = [{ path, name: path }];
        view.rerender();
        await waitFor(() =>
          expect(mocks.getDockState().openFiles.get(path)?.content).toBe("second"),
        );
      }
      const files = mocks.getDockState().openFiles;
      const edited = { ...fileState(path, "edited"), isDirty: true };
      files.set(path, edited);
      await act(async () => {
        if (outcome !== "success") first.reject(Error("read limit"));
        else first.resolve(fileResponse(path, "first"));
      });
      expect(files.get(path)).toBe(edited);
    } finally {
      view.unmount();
      pluginRegistry.unregisterPlugin("visits");
      mocks.savedTabs = [];
      mocks.sessionId = "sess-1";
    }
  },
);
