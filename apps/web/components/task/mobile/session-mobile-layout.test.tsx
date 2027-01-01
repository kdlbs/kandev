import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, renderHook, act, fireEvent, screen } from "@testing-library/react";
import { useState, type ComponentProps } from "react";
import type { OpenFileTab } from "@/lib/types/backend";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";
import type { ReviewItemSummary } from "@/lib/plugins/types";
import { ROOT_ACTIVATE_EVENT, ROOT_FOCUS_EVENT } from "../root-context-menu";

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));

const fetchAndOpenFileMock = vi.fn();
vi.mock("../file-browser-hooks", () => ({
  fetchAndOpenFile: (...args: unknown[]) => fetchAndOpenFileMock(...args),
}));

vi.mock("../task-plan-panel", () => ({
  TaskPlanPanel: (props: { taskId: string | null; mobileBottomOffset?: string }) => (
    <div
      data-testid="mock-task-plan-panel"
      data-task-id={props.taskId ?? ""}
      data-mobile-bottom-offset={props.mobileBottomOffset}
    />
  ),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: () => ({
    agents: [
      {
        id: "call-1",
        title: "Review auth",
        state: "running",
        sourceMessageId: "source-msg",
        hasDetails: true,
        depth: 0,
      },
    ],
    counts: { running: 1, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  }),
}));

vi.mock("../chat/subagents/agent-detail-panel", () => ({
  AgentDetailPanel: ({
    onShowInChat,
    onClose,
  }: {
    onShowInChat?: (messageId: string) => void;
    onClose?: () => void;
  }) => (
    <div data-testid="mock-mobile-agent-detail">
      <button type="button" onClick={() => onShowInChat?.("source-msg")}>
        Show in chat
      </button>
      <button type="button" onClick={onClose}>
        Close
      </button>
    </div>
  ),
}));

vi.mock("@/hooks/use-visual-viewport-offset", () => ({
  useVisualViewportOffset: () => ({ keyboardOpen: false, bottomOffset: 0 }),
}));

vi.mock("../review-item-selector", () => ({
  ReviewItemSelector: ({
    reviews,
    onSelectReview,
  }: {
    reviews: ReviewItemSummary[];
    onSelectReview: (review: ReviewItemSummary) => void;
  }) => (
    <button type="button" onClick={() => onSelectReview(reviews[1]!)}>
      Select review B
    </button>
  ),
}));

vi.mock("@/components/state-provider", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/components/state-provider")>()),
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      tasks: { activeTaskId: "task-1", activeSessionId: "session-1" },
      taskOverview: { byId: { "task-1": { workspaceId: "workspace-mobile" } } },
      taskPlans: { byTaskId: {} },
      markTaskPlanSeen: vi.fn(),
      messages: { bySession: {}, timelineBySession: {} },
    }),
}));

vi.mock("../review-detail-panel", async () => {
  const React = await import("react");
  return {
    ReviewDetailPanelComponent: ({ params }: { params: { reviewKey: string } }) => {
      const [feedback] = React.useState(`feedback for ${params.reviewKey}`);
      return <button type="button">{feedback}</button>;
    },
  };
});

import {
  MobilePanelArea,
  mobilePanelTopPadding,
  mobilePanelTopNavHeight,
  resolveMobilePluginPanel,
  resolveMobileCorePanel,
  resolveMobileReviewSource,
  terminalPaddingBottom,
  useMobilePanelHandlers,
  useMobileReviewPanelFallback,
} from "./session-mobile-layout";
import type { PluginLifecycleSnapshot } from "@/lib/plugins/registry";
import { pluginRegistry } from "@/lib/plugins/registry";

const MOCK_FILE: OpenFileTab = {
  path: "src/foo.ts",
  name: "foo.ts",
  content: "export const x = 1;",
  originalContent: "export const x = 1;",
  originalHash: "abc123",
  isDirty: false,
};

const OTHER_FILE: OpenFileTab = {
  ...MOCK_FILE,
  path: "src/bar.ts",
  name: "bar.ts",
};

