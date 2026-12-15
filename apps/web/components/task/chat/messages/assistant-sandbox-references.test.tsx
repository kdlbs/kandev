/* eslint-disable max-lines, max-lines-per-function, sonarjs/no-duplicate-string -- Published sandbox scenarios share one store fixture. */
import { StrictMode, useState } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { MarkdownFileLinkContext } from "@/components/shared/markdown-components";
import { taskId as toTaskId, sessionId as toSessionId, type Message } from "@/lib/types/http";
import type { Turn } from "@/lib/types/http";
import { AgentMessageContent } from "./agent-message-content";
import { analyzeAssistantTurnWindow } from "./assistant-sandbox-references";

const SESSION = "session-1";
const OTHER_SESSION = "session-2";
const TURN = "turn-1";
const OTHER_TURN = "turn-2";
const TASK = "task-1";
const WORKSPACE = "/root/.kandev/tasks/example";
const CARD_PATH = ".kandev/ux3656/repos-v2.png";
const DEFAULT_ALIAS = "sandbox:/mnt/data/.kandev/ux3656/repos-v2.png";
const SHORT_ALIAS = "sandbox:/mnt/data/ux3656/repos-v2.png";
function testImageState(sessionId: string | null | undefined, path: string | null, repo?: string) {
  return {
    key: JSON.stringify([sessionId, path, repo]),
    src: path ? "data:image/png;base64,aW1hZ2U=" : undefined,
  };
}
const imageRead = vi.hoisted(() => vi.fn());
const listTaskSessionMessages = vi.hoisted(() => vi.fn());

vi.mock("@/hooks/use-markdown-image", () => ({ useMarkdownImage: imageRead }));
vi.mock("@/lib/api/domains/session-api", () => ({ listTaskSessionMessages }));
imageRead.mockImplementation(testImageState);

function message(overrides: Partial<Message>): Message {
  return {
    id: "m1",
    session_id: toSessionId(SESSION),
    task_id: toTaskId(TASK),
    author_type: "agent",
    content: "",
    type: "message",
    created_at: "2026-12-15T10:00:00Z",
    ...overrides,
  };
}

function publicationArgs(
  options: {
    path?: string;
    repo?: string;
    sandboxUri?: string;
  } = {},
) {
  const props: Record<string, unknown> = { path: options.path ?? CARD_PATH };
  if (options.repo !== undefined) props.repo = options.repo;
  if (options.sandboxUri !== undefined) props.sandboxUri = options.sandboxUri;
  return {
    version: 2,
    catalog_version: 1,
    title: "Artifacts",
    spec: {
      root: "file",
      elements: {
        file: { type: "FilePreview", props, children: [] },
      },
    },
  };
}

function publicationCall(options: {
  id?: string;
  session?: string;
  turn?: string;
  createdAt?: string;
  status?: string;
  path?: string;
  repo?: string;
  sandboxUri?: string;
  output?: unknown;
  omitOutput?: boolean;
  result?: string;
  name?: string | null;
  input?: unknown;
}): Message {
  const generic: Record<string, unknown> = {
    input: "input" in options ? options.input : publicationArgs(options),
  };
  if (options.name !== null) {
    generic.name = options.name ?? "kandev-rich-output/show_rich_output_kandev";
  }
  if (!options.omitOutput) {
    generic.output =
      "output" in options
        ? options.output
        : { content: [{ type: "text", text: "Rich output accepted." }] };
  }
  const metadata: Record<string, unknown> = {
    tool_call_id: options.id ?? "tool-1",
    title: "mcp__kandev__show_rich_output_kandev",
    status: options.status ?? "complete",
    normalized: { kind: "generic", generic },
  };
  if (options.result !== undefined) metadata.result = options.result;
  return message({
    id: options.id ?? "tool-1",
    session_id: toSessionId(options.session ?? SESSION),
    turn_id: options.turn ?? TURN,
    created_at: options.createdAt ?? "2026-12-15T10:00:01Z",
    type: "tool_call",
    content: "mcp__kandev__show_rich_output_kandev",
    metadata,
  });
}

