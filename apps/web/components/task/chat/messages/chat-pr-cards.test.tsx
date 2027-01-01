/* eslint-disable max-lines -- chat card metadata, fallback, and cache-validity regressions share one harness. */
import type { ReactNode } from "react";
import { act, cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { TaskWorkspaceProvider } from "@/components/task/task-workspace-context";
import { repositoryId, taskId as taskIdBrand, sessionId, type Repository } from "@/lib/types/http";
import type { TaskPR } from "@/lib/types/github";
import { renderUserMessageBody } from "./user-message-body";
import { AgentMessageContent } from "./agent-message-content";
import { ChatPrMarkdown } from "./chat-pr-cards";
import { extractChatPullRequestLinks } from "./chat-pr-links";
import { __resetChatPRProviderMetadataCache } from "./chat-pr-card-lookup";

const copy = vi.hoisted(() => vi.fn().mockResolvedValue(undefined));
vi.mock("@/hooks/use-copy-to-clipboard", () => ({
  useCopyToClipboard: () => ({ copied: false, copy }),
}));

const fetchPRInfoMock = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/domains/github-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/domains/github-api")>();
  return {
    ...actual,
    fetchPRInfo: (...args: unknown[]) => fetchPRInfoMock(...args),
  };
});

const WORKSPACE_ID = "workspace-1";
const TASK_ID = "task-1";
const CORE_URL = "https://github.com/kdlbs/kandev/pull/42";
const SITE_URL = "https://github.com/kdlbs/site/pull/7";
const FAILED_URL = "https://github.com/kdlbs/kandev/pull/99";
const CLOSED_URL = "https://github.com/kdlbs/kandev/pull/43";
const OPEN_PROVIDER_URL = "https://github.com/kdlbs/kandev/pull/44";
const INLINE_URL = "https://github.com/kdlbs/kandev/pull/100";
const FENCED_URL = "https://github.com/kdlbs/kandev/pull/101";
const HIDDEN_URL = "https://github.com/kdlbs/kandev/pull/102";
const LONG_OWNER = "verylongorganizationnamewithseveralwords";
const LONG_REPO = "verylongrepositorynamewithseveralwords";
const LONG_URL = `https://github.com/${LONG_OWNER}/${LONG_REPO}/pull/123456`;
const CORE_IDENTITY = "kdlbs/kandev#42";
const SITE_IDENTITY = "kdlbs/site#7";
const FAILED_IDENTITY = "kdlbs/kandev#99";
const CLOSED_IDENTITY = "kdlbs/kandev#43";
const OPEN_PROVIDER_IDENTITY = "kdlbs/kandev#44";
const LONG_IDENTITY = `${LONG_OWNER}/${LONG_REPO}#123456`;
const CARD = "chat-pr-card";
const CARD_TITLE = "chat-pr-card-title";
const CARD_STATE = "chat-pr-card-state";
const CARD_CHECKS = "chat-pr-card-checks";
const CARD_CHECKS_ACCENT = "chat-pr-card-checks-accent";
const CARD_REPOSITORY = "chat-pr-card-repository";
const IDENTITY_ATTR = "data-pr-identity";
const REPOSITORY_TEXT = "kdlbs/kandev";
const TEST_TIMESTAMP = "2026-12-14T00:00:00Z";
const PUBLIC_HOST = "github.com";
const NEUTRAL_COLOR = "text-muted-foreground";
const MERGED_COLOR = "text-purple-500";
const CLOSED_COLOR = "text-red-500";
const WARNING_COLOR = "text-yellow-500";
const PASSING_COLOR = "text-green-500";
const REVIEW_COLOR = "text-sky-400";
const READY_COLOR = "text-emerald-400";
const MERGED_BADGE_BG = "bg-purple-500/15";
const MERGED_BADGE_TEXT = "text-purple-700";
const MERGED_BADGE_TEXT_DARK = "dark:text-purple-300";
const CLOSED_BADGE_BG = "bg-red-500/15";
const CLOSED_BADGE_TEXT = "text-red-700";
const CLOSED_BADGE_TEXT_DARK = "dark:text-red-300";

function makeRepository(overrides: Partial<Repository> = {}): Repository {
  return {
    id: repositoryId("repo-1"),
    workspace_id: WORKSPACE_ID as Repository["workspace_id"],
    provider: "github",
    provider_owner: "kdlbs",
    provider_name: "kandev",
    ...overrides,
  } as Repository;
}

function makeTaskPR(overrides: Partial<TaskPR> = {}): TaskPR {
  return {
    id: "pr-1",
    workspace_id: WORKSPACE_ID,
    task_id: TASK_ID,
    owner: "kdlbs",
    repo: "kandev",
    pr_number: 42,
    pr_url: CORE_URL,
    pr_title: "Core change",
    head_branch: "feat/core",
    base_branch: "main",
    author_login: "dev",
    state: "open",
    review_state: "",
    checks_state: "success",
    mergeable_state: "clean",
    is_draft: false,
    review_count: 0,
    pending_review_count: 0,
    comment_count: 0,
    unresolved_review_threads: 0,
    checks_total: 2,
    checks_passing: 2,
    additions: 1,
    deletions: 1,
    created_at: TEST_TIMESTAMP,
    merged_at: null,
    closed_at: null,
    last_synced_at: null,
    updated_at: TEST_TIMESTAMP,
    ...overrides,
  };
}