const CHAT_LINK_PATH = "src/chat-link.ts";
const REPO = "frontend";

describe("mobilePanelTopNavHeight", () => {
  it("reserves the fixed header only when no earlier page feedback owns the offset", () => {
    expect(mobilePanelTopNavHeight(false)).toBe("3.5rem");
    expect(mobilePanelTopNavHeight(true)).toBe("0px");
    expect(mobilePanelTopNavHeight(false, true)).toBe("0px");
    expect(mobilePanelTopNavHeight(true, true)).toBe("0px");
  });
});

describe("mobilePanelTopPadding", () => {
  it("omits both fixed-header and safe-area padding when page feedback owns clearance", () => {
    expect(mobilePanelTopPadding(false, true)).toBe("0px");
    expect(mobilePanelTopPadding(true, true)).toBe("0px");
  });

  it("keeps panel-owned safe-area padding for ordinary and shared-error layouts", () => {
    expect(mobilePanelTopPadding(false, false)).toBe(
      "calc(3.5rem + env(safe-area-inset-top, 0px))",
    );
    expect(mobilePanelTopPadding(true, false)).toBe("calc(0px + env(safe-area-inset-top, 0px))");
  });
});

function renderHandlers(initialSid: string | null = "s1") {
  const handlePanelChange = vi.fn();
  const view = renderHook(
    ({ sid }) =>
      useMobilePanelHandlers({
        effectiveSessionId: sid,
        handlePanelChange,
        activePanel: "chat",
      }),
    { initialProps: { sid: initialSid } },
  );
  return { handlePanelChange, ...view };
}

describe("useMobilePanelHandlers", () => {
  beforeEach(() => {
    fetchAndOpenFileMock.mockReset();
  });

  it("handleOpenFile sets selectedFile and switches to files panel", () => {
    const { result, handlePanelChange } = renderHandlers();
    expect(result.current.selectedFile).toBeNull();

    act(() => result.current.handleOpenFile(MOCK_FILE));

    expect(result.current.selectedFile).toEqual(MOCK_FILE);
    expect(handlePanelChange).toHaveBeenCalledWith("files");
  });

  it("handleOpenFileFromChat fetches and opens the viewer panel", () => {
    const { result, handlePanelChange } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH));

    expect(fetchAndOpenFileMock).toHaveBeenCalledWith(
      "s1",
      CHAT_LINK_PATH,
      expect.any(Function),
      expect.any(Function),
      { repo: undefined, signal: expect.objectContaining({ aborted: false }) },
    );

    const openFile = fetchAndOpenFileMock.mock.calls[0]?.[2] as (file: OpenFileTab) => void;
    act(() => openFile(MOCK_FILE));

    expect(result.current.selectedFile).toEqual(MOCK_FILE);
    expect(handlePanelChange).toHaveBeenCalledWith("files");
  });

  it("opens a fetched Markdown file with preview intent", () => {
    const { result, handlePanelChange } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat("README.md", REPO, true));

    expect(fetchAndOpenFileMock).toHaveBeenCalledWith(
      "s1",
      "README.md",
      expect.any(Function),
      expect.any(Function),
      { repo: REPO, signal: expect.objectContaining({ aborted: false }) },
    );

    const openFile = fetchAndOpenFileMock.mock.calls[0]?.[2] as (file: OpenFileTab) => void;
    act(() => openFile({ ...MOCK_FILE, path: "README.md", name: "README.md" }));

    expect(result.current.selectedFile).toMatchObject({ path: "README.md" });
    expect(result.current.selectedFilePreview).toBe(true);
    expect(handlePanelChange).toHaveBeenCalledWith("files");
  });

  it("passes repo through when opening a walkthrough file from mobile", () => {
    const { result } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH, REPO));

    expect(fetchAndOpenFileMock).toHaveBeenCalledWith(
      "s1",
      CHAT_LINK_PATH,
      expect.any(Function),
      expect.any(Function),
      { repo: REPO, signal: expect.objectContaining({ aborted: false }) },
    );
  });

  it("handleOpenFileFromChat no-ops when no active session", () => {
    const { result } = renderHandlers(null);
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH));

    expect(fetchAndOpenFileMock).not.toHaveBeenCalled();
    expect(result.current.selectedFile).toBeNull();
  });

  it("activates the destination panel before revealing the root", () => {
    const handlePanelChange = vi.fn();
    const view = renderHook(
      ({ panel }: { panel: MobileSessionPanel }) =>
        useMobilePanelHandlers({
          effectiveSessionId: "s1",
          handlePanelChange,
          activePanel: panel,
        }),
      { initialProps: { panel: "chat" as MobileSessionPanel } },
    );
    const focus = vi.fn();
    window.addEventListener(ROOT_FOCUS_EVENT, focus);
    try {
      act(() => {
        window.dispatchEvent(
          new CustomEvent(ROOT_ACTIVATE_EVENT, {
            detail: {
              surface: "files",
              trackerName: ".claude/worktrees/fix-b",
              repositoryName: "kandev",
              path: ".claude/worktrees/fix-b",
            },
          }),
        );
      });
      expect(handlePanelChange).toHaveBeenCalledWith("files");
      expect(focus).not.toHaveBeenCalled();

      act(() => view.rerender({ panel: "files" }));
      expect(focus).toHaveBeenCalledTimes(1);
      const focusEvent = focus.mock.calls[0]?.[0] as CustomEvent | undefined;
      expect(focusEvent?.detail.surface).toBe("files");
    } finally {
      window.removeEventListener(ROOT_FOCUS_EVENT, focus);
    }
  });
});