function turnBoundaryMessage(
  options: {
    id?: string;
    turn?: string;
    createdAt?: string;
  } = {},
): Message {
  return message({
    id: options.id ?? "previous-turn-message",
    turn_id: options.turn ?? OTHER_TURN,
    author_type: "agent",
    content: "previous turn",
    created_at: options.createdAt ?? "2026-12-15T09:59:59Z",
  });
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function RawToggleReply({
  comment,
  onOpenFile,
}: {
  comment: Message;
  onOpenFile: (path: string, repo?: string) => void;
}) {
  const [showRaw, setShowRaw] = useState(false);
  const toggleRaw = () => setShowRaw((value) => !value);
  return (
    <>
      <button type="button" data-testid="test-raw-toggle" onClick={toggleRaw}>
        Toggle raw
      </button>
      <AgentMessageContent
        comment={comment}
        showRaw={showRaw}
        onToggleRaw={toggleRaw}
        sessionId={SESSION}
        worktreePath={WORKSPACE}
        onOpenFile={onOpenFile}
        isTurnActive={false}
      />
    </>
  );
}

function replyMessage(options: {
  id?: string;
  session?: string;
  turn?: string;
  createdAt?: string;
  content?: string;
}): Message {
  return message({
    id: options.id ?? "reply-1",
    session_id: toSessionId(options.session ?? SESSION),
    turn_id: options.turn ?? TURN,
    created_at: options.createdAt ?? "2026-12-15T10:00:03Z",
    content: options.content ?? `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
  });
}

function promptMessage(turn = TURN): Message {
  return message({
    id: `prompt-${turn}`,
    turn_id: turn,
    author_type: "user",
    content: "make a report",
    created_at: "2026-12-15T10:00:00Z",
  });
}

function renderReply(
  comment: Message,
  messages: Message[],
  options: {
    meta?: { historyInitialized?: boolean; hasMore?: boolean; oldestCursor?: string | null };
    strictMode?: boolean;
    toggleRaw?: boolean;
  } = {},
) {
  const onOpenFile = vi.fn();
  const turn: Turn = {
    id: TURN,
    session_id: toSessionId(SESSION),
    task_id: toTaskId(TASK),
    started_at: "2026-12-15T10:00:00Z",
    created_at: "2026-12-15T10:00:00Z",
    updated_at: "2026-12-15T10:00:00Z",
  };
  const body = (
    <MarkdownFileLinkContext.Provider
      value={{ sessionId: SESSION, worktreePath: WORKSPACE, onOpenFile }}
    >
      {options.toggleRaw ? (
        <RawToggleReply comment={comment} onOpenFile={onOpenFile} />
      ) : (
        <AgentMessageContent
          comment={comment}
          showRaw={false}
          onToggleRaw={() => {}}
          sessionId={SESSION}
          worktreePath={WORKSPACE}
          onOpenFile={onOpenFile}
          isTurnActive={false}
        />
      )}
    </MarkdownFileLinkContext.Provider>
  );
  const view = render(
    <StateProvider
      initialState={{
        taskSessions: {
          items: {
            [SESSION]: {
              id: toSessionId(SESSION),
              task_id: toTaskId(TASK),
              state: "RUNNING",
              started_at: "2026-12-15T10:00:00Z",
              updated_at: "2026-12-15T10:00:00Z",
              worktree_path: WORKSPACE,
            },
          },
        },
        messages: {
          bySession: { [SESSION]: messages },
          metaBySession: {
            [SESSION]: {
              isLoading: false,
              isLoadingMore: false,
              oldestCursor: options.meta?.oldestCursor ?? null,
              historyInitialized: options.meta?.historyInitialized ?? true,
              hasMore: options.meta?.hasMore ?? false,
            },
          },
        },
        turns: {
          bySession: { [SESSION]: [turn] },
          activeBySession: { [SESSION]: null },
          loadedBySession: {},
          reconcileEpochBySession: {},
          settledBoundaryBySession: {},
        },
      }}
    >
      {options.strictMode ? <StrictMode>{body}</StrictMode> : body}
    </StateProvider>,
  );
  return { ...view, onOpenFile };
}

afterEach(() => {
  cleanup();
  imageRead.mockClear();
  listTaskSessionMessages.mockReset();
});

describe("published sandbox references in assistant replies", () => {
  it("resolves a declared short alias to the published workspace target on desktop render", () => {
    const comment = replyMessage({});
    const messages = [
      promptMessage(),
      publicationCall({ sandboxUri: SHORT_ALIAS, repo: "ux3656" }),
      comment,
    ];
    const { onOpenFile } = renderReply(comment, messages);
    expect(
      screen.getByRole("button", { name: "Open Shot" }).querySelector("img")?.getAttribute("src"),
    ).toBe("data:image/png;base64,aW1hZ2U=");
    expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH, "ux3656");
    const link = screen.getByRole("link", { name: "Open chart" });
    expect(link.getAttribute("href")).not.toContain("sandbox:");
    fireEvent.click(link);
    expect(onOpenFile).toHaveBeenCalledWith(CARD_PATH, "ux3656");
  });

  it("derives the full-path alias for a card without sandboxUri", () => {
    const comment = replyMessage({
      content: `![Shot](${DEFAULT_ALIAS})\n\n[Open chart](${DEFAULT_ALIAS})`,
    });
    const { onOpenFile } = renderReply(comment, [promptMessage(), publicationCall({}), comment]);
    expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH);
    fireEvent.click(screen.getByRole("link", { name: "Open chart" }));
    expect(onOpenFile).toHaveBeenCalledWith(CARD_PATH);
  });

  it("resolves sandbox references whose definition appears inside a blockquote", () => {
    const comment = replyMessage({
      content: `> [Open quoted preview][quoted]\n>\n> [quoted]: ${SHORT_ALIAS}`,
    });
    const { onOpenFile } = renderReply(comment, [
      promptMessage(),
      publicationCall({ sandboxUri: SHORT_ALIAS }),
      comment,
    ]);
    const link = screen.getByRole("link", { name: "Open quoted preview" });
    expect(link.getAttribute("href")).not.toContain("sandbox:");
    fireEvent.click(link);
    expect(onOpenFile).toHaveBeenCalledWith(CARD_PATH);
  });

  it("rejects the original unmatched short alias and stripped destinations", () => {
    const comment = replyMessage({
      content: [
        `![Shot](${SHORT_ALIAS})`,
        `[Open chart](${SHORT_ALIAS})`,
        `[Bad scheme](javascript:alert(1))`,
        `![Bad image](data:image/png;base64,aW1hZ2U=)`,
        `[Upper scheme](SANDBOX:/mnt/data/ux3656/repos-v2.png)`,
        `[Encoded scheme](sandbox:%2Fmnt%2Fdata%2Fx.png)`,
        `[Traversal](sandbox:/mnt/data/../secret.png)`,
        `![Malformed encoding](sandbox:/mnt/data/%E4%B8.png)`,
      ].join("\n\n"),
    });
    renderReply(comment, [promptMessage(), publicationCall({}), comment]);
    expect(sourceStatus("Shot")).toContain("Unavailable");
    expect(sourceStatus("Bad image")).toContain("Unavailable");
    expect(sourceStatus("Malformed encoding")).toContain("Unavailable");
    for (const label of [
      "Open chart",
      "Bad scheme",
      "Upper scheme",
      "Encoded scheme",
      "Traversal",
    ]) {
      expect(screen.getByText(label, { exact: true }).closest("a")).toBeNull();
    }
    expect(imageRead).toHaveBeenCalledWith(SESSION, null);
  });

  it("keeps normal missing-file errors for a valid published target", () => {
    imageRead.mockReturnValue({ key: "missing", src: undefined, error: true });
    try {
      const comment = replyMessage({
        content: `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
      });
      renderReply(comment, [
        promptMessage(),
        publicationCall({ sandboxUri: SHORT_ALIAS }),
        comment,
      ]);
      expect(sourceStatus("Shot")).toContain("Unavailable");
      expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH);
    } finally {
      imageRead.mockImplementation(testImageState);
    }
  });

  it("rejects conflicting repository publications, failed calls, later duplicates and cross-session duplicates", () => {
    const comment = replyMessage({
      content: `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
    });
    const conflicts = [
      promptMessage(),
      publicationCall({ id: "tool-a", sandboxUri: SHORT_ALIAS, repo: "alpha" }),
      publicationCall({
        id: "tool-b",
        sandboxUri: SHORT_ALIAS,
        repo: "beta",
        createdAt: "2026-12-15T10:00:02Z",
      }),
      comment,
    ];
    renderReply(comment, conflicts);
    expect(sourceStatus("Shot")).toContain("Unavailable");
    expect(screen.getByText("Open chart", { exact: true }).closest("a")).toBeNull();
    expect(imageRead).toHaveBeenCalledWith(SESSION, null);
    cleanup();

    for (const [label, messages] of [
      [
        "failed call",
        [promptMessage(), publicationCall({ sandboxUri: SHORT_ALIAS, status: "error" }), comment],
      ],
      [
        "explicit MCP error",
        [
          promptMessage(),
          publicationCall({
            sandboxUri: SHORT_ALIAS,
            output: { isError: true, content: [{ type: "text", text: "rejected" }] },
          }),
          comment,
        ],
      ],
      [
        "later call",
        [
          promptMessage(),
          comment,
          publicationCall({ sandboxUri: SHORT_ALIAS, createdAt: "2026-12-15T10:00:04Z" }),
        ],
      ],
      [
        "other turn",
        [
          promptMessage(),
          promptMessage(OTHER_TURN),
          publicationCall({ sandboxUri: SHORT_ALIAS, turn: OTHER_TURN }),
          comment,
        ],
      ],
      [
        "other session",
        [
          message({
            id: "other-prompt",
            session_id: toSessionId(OTHER_SESSION),
            turn_id: TURN,
            author_type: "user",
            content: "other",
          }),
          publicationCall({ sandboxUri: SHORT_ALIAS, session: OTHER_SESSION }),
          comment,
        ],
      ],
    ] as const) {
      imageRead.mockClear();
      renderReply(comment, [...messages]);
      expect(sourceStatus("Shot"), label).toContain("Unavailable");
      expect(screen.getByText("Open chart", { exact: true }).closest("a"), label).toBeNull();
      expect(imageRead, label).toHaveBeenCalledWith(SESSION, null);
      cleanup();
    }
  });

  it("keeps conflicting repeated identical targets collapsed", () => {
    const comment = replyMessage({
      content: `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
    });
    renderReply(comment, [
      promptMessage(),
      publicationCall({ id: "tool-a", sandboxUri: SHORT_ALIAS }),
      publicationCall({
        id: "tool-b",
        sandboxUri: SHORT_ALIAS,
        createdAt: "2026-12-15T10:00:02Z",
      }),
      comment,
    ]);
    expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH);
  });

  it("rejects title/content-only and foreign-provider publication identities", () => {
    const comment = replyMessage({
      content: `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
    });
    const args = publicationArgs({ sandboxUri: SHORT_ALIAS });
    const identities = [
      [
        "title/content only",
        publicationCall({ id: "title-only", name: null, sandboxUri: SHORT_ALIAS }),
      ],
      [
        "category-only direct args",
        publicationCall({
          id: "category-only",
          name: "other",
          input: { kind: "other", raw_input: args },
        }),
      ],
      [
        "bare normalized name with foreign provider",
        publicationCall({
          id: "bare-foreign",
          name: "show_rich_output_kandev",
          input: {
            raw_input: {
              providerIdentifier: "github",
              toolName: "show_rich_output_kandev",
              args,
            },
          },
        }),
      ],
      [
        "normalized name with conflicting provider envelope",
        publicationCall({
          id: "package-foreign",
          name: "kandev-rich-output/show_rich_output_kandev",
          input: {
            kind: "other",
            raw_input: {
              providerIdentifier: "github",
              toolName: "show_rich_output_kandev",
              args,
            },
          },
        }),
      ],
      [
        "foreign normalized name with built-in envelope",
        publicationCall({
          id: "foreign-name",
          name: "foreign/show_rich_output_kandev",
          input: {
            raw_input: {
              server: "kandev",
              tool: "show_rich_output_kandev",
              arguments: args,
            },
          },
        }),
      ],
    ] as const;
    for (const [label, tool] of identities) {
      imageRead.mockClear();
      renderReply(comment, [promptMessage(), tool, comment]);
      expect(sourceStatus("Shot"), label).toContain("Unavailable");
      expect(screen.getByText("Open chart", { exact: true }).closest("a"), label).toBeNull();
      expect(imageRead, label).toHaveBeenCalledWith(SESSION, null);
      cleanup();
    }
  });

  it("requires acknowledged successful result evidence", () => {
    const comment = replyMessage({
      content: `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
    });
    const failedResults = [
      [
        "missing result",
        publicationCall({ id: "missing", omitOutput: true, sandboxUri: SHORT_ALIAS }),
      ],
      ["null result", publicationCall({ id: "null", sandboxUri: SHORT_ALIAS, output: null })],
      [
        "empty content",
        publicationCall({ id: "empty-content", sandboxUri: SHORT_ALIAS, output: { content: [] } }),
      ],
      [
        "empty envelope",
        publicationCall({
          id: "empty-envelope",
          sandboxUri: SHORT_ALIAS,
          output: { structuredContent: null, content: [] },
        }),
      ],
      [
        "failed success flag",
        publicationCall({
          id: "success-false",
          sandboxUri: SHORT_ALIAS,
          output: { success: false },
        }),
      ],
      [
        "explicit error result",
        publicationCall({
          id: "explicit-error",
          sandboxUri: SHORT_ALIAS,
          output: { isError: true, content: [{ type: "text", text: "rejected" }] },
        }),
      ],
    ] as const;
    for (const [label, tool] of failedResults) {
      imageRead.mockClear();
      renderReply(comment, [promptMessage(), tool, comment]);
      expect(sourceStatus("Shot"), label).toContain("Unavailable");
      expect(screen.getByText("Open chart", { exact: true }).closest("a"), label).toBeNull();
      expect(imageRead, label).toHaveBeenCalledWith(SESSION, null);
      cleanup();
    }
  });

  it("resolves real successful native publication formats", () => {
    const comment = replyMessage({
      content: `![Shot](${SHORT_ALIAS})\n\n[Open chart](${SHORT_ALIAS})`,
    });
    const args = publicationArgs({ sandboxUri: SHORT_ALIAS });
    const formats = [
      ["package identity", publicationCall({ id: "format-package", sandboxUri: SHORT_ALIAS })],
      [
        "codex envelope",
        publicationCall({
          id: "format-codex",
          name: "other",
          input: {
            kind: "other",
            raw_input: {
              server: "kandev",
              tool: "show_rich_output_kandev",
              arguments: args,
            },
          },
          output: { content: [{ type: "text", text: "Rich output accepted." }] },
        }),
      ],
      [
        "cursor envelope",
        publicationCall({
          id: "format-cursor",
          name: "other",
          input: {
            kind: "other",
            raw_input: {
              providerIdentifier: "kandev",
              toolName: "show_rich_output_kandev",
              args,
            },
          },
          output: { success: true },
        }),
      ],
      [
        "persisted codex name",
        publicationCall({
          id: "format-canonical",
          name: "kandev/show_rich_output_kandev",
          input: args,
          output: {
            structuredContent: null,
            content: [{ type: "text", text: "Rich output accepted." }],
          },
        }),
      ],
      [
        "metadata result",
        publicationCall({
          id: "format-result",
          name: "kandev-rich-output/show_rich_output_kandev",
          input: args,
          omitOutput: true,
          result: "Rich output accepted.",
        }),
      ],
    ] as const;
    for (const [label, tool] of formats) {
      imageRead.mockClear();
      renderReply(comment, [promptMessage(), tool, comment]);
      expect(imageRead, label).toHaveBeenCalledWith(SESSION, CARD_PATH);
      expect(screen.getByRole("link", { name: "Open chart" }), label).toBeTruthy();
      cleanup();
    }
  });

  it("resolves the full-path alias from a legacy version 1 preview card", () => {
    const legacyTool = message({
      id: "legacy-tool",
      turn_id: TURN,
      created_at: "2026-12-15T10:00:01Z",
      type: "tool_call",
      content: "mcp__kandev__show_rich_output_kandev",
      metadata: {
        tool_call_id: "legacy-tool",
        title: "mcp__kandev__show_rich_output_kandev",
        status: "complete",
        normalized: {
          kind: "generic",
          generic: {
            name: "kandev-rich-output/show_rich_output_kandev",
            input: { version: 1, title: "Artifacts", blocks: [{ type: "file", path: CARD_PATH }] },
            output: { content: [{ type: "text", text: "Rich output accepted." }] },
          },
        },
      },
    });
    const comment = replyMessage({
      content: `![Shot](${DEFAULT_ALIAS})\n\n[Open chart](${DEFAULT_ALIAS})`,
    });
    const { onOpenFile } = renderReply(comment, [promptMessage(), legacyTool, comment]);
    expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH);
    fireEvent.click(screen.getByRole("link", { name: "Open chart" }));
    expect(onOpenFile).toHaveBeenCalledWith(CARD_PATH);
  });

  it("hydrates a turn whose earlier publication is outside the loaded window", async () => {
    const publication = publicationCall({ sandboxUri: SHORT_ALIAS });
    listTaskSessionMessages.mockResolvedValue({
      messages: [publication, promptMessage(), turnBoundaryMessage()],
      has_more: true,
      cursor: promptMessage().id,
    });
    const comment = replyMessage({});
    renderReply(comment, [comment], { meta: { historyInitialized: true, hasMore: true } });
    await waitFor(() =>
      expect(listTaskSessionMessages).toHaveBeenCalledWith(SESSION, {
        before: comment.id,
        limit: 100,
        sort: "desc",
        include_turns: true,
      }),
    );
    await waitFor(() => expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH));
    expect(listTaskSessionMessages).toHaveBeenCalledTimes(1);
  });

  it("hydrates past an earlier mid-turn steering row to expose a conflicting publication", async () => {
    const olderPublication = publicationCall({
      id: "tool-older",
      sandboxUri: SHORT_ALIAS,
      repo: "alpha",
      createdAt: "2026-12-15T10:00:00.500Z",
    });
    const visiblePublication = publicationCall({
      id: "tool-visible",
      sandboxUri: SHORT_ALIAS,
      repo: "beta",
      createdAt: "2026-12-15T10:00:02Z",
    });
    const steering = message({
      id: "steering",
      turn_id: TURN,
      author_type: "user",
      content: "also check alpha",
      created_at: "2026-12-15T10:00:01.500Z",
    });
    listTaskSessionMessages.mockResolvedValue({
      messages: [olderPublication, promptMessage()],
      has_more: false,
      cursor: promptMessage().id,
    });
    const comment = replyMessage({ createdAt: "2026-12-15T10:00:03Z" });
    renderReply(comment, [steering, visiblePublication, comment], {
      meta: { historyInitialized: true, hasMore: true },
    });
    await waitFor(() => expect(listTaskSessionMessages).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(sourceStatus("Shot")).toContain("Unavailable"));
    expect(screen.getByText("Open chart", { exact: true }).closest("a")).toBeNull();
    expect(imageRead).not.toHaveBeenCalledWith(SESSION, CARD_PATH);
  });

  it("stops hydration when fetching crosses into a previous turn without a user row", async () => {
    const publication = publicationCall({ sandboxUri: SHORT_ALIAS });
    const previousTurn = turnBoundaryMessage({
      id: "previous-turn-tool",
      createdAt: "2026-12-15T10:00:00Z",
    });
    listTaskSessionMessages.mockResolvedValue({
      messages: [publication, previousTurn],
      has_more: true,
      cursor: previousTurn.id,
    });
    const comment = replyMessage({});
    renderReply(comment, [comment], { meta: { historyInitialized: true, hasMore: true } });
    await waitFor(() => expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH));
    expect(listTaskSessionMessages).toHaveBeenCalledTimes(1);
  });

  it("fails closed when a hydration page leaves a gap in the turn block", async () => {
    const laterPublication = publicationCall({
      id: "tool-gap-later",
      sandboxUri: SHORT_ALIAS,
      createdAt: "2026-12-15T10:00:02.500Z",
    });
    const gapMessage = turnBoundaryMessage({
      id: "gap-other-turn",
      createdAt: "2026-12-15T10:00:02Z",
    });
    const olderPublication = publicationCall({
      id: "tool-gap-older",
      sandboxUri: SHORT_ALIAS,
      createdAt: "2026-12-15T10:00:01.500Z",
    });
    listTaskSessionMessages.mockResolvedValue({
      messages: [laterPublication, gapMessage, olderPublication],
      has_more: false,
      cursor: olderPublication.id,
    });
    const comment = replyMessage({});
    renderReply(comment, [comment], { meta: { historyInitialized: true, hasMore: true } });
    await waitFor(() => expect(sourceStatus("Shot")).toContain("Unavailable"));
    expect(listTaskSessionMessages).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Open chart", { exact: true }).closest("a")).toBeNull();
    expect(imageRead).not.toHaveBeenCalledWith(SESSION, CARD_PATH);
  });

  it("does not resolve from a disjoint older window before the latest contiguous boundary", async () => {
    const olderWindowRow = turnBoundaryMessage({
      id: "older-around-window",
      createdAt: "2026-12-15T09:59:00Z",
    });
    const visiblePublication = publicationCall({
      id: "tool-visible",
      sandboxUri: SHORT_ALIAS,
      repo: "beta",
      createdAt: "2026-12-15T10:00:02Z",
    });
    const conflictingPublication = publicationCall({
      id: "tool-hidden",
      sandboxUri: SHORT_ALIAS,
      repo: "alpha",
      createdAt: "2026-12-15T10:00:01Z",
    });
    listTaskSessionMessages.mockResolvedValue({
      messages: [conflictingPublication],
      has_more: false,
      cursor: conflictingPublication.id,
    });
    const comment = replyMessage({ createdAt: "2026-12-15T10:00:03Z" });
    renderReply(comment, [olderWindowRow, visiblePublication, comment], {
      meta: {
        historyInitialized: true,
        hasMore: true,
        oldestCursor: visiblePublication.id,
      },
    });
    await waitFor(() => expect(listTaskSessionMessages).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(sourceStatus("Shot")).toContain("Unavailable"));
    expect(screen.getByText("Open chart", { exact: true }).closest("a")).toBeNull();
    expect(imageRead).not.toHaveBeenCalledWith(SESSION, CARD_PATH);
  });

  it("fails closed without overwriting pagination metadata when a hydration page is invalid", async () => {
    const comment = replyMessage({});
    listTaskSessionMessages.mockResolvedValue({
      messages: [comment, comment],
      has_more: true,
      cursor: comment.id,
    });
    renderReply(comment, [comment], { meta: { historyInitialized: true, hasMore: true } });
    await waitFor(() => expect(sourceStatus("Shot")).toContain("Unavailable"));
    expect(listTaskSessionMessages).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Open chart", { exact: true }).closest("a")).toBeNull();
    expect(imageRead).not.toHaveBeenCalledWith(SESSION, CARD_PATH);
  });

  it("keeps the hydration subscriber attached through StrictMode setup cleanup", async () => {
    const page = deferred<{
      messages: Message[];
      has_more: boolean;
      cursor: string;
    }>();
    listTaskSessionMessages.mockReturnValue(page.promise);
    const comment = replyMessage({});
    renderReply(comment, [comment], {
      meta: { historyInitialized: true, hasMore: true },
      strictMode: true,
    });
    await waitFor(() => expect(listTaskSessionMessages).toHaveBeenCalledTimes(1));
    page.resolve({
      messages: [publicationCall({ sandboxUri: SHORT_ALIAS }), promptMessage()],
      has_more: false,
      cursor: promptMessage().id,
    });
    await waitFor(() => expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH));
    expect(listTaskSessionMessages).toHaveBeenCalledTimes(1);
  });

  it("reattaches the hydration subscriber after raw mode off/on during fetch", async () => {
    const page = deferred<{
      messages: Message[];
      has_more: boolean;
      cursor: string;
    }>();
    listTaskSessionMessages.mockReturnValue(page.promise);
    const comment = replyMessage({});
    renderReply(comment, [comment], {
      meta: { historyInitialized: true, hasMore: true },
      toggleRaw: true,
    });
    await waitFor(() => expect(listTaskSessionMessages).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByTestId("test-raw-toggle"));
    fireEvent.click(screen.getByTestId("test-raw-toggle"));
    page.resolve({
      messages: [publicationCall({ sandboxUri: SHORT_ALIAS }), promptMessage()],
      has_more: false,
      cursor: promptMessage().id,
    });
    await waitFor(() => expect(imageRead).toHaveBeenCalledWith(SESSION, CARD_PATH));
    expect(listTaskSessionMessages).toHaveBeenCalledTimes(1);
  });

  it("keeps a reference unresolved when hydration fails", async () => {
    listTaskSessionMessages.mockRejectedValue(new Error("offline"));
    const comment = replyMessage({});
    renderReply(comment, [comment], {
      meta: { historyInitialized: true, hasMore: true },
    });
    await waitFor(() => expect(sourceStatus("Shot")).toContain("Unavailable"));
    expect(screen.getByText("Open chart", { exact: true }).closest("a")).toBeNull();
    expect(imageRead).toHaveBeenCalledWith(SESSION, null);
  });

  it("does not request history for ordinary Markdown", async () => {
    const comment = replyMessage({
      content: "[Local](./preview.png)",
    });
    renderReply(comment, [comment], {
      meta: { historyInitialized: true, hasMore: true },
    });
    await Promise.resolve();
    expect(listTaskSessionMessages).not.toHaveBeenCalled();
  });

  it("shares turn analysis and publication maps across replies", () => {
    const first = replyMessage({ id: "reply-a" });
    const second = replyMessage({ id: "reply-b", createdAt: "2026-12-15T10:00:04Z" });
    const messages = [promptMessage(), publicationCall({ sandboxUri: SHORT_ALIAS }), first, second];
    const meta = { historyInitialized: true, hasMore: false };
    const firstAnalysis = analyzeAssistantTurnWindow({ comment: first, messages, meta });
    const repeated = analyzeAssistantTurnWindow({
      comment: { ...first },
      messages,
      meta,
    });
    const secondAnalysis = analyzeAssistantTurnWindow({ comment: second, messages, meta });
    expect(repeated).toBe(firstAnalysis);
    expect(secondAnalysis.map).toBe(firstAnalysis.map);
    expect(firstAnalysis.map.get(SHORT_ALIAS)).toEqual({ path: CARD_PATH });
  });
});

function sourceStatus(name: string): string {
  return (
    screen
      .getAllByRole("status")
      .map((node) => node.textContent ?? "")
      .find((text) => text.includes(name)) ?? ""
  );
}
