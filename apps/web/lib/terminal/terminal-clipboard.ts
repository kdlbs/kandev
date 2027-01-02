import { ClipboardAddon } from "@xterm/addon-clipboard";
import type { IClipboardProvider } from "@xterm/addon-clipboard";
import type { Terminal } from "@xterm/xterm";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";

export function createTerminalClipboardProvider(terminal: Terminal): IClipboardProvider {
  return {
    readText: () => "",
    writeText: (selection, text) => {
      const target = selection as string;
      if (
        (target !== "c" && target !== "") ||
        text.length === 0 ||
        document.activeElement !== terminal.textarea
      ) {
        return;
      }
      void copyToClipboard(text);
    },
  };
}

export function loadTerminalClipboard(terminal: Terminal): void {
  terminal.loadAddon(new ClipboardAddon(undefined, createTerminalClipboardProvider(terminal)));
}
