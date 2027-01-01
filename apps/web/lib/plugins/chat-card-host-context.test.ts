import { beforeEach, describe, expect, it, vi } from "vitest";
import { buildChatCardHostContext, flushChatCardSavedWrites } from "./chat-card-host-context";
import type { ChatCardState } from "./chat-card-types";
import type { Session } from "./chat-card-session";

const { postCardData } = vi.hoisted(() => ({ postCardData: vi.fn() }));

vi.mock("./chat-card-api", () => ({ postCardData }));

beforeEach(() => {
  postCardData
    .mockReset()
    .mockImplementation(
      async ({ value, baseRevision }: { value: unknown; baseRevision: number }) => ({
        value,
        revision: baseRevision + 1,
      }),
    );
});

describe("chat card host context", () => {
  it("becomes live when the matching digest is present in card state", () => {
    const liveState: ChatCardState = {
      revision: 2,
      canUndo: false,
      cards: [
        {
          id: "card-1",
          revision: 2,
          canUndo: false,
          card: {
            id: "card-1",
            draft: 1,
            title: "Task board",
            digest: "digest-1",
            data: "tasks tasks.write",
          },
        },
      ],
    };
    const session = {
      workspaceId: "workspace-1",
      state: null,
    } as unknown as Session;
    const load = { digest: "digest-1", data: "tasks tasks.write" };
    const context = buildChatCardHostContext(session, "card-1", load, {
      subscribeSaved: () => () => {},
      applySavedValue: () => {},
    });

    expect(context.canReadTasks()).toBe(false);

    session.state = liveState;

    expect(context.canReadTasks()).toBe(true);
    expect(context.canWriteTasks()).toBe(true);
  });

  it("joins quick writes for the same key and flushes the latest value", async () => {
    const state: ChatCardState = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: "card-1",
          revision: 1,
          canUndo: false,
          card: {
            id: "card-1",
            draft: 1,
            title: "Project notes",
            digest: "digest-1",
          },
        },
      ],
    };
    const session = {
      workspaceId: "workspace-1",
      state,
    } as unknown as Session;
    const applySavedValue = vi.fn();
    const savedKey = "notes.text";
    const finalNote = "Final note";
    const context = buildChatCardHostContext(
      session,
      "card-1",
      { digest: "digest-1" },
      { subscribeSaved: () => () => {}, applySavedValue },
    );

    expect(flushChatCardSavedWrites(session, "card-1")).toBeUndefined();
    const first = context.writeSaved(savedKey, "F");
    const second = context.writeSaved(savedKey, "Fi");
    const latest = context.writeSaved(savedKey, finalNote);
    const flush = flushChatCardSavedWrites(session, "card-1");
    expect(flush).toBeInstanceOf(Promise);
    await flush;
    await Promise.all([first, second, latest]);

    expect(postCardData).toHaveBeenCalledTimes(1);
    expect(postCardData).toHaveBeenCalledWith({
      workspaceId: "workspace-1",
      id: "card-1",
      key: savedKey,
      digest: "digest-1",
      value: finalNote,
      baseRevision: 0,
      selection: 1,
      changed: 0,
      requestId: expect.any(String),
      signal: expect.any(AbortSignal),
    });
    expect(applySavedValue).toHaveBeenCalledWith(session, {
      cardId: "card-1",
      key: savedKey,
      value: finalNote,
      revision: 1,
      selection: 1,
      changed: 0,
      digest: "digest-1",
    });
  });
});
