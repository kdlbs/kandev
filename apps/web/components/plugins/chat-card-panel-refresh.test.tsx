import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { EMPTY_CHAT_CARD_SNAPSHOT } from "@/lib/plugins/chat-card-types";
import { ChatCardPanel } from "./chat-card-panel";
import { PanelBody } from "./chat-card-panel";

afterEach(cleanup);

describe("PanelBody scheduled card footer", () => {
  it("renders the footer after the live card content", () => {
    const snapshot = {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      id: "card-1",
      phase: "live" as const,
      card: { id: "card-1", draft: 1, title: "Daily to-dos", digest: "digest-1" },
      component: () => <span data-testid="card-body">Card content</span>,
      refresh: {
        everyMinutes: 120,
        nextAt: "2027-01-02T09:30:00Z",
        updatedAt: "2027-01-02T08:30:00Z",
        running: false,
        paused: false,
      },
    };

    render(
      <PanelBody snapshot={snapshot} onRetry={() => {}} onAllow={() => {}} onDecline={() => {}} />,
    );

    const content = screen.getByTestId("card-body");
    const footer = screen.getByRole("status");
    expect(footer.textContent).toContain("Updates every 2 h");
    expect(footer.textContent).toContain("Updated");
    expect(content.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("keeps the scheduled footer visible while offline without rendering menu actions", () => {
    const snapshot = {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      id: "card-1",
      phase: "offline" as const,
      card: { id: "card-1", draft: 1, title: "Daily to-dos", digest: "digest-1" },
      refresh: {
        everyMinutes: 60,
        nextAt: "2027-01-02T09:30:00Z",
        running: false,
        paused: false,
      },
    };

    render(
      <PanelBody snapshot={snapshot} onRetry={() => {}} onAllow={() => {}} onDecline={() => {}} />,
    );

    expect(screen.getAllByRole("status").at(-1)?.textContent).toContain("Updates every 1 h");
    expect(screen.queryByRole("button", { name: "Resume" })).toBeNull();
  });
});

describe("ChatCardPanel scheduled actions", () => {
  it("shows actions for a scheduled card and disables them while offline", async () => {
    const snapshot = {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      id: "card-1",
      phase: "live" as const,
      card: { id: "card-1", draft: 1, title: "Daily summary", digest: "digest-1" },
      component: () => <span>Summary</span>,
      refresh: {
        everyMinutes: 60,
        nextAt: "2027-01-02T09:30:00Z",
        running: false,
        paused: false,
      },
    };
    const props = {
      snapshot,
      onUndo: () => {},
      onRemove: () => {},
      onSetPage: () => {},
      onRetry: () => {},
      onAllow: () => {},
      onDecline: () => {},
    };
    const { rerender } = render(<ChatCardPanel {...props} />);

    fireEvent.keyDown(screen.getByRole("button", { name: "Card actions" }), { key: "Enter" });
    expect(await screen.findByRole("menuitem", { name: "Pause updates" })).not.toBeNull();
    expect(screen.getByRole("menuitem", { name: "Stop updates" })).not.toBeNull();

    rerender(<ChatCardPanel {...props} snapshot={{ ...snapshot, phase: "offline" }} />);
    fireEvent.keyDown(screen.getByRole("button", { name: "Card actions" }), { key: "Enter" });
    expect(
      (await screen.findByRole("menuitem", { name: "Pause updates" })).getAttribute(
        "aria-disabled",
      ),
    ).toBe("true");
    expect(
      screen.getByRole("menuitem", { name: "Stop updates" }).getAttribute("aria-disabled"),
    ).toBe("true");
  });
});
