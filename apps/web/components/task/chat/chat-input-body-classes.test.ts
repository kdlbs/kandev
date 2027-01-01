import { describe, expect, it } from "vitest";
import { getChatInputEditorShellStyle } from "./chat-input-body-classes";

describe("getChatInputEditorShellStyle", () => {
  it("keeps the configured height for a regular context", () => {
    expect(
      getChatInputEditorShellStyle({ height: "12rem", compact: false, keyboardDocked: false }),
    ).toEqual({ height: "12rem" });
  });

  it("retains the compact context minimum height when undocked", () => {
    expect(
      getChatInputEditorShellStyle({ height: "12rem", compact: true, keyboardDocked: false }),
    ).toEqual({ minHeight: "12rem" });
  });

  it("uses the standard minimum and allows room for larger controls while docked", () => {
    expect(
      getChatInputEditorShellStyle({ height: "12rem", compact: true, keyboardDocked: true }),
    ).toEqual({ minHeight: 110 });
  });
});
