import { expect, it, vi } from "vitest";
import { applySavedCardValue } from "./chat-card-saved-state";
import type { ChatCardState } from "./chat-card-types";
import type { Session } from "./chat-card-session";

it("ignores an acknowledgement from a different card selection", () => {
  const state: ChatCardState = {
    revision: 3,
    canUndo: false,
    cards: [
      {
        id: "card-1",
        revision: 3,
        changed: 8,
        canUndo: false,
        card: { id: "card-1", draft: 2, title: "Notes", digest: "new-version" },
        saved: { "notes.text": "new value" },
        savedRevisions: { "notes.text": 3 },
      },
    ],
  };
  const session = { state, stateRequest: 0, refreshing: false } as unknown as Session;
  const publishSession = vi.fn();

  applySavedCardValue(
    session,
    {
      cardId: "card-1",
      key: "notes.text",
      value: "old response",
      revision: 2,
      selection: 2,
      changed: 7,
      digest: "old-version",
    },
    { publishSession },
  );

  expect(session.state).toBe(state);
  expect(publishSession).not.toHaveBeenCalled();
});

it("does not put an older write acknowledgement over newer saved data", () => {
  const state: ChatCardState = {
    revision: 2,
    canUndo: false,
    cards: [
      {
        id: "card-1",
        revision: 2,
        changed: 5,
        canUndo: false,
        card: { id: "card-1", draft: 1, title: "Notes", digest: "live" },
        saved: { "notes.text": "newer chat value" },
        savedRevisions: { "notes.text": 4 },
      },
    ],
  };
  const session = { state, stateRequest: 0, refreshing: false } as unknown as Session;
  const publishSession = vi.fn();

  applySavedCardValue(
    session,
    {
      cardId: "card-1",
      key: "notes.text",
      value: "older browser value",
      revision: 3,
      selection: 2,
      changed: 5,
      digest: "live",
    },
    { publishSession },
  );

  expect(session.state).toBe(state);
  expect(publishSession).not.toHaveBeenCalled();
});

it("applies a newer delete acknowledgement as absence", () => {
  const state: ChatCardState = {
    revision: 2,
    canUndo: false,
    cards: [
      {
        id: "card-1",
        revision: 2,
        changed: 5,
        canUndo: false,
        card: { id: "card-1", draft: 1, title: "Notes", digest: "live" },
        saved: { "notes.text": "old value" },
        savedRevisions: { "notes.text": 3 },
      },
    ],
  };
  const session = { state, stateRequest: 0, refreshing: false } as unknown as Session;
  const publishSession = vi.fn();

  applySavedCardValue(
    session,
    {
      cardId: "card-1",
      key: "notes.text",
      value: null,
      revision: 4,
      selection: 2,
      changed: 5,
      digest: "live",
    },
    { publishSession },
  );

  const updatedCard = session.state?.cards?.[0];
  expect(updatedCard?.saved?.["notes.text"]).toBeUndefined();
  expect(updatedCard?.savedRevisions?.["notes.text"]).toBe(4);
  expect(publishSession).toHaveBeenCalledTimes(1);
});
