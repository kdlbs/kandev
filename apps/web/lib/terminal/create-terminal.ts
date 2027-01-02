import { FitAddon } from "@xterm/addon-fit";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { loadTerminalClipboard } from "./terminal-clipboard";
import { Terminal, type ITerminalOptions } from "@xterm/xterm";
import { TERMINAL_MINIMUM_CONTRAST_RATIO } from "@/lib/theme/terminal-theme";

type CreateTerminalOptions = Pick<
  ITerminalOptions,
  "convertEol" | "cursorBlink" | "disableStdin" | "fontFamily" | "fontSize" | "theme"
> & {
  linkHandler?: ConstructorParameters<typeof WebLinksAddon>[0];
  clipboard?: boolean;
};

export function createTerminal(
  container: HTMLElement,
  options: CreateTerminalOptions,
): { terminal: Terminal; fitAddon: FitAddon } {
  const terminal = new Terminal({
    allowProposedApi: true,
    cursorBlink: options.cursorBlink ?? true,
    disableStdin: options.disableStdin ?? false,
    convertEol: options.convertEol ?? false,
    scrollOnUserInput: true,
    scrollback: 5000,
    fontSize: options.fontSize ?? 13,
    // i18n-exempt: CSS font-family stack, not copy.
    fontFamily: options.fontFamily ?? 'Menlo, Monaco, "Courier New", monospace',
    macOptionIsMeta: true,
    minimumContrastRatio: TERMINAL_MINIMUM_CONTRAST_RATIO,
    theme: options.theme,
  });
  const fitAddon = new FitAddon();
  terminal.loadAddon(fitAddon);
  terminal.loadAddon(new Unicode11Addon());
  terminal.unicode.activeVersion = "11";
  terminal.loadAddon(new WebLinksAddon(options.linkHandler));
  if (options.clipboard) loadTerminalClipboard(terminal);
  terminal.open(container);
  return { terminal, fitAddon };
}