function makeState(
  args: {
    repositoriesByWorkspace?: Record<string, Repository[]>;
    taskPRs?: TaskPR[];
    workspaceId?: string;
  } = {},
) {
  const workspaceId = args.workspaceId ?? WORKSPACE_ID;
  return {
    workspaces: { activeId: workspaceId, items: [] },
    repositories: {
      itemsByWorkspaceId: args.repositoriesByWorkspace ?? { [workspaceId]: [] },
      loadingByWorkspaceId: {},
      loadedByWorkspaceId: {},
    },
    taskPRs: args.taskPRs?.length
      ? {
          workspaceId,
          workspaceContextGeneration: 0,
          byTaskId: { [TASK_ID]: args.taskPRs },
        }
      : undefined,
  };
}

function repositoryState() {
  return makeState({ repositoriesByWorkspace: { [WORKSPACE_ID]: [makeRepository()] } });
}

type MessageRole = "user" | "assistant";

function MessageBody({
  role,
  content,
  taskId = TASK_ID,
  showRaw = false,
}: {
  role: MessageRole;
  content: string;
  taskId?: string;
  showRaw?: boolean;
}) {
  if (role === "user") {
    return renderUserMessageBody({
      hasContent: true,
      showRaw,
      hasAttachments: false,
      content,
      taskId,
    }) as ReactNode;
  }
  return (
    <AgentMessageContent
      comment={{
        id: "message-1",
        task_id: taskIdBrand(taskId),
        session_id: sessionId("session-1"),
        author_type: "agent",
        content,
        type: "message",
        created_at: TEST_TIMESTAMP,
      }}
      showRaw={showRaw}
      onToggleRaw={() => {}}
      isTurnActive={false}
    />
  );
}

function Providers({
  initialState,
  children,
}: {
  initialState: ReturnType<typeof makeState>;
  children: ReactNode;
}) {
  return (
    <StateProvider initialState={initialState}>
      <ToastProvider>
        <TooltipProvider>{children}</TooltipProvider>
      </ToastProvider>
    </StateProvider>
  );
}

