import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ImagePreviewDialog } from "./image-preview-dialog";

const SOURCE = "data:image/png;base64,aW1hZ2U=";
const PRESSED = "aria-pressed";
const COUNTER = "question-image-counter";
const PREVIOUS = "question-image-previous";
const NEXT = "question-image-next";
const DIALOG_NAME = "Image preview";
const FULL_SIZE_TWO = "Full size Agent image 2 of 3";
const ACTUAL_SIZE = "Actual size";
const SRC_THREE = "blob:three";
const ALT_ONE = "Agent image 1 of 3";
const ALT_TWO = "Agent image 2 of 3";
const ALT_THREE = "Agent image 3 of 3";
const CANVAS_NAME = "Image inspection";
const GALLERY = [
  { id: "image-1:0", src: "blob:one", alt: ALT_ONE },
  { id: "image-2:0", src: "blob:two", alt: ALT_TWO },
  { id: "image-3:0", src: SRC_THREE, alt: ALT_THREE },
];
const isUnavailable = (handle: HTMLElement) => handle.getAttribute("aria-disabled") === "true";
afterEach(cleanup);

it("opens and closes an attachment image with its original source and label", async () => {
  render(<ImagePreviewDialog src={SOURCE} alt="Attached screenshot" />);
  const trigger = screen.getByRole("button", { name: "Open Attached screenshot" });
  await act(async () => fireEvent.click(trigger));
  const dialog = screen.getByRole("dialog", { name: DIALOG_NAME });
  expect(
    within(dialog).getByRole("img", { name: "Full size Attached screenshot" }).getAttribute("src"),
  ).toBe(SOURCE);
  await act(async () => fireEvent.click(within(dialog).getByRole("button", { name: "Close" })));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button", { name: "Open Attached screenshot" })).toBe(trigger);
});

it("keeps noninteractive images outside the dialog interaction", () => {
  render(<ImagePreviewDialog src={SOURCE} alt="Static screenshot" interactive={false} />);
  const image = screen.getByRole("img", { name: "Static screenshot" });
  fireEvent.click(image);
  expect(image.getAttribute("src")).toBe(SOURCE);
  expect(image.getAttribute("draggable")).toBe("false");
  expect(screen.queryByRole("button")).toBeNull();
  expect(screen.queryByRole("dialog")).toBeNull();
});

