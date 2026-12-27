import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  MessageActionDisclosureProvider,
  MessageDisclosureSurface,
  useMessageActionDisclosure,
} from "./message-action-disclosure";

const messageTestId = (kind: "body" | "actions", id: string) => `message-${kind}-${id}`;

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: true }),
}));

function Message({ id }: { id: string }) {
  const { expanded } = useMessageActionDisclosure(id);
  return (
    <MessageDisclosureSurface messageId={id}>
      <div data-testid={messageTestId("body", id)}>Message {id}</div>
      <div hidden={!expanded} data-testid={messageTestId("actions", id)}>
        Actions {id}
      </div>
    </MessageDisclosureSurface>
  );
}

function Conversation({ sessionId = "session-1" }: { sessionId?: string }) {
  return (
    <MessageActionDisclosureProvider sessionId={sessionId}>
      <Message id="message-1" />
      <Message id="message-2" />
    </MessageActionDisclosureProvider>
  );
}

describe("mobile message action disclosure", () => {
  afterEach(cleanup);

  it("shows one footer at a time and collapses it on a second tap", () => {
    render(<Conversation />);

    fireEvent.click(screen.getByTestId(messageTestId("body", "message-1")));
    expect(screen.getByTestId(messageTestId("actions", "message-1")).hasAttribute("hidden")).toBe(
      false,
    );
    fireEvent.click(screen.getByTestId(messageTestId("body", "message-2")));
    expect(screen.getByTestId(messageTestId("actions", "message-1")).hasAttribute("hidden")).toBe(
      true,
    );
    expect(screen.getByTestId(messageTestId("actions", "message-2")).hasAttribute("hidden")).toBe(
      false,
    );
    fireEvent.click(screen.getByTestId(messageTestId("body", "message-2")));
    expect(screen.getByTestId(messageTestId("actions", "message-2")).hasAttribute("hidden")).toBe(
      true,
    );
  });

  it("ignores nested controls and links", () => {
    render(
      <MessageActionDisclosureProvider sessionId="session-1">
        <MessageDisclosureSurface messageId="message-1">
          <a href="#link" data-testid="message-link">
            Link
          </a>
          <button type="button" data-testid="message-control">
            Control
          </button>
          <div hidden data-testid="message-footer" />
        </MessageDisclosureSurface>
      </MessageActionDisclosureProvider>,
    );

    fireEvent.click(screen.getByTestId("message-link"));
    fireEvent.click(screen.getByTestId("message-control"));
    expect(screen.getByTestId("message-footer").hasAttribute("hidden")).toBe(true);
  });

  it("does not toggle while text is selected", () => {
    render(<Conversation />);
    const selection = vi.spyOn(window, "getSelection").mockReturnValue({
      toString: () => "selected words",
    } as Selection);

    fireEvent.click(screen.getByTestId(messageTestId("body", "message-1")));

    expect(screen.getByTestId("message-actions-message-1").hasAttribute("hidden")).toBe(true);
    selection.mockRestore();
  });

  it("clears the disclosure when the conversation changes", () => {
    const host = render(<Conversation />);
    fireEvent.click(screen.getByTestId(messageTestId("body", "message-1")));
    host.rerender(<Conversation sessionId="session-2" />);
    expect(screen.getByTestId("message-actions-message-1").hasAttribute("hidden")).toBe(true);
  });
});
