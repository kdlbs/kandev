import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { OpenFileTab } from "@/lib/types/backend";
import { installFileEditorTab } from "./task-center-panel-file-tabs";

const mockUpdateFileContent = vi.fn();
const mockGetWebSocketClient = vi.fn();
const mockRequestFileContent = vi.fn();
const mockSaveDocument = vi.fn();
const mockToast = vi.fn();

vi.mock("@/lib/ws/workspace-files", () => ({
  requestFileContent: (...args: unknown[]) => mockRequestFileContent(...args),
  updateFileContent: (...args: unknown[]) => mockUpdateFileContent(...args),
  deleteFile: vi.fn(),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => mockGetWebSocketClient(),
}));

vi.mock("@/lib/lsp/lsp-client-manager", () => ({
  lspClientManager: {
    saveDocument: (...args: unknown[]) => mockSaveDocument(...args),
  },
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mockToast }),
}));

vi.mock("@/lib/utils/file-diff", () => ({
  calculateHash: async (content: string) => `hash:${content.length}`,
  generateUnifiedDiff: () => "@@ -1 +1 @@\n-before\n+after",
}));

import { loadSavedFileTabs, useFileSaveDelete } from "./task-center-panel-restoration";

const SESSION_ID = "session";
const PATH = "src/Main.kt";
const REPO = "backend";
const CLIENT = {} as ReturnType<typeof import("@/lib/ws/connection").getWebSocketClient>;
const OPEN_TAB = installFileEditorTab({
  path: PATH,
  name: "Main.kt",
  repo: REPO,
  content: "after",
  originalContent: "before",
  originalHash: "old-hash",
  isDirty: true,
});

function renderSaveHook(initialTabs: OpenFileTab[] = [OPEN_TAB]) {
  const setOpenFileTabs = vi.fn();
  const hook = renderHook(
    ({ openFileTabs }) =>
      useFileSaveDelete({
        activeSessionId: SESSION_ID,
        openFileTabs,
        setOpenFileTabs,
        handleCloseFileTab: vi.fn(),
      }),
    { initialProps: { openFileTabs: initialTabs } },
  );
  return { ...hook, setOpenFileTabs };
}

describe("task center file saves", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetWebSocketClient.mockReturnValue(CLIENT);
  });

  it("notifies the language server with the persisted snapshot after a successful save", async () => {
    mockUpdateFileContent.mockResolvedValueOnce({ success: true, new_hash: "new-hash" });
    const { result } = renderSaveHook();

    await act(async () => {
      await result.current.handleFileSave(PATH, REPO);
    });

    expect(mockSaveDocument).toHaveBeenCalledWith(SESSION_ID, PATH, REPO, "after", "after");
  });

  it("preserves edits made while the persisted save is in flight", async () => {
    let resolveSave!: (response: { success: boolean; new_hash: string }) => void;
    mockUpdateFileContent.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveSave = resolve;
      }),
    );
    const view = renderSaveHook();

    let savePromise!: Promise<void>;
    act(() => {
      savePromise = view.result.current.handleFileSave(PATH, REPO);
    });
    const newerTab = { ...OPEN_TAB, content: "newer edit", isDirty: true };
    view.rerender({ openFileTabs: [newerTab] });
    await act(async () => {
      resolveSave({ success: true, new_hash: "new-hash" });
      await savePromise;
    });

    expect(mockSaveDocument).toHaveBeenCalledWith(SESSION_ID, PATH, REPO, "after", "newer edit");
    const update = view.setOpenFileTabs.mock.calls[0]?.[0] as (
      tabs: OpenFileTab[],
    ) => OpenFileTab[];
    expect(update([newerTab])).toEqual([
      expect.objectContaining({
        content: "newer edit",
        originalContent: "after",
        originalHash: "new-hash",
        isDirty: true,
      }),
    ]);
  });

  it("does not notify the language server after a rejected save", async () => {
    mockUpdateFileContent.mockResolvedValueOnce({ success: false, error: "write failed" });
    const { result } = renderSaveHook();

    await act(async () => {
      await result.current.handleFileSave(PATH, REPO);
    });

    expect(mockSaveDocument).not.toHaveBeenCalled();
  });
});