// @covers AC-AGENTS-SHARED-IMAGE-INSPECTION-001.1, AC-AGENTS-SHARED-IMAGE-INSPECTION-001.3
it("switches inspection modes and resets on source replacement and reopening", async () => {
  const view = render(<ImagePreviewDialog src={SOURCE} alt="Screenshot" />);
  const trigger = screen.getByRole("button", { name: "Open Screenshot" });
  await act(async () => fireEvent.click(trigger));
  let dialog = screen.getByRole("dialog");
  const originalImage = within(dialog).getByRole("img");
  expect(within(dialog).getByRole("button", { name: "Fit" }).getAttribute(PRESSED)).toBe("true");
  await act(async () => fireEvent.click(within(dialog).getByRole("button", { name: ACTUAL_SIZE })));
  expect(within(dialog).getByRole("button", { name: ACTUAL_SIZE }).getAttribute(PRESSED)).toBe(
    "true",
  );
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe(SOURCE);
  expect(within(dialog).getByRole("img")).toBe(originalImage);
  view.rerender(<ImagePreviewDialog src="blob:replacement" alt="Screenshot" />);
  dialog = screen.getByRole("dialog");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:replacement");
  expect(within(dialog).getByRole("button", { name: "Fit" }).getAttribute(PRESSED)).toBe("true");
  await act(async () => fireEvent.click(within(dialog).getByRole("button", { name: ACTUAL_SIZE })));
  await act(async () => fireEvent.click(within(dialog).getByRole("button", { name: "Close" })));
  await act(async () => fireEvent.click(trigger));
  expect(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Fit" }).getAttribute(PRESSED),
  ).toBe("true");
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.1, AC-TASKS-IMAGE-THUMBNAILS-002.2, AC-TASKS-IMAGE-THUMBNAILS-002.3, AC-TASKS-IMAGE-THUMBNAILS-002.5
it("steps through gallery entries with controls and arrow keys, stops at the ends, and restores opener focus", async () => {
  render(
    <ImagePreviewDialog
      src="blob:two"
      alt="Agent image 2 of 3"
      gallery={GALLERY}
      initialImageId="image-2:0"
    />,
  );
  const trigger = screen.getByRole("button", { name: "Open Agent image 2 of 3" });
  await act(async () => fireEvent.click(trigger));
  const dialog = screen.getByRole("dialog", { name: DIALOG_NAME });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 3");
  expect(within(dialog).getByRole("img", { name: FULL_SIZE_TWO }).getAttribute("src")).toBe(
    "blob:two",
  );

  fireEvent.click(within(dialog).getByTestId(NEXT));
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("3 of 3");
  expect(within(dialog).getByTestId(NEXT)).toSatisfy(isUnavailable);
  expect(within(dialog).getByTestId(PREVIOUS)).not.toSatisfy(isUnavailable);
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe(SRC_THREE);

  fireEvent.keyDown(dialog, { key: "ArrowRight" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("3 of 3");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe(SRC_THREE);

  fireEvent.keyDown(dialog, { key: "ArrowLeft" });
  fireEvent.keyDown(dialog, { key: "ArrowLeft" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 3");
  expect(within(dialog).getByTestId(PREVIOUS)).toSatisfy(isUnavailable);
  fireEvent.keyDown(dialog, { key: "ArrowLeft" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 3");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:one");

  fireEvent.keyDown(dialog, { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(screen.getByRole("button", { name: "Open Agent image 2 of 3" })).toBe(trigger);
  await waitFor(() => expect(document.activeElement).toBe(trigger));
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.2, AC-TASKS-IMAGE-THUMBNAILS-002.3
it("starts each step in Fit and keeps canvas arrows and swipes inactive at Actual size", async () => {
  render(
    <ImagePreviewDialog
      src="blob:one"
      alt={ALT_ONE}
      gallery={GALLERY}
      initialImageId="image-1:0"
    />,
  );
  await act(async () =>
    fireEvent.click(screen.getByRole("button", { name: "Open Agent image 1 of 3" })),
  );
  const dialog = screen.getByRole("dialog");
  await act(async () => fireEvent.click(within(dialog).getByRole("button", { name: ACTUAL_SIZE })));
  expect(within(dialog).getByRole("button", { name: ACTUAL_SIZE }).getAttribute(PRESSED)).toBe(
    "true",
  );

  const canvas = within(dialog).getByRole("region", { name: CANVAS_NAME });
  fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 100 });
  fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 100, clientY: 100 });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 3");
  fireEvent.keyDown(canvas, { key: "ArrowRight" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 3");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:one");

  fireEvent.keyDown(dialog, { key: "ArrowRight" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 3");
  expect(within(dialog).getByRole("button", { name: "Fit" }).getAttribute(PRESSED)).toBe("true");
  expect(within(dialog).getByRole("button", { name: ACTUAL_SIZE }).getAttribute(PRESSED)).toBe(
    "false",
  );

  const fitCanvas = within(dialog).getByRole("region", { name: CANVAS_NAME });
  fireEvent.pointerDown(fitCanvas, { pointerId: 2, clientX: 200, clientY: 100 });
  fireEvent.pointerUp(fitCanvas, { pointerId: 2, clientX: 100, clientY: 100 });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("3 of 3");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe(SRC_THREE);
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.4
it("keeps the shown image when the gallery grows and falls back to the opener when that entry disappears", async () => {
  const view = render(
    <ImagePreviewDialog
      src="blob:one"
      alt={ALT_ONE}
      gallery={GALLERY.slice(0, 2)}
      initialImageId="image-1:0"
    />,
  );
  await act(async () =>
    fireEvent.click(screen.getByRole("button", { name: "Open Agent image 1 of 3" })),
  );
  let dialog = screen.getByRole("dialog");
  await act(async () => fireEvent.click(within(dialog).getByTestId(NEXT)));
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 2");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:two");
  expect(within(dialog).getByTestId(NEXT)).toSatisfy(isUnavailable);

  view.rerender(
    <ImagePreviewDialog
      src="blob:one"
      alt={ALT_ONE}
      gallery={GALLERY}
      initialImageId="image-1:0"
    />,
  );
  dialog = screen.getByRole("dialog");
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 3");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:two");
  expect(within(dialog).getByTestId(NEXT)).not.toSatisfy(isUnavailable);

  view.rerender(
    <ImagePreviewDialog
      src="blob:one"
      alt={ALT_ONE}
      gallery={[GALLERY[0], GALLERY[2]]}
      initialImageId="image-1:0"
    />,
  );
  dialog = screen.getByRole("dialog");
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 2");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:one");
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.6
it("shows no navigation controls for a single-image gallery", async () => {
  render(
    <ImagePreviewDialog
      src="blob:one"
      alt="Agent image 1 of 1"
      gallery={[GALLERY[0]]}
      initialImageId="image-1:0"
    />,
  );
  await act(async () =>
    fireEvent.click(screen.getByRole("button", { name: "Open Agent image 1 of 1" })),
  );
  const dialog = screen.getByRole("dialog");
  expect(within(dialog).queryByTestId(COUNTER)).toBeNull();
  expect(within(dialog).queryByTestId(PREVIOUS)).toBeNull();
  expect(within(dialog).queryByTestId(NEXT)).toBeNull();
});

async function openFirstImage(total: number) {
  const view = render(
    <ImagePreviewDialog
      src="blob:one"
      alt={ALT_ONE}
      gallery={GALLERY.slice(0, total)}
      initialImageId="image-1:0"
    />,
  );
  await act(async () =>
    fireEvent.click(screen.getByRole("button", { name: "Open Agent image 1 of 3" })),
  );
  return view;
}

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.4
it("keeps the shown image mounted when a second image arrives", async () => {
  const view = await openFirstImage(1);
  const dialog = screen.getByRole("dialog");
  await act(async () => fireEvent.click(within(dialog).getByRole("button", { name: ACTUAL_SIZE })));
  const image = within(dialog).getByRole("img");
  const canvas = within(dialog).getByRole("region", { name: CANVAS_NAME });

  view.rerender(
    <ImagePreviewDialog
      src="blob:one"
      alt={ALT_ONE}
      gallery={GALLERY.slice(0, 2)}
      initialImageId="image-1:0"
    />,
  );

  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 2");
  expect(within(dialog).getByRole("img")).toBe(image);
  expect(within(dialog).getByRole("region", { name: CANVAS_NAME })).toBe(canvas);
  expect(within(dialog).getByRole("button", { name: ACTUAL_SIZE }).getAttribute(PRESSED)).toBe(
    "true",
  );
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.2
it("keeps focus in the dialog when a step disables the focused handle", async () => {
  await openFirstImage(2);
  const dialog = screen.getByRole("dialog");
  const next = within(dialog).getByTestId(NEXT);
  next.focus();
  fireEvent.click(next);
  expect(next).toSatisfy(isUnavailable);
  expect(next).toHaveProperty("disabled", false);
  expect(document.activeElement).toBe(next);
  fireEvent.keyDown(next, { key: "ArrowLeft" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 2");
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.2
it("leaves modified arrow keys to the browser", async () => {
  await openFirstImage(2);
  const dialog = screen.getByRole("dialog");
  for (const modifier of ["altKey", "ctrlKey", "metaKey", "shiftKey"]) {
    expect(fireEvent.keyDown(dialog, { key: "ArrowRight", [modifier]: true })).toBe(true);
  }
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 2");
});