describe("useMobilePanelHandlers selection state", () => {
  beforeEach(() => {
    fetchAndOpenFileMock.mockReset();
  });

  it("handlePanelChangeAndClearSheet clears the viewer when switching panels", () => {
    const { result, handlePanelChange } = renderHandlers();
    act(() => result.current.handleOpenFile(MOCK_FILE));
    expect(result.current.selectedFile).toEqual(MOCK_FILE);

    act(() => result.current.handlePanelChangeAndClearSheet("plan"));

    expect(result.current.selectedFile).toBeNull();
    expect(handlePanelChange).toHaveBeenCalledWith("plan");
  });

  it("clears selectedFile when effectiveSessionId changes", () => {
    const { result, rerender } = renderHandlers();
    act(() => result.current.handleOpenFile(MOCK_FILE));
    expect(result.current.selectedFile).toEqual(MOCK_FILE);

    rerender({ sid: "s2" });
    expect(result.current.selectedFile).toBeNull();
  });

  it("keeps selectedFile when rerendered with same session", () => {
    const { result, rerender } = renderHandlers();
    act(() => result.current.handleOpenFile(MOCK_FILE));
    rerender({ sid: "s1" });
    expect(result.current.selectedFile).toEqual(MOCK_FILE);
  });

  it("rejects stale handleOpenFileFromChat callback after session change", () => {
    const { result, rerender } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH));

    expect(fetchAndOpenFileMock).toHaveBeenCalledWith(
      "s1",
      CHAT_LINK_PATH,
      expect.any(Function),
      expect.any(Function),
      { repo: undefined, signal: expect.objectContaining({ aborted: false }) },
    );

    // Simulate session switch before the async callback fires
    rerender({ sid: "s2" });
    expect(result.current.selectedFile).toBeNull();

    // Invoke the stale callback that was registered for session s1
    const staleCallback = fetchAndOpenFileMock.mock.calls[0]?.[2] as (file: OpenFileTab) => void;
    act(() => staleCallback(MOCK_FILE));

    // Should still be null because the callback belongs to the old session
    expect(result.current.selectedFile).toBeNull();
  });

  it("latest handleOpenFile call wins", () => {
    const { result } = renderHandlers();
    act(() => {
      result.current.handleOpenFile(MOCK_FILE);
      result.current.handleOpenFile(OTHER_FILE);
    });
    expect(result.current.selectedFile).toEqual(OTHER_FILE);
  });
});

