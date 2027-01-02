import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Terminal } from "@xterm/xterm";
import { useTerminalFontOptions } from "./use-terminal-font-options";

describe("useTerminalFontOptions", () => {
  it("updates the existing terminal, clears glyphs, and fits after a setting change", () => {
    const terminal = {
      options: { fontFamily: "Old Mono", fontSize: 12 },
      clearTextureAtlas: vi.fn(),
    } as unknown as Terminal;
    const terminalRef = { current: terminal };
    const onMeasured = vi.fn();
    const { rerender } = renderHook(
      ({ fontFamily, fontSize }) =>
        useTerminalFontOptions(terminalRef, fontFamily, fontSize, 12, onMeasured),
      { initialProps: { fontFamily: "Old Mono", fontSize: 12 } },
    );

    rerender({ fontFamily: "New Mono", fontSize: 15 });

    expect(terminalRef.current).toBe(terminal);
    expect(terminal.options).toMatchObject({ fontFamily: "New Mono", fontSize: 15 });
    expect(terminal.clearTextureAtlas).toHaveBeenCalledOnce();
    expect(onMeasured).toHaveBeenCalledOnce();
  });

  it("does not clear or fit when options are unchanged", () => {
    const terminal = {
      options: { fontFamily: "Mono", fontSize: 13 },
      clearTextureAtlas: vi.fn(),
    } as unknown as Terminal;
    const onMeasured = vi.fn();

    renderHook(() =>
      useTerminalFontOptions({ current: terminal }, "Mono", undefined, 13, onMeasured),
    );

    expect(terminal.clearTextureAtlas).not.toHaveBeenCalled();
    expect(onMeasured).not.toHaveBeenCalled();
  });
});
