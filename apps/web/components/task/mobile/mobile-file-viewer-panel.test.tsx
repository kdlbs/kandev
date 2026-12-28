import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";

const htmlPreview = vi.hoisted(() => ({
  isPublishing: false,
  url: "http://api.test/port-proxy/session-1/43127/reports/index.html?v=1" as string | null,
  error: null,
  publish: vi
    .fn()
    .mockResolvedValue("http://api.test/port-proxy/session-1/43127/reports/index.html?v=1"),
  reset: vi.fn(),
}));

const state = {
  userSettings: { markdownPreviewByDefault: true },
  taskSessions: {
    items: {
      "session-1": {
        id: "session-1",
        task_id: "task-1",
        repository_id: "primary-repo",
        workspace_path: "/tmp/task-root",
        worktree_path: "/tmp/task-root/kandev",
      },
    },
  },
  tasks: { activeTaskId: "task-1" },
  kanban: { tasks: [] },
  kanbanMulti: { snapshots: {} },
  workspaces: { activeId: null },
  previewFeedback: {
    byTaskId: {},
    loadedByTaskId: {},
    loadingByTaskId: {},
    errorByTaskId: {},
  },
  connection: { status: "disconnected" },
};
const storeApi = { getState: () => state };
const README_CONTENT = "# README";
const REPORT_CONTENT = "<h1>Report</h1>";
const README_PATH = "README.md";
const REPORT_PATH = "reports/index.html";
const FILE_CONTENT_TEST_ID = "file-content";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (value: typeof state) => unknown) => selector(state),
  useAppStoreApi: () => storeApi,
}));

vi.mock("@/components/editors/external-vcs-file-link", () => ({
  ExternalVcsFileLink: (props: Record<string, unknown>) => (
    <span data-testid="external-vcs-file-link-props" data-props={JSON.stringify(props)} />
  ),
  useExternalVcsFileStatus: () => ({ status: "untracked" }),
}));

const downloadFile = vi.hoisted(() => vi.fn());
vi.mock("@/hooks/use-file-operations", () => ({ useFileOperations: () => ({ downloadFile }) }));
vi.mock("../plugin-file-preview", () => ({
  PluginFilePreview: () => <div data-testid="plugin-file-preview" />,
}));
vi.mock("../file-viewer-content", () => ({
  FileViewerContent: () => <span data-testid={FILE_CONTENT_TEST_ID} />,
}));
vi.mock("../file-editor-content", () => ({
  FileEditorContent: (props: {
    path: string;
    readOnly?: boolean;
    showToolbar?: boolean;
    enableComments?: boolean;
  }) => (
    <span
      data-testid={FILE_EDITOR_CONTENT_TEST_ID}
      data-path={props.path}
      data-read-only={props.readOnly}
      data-show-toolbar={props.showToolbar}
      data-comments-enabled={props.enableComments}
    />
  ),
}));
vi.mock("../markdown-preview-content", () => ({
  MarkdownPreviewContent: ({ onTogglePreview }: { onTogglePreview: () => void }) => (
    <div data-testid="markdown-preview">
      <button type="button" onClick={onTogglePreview}>
        Show code
      </button>
    </div>
  ),
}));
vi.mock("@/hooks/use-html-preview-publisher", () => ({
  useHtmlPreviewPublisher: () => htmlPreview,
  getHtmlPreviewPublishErrorKey: () => "task:htmlPreviewPublishFailed",
}));
vi.mock("../file-image-viewer", () => ({ FileImageViewer: () => null }));
vi.mock("../file-binary-viewer", () => ({
  FileBinaryViewer: ({ worktreePath }: { worktreePath?: string }) => (
    <span data-testid="binary-viewer" data-worktree-path={worktreePath} />
  ),
}));

import { MobileFileViewerPanel } from "./mobile-file-viewer-panel";
import { pluginRegistry } from "@/lib/plugins/registry";

const MOBILE_CODE_FILE_PATH = "src/new.ts";
const MOBILE_CODE_FILE_CONTENT = "export const value = 1;";
const FILE_HASH = "hash";
const FILE_EDITOR_CONTENT_TEST_ID = "file-editor-content";

afterEach(() => {
  cleanup();
  state.userSettings.markdownPreviewByDefault = true;
});

describe("MobileFileViewerPanel workspace path", () => {
  it("uses the effective workspace path for binary file viewers", () => {
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: "dist/archive.zip",
            name: "archive.zip",
            content: "",
            originalContent: "",
            originalHash: FILE_HASH,
            isDirty: false,
            isBinary: true,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    expect(screen.getByTestId("binary-viewer").getAttribute("data-worktree-path")).toBe(
      "/tmp/task-root",
    );
  });
});

describe("MobileFileViewerPanel external file action", () => {
  it("uses the selected editor provider in read-only mode with comments enabled", () => {
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: MOBILE_CODE_FILE_PATH,
            name: "new.ts",
            content: MOBILE_CODE_FILE_CONTENT,
            originalContent: MOBILE_CODE_FILE_CONTENT,
            originalHash: FILE_HASH,
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    const editor = screen.getByTestId(FILE_EDITOR_CONTENT_TEST_ID);
    expect(editor.getAttribute("data-path")).toBe(MOBILE_CODE_FILE_PATH);
    expect(editor.getAttribute("data-read-only")).toBe("true");
    expect(editor.getAttribute("data-show-toolbar")).toBe("false");
    expect(editor.getAttribute("data-comments-enabled")).toBe("true");
  });

  it("renders a touch-sized action scoped to the open file's repository", () => {
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: MOBILE_CODE_FILE_PATH,
            name: "new.ts",
            repo: "frontend",
            content: "",
            originalContent: "",
            originalHash: FILE_HASH,
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    const props = JSON.parse(
      screen.getByTestId("external-vcs-file-link-props").dataset.props ?? "{}",
    );
    expect(props).toEqual({
      filePath: MOBILE_CODE_FILE_PATH,
      status: "untracked",
      taskId: "task-1",
      sessionId: "session-1",
      repositoryName: "frontend",
      size: "touch",
    });
  });
});

