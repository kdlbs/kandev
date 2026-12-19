import { describe, expect, it } from "vitest";
import type { VisualViewportOffset } from "@/hooks/use-visual-viewport-offset";
import { taskCreateDialogViewportStyle } from "./task-create-dialog-viewport";

describe("taskCreateDialogViewportStyle", () => {
  it("keeps the dialog centered when the keyboard changes the viewport", () => {
    const viewport: VisualViewportOffset = {
      bottomOffset: 160,
      keyboardOpen: true,
      viewportBottom: 410,
      viewportTop: 80,
      viewportHeight: 330,
    };

    expect(taskCreateDialogViewportStyle(viewport)).toEqual({
      top: "80px",
      height: "330px",
      left: "50%",
      right: "auto",
      bottom: "auto",
      margin: 0,
      translate: "-50% 0",
    });
  });
});