describe("useMobilePanelHandlers file viewer close", () => {
  beforeEach(() => {
    fetchAndOpenFileMock.mockReset();
  });

  it("closes a chat-opened viewer back to chat", () => {
    const { result, handlePanelChange } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH));
    const openFile = fetchAndOpenFileMock.mock.calls[0]?.[2] as (file: OpenFileTab) => void;
    act(() => openFile(MOCK_FILE));
    expect(handlePanelChange).toHaveBeenLastCalledWith("files");

    act(() => result.current.handleCloseFileViewer());

    expect(result.current.selectedFile).toBeNull();
    expect(handlePanelChange).toHaveBeenLastCalledWith("chat");
  });

  it("closes a Files viewer back to Files", () => {
    const handlePanelChange = vi.fn();
    const { result } = renderHook(() =>
      useMobilePanelHandlers({
        effectiveSessionId: "s1",
        handlePanelChange,
        activePanel: "files",
      }),
    );
    act(() => result.current.handleOpenFile(MOCK_FILE));

    act(() => result.current.handleCloseFileViewer());

    expect(result.current.selectedFile).toBeNull();
    expect(handlePanelChange).toHaveBeenLastCalledWith("files");
  });
});

describe("useMobilePanelHandlers request cancellation", () => {
  beforeEach(() => {
    fetchAndOpenFileMock.mockReset();
  });

  it("aborts stale chat file requests when a newer one starts", () => {
    const { result } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH));
    const firstOptions = fetchAndOpenFileMock.mock.calls[0]?.[4] as { signal: AbortSignal };

    act(() => result.current.handleOpenFileFromChat("src/newer.ts"));
    const secondOptions = fetchAndOpenFileMock.mock.calls[1]?.[4] as { signal: AbortSignal };

    expect(firstOptions.signal.aborted).toBe(true);
    expect(secondOptions.signal.aborted).toBe(false);
  });

  it("aborts stale chat file requests when the session changes", () => {
    const { result, rerender } = renderHandlers();
    act(() => result.current.handleOpenFileFromChat(CHAT_LINK_PATH));
    const firstOptions = fetchAndOpenFileMock.mock.calls[0]?.[4] as { signal: AbortSignal };

    rerender({ sid: "s2" });

    expect(firstOptions.signal.aborted).toBe(true);
  });
});

describe("useMobileReviewPanelFallback", () => {
  it("persists chat when the last linked review disappears", () => {
    const handlePanelChange = vi.fn();

    const { result } = renderHook(() =>
      useMobileReviewPanelFallback("review", false, handlePanelChange),
    );

    expect(result.current).toBe("chat");
    expect(handlePanelChange).toHaveBeenCalledOnce();
    expect(handlePanelChange).toHaveBeenCalledWith("chat");
  });

  it("keeps Review selected while a registered provider is still loading", () => {
    const handlePanelChange = vi.fn();
    const { result } = renderHook(() =>
      useMobileReviewPanelFallback("review", false, handlePanelChange, true),
    );

    expect(result.current).toBe("review");
    expect(handlePanelChange).not.toHaveBeenCalled();
  });
});

describe("resolveMobilePluginPanel", () => {
  const panel = "plugin:plugin-a:notes" as const;

  function lifecycle(status: PluginLifecycleSnapshot["status"]): PluginLifecycleSnapshot {
    return { status, generation: 3 };
  }

  it("preserves the selected panel while its plugin is loading or recovering", () => {
    expect(resolveMobilePluginPanel(panel, lifecycle("loading"), false)).toBe(panel);
    expect(resolveMobilePluginPanel(panel, lifecycle("failed"), false)).toBe(panel);
  });

  it("falls back to Chat only after definitive removal or a ready missing registration", () => {
    expect(resolveMobilePluginPanel(panel, lifecycle("removed"), false)).toBe("chat");
    expect(resolveMobilePluginPanel(panel, lifecycle("ready"), false)).toBe("chat");
  });

  it("keeps a ready selected panel when its registration is present", () => {
    expect(resolveMobilePluginPanel(panel, lifecycle("ready"), true)).toBe(panel);
  });
});