describe("task center file restoration", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetWebSocketClient.mockReturnValue(CLIENT);
  });

  it("restores generic rendered preview state for center-panel tabs", async () => {
    mockRequestFileContent.mockResolvedValueOnce({
      path: "README.md",
      content: "# README",
      is_binary: false,
      resolved_path: "docs/README.md",
    });

    const tabs = await loadSavedFileTabs("session", [
      { path: "README.md", name: "README.md", renderedPreview: true, pinned: true },
    ]);

    expect(tabs?.[0]).toMatchObject({
      path: "README.md",
      name: "README.md",
      content: "# README",
      originalContent: "# README",
      originalHash: "hash:8",
      resolvedPath: "docs/README.md",
      isDirty: false,
      isBinary: false,
      renderedPreview: true,
    });
  });

  it("waits for a matching viewer during startup after a CSV text read fails", async () => {
    const { loadPlugins, unloadPlugin } = await import("@/lib/plugins/host");
    const gate = Promise.withResolvers<void>();
    const id = "delayed-csv";
    const fileViewers = [{ id, title: "CSV viewer", extensions: ["csv"] }];
    const loading = loadPlugins(
      [{ id, name: id, bundleUrl: "/delayed-csv.js", fileViewers }],
      () => ({}) as import("@/lib/plugins/types").PluginHostApi,
      async () => {
        await gate.promise;
        const win = window as unknown as {
          registerKandevPlugin: (
            id: string,
            plugin: import("@/lib/plugins/types").KandevPlugin,
          ) => void;
        };
        win.registerKandevPlugin(id, {
          initialize(registry) {
            registry.registerFileViewer({ id, Component: () => null });
          },
        });
      },
    );
    try {
      mockRequestFileContent.mockRejectedValueOnce(Error("read limit"));
      const restoring = loadSavedFileTabs(SESSION_ID, [{ path: "large.csv", name: "large.csv" }]);
      await Promise.resolve();
      expect(mockRequestFileContent).toHaveBeenCalledTimes(1);
      gate.resolve();
      await loading;
      expect(await restoring).toEqual([
        expect.objectContaining({ path: "large.csv", previewOnly: true }),
      ]);
    } finally {
      gate.resolve();
      await loading;
      unloadPlugin(id);
    }
  });

  it("restores a large CSV through its installed viewer when the text read fails", async () => {
    const { pluginRegistry } = await import("@/lib/plugins/registry");
    pluginRegistry.setDeclaredFileViewers("csv", [
      { id: "csv", title: "CSV viewer", extensions: ["csv"] },
    ]);
    pluginRegistry.forPlugin("csv").registerFileViewer({ id: "csv", Component: () => null });
    pluginRegistry.markPluginReady("csv", 1);

    try {
      mockRequestFileContent.mockRejectedValueOnce(new Error("file too large"));
      const tabs = await loadSavedFileTabs(SESSION_ID, [
        { path: "large.csv", name: "large.csv", repo: REPO },
      ]);
      expect(tabs).toEqual([
        expect.objectContaining({ path: "large.csv", repo: REPO, previewOnly: true }),
      ]);
    } finally {
      pluginRegistry.unregisterPlugin("csv");
    }
  });

  it("does not restore obsolete in-place preview state for HTML tabs", async () => {
    mockRequestFileContent.mockResolvedValueOnce({
      path: "reports/index.html",
      content: "<h1>Report</h1>",
      is_binary: false,
    });

    const tabs = await loadSavedFileTabs("session", [
      { path: "reports/index.html", name: "index.html", renderedPreview: true, pinned: true },
    ]);

    expect(tabs?.[0]?.renderedPreview).toBeUndefined();
  });
});