describe("MobileFileViewerPanel Markdown preview mode", () => {
  it.each([true, false])("opens Markdown with saved default %s", (enabled) => {
    state.userSettings.markdownPreviewByDefault = enabled;
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: README_PATH,
            name: README_PATH,
            content: README_CONTENT,
            originalContent: README_CONTENT,
            originalHash: "hash",
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    expect(screen.queryByTestId("markdown-preview") !== null).toBe(enabled);
    expect(screen.queryByTestId(FILE_EDITOR_CONTENT_TEST_ID) !== null).toBe(!enabled);
    state.userSettings.markdownPreviewByDefault = true;
  });

  it("opens a Markdown file directly in preview mode when requested", () => {
    state.userSettings.markdownPreviewByDefault = false;
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: README_PATH,
            name: README_PATH,
            content: README_CONTENT,
            originalContent: README_CONTENT,
            originalHash: FILE_HASH,
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
          initialRenderedPreview
        />
      </TooltipProvider>,
    );

    expect(screen.getByTestId("markdown-preview")).toBeTruthy();
    expect(screen.queryByTestId(FILE_EDITOR_CONTENT_TEST_ID)).toBeNull();
  });

  it("resets preview mode when the same path is opened from another repository", () => {
    const { rerender } = render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: README_PATH,
            name: README_PATH,
            repo: "frontend",
            content: README_CONTENT,
            originalContent: README_CONTENT,
            originalHash: FILE_HASH,
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Show code" }));
    expect(screen.getByTestId(FILE_EDITOR_CONTENT_TEST_ID)).toBeTruthy();

    rerender(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: README_PATH,
            name: README_PATH,
            repo: "backend",
            content: README_CONTENT,
            originalContent: README_CONTENT,
            originalHash: FILE_HASH,
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    expect(screen.getByTestId("markdown-preview")).toBeTruthy();
  });
});

describe("MobileFileViewerPanel HTML preview mode", () => {
  it("previews an HTML file and returns to the source viewer", () => {
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: REPORT_PATH,
            name: "index.html",
            content: REPORT_CONTENT,
            originalContent: REPORT_CONTENT,
            originalHash: FILE_HASH,
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
        />
      </TooltipProvider>,
    );

    const toggle = screen.getByTestId("html-preview-toggle");
    expect(toggle.className).toContain("h-11");
    expect(toggle.className).toContain("w-11");
    fireEvent.click(toggle);
    expect(htmlPreview.publish).toHaveBeenCalledWith({
      path: REPORT_PATH,
      repo: undefined,
      content: REPORT_CONTENT,
    });
    expect(screen.getByTestId("html-preview-frame")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show code" }));
    expect(screen.getByTestId(FILE_EDITOR_CONTENT_TEST_ID)).toBeTruthy();
  });

  it("does not restore persisted in-place preview state for HTML", () => {
    render(
      <TooltipProvider>
        <MobileFileViewerPanel
          file={{
            path: REPORT_PATH,
            name: "index.html",
            content: REPORT_CONTENT,
            originalContent: REPORT_CONTENT,
            originalHash: "hash",
            isDirty: false,
          }}
          sessionId="session-1"
          onClose={vi.fn()}
          initialRenderedPreview
        />
      </TooltipProvider>,
    );

    expect(screen.getByTestId(FILE_EDITOR_CONTENT_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId("html-preview-frame")).toBeNull();
  });
});

it("offers one download path for a file that is too large to open", () => {
  downloadFile.mockClear();
  render(
    <TooltipProvider>
      <MobileFileViewerPanel
        file={{
          path: "prod.dump",
          name: "prod.dump",
          repo: "api",
          content: "",
          originalContent: "",
          originalHash: FILE_HASH,
          isDirty: false,
          isBinary: true,
          tooLarge: { size: 32212254720 },
        }}
        sessionId="session-1"
        onClose={vi.fn()}
      />
    </TooltipProvider>,
  );

  expect(screen.getByText("This file is too large to open")).toBeTruthy();
  expect(screen.getByText("30.0 GB")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Download" }));
  fireEvent.click(screen.getByRole("button", { name: "Download file" }));
  expect(downloadFile.mock.calls).toEqual([
    ["prod.dump", "api"],
    ["prod.dump", "api"],
  ]);
});

it("replaces the too-large screen when a plugin viewer registers after the file is restored", () => {
  const file = {
    path: "run.trace",
    name: "run.trace",
    repo: "api",
    content: "",
    originalContent: "",
    originalHash: FILE_HASH,
    isDirty: false,
    isBinary: true,
    tooLarge: { size: 20_000_000 },
  };
  render(
    <TooltipProvider>
      <MobileFileViewerPanel file={file} sessionId="session-1" onClose={vi.fn()} />
    </TooltipProvider>,
  );
  expect(screen.getByText("This file is too large to open")).toBeTruthy();

  try {
    act(() => {
      pluginRegistry.setDeclaredFileViewers("trace", [
        { id: "trace", title: "Trace viewer", extensions: ["trace"] },
      ]);
      pluginRegistry.forPlugin("trace").registerFileViewer({ id: "trace", Component: () => null });
      pluginRegistry.markPluginReady("trace", 1);
    });
    expect(screen.queryByText("This file is too large to open")).toBeNull();
    expect(screen.getByTestId("plugin-file-preview")).toBeTruthy();
  } finally {
    pluginRegistry.unregisterPlugin("trace");
  }
});