describe("resolveMobileCorePanel", () => {
  it("keeps a managed Background Work selection", () => {
    expect(resolveMobileCorePanel("background-work", null, true)).toBe("background-work");
  });

  it("returns to Chat for passthrough or feature-disabled Background Work state", () => {
    expect(resolveMobileCorePanel("background-work", null, false)).toBe("chat");
  });

  it("keeps a managed Agents selection and falls back when unavailable", () => {
    expect(resolveMobileCorePanel("agents", null, true, true)).toBe("agents");
    expect(resolveMobileCorePanel("agents", null, true, false)).toBe("chat");
  });

  it("still falls back from an unavailable review surface", () => {
    expect(resolveMobileCorePanel("review", null, true)).toBe("chat");
    expect(resolveMobileCorePanel("review", "reviews", true)).toBe("review");
  });
});

describe("MobilePanelArea PR identity", () => {
  it("remounts detail feedback when the user chooses another mixed-provider review", () => {
    function MobileReviewHarness() {
      const reviews: ReviewItemSummary[] = [
        {
          providerId: "github",
          reviewKey: "pr-a",
          title: "GitHub pull request",
          url: "https://github.test/a",
          connectionScope: "https://github.test",
          repositoryId: "owner/repository",
          changeRequestNumber: 1,
          state: "OPEN",
        },
        {
          providerId: "bitbucket",
          reviewKey: "pr-b",
          title: "Bitbucket pull request",
          url: "https://bitbucket.test/b",
          connectionScope: "https://bitbucket.test",
          repositoryId: "workspace/repository",
          changeRequestNumber: 2,
          state: "OPEN",
        },
      ];
      const [selectedReview, setSelectedReview] = useState<ReviewItemSummary | null>(reviews[0]!);
      return (
        <MobilePanelArea
          currentMobilePanel="review"
          activeTaskId="task-1"
          isPassthroughMode={false}
          effectiveSessionId="session-1"
          selectedFile={null}
          selectedFilePreview={false}
          selectedDiff={null}
          handleOpenFileFromChat={vi.fn()}
          handleClearSelectedDiff={vi.fn()}
          handleOpenFile={vi.fn()}
          handlePanelChangeAndClearSheet={vi.fn()}
          handleCloseSubscriptions={vi.fn()}
          onNavigateToPrompt={vi.fn()}
          mobileScrollTarget={null}
          topPadding="3.5rem"
          reviews={reviews}
          selectedReview={selectedReview}
          onSelectReview={setSelectedReview}
        />
      );
    }

    render(<MobileReviewHarness />);
    expect(screen.getByRole("button", { name: "feedback for pr-a" })).not.toBeNull();

    act(() => screen.getByRole("button", { name: "Select review B" }).click());

    expect(screen.queryByRole("button", { name: "feedback for pr-a" })).toBeNull();
    expect(screen.getByRole("button", { name: "feedback for pr-b" })).not.toBeNull();
  });
});

describe("MobilePanelArea Plan formatting offset", () => {
  it("leaves the Plan panel free of a footer offset", () => {
    render(
      <MobilePanelArea
        currentMobilePanel="plan"
        activeTaskId="task-1"
        isPassthroughMode={false}
        effectiveSessionId="session-1"
        selectedFile={null}
        selectedFilePreview={false}
        selectedDiff={null}
        handleOpenFileFromChat={vi.fn()}
        handleClearSelectedDiff={vi.fn()}
        handleOpenFile={vi.fn()}
        handlePanelChangeAndClearSheet={vi.fn()}
        handleCloseSubscriptions={vi.fn()}
        onNavigateToPrompt={vi.fn()}
        mobileScrollTarget={null}
        topPadding="3.5rem"
        reviews={[]}
        selectedReview={null}
        onSelectReview={vi.fn()}
      />,
    );

    expect(screen.getByTestId("mock-task-plan-panel").getAttribute("data-task-id")).toBe("task-1");
    expect(
      screen.getByTestId("mock-task-plan-panel").getAttribute("data-mobile-bottom-offset"),
    ).toBeNull();
  });
});

