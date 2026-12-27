import { describe, expect, it } from "vitest";
import { getCaretScrollAdjustment } from "./use-composer-caret-visibility";

describe("getCaretScrollAdjustment", () => {
  it("scrolls down when the caret falls below the editor viewport", () => {
    expect(getCaretScrollAdjustment(96, 115, 20, 74)).toBe(41);
  });

  it("scrolls up when the caret falls above the editor viewport", () => {
    expect(getCaretScrollAdjustment(-10, 9, 0, 54)).toBe(-10);
  });

  it("leaves a caret inside the editor viewport in place", () => {
    expect(getCaretScrollAdjustment(24, 43, 0, 54)).toBe(0);
  });
});
