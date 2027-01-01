import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardPanel } from "./chat-card-panel";

const fetchSpy = vi.fn<typeof fetch>();

function crashingSnapshot(): ChatCardSnapshot {
  const Crash = () => {
    throw new TypeError("Cannot read properties of undefined\n  at Crash (card.js:1:1)");
  };
  return {
    phase: "live",
    id: "chat-crash",
    workspaceId: "ws-1",
    state: { revision: 1, canUndo: true },
    card: { id: "chat-crash", draft: 1, title: "Broken card", digest: "digest-crash" },
    title: "Broken card",
    component: Crash,
    canUndo: true,
    failure: null,
    undoing: false,
    removing: false,
    answering: false,
    loadFailed: false,
    accessRefused: false,
  };
}

beforeEach(() => {
  fetchSpy.mockReset();
  vi.stubGlobal("fetch", fetchSpy);
  vi.spyOn(console, "error").mockImplementation(() => undefined);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("ChatCardPanel runtime error reporting", () => {
  it("reports a sanitized runtime error when the live card crashes", async () => {
    fetchSpy.mockResolvedValueOnce(
      new Response(JSON.stringify({ value: { recorded: true } }), { status: 200 }),
    );

    render(
      <ChatCardPanel
        snapshot={crashingSnapshot()}
        onUndo={vi.fn()}
        onRemove={vi.fn()}
        onSetPage={vi.fn()}
        onRetry={vi.fn()}
        onAllow={vi.fn()}
        onDecline={vi.fn()}
      />,
    );

    expect(screen.getByRole("alert")).toBeTruthy();
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    const [url, init] = fetchSpy.mock.calls[0]!;
    expect(String(url)).toContain("/api/plugins/chat-card/v1/runtime-error");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body))).toEqual({
      workspaceId: "ws-1",
      id: "chat-crash",
      digest: "digest-crash",
      name: "TypeError",
      message: "Cannot read properties of undefined",
    });
  });

  it("keeps showing the fallback UI when reporting fails", async () => {
    fetchSpy.mockRejectedValueOnce(new Error("offline"));

    render(
      <ChatCardPanel
        snapshot={crashingSnapshot()}
        onUndo={vi.fn()}
        onRemove={vi.fn()}
        onSetPage={vi.fn()}
        onRetry={vi.fn()}
        onAllow={vi.fn()}
        onDecline={vi.fn()}
      />,
    );

    expect(screen.getByRole("alert")).toBeTruthy();
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    expect(screen.getByRole("alert")).toBeTruthy();
  });
});
