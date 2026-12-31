import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Terminal } from "@xterm/xterm";
import { useTerminalFontLoad } from "./use-terminal-font-load";

const STACK = '"Fira Code", "FiraCodeBundled", monospace';

function createTerminal() {
  const families: string[] = [];
  let fontFamily = STACK;
  const terminal = {
    options: {
      get fontFamily() {
        return fontFamily;
      },
      set fontFamily(value: string) {
        if (value !== fontFamily) families.push(value);
        fontFamily = value;
      },
    },
    clearTextureAtlas: vi.fn(),
  };
  return { families, terminal, terminalRef: { current: terminal as unknown as Terminal } };
}

// @covers AC-UI-TERMINAL-FONT-DELIVERY-001.4
describe("useTerminalFontLoad", () => {
  let fonts: EventTarget;

  beforeEach(() => {
    fonts = new EventTarget();
    Object.defineProperty(document, "fonts", { configurable: true, value: fonts });
  });

  afterEach(() => {
    Reflect.deleteProperty(document, "fonts");
  });

  function finishLoading(...families: string[]) {
    const event = Object.assign(new Event("loadingdone"), {
      fontfaces: families.map((family) => ({ family })),
    });
    fonts.dispatchEvent(event);
  }

  it.each(["FiraCodeBundled", '"FiraCodeBundled"'])(
    "measures again when the terminal font %s arrives",
    (family) => {
      const { families, terminal, terminalRef } = createTerminal();
      const onMeasured = vi.fn(() => expect(terminal.options.fontFamily).toBe(STACK));
      renderHook(() => useTerminalFontLoad(terminalRef, onMeasured));

      finishLoading("Geist", family);

      expect(families).toEqual(["monospace", STACK]);
      expect(terminal.clearTextureAtlas).toHaveBeenCalledOnce();
      expect(onMeasured).toHaveBeenCalledOnce();
    },
  );

  it("ignores fonts of the rest of the page and events without fonts", () => {
    const { families, terminalRef } = createTerminal();
    const onMeasured = vi.fn();
    renderHook(() => useTerminalFontLoad(terminalRef, onMeasured));

    finishLoading("Geist", "JetBrainsMonoBundled");
    fonts.dispatchEvent(new Event("loadingdone"));

    expect(families).toEqual([]);
    expect(onMeasured).not.toHaveBeenCalled();
  });

  it("stops listening after unmount", () => {
    const { terminalRef } = createTerminal();
    const onMeasured = vi.fn();
    const { unmount } = renderHook(() => useTerminalFontLoad(terminalRef, onMeasured));

    unmount();
    finishLoading("FiraCodeBundled");

    expect(onMeasured).not.toHaveBeenCalled();
  });
});