function renderMessage(
  role: MessageRole,
  content: string,
  options: { initialState?: ReturnType<typeof makeState>; taskId?: string; showRaw?: boolean } = {},
) {
  return render(
    <Providers initialState={options.initialState ?? makeState()}>
      <MessageBody
        role={role}
        content={content}
        taskId={options.taskId}
        showRaw={options.showRaw}
      />
    </Providers>,
  );
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

function identityOf(element: HTMLElement | null): string | null {
  return element?.getAttribute(IDENTITY_ATTR) ?? null;
}

function iconClassesOf(card: HTMLElement): string {
  return card.querySelector("svg")?.getAttribute("class") ?? "";
}

function details(card = screen.getByTestId(CARD)) {
  if (document.activeElement !== card) act(() => card.focus());
  return within(screen.getByRole("tooltip"));
}

function checksAccentOf(card: HTMLElement): HTMLElement | null {
  return details(card).queryByTestId(CARD_CHECKS_ACCENT);
}

function StoreCapture({
  storeRef,
}: {
  storeRef: { current: ReturnType<typeof useAppStoreApi> | null };
}) {
  storeRef.current = useAppStoreApi();
  return null;
}

function expectNoCardMetadata() {
  expect(details().queryByTestId(CARD_TITLE)).toBeNull();
  expect(details().queryByTestId(CARD_STATE)).toBeNull();
  expect(details().queryByTestId(CARD_CHECKS)).toBeNull();
}

beforeEach(() => {
  fetchPRInfoMock.mockReset();
  __resetChatPRProviderMetadataCache();
});

afterEach(() => {
  cleanup();
  __resetChatPRProviderMetadataCache();
});

describe("extractChatPullRequestLinks", () => {
  it("collects named, bare and reference links in order and skips non-prose nodes", () => {
    const content = [
      `Both PRs are ready: [Core](${CORE_URL}) and ${SITE_URL}.`,
      "",
      `[Reference][ref]`,
      "",
      `[ref]: ${FAILED_URL}`,
      "",
      `Inline code \`${INLINE_URL}\` and fenced code:`,
      "",
      "```",
      FENCED_URL,
      "```",
      "",
      `<!-- [Hidden](${HIDDEN_URL}) -->`,
      "",
      `<kandev-system>[Hidden system](${HIDDEN_URL})</kandev-system>`,
      "",
      "https://gitlab.com/kdlbs/kandev/pull/42 http://github.com/kdlbs/kandev/pull/42",
    ].join("\n");
    expect(extractChatPullRequestLinks(content)).toEqual([
      { identity: CORE_IDENTITY, owner: "kdlbs", repo: "kandev", number: 42, url: CORE_URL },
      { identity: SITE_IDENTITY, owner: "kdlbs", repo: "site", number: 7, url: SITE_URL },
      { identity: FAILED_IDENTITY, owner: "kdlbs", repo: "kandev", number: 99, url: FAILED_URL },
    ]);
  });
});

describe.each<MessageRole>(["user", "assistant"])("%s messages", (role) => {
  it("renders each link inline and preserves prose and deep links", () => {
    const content = [
      "Both PRs are ready.",
      `[Core PR](${CORE_URL}) and again [Core duplicate](https://github.com/KDLBS/Kandev/pull/42#discussion).`,
      `Website: ${SITE_URL}`,
      `Inline code stays code: \`${INLINE_URL}\``,
      "```",
      FENCED_URL,
      "```",
    ].join("\n\n");
    const { container } = renderMessage(role, content);
    expect(screen.getByText(/Both PRs are ready\./)).toBeTruthy();
    const cards = screen.getAllByTestId(CARD);
    expect(cards.map(identityOf)).toEqual([CORE_IDENTITY, CORE_IDENTITY, SITE_IDENTITY]);
    expect(cards.every((card) => card.closest("p"))).toBe(true);
    expect(screen.queryByTestId("chat-pr-cards")).toBeNull();
    expect(cards[0].textContent).toContain("Core PR");
    expect(cards[1].getAttribute("href")).toContain("/KDLBS/Kandev/pull/42#discussion");
    expect(cards[2].textContent).toBe("#7");
    expect(container.querySelector("code")?.textContent).toContain(INLINE_URL);
    expect(container.textContent).toContain(FENCED_URL);
    expect(cards.map(identityOf)).not.toContain("kdlbs/kandev#100");
    expect(cards.map(identityOf)).not.toContain("kdlbs/kandev#101");
  });

  it("keeps the same compact chip while details load on focus", async () => {
    const pending = deferred<{ number: number; title: string; state: string }>();
    fetchPRInfoMock.mockReturnValue(pending.promise);
    renderMessage(role, `See [PR #42](${CORE_URL}) today`, { initialState: repositoryState() });
    const card = screen.getByTestId(CARD);
    expect(card.textContent).toBe("#42");
    expect(iconClassesOf(card)).toContain(NEUTRAL_COLOR);
    act(() => card.focus());
    expect(details(card).getByText("Loading pull request details...")).toBeTruthy();
    await act(async () => pending.resolve({ number: 42, title: "Loaded title", state: "merged" }));
    expect(screen.getByTestId(CARD)).toBe(card);
    expect(card.textContent).toBe("#42");
    expect(iconClassesOf(card)).toContain(MERGED_COLOR);
    expect(details().getByTestId(CARD_TITLE).textContent).toBe("Loaded title");
  });

  it("keeps code, hidden comments and non-PR URLs out of cards", () => {
    const content = [
      `Visible [Core PR](${CORE_URL}).`,
      "",
      `\`${INLINE_URL}\``,
      "",
      "```",
      FENCED_URL,
      "```",
      "",
      `<!-- [Hidden comment](${FAILED_URL}) -->`,
      "",
      "https://example.com/kdlbs/kandev/pull/42 and https://github.com/kdlbs/kandev/issues/42",
    ].join("\n");
    renderMessage(role, content);
    const cards = screen.getAllByTestId(CARD);
    expect(cards).toHaveLength(1);
    expect(identityOf(cards[0])).toBe(CORE_IDENTITY);
  });

  it("renders identity on lookup failure", async () => {
    fetchPRInfoMock.mockRejectedValue(new Error("provider unavailable"));
    renderMessage(role, `Check ${FAILED_URL}`, { initialState: repositoryState() });
    const card = screen.getByTestId(CARD);
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
    await act(async () => {
      await Promise.resolve();
    });
    expect(card.getAttribute("href")).toBe(FAILED_URL);
    expect(card.getAttribute("aria-label")).toContain(REPOSITORY_TEXT);
    expect(details(card).queryByText("Loading pull request details...")).toBeNull();
    expect(card.textContent).toContain("#99");
    expectNoCardMetadata();
    expect(iconClassesOf(card)).toContain(NEUTRAL_COLOR);
    expect(checksAccentOf(card)).toBeNull();
    expect(card.tagName).toBe("A");
  });
});

describe("user message workflow instructions", () => {
  it("does not collect links from collapsed workflow instructions or hidden attachment markers", () => {
    const content = [
      "## Workflow instructions",
      "",
      `[Instruction link](${HIDDEN_URL})`,
      "",
      "<!-- /workflow-instructions -->",
      "",
      `Visible [Core PR](${CORE_URL}).`,
      "",
      "<!-- kandev-comment-files:group-a -->",
      "",
      `<!-- [Hidden attachment](${FAILED_URL}) -->`,
    ].join("\n");
    const result = render(
      <Providers initialState={makeState()}>
        {renderUserMessageBody({
          hasContent: true,
          showRaw: false,
          hasAttachments: true,
          attachments: [{ comment_id: "group-a" }],
          content,
          taskId: TASK_ID,
        })}
      </Providers>,
    );
    const cards = screen.getAllByTestId(CARD);
    expect(cards).toHaveLength(1);
    expect(identityOf(cards[0])).toBe(CORE_IDENTITY);
    expect(result.container.textContent).not.toContain("kandev-comment-files");
  });
});

describe("task PR metadata join", () => {
  it("joins viewer-authorized task PR data by full normalized identity", () => {
    const state = makeState({
      repositoriesByWorkspace: { [WORKSPACE_ID]: [makeRepository()] },
      taskPRs: [
        makeTaskPR({
          owner: "KDLBS",
          repo: "Kandev",
          pr_title: "Core task PR",
          checks_state: "success",
          review_state: "pending",
          pending_review_count: 1,
        }),
      ],
    });
    renderMessage(
      "assistant",
      `[Core](${CORE_URL}) and [Other PR](https://github.com/other/repo/pull/43)`,
      { initialState: state },
    );
    const cards = screen.getAllByTestId(CARD);
    expect(cards).toHaveLength(2);
    expect(details(cards[0]).getByTestId(CARD_TITLE).textContent).toContain("Core task PR");
    expect(iconClassesOf(cards[0])).toContain(REVIEW_COLOR);
    expect(iconClassesOf(cards[1])).toContain(NEUTRAL_COLOR);
    expect(iconClassesOf(cards[1])).not.toContain(REVIEW_COLOR);
    const stateBadge = details(cards[0]).getByTestId(CARD_STATE);
    expect(stateBadge.textContent).toBe("Open");
    expect(stateBadge.className).toContain("bg-muted");
    expect(stateBadge.className).toContain(NEUTRAL_COLOR);
    expect(stateBadge.className).not.toContain("purple");
    expect(details(cards[0]).getByTestId(CARD_CHECKS).textContent).toBe("Checks passed");
    const checksAccent = checksAccentOf(cards[0]);
    expect(checksAccent?.className).toContain(PASSING_COLOR);
    expect(checksAccent?.getAttribute("aria-hidden")).toBe("true");
    expect(details(cards[1]).getByTestId(CARD_REPOSITORY).textContent).not.toContain(
      "Core task PR",
    );
    expect(details(cards[1]).queryByTestId(CARD_STATE)).toBeNull();
    expect(fetchPRInfoMock).not.toHaveBeenCalled();
  });
});

describe("chat card status colors", () => {
  it("shows independent terminal and checks colors across live PR updates", () => {
    const storeRef: { current: ReturnType<typeof useAppStoreApi> | null } = { current: null };
    const state = makeState({
      taskPRs: [
        makeTaskPR({
          state: "merged",
          checks_state: "pending",
        }),
      ],
    });
    render(
      <Providers initialState={state}>
        <StoreCapture storeRef={storeRef} />
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    const card = screen.getByTestId(CARD);
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Merged");
    expect(iconClassesOf(card)).toContain(MERGED_COLOR);
    expect(details().getByTestId(CARD_STATE).className).toContain(MERGED_BADGE_BG);
    expect(details().getByTestId(CARD_STATE).className).toContain(MERGED_BADGE_TEXT);
    expect(details().getByTestId(CARD_STATE).className).toContain(MERGED_BADGE_TEXT_DARK);
    expect(details().getByTestId(CARD_CHECKS).textContent).toBe("Checks running");
    expect(checksAccentOf(card)?.className).toContain(WARNING_COLOR);

    act(() => {
      storeRef.current
        ?.getState()
        .setTaskPR(TASK_ID, makeTaskPR({ state: "merged", checks_state: "success" }));
    });
    expect(iconClassesOf(card)).toContain(MERGED_COLOR);
    expect(details().getByTestId(CARD_CHECKS).textContent).toBe("Checks passed");
    expect(checksAccentOf(card)?.className).toContain(PASSING_COLOR);
    expect(checksAccentOf(card)?.className).not.toContain(WARNING_COLOR);

    act(() => {
      storeRef.current
        ?.getState()
        .setTaskPR(TASK_ID, makeTaskPR({ state: "merged", checks_state: "failure" }));
    });
    expect(iconClassesOf(card)).toContain(MERGED_COLOR);
    expect(details().getByTestId(CARD_CHECKS).textContent).toBe("Checks failed");
    expect(checksAccentOf(card)?.className).toContain(CLOSED_COLOR);

    act(() => {
      storeRef.current
        ?.getState()
        .setTaskPR(TASK_ID, makeTaskPR({ state: "open", checks_state: "pending" }));
    });
    expect(iconClassesOf(card)).toContain(WARNING_COLOR);
    expect(details().getByTestId(CARD_STATE).className).toContain("bg-muted");
    expect(details().getByTestId(CARD_STATE).className).not.toContain("purple");
    expect(card.querySelector('[data-testid="pr-ci-bubble-in-progress"]')).not.toBeNull();
    expect(details().getByTestId(CARD_CHECKS).textContent).toBe("Checks running");
    expect(checksAccentOf(card)?.className).toContain(WARNING_COLOR);

    act(() => {
      storeRef.current
        ?.getState()
        .setTaskPR(TASK_ID, makeTaskPR({ state: "open", checks_state: "failure" }));
    });
    expect(iconClassesOf(card)).toContain(CLOSED_COLOR);
    expect(iconClassesOf(card)).not.toContain(WARNING_COLOR);
    expect(card.querySelector('[data-testid="pr-ci-bubble-failed"]')).not.toBeNull();
    expect(details().getByTestId(CARD_CHECKS).textContent).toBe("Checks failed");
    expect(checksAccentOf(card)?.className).toContain(CLOSED_COLOR);

    act(() => {
      storeRef.current
        ?.getState()
        .setTaskPR(TASK_ID, makeTaskPR({ state: "open", checks_state: "unstable" }));
    });
    expect(iconClassesOf(card)).toContain(NEUTRAL_COLOR);
    expect(details().getByTestId(CARD_CHECKS).textContent).toBe("Checks not successful");
    expect(checksAccentOf(card)).toBeNull();
    expect(details().getByTestId(CARD_CHECKS).className).toContain(NEUTRAL_COLOR);
  });
});

describe("task PR metadata host identity", () => {
  it.each([
    [
      "explicit enterprise host",
      {
        github_host: "github.example.com",
        pr_url: "https://github.example.com/kdlbs/kandev/pull/42",
      },
    ],
    [
      "legacy pr_url fallback",
      {
        github_host: "",
        pr_url: "https://github.example.com/kdlbs/kandev/pull/42",
      },
    ],
  ])("does not join private metadata from a %s collision", async (_label, hostOverride) => {
    fetchPRInfoMock.mockResolvedValue({
      number: 42,
      title: "Public preview",
      state: "open",
      draft: false,
    });
    const state = makeState({
      repositoriesByWorkspace: { [WORKSPACE_ID]: [makeRepository()] },
      taskPRs: [
        makeTaskPR({
          ...hostOverride,
          pr_title: "Enterprise secret",
          state: "open",
          checks_state: "success",
        }),
      ],
    });
    renderMessage("assistant", `[Core](${CORE_URL})`, { initialState: state });
    const card = screen.getByTestId(CARD);
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Public preview");
    expect(card.textContent).not.toContain("Enterprise secret");
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Open");
  });
});

describe("task PR draft state", () => {
  it("shows draft colors and transitions to ready and merged", () => {
    const storeRef: { current: ReturnType<typeof useAppStoreApi> | null } = { current: null };
    const state = makeState({
      taskPRs: [
        makeTaskPR({
          github_host: PUBLIC_HOST,
          state: "open",
          is_draft: true,
          mergeable_state: "draft",
          checks_state: "pending",
          pr_title: "Draft change",
        }),
      ],
    });
    render(
      <Providers initialState={state}>
        <StoreCapture storeRef={storeRef} />
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Draft");
    expect(details().getByTestId(CARD_STATE).className).toContain("bg-muted");
    expect(details().getByTestId(CARD_STATE).className).not.toContain("purple");
    expect(iconClassesOf(screen.getByTestId(CARD))).toContain(NEUTRAL_COLOR);
    expect(checksAccentOf(screen.getByTestId(CARD))?.className).toContain(WARNING_COLOR);
    expect(fetchPRInfoMock).not.toHaveBeenCalled();

    act(() => {
      storeRef.current?.getState().setTaskPR(
        TASK_ID,
        makeTaskPR({
          github_host: PUBLIC_HOST,
          state: "open",
          is_draft: false,
          pr_title: "Draft change",
        }),
      );
    });
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Open");
    expect(iconClassesOf(screen.getByTestId(CARD))).toContain(READY_COLOR);
    expect(iconClassesOf(screen.getByTestId(CARD))).not.toContain(NEUTRAL_COLOR);
    expect(checksAccentOf(screen.getByTestId(CARD))?.className).toContain(PASSING_COLOR);
    expect(fetchPRInfoMock).not.toHaveBeenCalled();

    act(() => {
      storeRef.current?.getState().setTaskPR(
        TASK_ID,
        makeTaskPR({
          github_host: PUBLIC_HOST,
          state: "merged",
          is_draft: false,
          pr_title: "Draft change",
        }),
      );
    });
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Merged");
    expect(details().getByTestId(CARD_STATE).className).toContain(MERGED_BADGE_BG);
    expect(iconClassesOf(screen.getByTestId(CARD))).toContain(MERGED_COLOR);
    expect(iconClassesOf(screen.getByTestId(CARD))).not.toContain(READY_COLOR);
    expect(fetchPRInfoMock).not.toHaveBeenCalled();
  });

  it.each([
    { draft: true, label: "Draft" },
    { draft: false, label: "Open" },
  ])(
    "resolves an open linked PR with unknown draft through provider metadata ($label)",
    async ({ draft, label }) => {
      fetchPRInfoMock.mockResolvedValue({
        number: 42,
        title: "Provider title",
        state: "open",
        draft,
      });
      const state = makeState({
        repositoriesByWorkspace: { [WORKSPACE_ID]: [makeRepository()] },
        taskPRs: [
          makeTaskPR({
            github_host: PUBLIC_HOST,
            state: "open",
            is_draft: undefined,
            pr_title: "Linked title",
          }),
        ],
      });
      renderMessage("assistant", `[Core](${CORE_URL})`, { initialState: state });
      await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
      await waitFor(() => expect(details().getByTestId(CARD_STATE).textContent).toBe(label));
      expect(details().getByTestId(CARD_TITLE).textContent).toBe("Linked title");
    },
  );
});

describe("provider metadata fallback", () => {
  it("does not repeat provider lookups while message text streams", async () => {
    fetchPRInfoMock.mockResolvedValue({
      number: 42,
      title: "Core PR",
      state: "open",
      draft: false,
    });
    const state = repositoryState();
    const view = render(
      <Providers initialState={state}>
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Core PR");
    expect(fetchPRInfoMock).toHaveBeenCalledTimes(1);

    view.rerender(
      <Providers initialState={state}>
        <ChatPrMarkdown taskId={TASK_ID} content={`Streaming ${CORE_URL} with more text`} />
      </Providers>,
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(details().getByTestId(CARD_TITLE).textContent).toBe("Core PR");
    expect(fetchPRInfoMock).toHaveBeenCalledTimes(1);
  });

  it("fills missing metadata through deduplicated workspace provider lookups", async () => {
    fetchPRInfoMock.mockResolvedValue({
      number: 42,
      title: "Release highlights",
      state: "open",
      draft: true,
    });
    render(
      <Providers initialState={repositoryState()}>
        <ChatPrMarkdown taskId={TASK_ID} content={`See ${CORE_URL}`} />
        <ChatPrMarkdown taskId={TASK_ID} content={`Again [Core](${CORE_URL})`} />
      </Providers>,
    );
    for (const card of screen.getAllByTestId(CARD)) {
      const tooltip = details(card);
      expect((await tooltip.findByTestId(CARD_TITLE)).textContent).toBe("Release highlights");
      expect(tooltip.getByTestId(CARD_STATE).textContent).toBe("Draft");
      expect(iconClassesOf(card)).toContain(NEUTRAL_COLOR);
      expect(tooltip.queryByTestId(CARD_CHECKS)).toBeNull();
      expect(checksAccentOf(card)).toBeNull();
    }
    expect(fetchPRInfoMock).toHaveBeenCalledTimes(1);
    expect(fetchPRInfoMock).toHaveBeenCalledWith(
      WORKSPACE_ID,
      "kdlbs",
      "kandev",
      42,
      expect.objectContaining({ expectedHost: PUBLIC_HOST }),
    );
  });

  it("never fetches unknown repositories or arbitrary destinations", async () => {
    const state = makeState({
      repositoriesByWorkspace: {
        [WORKSPACE_ID]: [makeRepository({ provider_owner: "other", provider_name: "known" })],
      },
    });
    renderMessage("assistant", `Unknown ${CORE_URL} and http://github.com/kdlbs/kandev/pull/42`, {
      initialState: state,
    });
    expect(screen.getAllByTestId(CARD)).toHaveLength(1);
    await act(async () => {
      await Promise.resolve();
    });
    expect(fetchPRInfoMock).not.toHaveBeenCalled();
  });
});

describe("provider-only card colors", () => {
  it("colors merged and closed cards and keeps open provider-only cards neutral", async () => {
    fetchPRInfoMock.mockImplementation(async (_workspaceId, _owner, _repo, number) => {
      if (number === 42) {
        return { number, title: "Merged in provider", state: "merged", draft: false };
      }
      if (number === 43) {
        return { number, title: "Closed in provider", state: "closed", draft: false };
      }
      return { number, title: "Open in provider", state: "open", draft: false };
    });
    renderMessage("assistant", `${CORE_URL} ${CLOSED_URL} ${OPEN_PROVIDER_URL}`, {
      initialState: repositoryState(),
    });
    const cards = screen.getAllByTestId(CARD);
    expect(cards.map(identityOf)).toEqual([CORE_IDENTITY, CLOSED_IDENTITY, OPEN_PROVIDER_IDENTITY]);
    for (const [index, label, color, bg, light, dark] of [
      [0, "Merged", MERGED_COLOR, MERGED_BADGE_BG, MERGED_BADGE_TEXT, MERGED_BADGE_TEXT_DARK],
      [1, "Closed", CLOSED_COLOR, CLOSED_BADGE_BG, CLOSED_BADGE_TEXT, CLOSED_BADGE_TEXT_DARK],
      [2, "Open", NEUTRAL_COLOR, "bg-muted", NEUTRAL_COLOR, null],
    ] as const) {
      const card = cards[index];
      const tooltip = details(card);
      const badge = await tooltip.findByTestId(CARD_STATE);
      expect(badge.textContent).toBe(label);
      expect(iconClassesOf(card)).toContain(color);
      expect(badge.className).toContain(bg);
      expect(badge.className).toContain(light);
      if (dark) expect(badge.className).toContain(dark);
      expect(tooltip.queryByTestId(CARD_CHECKS)).toBeNull();
      expect(checksAccentOf(card)).toBeNull();
    }
  });
});

describe("card accessibility", () => {
  it("renders one focusable accessible external anchor with wrapping classes and status", () => {
    const state = makeState({
      taskPRs: [makeTaskPR({ pr_title: "Core change", checks_state: "failure" })],
    });
    renderMessage("user", `[Read more](${LONG_URL}) and [Core](${CORE_URL})`, {
      initialState: state,
    });
    const cards = screen.getAllByTestId(CARD);
    expect(cards).toHaveLength(2);
    const [longCard, coreCard] = cards;
    expect(coreCard.tagName).toBe("A");
    expect(coreCard.getAttribute("href")).toBe(CORE_URL);
    expect(coreCard.getAttribute("target")).toBe("_blank");
    expect(coreCard.getAttribute("rel")).toBe("noopener noreferrer");
    expect(coreCard.getAttribute("tabindex")).toBeNull();
    const tooltip = details(coreCard);
    expect(document.activeElement).toBe(coreCard);
    expect(coreCard.querySelector("a, button")).toBeNull();
    expect(coreCard.textContent).toBe("Core #42");
    expect(tooltip.getByTestId(CARD_TITLE).textContent).toBe("Core change");
    expect(tooltip.getByTestId(CARD_STATE).textContent).toBe("Open");
    expect(tooltip.getByTestId(CARD_CHECKS).textContent).toBe("Checks failed");
    expect(screen.getByRole("link", { name: /#42/ })).toBe(coreCard);
    expect(details(longCard).getByTestId(CARD_REPOSITORY).textContent).toContain(LONG_OWNER);
    expect(identityOf(longCard)).toBe(LONG_IDENTITY);
  });
});

describe("streaming and tool records", () => {
  it("keeps card identity and DOM stable while streaming updates add links", () => {
    const state = makeState();
    const view = render(
      <Providers initialState={state}>
        <MessageBody role="assistant" content="Streaming https://github.com/kdlbs/kandev/pull/" />
      </Providers>,
    );
    expect(screen.queryByTestId(CARD)).toBeNull();
    view.rerender(
      <Providers initialState={state}>
        <MessageBody role="assistant" content={`Streaming ${CORE_URL}`} />
      </Providers>,
    );
    const firstCard = screen.getByTestId(CARD);
    expect(identityOf(firstCard)).toBe(CORE_IDENTITY);
    view.rerender(
      <Providers initialState={state}>
        <MessageBody
          role="assistant"
          content={`Streaming ${CORE_URL} and ${SITE_URL} and [duplicate](${CORE_URL}?tab=files)`}
        />
      </Providers>,
    );
    const cards = screen.getAllByTestId(CARD);
    expect(cards).toHaveLength(3);
    expect(cards[0]).toBe(firstCard);
    expect(cards.map(identityOf)).toEqual([CORE_IDENTITY, SITE_IDENTITY, CORE_IDENTITY]);
  });

  it("keeps an existing link focused when the first PR link appears", () => {
    const state = makeState();
    const view = render(
      <Providers initialState={state}>
        <ChatPrMarkdown taskId={TASK_ID} content="See [docs](https://example.com/docs)." />
      </Providers>,
    );
    const docsLink = screen.getByRole("link", { name: "docs" });
    act(() => docsLink.focus());
    expect(document.activeElement).toBe(docsLink);
    view.rerender(
      <Providers initialState={state}>
        <ChatPrMarkdown
          taskId={TASK_ID}
          content={`See [docs](https://example.com/docs) and ${CORE_URL}.`}
        />
      </Providers>,
    );
    expect(screen.getByRole("link", { name: "docs" })).toBe(docsLink);
    expect(document.activeElement).toBe(docsLink);
  });

  it("skips assistant tool records", () => {
    render(
      <Providers initialState={makeState()}>
        <AgentMessageContent
          comment={{
            id: "tool-message",
            task_id: taskIdBrand(TASK_ID),
            session_id: sessionId("session-1"),
            author_type: "agent",
            content: `Tool output ${CORE_URL}`,
            type: "tool_call",
            created_at: TEST_TIMESTAMP,
          }}
          showRaw={false}
          onToggleRaw={() => {}}
          isTurnActive={false}
        />
      </Providers>,
    );
    expect(screen.queryByTestId(CARD)).toBeNull();
  });
});

describe("provider lookup access and failure recovery", () => {
  it("hides and invalidates provider metadata when a repository leaves the authorized list", async () => {
    fetchPRInfoMock
      .mockResolvedValueOnce({ number: 42, title: "First lookup", state: "merged", draft: false })
      .mockResolvedValueOnce({ number: 42, title: "Fresh lookup", state: "closed", draft: false });
    const storeRef: { current: ReturnType<typeof useAppStoreApi> | null } = { current: null };
    render(
      <Providers initialState={repositoryState()}>
        <StoreCapture storeRef={storeRef} />
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("First lookup");
    expect(screen.getByTestId(CARD)).toBeTruthy();
    expect(iconClassesOf(screen.getByTestId(CARD))).toContain(MERGED_COLOR);
    expect(details().getByTestId(CARD_STATE).className).toContain(MERGED_BADGE_BG);
    expect(details().queryByTestId(CARD_CHECKS)).toBeNull();
    expect(fetchPRInfoMock).toHaveBeenCalledTimes(1);

    act(() => {
      storeRef.current?.getState().setRepositories(WORKSPACE_ID, []);
    });
    await waitFor(() => expect(details().queryByTestId(CARD_TITLE)).toBeNull());
    expect(details().queryByTestId(CARD_STATE)).toBeNull();
    expect(iconClassesOf(screen.getByTestId(CARD))).toContain(NEUTRAL_COLOR);
    expect(iconClassesOf(screen.getByTestId(CARD))).not.toContain(MERGED_COLOR);
    expect(fetchPRInfoMock).toHaveBeenCalledTimes(1);

    act(() => {
      storeRef.current?.getState().setRepositories(WORKSPACE_ID, [makeRepository()]);
    });
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(2));
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Fresh lookup");
    expect(screen.queryByText("First lookup")).toBeNull();
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Closed");
    expect(iconClassesOf(screen.getByTestId(CARD))).toContain(CLOSED_COLOR);
    expect(iconClassesOf(screen.getByTestId(CARD))).not.toContain(MERGED_COLOR);
    expect(details().getByTestId(CARD_STATE).className).toContain(CLOSED_BADGE_BG);
    expect(details().queryByTestId(CARD_CHECKS)).toBeNull();
  });

  it("retries a transient lookup failure after remount", async () => {
    fetchPRInfoMock
      .mockRejectedValueOnce(new Error("temporary provider failure"))
      .mockResolvedValueOnce({
        number: 42,
        title: "Recovered lookup",
        state: "open",
        draft: false,
      });
    const view = render(
      <Providers initialState={repositoryState()}>
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(details().queryByTestId(CARD_TITLE)).toBeNull());
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    view.unmount();

    render(
      <Providers initialState={repositoryState()}>
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(2));
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Recovered lookup");
  });
});

describe("stale provider lookup protection", () => {
  it("discards a stale response after a task switch in the same workspace", async () => {
    const stale = deferred<Record<string, unknown>>();
    const fresh = deferred<Record<string, unknown>>();
    fetchPRInfoMock.mockReturnValueOnce(stale.promise).mockReturnValueOnce(fresh.promise);
    const state = repositoryState();
    const renderTask = (taskId: string, source: string) => (
      <Providers initialState={state}>
        <TaskWorkspaceProvider taskId={taskId} workspaceId={WORKSPACE_ID}>
          <ChatPrMarkdown taskId={taskId} content={source} />
        </TaskWorkspaceProvider>
      </Providers>
    );
    const view = render(renderTask("task-1", CORE_URL));
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
    view.rerender(renderTask("task-2", FAILED_URL));
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(2));
    await act(async () => {
      stale.resolve({ title: "Stale task PR", state: "open" });
      await Promise.resolve();
    });
    expect(screen.queryByText("Stale task PR")).toBeNull();
    expect(details().queryByTestId(CARD_STATE)).toBeNull();
    await act(async () => {
      fresh.resolve({ title: "Fresh task PR", state: "open" });
      await Promise.resolve();
    });
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Fresh task PR");
    expect(details().getByTestId(CARD_STATE).textContent).toBe("Open");
  });

  it("discards stale responses after workspace changes", async () => {
    const stale = deferred<Record<string, unknown>>();
    const fresh = deferred<Record<string, unknown>>();
    fetchPRInfoMock.mockReturnValueOnce(stale.promise).mockReturnValueOnce(fresh.promise);
    const state = makeState({
      repositoriesByWorkspace: {
        [WORKSPACE_ID]: [makeRepository()],
        "workspace-2": [
          makeRepository({ workspace_id: "workspace-2" as Repository["workspace_id"] }),
        ],
      },
    });
    const renderWorkspace = (workspaceId: string) => (
      <Providers initialState={state}>
        <TaskWorkspaceProvider taskId={TASK_ID} workspaceId={workspaceId}>
          <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
        </TaskWorkspaceProvider>
      </Providers>
    );
    const view = render(renderWorkspace(WORKSPACE_ID));
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
    view.rerender(renderWorkspace("workspace-2"));
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(2));
    await act(async () => {
      stale.resolve({ title: "Stale workspace PR", state: "open" });
      await Promise.resolve();
    });
    expect(screen.queryByText("Stale workspace PR")).toBeNull();
    await act(async () => {
      fresh.resolve({ title: "Fresh workspace PR", state: "open" });
      await Promise.resolve();
    });
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Fresh workspace PR");
    expect(screen.queryByText("Stale workspace PR")).toBeNull();
  });

  it("discards stale responses after access scope changes", async () => {
    const stale = deferred<Record<string, unknown>>();
    const fresh = deferred<Record<string, unknown>>();
    fetchPRInfoMock.mockReturnValueOnce(stale.promise).mockReturnValueOnce(fresh.promise);
    const storeRef: { current: ReturnType<typeof useAppStoreApi> | null } = { current: null };
    render(
      <Providers initialState={repositoryState()}>
        <StoreCapture storeRef={storeRef} />
        <ChatPrMarkdown taskId={TASK_ID} content={CORE_URL} />
      </Providers>,
    );
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(1));
    act(() => {
      storeRef.current?.setState((state) => ({
        workspaceContextGeneration: state.workspaceContextGeneration + 1,
      }));
    });
    await waitFor(() => expect(fetchPRInfoMock).toHaveBeenCalledTimes(2));
    await act(async () => {
      stale.resolve({ title: "Stale access PR", state: "open" });
      await Promise.resolve();
    });
    expect(screen.queryByText("Stale access PR")).toBeNull();
    await act(async () => {
      fresh.resolve({ title: "Fresh access PR", state: "open" });
      await Promise.resolve();
    });
    expect((await details().findByTestId(CARD_TITLE)).textContent).toBe("Fresh access PR");
    expect(screen.queryByText("Stale access PR")).toBeNull();
  });
});
