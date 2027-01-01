import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import { FilePreview } from "./file-preview-block";

const transport = vi.hoisted(() => ({
  read: vi.fn(),
  client: {},
}));

vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => transport.client }));
vi.mock("@/lib/ws/workspace-files", () => ({ requestFileContent: transport.read }));

const MISSING_MESSAGE = "File not found in the workspace.";
const GENERAL_MESSAGE = "Preview unavailable.";
const PREVIEW_TOGGLE = "rich-output-file-preview-toggle";

afterEach(() => {
  cleanup();
  transport.read.mockReset();
});

it("shows the missing-file message with an alert icon and unchanged card actions", async () => {
  transport.read.mockRejectedValue(
    new WebSocketRequestError("file not found", "not_found", { reason: "file_not_found" }),
  );
  render(
    <FilePreview
      path="reports/missing.txt"
      title="Missing report"
      sessionId="session-1"
      onOpenFile={vi.fn()}
    />,
  );

  fireEvent.click(screen.getByTestId(PREVIEW_TOGGLE));

  const message = await screen.findByText(MISSING_MESSAGE);
  expect(screen.queryByText(GENERAL_MESSAGE)).toBeNull();
  expect(message.parentElement?.querySelector("svg")).toBeTruthy();
  expect(screen.getByText("Missing report")).toBeTruthy();
  expect(screen.getByTestId("rich-output-file-open")).toBeTruthy();
});

it.each([
  ["a generic error", new Error("request failed")],
  [
    "a missing-file error without details",
    new WebSocketRequestError("file not found", "not_found"),
  ],
  [
    "another failure reason",
    new WebSocketRequestError("too large", "validation", { reason: "file_too_large" }),
  ],
])("keeps the general message for %s", async (_name, error) => {
  transport.read.mockRejectedValue(error);
  render(<FilePreview path="reports/failure.txt" sessionId="session-1" />);

  fireEvent.click(screen.getByTestId(PREVIEW_TOGGLE));

  expect(await screen.findByText(GENERAL_MESSAGE)).toBeTruthy();
  expect(screen.queryByText(MISSING_MESSAGE)).toBeNull();
});

it("reads again when a later expansion follows a missing-file failure", async () => {
  transport.read.mockRejectedValueOnce(
    new WebSocketRequestError("file not found", "not_found", { reason: "file_not_found" }),
  );
  render(<FilePreview path="reports/later.txt" sessionId="session-1" />);
  const toggle = screen.getByTestId(PREVIEW_TOGGLE);

  fireEvent.click(toggle);
  expect(await screen.findByText(MISSING_MESSAGE)).toBeTruthy();
  expect(toggle.getAttribute("aria-expanded")).toBe("true");

  fireEvent.click(toggle);
  expect(toggle.getAttribute("aria-expanded")).toBe("false");

  transport.read.mockResolvedValueOnce({ content: "created later", is_binary: false });
  fireEvent.click(toggle);

  expect(await screen.findByText("created later")).toBeTruthy();
  expect(screen.queryByText(MISSING_MESSAGE)).toBeNull();
  expect(transport.read).toHaveBeenCalledTimes(2);
});
