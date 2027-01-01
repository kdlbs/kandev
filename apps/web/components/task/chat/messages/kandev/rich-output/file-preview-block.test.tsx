import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import { FilePreview } from "./file-preview-block";
import { RichOutputImageGalleryProvider } from "./image-gallery";

const transport = vi.hoisted(() => ({
  read: vi.fn(),
  client: {},
}));

vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => transport.client }));
vi.mock("@/lib/ws/workspace-files", () => ({ requestFileContent: transport.read }));

const MISSING_MESSAGE = "File not found in the workspace.";
const GENERAL_MESSAGE = "Preview unavailable.";
const SESSION_ID = "session-1";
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
      sessionId={SESSION_ID}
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
  render(<FilePreview path="reports/failure.txt" sessionId={SESSION_ID} />);

  fireEvent.click(screen.getByTestId(PREVIEW_TOGGLE));

  expect(await screen.findByText(GENERAL_MESSAGE)).toBeTruthy();
  expect(screen.queryByText(MISSING_MESSAGE)).toBeNull();
});

it("reads again when a later expansion follows a missing-file failure", async () => {
  transport.read.mockRejectedValueOnce(
    new WebSocketRequestError("file not found", "not_found", { reason: "file_not_found" }),
  );
  render(<FilePreview path="reports/later.txt" sessionId={SESSION_ID} />);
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

const [FIRST, SECOND, THIRD] = ["first.png", "second.png", "third.png"];

it("steps through the open image previews of one output in card order", async () => {
  const resolvers = new Map<string, () => void>();
  transport.read.mockImplementation(
    (_client, _session, path: string) =>
      new Promise((resolve) => {
        resolvers.set(path, () => resolve({ content: btoa(path), is_binary: true }));
      }),
  );
  render(
    <RichOutputImageGalleryProvider>
      {[FIRST, SECOND, THIRD].map((path) => (
        <FilePreview key={path} path={path} sessionId={SESSION_ID} />
      ))}
    </RichOutputImageGalleryProvider>,
  );
  // Reads finish out of order; navigation must still follow the cards.
  await act(async () => {
    for (const path of [THIRD, FIRST, SECOND]) resolvers.get(path)?.();
  });

  fireEvent.click(await screen.findByRole("button", { name: `Open ${FIRST}` }));
  const shown = () => screen.getByRole("dialog").querySelector("img")?.getAttribute("src");
  fireEvent.click(screen.getByTestId("question-image-next"));
  expect(shown()).toContain(btoa(SECOND));
  fireEvent.click(screen.getByTestId("question-image-next"));
  expect(shown()).toContain(btoa(THIRD));
  fireEvent.click(screen.getByTestId("question-image-previous"));
  expect(shown()).toContain(btoa(SECOND));
});
