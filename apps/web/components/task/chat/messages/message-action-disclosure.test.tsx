import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  MessageActionDisclosureProvider,
  MessageDisclosureSurface,
  useMessageActionDisclosure,
} from "./message-action-disclosure";

const messageTestId = (kind: "body" | "actions", id: string) => `message-${kind}-${id}`;
const FIRST_MESSAGE_ID = "message-1";
const SECOND_MESSAGE_ID = "message-2";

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
      <Message id={FIRST_MESSAGE_ID} />
      <Message id={SECOND_MESSAGE_ID} />
    </MessageActionDisclosureProvider>
  );
}

describe("mobile message action disclosure", () => {
  afterEach(cleanup);

  it("shows one footer at a time and collapses it on a second tap", () => {
    render(<Conversation />);

    fireEvent.click(screen.getByTestId(messageTestId("body", FIRST_MESSAGE_ID)));
    expect(
      screen.getByTestId(messageTestId("actions", FIRST_MESSAGE_ID)).hasAttribute("hidden"),
    ).toBe(false);
    fireEvent.click(screen.getByTestId(messageTestId("body", SECOND_MESSAGE_ID)));
    expect(
      screen.getByTestId(messageTestId("actions", FIRST_MESSAGE_ID)).hasAttribute("hidden"),
    ).toBe(true);
    expect(
      screen.getByTestId(messageTestId("actions", SECOND_MESSAGE_ID)).hasAttribute("hidden"),
    ).toBe(false);
    fireEvent.click(screen.getByTestId(messageTestId("body", SECOND_MESSAGE_ID)));
    expect(
      screen.getByTestId(messageTestId("actions", SECOND_MESSAGE_ID)).hasAttribute("hidden"),
    ).toBe(true);
  });

  it("ignores nested controls and links", () => {
    render(
      <MessageActionDisclosureProvider sessionId="session-1">
        <MessageDisclosureSurface messageId={FIRST_MESSAGE_ID}>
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

    expect(screen.getByRole("button", { name: "More actions" }).closest("a")).toBeNull();
    fireEvent.click(screen.getByTestId("message-link"));
    fireEvent.click(screen.getByTestId("message-control"));
    expect(screen.getByTestId("message-footer").hasAttribute("hidden")).toBe(true);
  });

  it("does not toggle while text is selected", () => {
    render(<Conversation />);
    const selection = vi.spyOn(window, "getSelection").mockReturnValue({
      toString: () => "selected words",
    } as Selection);

    fireEvent.click(screen.getByTestId(messageTestId("body", FIRST_MESSAGE_ID)));

    expect(screen.getByTestId(`message-actions-${FIRST_MESSAGE_ID}`).hasAttribute("hidden")).toBe(
      true,
    );
    selection.mockRestore();
  });

  it("provides a named, focusable disclosure control for keyboard activation", () => {
    render(<Conversation />);

    const trigger = screen.getByTestId(`message-action-disclosure-${FIRST_MESSAGE_ID}`);
    expect(trigger.getAttribute("type")).toBe("button");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(trigger);

    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId(`message-actions-${FIRST_MESSAGE_ID}`).hasAttribute("hidden")).toBe(
      false,
    );
  });

  it("dismisses expanded actions when pointer moves outside the message", () => {
    render(<Conversation />);
    fireEvent.click(screen.getByTestId(messageTestId("body", FIRST_MESSAGE_ID)));
    expect(screen.getByTestId(`message-actions-${FIRST_MESSAGE_ID}`).hasAttribute("hidden")).toBe(
      false,
    );

    fireEvent.pointerDown(document.body);

    expect(screen.getByTestId(`message-actions-${FIRST_MESSAGE_ID}`).hasAttribute("hidden")).toBe(
      true,
    );
  });

  it("clears the disclosure across an A to B to A conversation switch", () => {
    const host = render(<Conversation />);
    fireEvent.click(screen.getByTestId(messageTestId("body", FIRST_MESSAGE_ID)));
    host.rerender(<Conversation sessionId="session-2" />);
    expect(screen.getByTestId(`message-actions-${FIRST_MESSAGE_ID}`).hasAttribute("hidden")).toBe(
      true,
    );
    host.rerender(<Conversation sessionId="session-1" />);
    expect(screen.getByTestId(`message-actions-${FIRST_MESSAGE_ID}`).hasAttribute("hidden")).toBe(
      true,
    );
  });
});