it("reuses free restoration slots while preserving order and skipping failures", async () => {
  mockGetWebSocketClient.mockReturnValue(CLIENT);
  const tabs = Array.from({ length: 6 }, (_, index) => ({
    path: `file-${index}.md`,
    name: `file-${index}.md`,
    repo: "docs",
    renderedPreview: true,
  }));
  const pending = tabs.map(() => {
    let resolve!: (value: { content: string; is_binary: boolean }) => void;
    let reject!: (reason: Error) => void;
    const promise = new Promise<{ content: string; is_binary: boolean }>((yes, no) => {
      resolve = yes;
      reject = no;
    });
    return { promise, resolve, reject };
  });
  mockRequestFileContent
    .mockReset()
    .mockImplementation(
      (_client, _session, path) => pending[tabs.findIndex((tab) => tab.path === path)].promise,
    );
  const loading = loadSavedFileTabs(SESSION_ID, tabs);
  const started = mockRequestFileContent.mock.calls.length;
  await act(async () => {
    pending[3].resolve({ content: "fourth", is_binary: false });
  });
  expect(mockRequestFileContent.mock.calls.length - 1).toBe(4);
  await act(async () => {
    pending[2].resolve({ content: "third", is_binary: false });
    pending[1].reject(new Error("missing"));
  });
  const startedWhileFirstIsPending = mockRequestFileContent.mock.calls.length;
  pending[0].resolve({ content: "first", is_binary: false });
  pending[5].resolve({ content: "sixth", is_binary: false });
  pending[4].resolve({ content: "fifth", is_binary: false });
  const loaded = await loading;
  expect(started).toBe(4);
  expect(startedWhileFirstIsPending).toBe(6);
  expect(loaded?.map((tab) => tab.path)).toEqual([
    tabs[0].path,
    ...tabs.slice(2).map((tab) => tab.path),
  ]);
  expect(loaded?.every((tab) => tab.repo === "docs" && tab.renderedPreview)).toBe(true);
});
it("starts the visible saved file before inactive restoration slots", async () => {
  mockGetWebSocketClient.mockReturnValue(CLIENT);
  const tabs = Array.from({ length: 6 }, (_, index) => ({
    path: `source-${index}.ts`,
    name: `source-${index}.ts`,
    repo: "app",
  }));
  const pending = tabs.map(() => {
    let resolve!: (value: { content: string; is_binary: boolean }) => void;
    const promise = new Promise<{ content: string; is_binary: boolean }>((done) => {
      resolve = done;
    });
    return { promise, resolve };
  });
  mockRequestFileContent
    .mockReset()
    .mockImplementation(
      (_client, _session, path) => pending[tabs.findIndex((tab) => tab.path === path)].promise,
    );

  const loading = loadSavedFileTabs(SESSION_ID, tabs, `file:app\u0000${tabs[4].path}`);
  expect(mockRequestFileContent.mock.calls.map((call) => call[2])).toEqual([
    tabs[4].path,
    tabs[0].path,
    tabs[1].path,
    tabs[2].path,
  ]);
  pending.forEach((entry, index) => entry.resolve({ content: `${index}`, is_binary: false }));
  const loaded = await loading;
  expect(loaded?.map((tab) => tab.path)).toEqual(tabs.map((tab) => tab.path));
});

it("abandons a stale restoration visit without starting reads", async () => {
  mockGetWebSocketClient.mockReturnValue(CLIENT);
  mockRequestFileContent.mockReset();
  const tabs = [{ path: "stale.ts", name: "stale.ts", repo: "app" }];

  const loaded = await loadSavedFileTabs(SESSION_ID, tabs, undefined, () => false);

  expect(mockRequestFileContent).not.toHaveBeenCalled();
  expect(loaded).toEqual([]);
});

it("restores read-failure discovery tabs while skipping source-file read failures", async () => {
  mockGetWebSocketClient.mockReturnValue(CLIENT);
  mockRequestFileContent.mockRejectedValue(Error("read limit"));
  const tabs = await loadSavedFileTabs(SESSION_ID, [
    { path: "model.obj", name: "model.obj", pinned: true },
    { path: "source.ts", name: "source.ts", pinned: true },
  ]);
  expect(tabs).toHaveLength(1);
  expect(tabs?.[0]).toMatchObject({ path: "model.obj", previewOnly: true, content: "" });
});

it("restores a file above the read limit instead of dropping its tab", async () => {
  const { WebSocketRequestError } = await import("@/lib/ws/request-error");
  mockGetWebSocketClient.mockReturnValue(CLIENT);
  mockRequestFileContent.mockRejectedValueOnce(
    new WebSocketRequestError("any wording", "VALIDATION_ERROR", {
      reason: "file_too_large",
      size: 11_000_000,
    }),
  );

  await expect(
    loadSavedFileTabs(SESSION_ID, [{ path: "app.log", name: "app.log" }]),
  ).resolves.toEqual([
    expect.objectContaining({ path: "app.log", tooLarge: { size: 11_000_000 } }),
  ]);
});
