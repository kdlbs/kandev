import { useEffect, type RefObject } from "react";
import type { Terminal } from "@xterm/xterm";

/** Applies font setting changes to an open terminal without replacing it. */
export function useTerminalFontOptions(
  terminalRef: RefObject<Terminal | null>,
  fontFamily: string,
  fontSize: number | undefined,
  defaultFontSize: number,
  onMeasured: () => void,
): void {
  useEffect(() => {
    const terminal = terminalRef.current;
    if (!terminal) return;

    let changed = false;
    if (terminal.options.fontFamily !== fontFamily) {
      terminal.options.fontFamily = fontFamily;
      changed = true;
    }
    const nextFontSize = fontSize ?? defaultFontSize;
    if (terminal.options.fontSize !== nextFontSize) {
      terminal.options.fontSize = nextFontSize;
      changed = true;
    }
    if (!changed) return;

    terminal.clearTextureAtlas();
    onMeasured();
  }, [terminalRef, fontFamily, fontSize, defaultFontSize, onMeasured]);
}
