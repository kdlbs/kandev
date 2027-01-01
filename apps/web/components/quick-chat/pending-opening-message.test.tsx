import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PendingOpeningMessage } from "./pending-opening-message";
import type { OpeningMessageHandoff } from "./opening-message-handoff";

const handoff: OpeningMessageHandoff = {
  text: "Inspect the trace",
  attachments: [
    {
      type: "resource",
      attachment_id: "trace-1",
      mime_type: "text/plain",
      name: "trace.txt",
      size_bytes: 32,
    },
  ],
  clientMessageId: "opening-message-1",
  clientQueueId: "opening-message-1",
  attempted: true,
  status: "pending",
};

describe("PendingOpeningMessage", () => {
  afterEach(cleanup);

  it("renders the opening payload and waiting state in the transcript", () => {
    render(<PendingOpeningMessage handoff={handoff} onEdit={vi.fn()} />);

    expect(screen.getByTestId("pending-opening-message").textContent).toContain(
      "Inspect the trace",
    );
    expect(screen.getByText("trace.txt")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
  });

  it("offers Edit for a failed opening and respects a non-empty composer", () => {
    const onEdit = vi.fn();
    render(
      <PendingOpeningMessage
        handoff={{ ...handoff, status: "failed" }}
        onEdit={onEdit}
        editDisabled
      />,
    );

    const edit = screen.getByRole("button", { name: "Edit" });
    expect((edit as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(edit);
    expect(onEdit).not.toHaveBeenCalled();
  });

  it("calls Edit for a failed opening message", () => {
    const onEdit = vi.fn();
    render(<PendingOpeningMessage handoff={{ ...handoff, status: "failed" }} onEdit={onEdit} />);

    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    expect(onEdit).toHaveBeenCalledOnce();
  });
});
