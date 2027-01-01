import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  createOpeningMessageHandoff,
  openingMessageHandoffKey,
  readOpeningMessageHandoff,
  removeOpeningMessageHandoff,
  writeOpeningMessageHandoff,
} from "./opening-message-handoff";

const identity = { userId: "user-1", workspaceId: "workspace-1", sessionId: "session-1" };

beforeEach(() => sessionStorage.clear());

describe("opening message handoff storage", () => {
  it("scopes the handoff to user, workspace, and session and stores attachment descriptors only", () => {
    const handoff = createOpeningMessageHandoff(
      {
        message: "Inspect the trace",
        clientMessageId: "opening-message-1",
        attachments: [
          {
            type: "resource",
            data: "private-file-bytes",
            attachment_id: "trace-1",
            mime_type: "text/plain",
            name: "trace.txt",
            size_bytes: 32,
          },
        ],
      },
      false,
    );

    writeOpeningMessageHandoff(identity, handoff);

    expect(readOpeningMessageHandoff(identity)).toEqual({
      text: "Inspect the trace",
      clientMessageId: "opening-message-1",
      clientQueueId: "opening-message-1",
      attempted: false,
      status: "pending",
      attachments: [
        {
          type: "resource",
          attachment_id: "trace-1",
          mime_type: "text/plain",
          name: "trace.txt",
          size_bytes: 32,
        },
      ],
    });
    expect(sessionStorage.getItem(openingMessageHandoffKey(identity))).not.toContain(
      "private-file-bytes",
    );
    expect(readOpeningMessageHandoff({ ...identity, userId: "user-2" })).toBeNull();
    expect(readOpeningMessageHandoff({ ...identity, workspaceId: "workspace-2" })).toBeNull();
    expect(readOpeningMessageHandoff({ ...identity, sessionId: "session-2" })).toBeNull();
  });

  it("removes a handoff for its owning session", () => {
    const handoff = createOpeningMessageHandoff(
      { message: "Hello", clientMessageId: "msg-1" },
      true,
    );
    writeOpeningMessageHandoff(identity, handoff);

    removeOpeningMessageHandoff(identity);

    expect(readOpeningMessageHandoff(identity)).toBeNull();
  });

  it.each(["QuotaExceededError", "SecurityError"])(
    "keeps session-storage %s errors from interrupting opening-message delivery",
    (errorName) => {
      const handoff = createOpeningMessageHandoff(
        { message: "Inspect the trace", clientMessageId: "opening-message-2" },
        false,
      );
      const setItem = vi.spyOn(window.sessionStorage, "setItem").mockImplementation(() => {
        throw new DOMException("Storage is unavailable", errorName);
      });

      try {
        expect(() => writeOpeningMessageHandoff(identity, handoff)).not.toThrow();
        expect(setItem).toHaveBeenCalledWith(
          openingMessageHandoffKey(identity),
          expect.any(String),
        );
      } finally {
        setItem.mockRestore();
      }
    },
  );

  it("keeps the handoff in memory when session storage rejects the write", () => {
    const handoff = createOpeningMessageHandoff(
      { message: "Keep this message", clientMessageId: "opening-message-3" },
      false,
    );
    const setItem = vi.spyOn(window.sessionStorage, "setItem").mockImplementation(() => {
      throw new DOMException("Storage is full", "QuotaExceededError");
    });

    try {
      writeOpeningMessageHandoff(identity, handoff);
    } finally {
      setItem.mockRestore();
    }

    expect(readOpeningMessageHandoff(identity)).toMatchObject({
      text: "Keep this message",
      clientMessageId: "opening-message-3",
      attempted: false,
    });
    removeOpeningMessageHandoff(identity);
    expect(readOpeningMessageHandoff(identity)).toBeNull();
  });
});
