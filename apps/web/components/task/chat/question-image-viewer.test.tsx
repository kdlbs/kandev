import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { ClarificationQuestion } from "@/lib/types/http";
import { QuestionImageGallery } from "./question-image-gallery";
import { QuestionImageViewer } from "./question-image-viewer";

const COUNTER = "question-image-counter";

afterEach(cleanup);

it("a second thumbnail cannot release the open viewer's shortcut guard", () => {
  const onInspectionChange = vi.fn();
  const { rerender } = render(
    <QuestionImageViewer
      src="blob:first"
      alt="First layout"
      onInspectionChange={onInspectionChange}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /First layout/ }));
  expect(onInspectionChange).toHaveBeenLastCalledWith(true);
  onInspectionChange.mockClear();
  rerender(
    <>
      <QuestionImageViewer
        src="blob:first"
        alt="First layout"
        onInspectionChange={onInspectionChange}
      />
      <QuestionImageViewer
        src="blob:second"
        alt="Second layout"
        onInspectionChange={onInspectionChange}
      />
    </>,
  );
  expect(onInspectionChange).not.toHaveBeenCalledWith(false);
});

it("uses the shared controls for arrow keys and swipes in Fit without stepping at Actual size", () => {
  const question: ClarificationQuestion = {
    id: "q1",
    title: "",
    prompt: "Pick one",
    options: [],
    images: [
      { id: "one", path: "one.png", alt: "One" },
      { id: "two", path: "two.png", alt: "Two" },
    ],
  };
  render(
    <QuestionImageGallery question={question}>
      <QuestionImageViewer imageId="one" src="blob:one" alt="One" />
      <QuestionImageViewer imageId="two" src="blob:two" alt="Two" />
    </QuestionImageGallery>,
  );
  fireEvent.click(screen.getByRole("button", { name: /One/ }));
  const dialog = screen.getByRole("dialog");
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 2");
  fireEvent.keyDown(dialog, { key: "ArrowRight" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 2");
  expect(within(dialog).getByRole("img").getAttribute("src")).toBe("blob:two");

  fireEvent.click(within(dialog).getByRole("button", { name: "Actual size" }));
  const canvas = within(dialog).getByTestId("question-image-canvas");
  fireEvent.pointerDown(canvas, { pointerId: 1, clientX: 200, clientY: 100 });
  fireEvent.pointerUp(canvas, { pointerId: 1, clientX: 100, clientY: 100 });
  fireEvent.keyDown(canvas, { key: "ArrowLeft" });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 2");

  fireEvent.click(within(dialog).getByRole("button", { name: "Fit" }));
  fireEvent.pointerDown(canvas, { pointerId: 2, clientX: 200, clientY: 100 });
  fireEvent.pointerUp(canvas, { pointerId: 2, clientX: 100, clientY: 100 });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("2 of 2");
  fireEvent.pointerDown(canvas, { pointerId: 3, clientX: 100, clientY: 100 });
  fireEvent.pointerUp(canvas, { pointerId: 3, clientX: 200, clientY: 100 });
  expect(within(dialog).getByTestId(COUNTER).textContent).toBe("1 of 2");
});
