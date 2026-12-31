import { useEffect, type RefObject } from "react";
import type { Terminal } from "@xterm/xterm";

/** Measures the letters again when a font of the terminal arrives after it opened. */
export function useTerminalFontLoad(
  terminalRef: RefObject<Terminal | null>,
  onMeasured: () => void,
): void {
  useEffect(() => {
    const fonts = document.fonts;
    const handleLoaded = (event: FontFaceSetLoadEvent) => {
      const terminal = terminalRef.current;
      const fontFamily = terminal?.options.fontFamily;
      if (!terminal || !fontFamily) return;
      const isOwnFont = event.fontfaces?.some((face) =>
        fontFamily.includes(`"${face.family.replace(/["']/g, "")}"`),
      );
      if (!isOwnFont) return;
      // xterm measures only when the option changes.
      terminal.options.fontFamily = "monospace";
      terminal.options.fontFamily = fontFamily;
      // Terminals share glyphs, so the ones drawn in the fallback font can survive the change.
      terminal.clearTextureAtlas();
      onMeasured();
    };
    fonts?.addEventListener("loadingdone", handleLoaded);
    return () => fonts?.removeEventListener("loadingdone", handleLoaded);
  }, [terminalRef, onMeasured]);
}