function renderMobilePanel(
  currentMobilePanel: string,
  overrides: Partial<ComponentProps<typeof MobilePanelArea>> = {},
) {
  return render(
    <MobilePanelArea
      currentMobilePanel={currentMobilePanel as never}
      activeTaskId="task-1"
      isPassthroughMode={false}
      effectiveSessionId="session-1"
      selectedFile={null}
      selectedFilePreview={false}
      selectedDiff={null}
      handleOpenFileFromChat={vi.fn()}
      handleClearSelectedDiff={vi.fn()}
      handleOpenFile={vi.fn()}
      handlePanelChangeAndClearSheet={vi.fn()}
      handleCloseSubscriptions={vi.fn()}
      onNavigateToPrompt={vi.fn()}
      mobileScrollTarget={null}
      topPadding="3.5rem"
      reviews={[]}
      selectedReview={null}
      onSelectReview={vi.fn()}
      {...overrides}
    />,
  );
}

describe("MobilePanelArea — plugin task panel (AC7)", () => {
  afterEach(() => {
    pluginRegistry.unregisterPlugin("kandev-plugin-notes");
  });

  it("renders the plugin's Component with mobile presentation when selected", () => {
    function Notes(props: {
      panelId: string;
      taskId: string;
      workspaceId: string;
      presentation: string;
    }) {
      return (
        <div data-testid="notes-mobile-body">
          {props.panelId}|{props.taskId}|{props.workspaceId}|{props.presentation}
        </div>
      );
    }
    pluginRegistry
      .forPlugin("kandev-plugin-notes")
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes, mobileEnabled: true });

    renderMobilePanel("plugin:kandev-plugin-notes:notes");

    expect(screen.getByTestId("notes-mobile-body").textContent).toBe(
      "plugin:kandev-plugin-notes:notes|task-1|workspace-mobile|mobile",
    );
  });

  it("renders nothing for a panel id that isn't a plugin id", () => {
    renderMobilePanel("not-a-plugin-panel-id");
    expect(screen.queryByTestId("notes-mobile-body")).toBeNull();
  });
});

describe("MobilePanelArea — Agents", () => {
  it("renders the Agents list in its own drawer provider and routes Show in chat", async () => {
    const onNavigateToPrompt = vi.fn(() => ({ status: "accepted" as const }));
    renderMobilePanel("agents", { onNavigateToPrompt });

    expect(screen.getByTestId("agents-mobile-panel")).toBeTruthy();
    expect(screen.getByTestId("agent-list")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Open agent, Review auth/ }));

    expect(await screen.findByTestId("mock-mobile-agent-detail")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show in chat" }));
    expect(onNavigateToPrompt).toHaveBeenCalledWith("source-msg");
  });
});

describe("terminalPaddingBottom", () => {
  it("pads by the keybar height alone when the keyboard is closed", () => {
    expect(terminalPaddingBottom(false, 0)).toBe("58px");
    // bottomOffset is irrelevant while the keyboard is closed.
    expect(terminalPaddingBottom(false, 300)).toBe("58px");
  });

  it("uses the live keyboard offset with the safe-area padding already applied when the keyboard is open", () => {
    expect(terminalPaddingBottom(true, 300)).toBe(
      "calc(58px + max(0px, 300px - env(safe-area-inset-bottom, 0px)))",
    );
  });
});

describe("resolveMobileReviewSource", () => {
  it("keeps built-in source precedence for saved mobile state", () => {
    expect(resolveMobileReviewSource(true, true)).toBe("github");
    expect(resolveMobileReviewSource(false, true)).toBe("gitlab");
    expect(resolveMobileReviewSource(false, false)).toBeNull();
  });
});
