import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { EMPTY_CHAT_CARD_SNAPSHOT } from "@/lib/plugins/chat-card-types";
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
        everyMinutes: 60,
        nextAt: "2027-01-02T09:30:00Z",
        running: false,
        paused: false,
      },
    };

    render(
      <PanelBody snapshot={snapshot} onRetry={() => {}} onAllow={() => {}} onDecline={() => {}} />,
    );

    const content = screen.getByTestId("card-body");
    const footer = screen.getByText("Updates every 60 min");
    expect(content.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});
