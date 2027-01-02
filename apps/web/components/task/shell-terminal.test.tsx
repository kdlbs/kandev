import { cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ShellTerminal } from "./shell-terminal";

const { terminal, fitAddon, createTerminal } = vi.hoisted(() => {
  const terminal = {
    options: { fontFamily: "Mono", fontSize: 12 },
    write: vi.fn(),
    clearTextureAtlas: vi.fn(),
    dispose: vi.fn(),
  };
  const fitAddon = { fit: vi.fn() };
  return {
    terminal,
    fitAddon,
    createTerminal: vi.fn(() => ({ terminal, fitAddon })),
  };
});

const appState = vi.hoisted(() => ({
  userSettings: { terminalFontFamily: "Mono", terminalFontSize: 12 },
}));

vi.mock("@/lib/terminal/create-terminal", () => ({ createTerminal }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) => selector(appState),
}));
vi.mock("@/components/theme/app-theme", () => ({ useTheme: () => ({ resolvedTheme: "dark" }) }));
vi.mock("@/hooks/use-terminal-link-handler", () => ({ useTerminalLinkHandler: () => undefined }));
vi.mock("./terminal-buffer-reader", () => ({
  exposeBufferReader: vi.fn(),
  clearBufferReader: vi.fn(),
}));
vi.mock("./use-terminal-font-load", () => ({ useTerminalFontLoad: vi.fn() }));
vi.mock("./use-terminal-theme", () => ({ useTerminalTheme: vi.fn() }));
vi.mock("./use-terminal-search", () => ({
  useTerminalSearch: () => ({ isOpen: false, open: vi.fn(), close: vi.fn() }),
}));
vi.mock("./terminal-search-bar", () => ({ TerminalSearchBar: () => null }));
vi.mock("./terminal-jump-to-latest", () => ({ TerminalJumpToLatest: () => null }));
vi.mock("@/hooks/use-panel-search", () => ({ usePanelSearch: vi.fn() }));
vi.mock("@/lib/terminal/suppress-ios-keyboard-assists", () => ({
  suppressIOSKeyboardAssists: vi.fn(),
}));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

describe("ShellTerminal", () => {
  beforeEach(() => {
    terminal.write.mockClear();
    terminal.clearTextureAtlas.mockClear();
    terminal.dispose.mockClear();
    fitAddon.fit.mockClear();
    createTerminal.mockClear();
    appState.userSettings = { terminalFontFamily: "Mono", terminalFontSize: 12 };
  });
  afterEach(cleanup);

  it("continues from its absolute position and resets when retention skips output", () => {
    const view = render(
      <ShellTerminal processId="dev" processOutput="abc" processOutputStart={0} />,
    );
    expect(terminal.write).toHaveBeenNthCalledWith(1, "abc");

    view.rerender(<ShellTerminal processId="dev" processOutput="bcde" processOutputStart={1} />);
    expect(terminal.write).toHaveBeenNthCalledWith(2, "de");

    view.rerender(<ShellTerminal processId="dev" processOutput="tail" processOutputStart={10} />);
    expect(terminal.write).toHaveBeenNthCalledWith(3, "\x1bctail");
    expect(createTerminal).toHaveBeenCalledOnce();
  });

  it("replaces unfinished output when the process changes", async () => {
    const { Terminal } = await vi.importActual<typeof import("@xterm/xterm")>("@xterm/xterm");
    const screen = new Terminal({ convertEol: true });
    terminal.write.mockImplementation((data: string) => screen.write(data));
    const view = render(<ShellTerminal processId="one" processOutput={"old\nold tail"} />);

    view.rerender(<ShellTerminal processId="two" processOutput="new" />);

    await new Promise<void>((resolve) => screen.write("", resolve));
    const lines = Array.from({ length: screen.buffer.active.length }, (_, row) =>
      screen.buffer.active.getLine(row)?.translateToString(true),
    ).filter(Boolean);
    expect(lines).toEqual(["new"]);
    terminal.write.mockReset();
    screen.dispose();
  });

  it("applies font changes without replacing the terminal", () => {
    const view = render(<ShellTerminal processId="dev" processOutput="ready" />);
    appState.userSettings = { terminalFontFamily: "New Mono", terminalFontSize: 15 };

    view.rerender(<ShellTerminal processId="dev" processOutput="ready" />);

    expect(createTerminal).toHaveBeenCalledOnce();
    expect(terminal.options).toMatchObject({ fontFamily: "New Mono", fontSize: 15 });
    expect(terminal.clearTextureAtlas).toHaveBeenCalledOnce();
    expect(fitAddon.fit).toHaveBeenCalled();
    expect(terminal.write).toHaveBeenCalledOnce();
  });
});
