import { describe, it, expect } from "vitest";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { RenderItem } from "@/hooks/use-processed-messages";
import { copilotManagedPluginsWarningMessageId } from "@/lib/copilot-managed-plugins-warning";
import { copilotSkillBudgetWarningMessageId } from "@/lib/copilot-skill-budget-warning";
import {
  dividerCursorForRenderedItems,
  findUnreadDividerItemId,
  newestAcknowledgeableMessageId,
} from "./session-unread-divider";

function makeMessage(id: string, content = ""): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    author_type: "agent",
    content,
    type: "message",
    created_at: "",
  };
}

const messageItem = (message: Message): RenderItem => ({ type: "message", message });
const turnGroup = (id: string, messages: Message[]): RenderItem => ({
  type: "turn_group",
  id,
  turnId: messages[0]?.turn_id ?? null,
  messages,
});
const prepareProgress = (id: string): RenderItem => ({
  type: "prepare_progress",
  id,
  sessionId: "s1",
});

describe("findUnreadDividerItemId", () => {
  it("returns null when there is no read cursor yet", () => {
    const items = [messageItem(makeMessage("m1"))];
    expect(findUnreadDividerItemId(items, null)).toBeNull();
    expect(findUnreadDividerItemId(items, undefined)).toBeNull();
    expect(findUnreadDividerItemId(items, "")).toBeNull();
  });

  it("places the divider before the next standalone message after the cursor", () => {
    const items = [
      messageItem(makeMessage("m1")),
      messageItem(makeMessage("m2")),
      messageItem(makeMessage("m3")),
    ];
    expect(findUnreadDividerItemId(items, "m1")).toBe("m2");
  });

  it("returns null when the cursor already points at the newest message", () => {
    const items = [messageItem(makeMessage("m1")), messageItem(makeMessage("m2"))];
    expect(findUnreadDividerItemId(items, "m2")).toBeNull();
  });

  it("treats a turn_group as a single unit — a cursor inside the group places the divider after the whole group, not mid-group", () => {
    const a1 = makeMessage("a1");
    const a2 = makeMessage("a2");
    const a3 = makeMessage("a3");
    const items = [turnGroup("turn-group-a1", [a1, a2, a3]), messageItem(makeMessage("m-after"))];
    // Cursor sits on the middle message of the group — the divider must not
    // split the group, so it lands before the next item entirely.
    expect(findUnreadDividerItemId(items, "a2")).toBe("m-after");
  });

  it("returns null when the cursor is the last message inside the newest turn_group", () => {
    const a1 = makeMessage("a1");
    const a2 = makeMessage("a2");
    const items = [turnGroup("turn-group-a1", [a1, a2])];
    expect(findUnreadDividerItemId(items, "a2")).toBeNull();
  });

  it("skips non-message items (prepare_progress) when locating the next unread message", () => {
    const items = [
      messageItem(makeMessage("m1")),
      prepareProgress("prepare-1"),
      messageItem(makeMessage("m2")),
    ];
    expect(findUnreadDividerItemId(items, "m1")).toBe("m2");
  });

  it("ignores the local Copilot managed-plugin warning row and still marks the next reply", () => {
    const warning = messageItem(makeMessage(copilotManagedPluginsWarningMessageId("s1")));
    const items = [messageItem(makeMessage("m1")), warning, messageItem(makeMessage("m2"))];
    expect(findUnreadDividerItemId(items, "m1")).toBe("m2");
  });

  it("ignores the local Copilot skill budget warning row and still marks the next reply", () => {
    const warning = messageItem(makeMessage(copilotSkillBudgetWarningMessageId("s1")));
    const items = [messageItem(makeMessage("m1")), warning, messageItem(makeMessage("m2"))];
    expect(findUnreadDividerItemId(items, "m1")).toBe("m2");
  });

  it("treats a cursor missing from the loaded window as the whole window being unread, placing the divider before its first message", () => {
    // Simulates returning to an old task: the persisted cursor points at a
    // message far older than what pagination has loaded so far.
    const items = [messageItem(makeMessage("m10")), messageItem(makeMessage("m11"))];
    expect(findUnreadDividerItemId(items, "m1-not-loaded")).toBe("m10");
  });

  it("ignores the synthetic task-description placeholder as a cursor boundary", () => {
    // A CREATED session with no real messages yet renders only the
    // frontend-only task-description placeholder. It must never satisfy a
    // real lastReadMessageId lookup or be treated as a message to place the
    // divider after.
    const items = [messageItem(makeMessage("task-description"))];
    expect(findUnreadDividerItemId(items, "m1")).toBeNull();
  });
});

describe("newestAcknowledgeableMessageId", () => {
  it("returns null when nothing is loaded", () => {
    expect(newestAcknowledgeableMessageId([])).toBeNull();
  });

  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6
  it("acknowledges the newest loaded message even when the transcript hides it", () => {
    expect(newestAcknowledgeableMessageId([makeMessage("m1"), makeMessage("m2-hidden")])).toBe(
      "m2-hidden",
    );
  });

  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6
  it("never acknowledges a footer-action notice, which a retry can delete", () => {
    const retryNotice = {
      ...makeMessage("retry-notice"),
      metadata: { retrying: true, actions: [{ type: "ws" }] },
    } as Message;
    expect(newestAcknowledgeableMessageId([makeMessage("m1"), retryNotice])).toBe("m1");
    expect(newestAcknowledgeableMessageId([retryNotice])).toBeNull();
    expect(newestAcknowledgeableMessageId([retryNotice, makeMessage("m2")])).toBe("m2");
  });

  it("acknowledges a recovery card, which stays inline with its actions", () => {
    const recoveryCard = {
      ...makeMessage("recovery-card"),
      metadata: { recovery_actions: true, actions: [{ type: "ws" }] },
    } as Message;
    expect(newestAcknowledgeableMessageId([makeMessage("m1"), recoveryCard])).toBe("recovery-card");
  });

  it("never acknowledges the synthetic task-description placeholder", () => {
    expect(newestAcknowledgeableMessageId([makeMessage("task-description")])).toBeNull();
    expect(
      newestAcknowledgeableMessageId([makeMessage("m1"), makeMessage("task-description")]),
    ).toBe("m1");
  });
});

describe("dividerCursorForRenderedItems", () => {
  const raw = [makeMessage("m1"), makeMessage("h2"), makeMessage("m3"), makeMessage("h4")];
  const items = [messageItem(raw[0]), messageItem(raw[2])];

  it("keeps a cursor that is rendered", () => {
    expect(dividerCursorForRenderedItems(raw, items, "m1")).toBe("m1");
  });

  it("maps a hidden cursor to the newest rendered message before it", () => {
    expect(dividerCursorForRenderedItems(raw, items, "h2")).toBe("m1");
    expect(findUnreadDividerItemId(items, dividerCursorForRenderedItems(raw, items, "h4"))).toBe(
      null,
    );
  });

  it("passes through a cursor outside the loaded window or with nothing rendered before it", () => {
    expect(dividerCursorForRenderedItems(raw, items, "older")).toBe("older");
    const hiddenFirst = [makeMessage("h0"), ...raw];
    expect(dividerCursorForRenderedItems(hiddenFirst, items, "h0")).toBe("h0");
    expect(findUnreadDividerItemId(items, "h0")).toBe("m1");
  });

  it("returns no cursor when there is none", () => {
    expect(dividerCursorForRenderedItems(raw, items, null)).toBeNull();
  });
});
