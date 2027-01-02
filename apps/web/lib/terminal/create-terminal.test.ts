import { describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => {
  const terminals: MockTerminal[] = [];
  const fitAddons: MockFitAddon[] = [];
  const unicodeAddons: MockUnicode11Addon[] = [];
  const linkAddons: MockWebLinksAddon[] = [];
  const loadClipboard = vi.fn();

  class MockTerminal {
    readonly unicode = { activeVersion: "6" };
    readonly loadAddon = vi.fn();
    readonly open = vi.fn();

    constructor(readonly options: unknown) {
      terminals.push(this);
    }
  }

  class MockFitAddon {
    constructor() {
      fitAddons.push(this);
    }
  }

  class MockUnicode11Addon {
    constructor() {
      unicodeAddons.push(this);
    }
  }

  class MockWebLinksAddon {
    constructor(readonly linkHandler?: (event: MouseEvent, uri: string) => void) {
      linkAddons.push(this);
    }
  }

  return {
    terminals,
    fitAddons,
    unicodeAddons,
    linkAddons,
    loadClipboard,
    MockTerminal,
    MockFitAddon,
    MockUnicode11Addon,
    MockWebLinksAddon,
  };
});

vi.mock("@xterm/xterm", () => ({ Terminal: mocks.MockTerminal }));
vi.mock("@xterm/addon-fit", () => ({ FitAddon: mocks.MockFitAddon }));
vi.mock("@xterm/addon-unicode11", () => ({ Unicode11Addon: mocks.MockUnicode11Addon }));
vi.mock("@xterm/addon-web-links", () => ({ WebLinksAddon: mocks.MockWebLinksAddon }));
vi.mock("./terminal-clipboard", () => ({ loadTerminalClipboard: mocks.loadClipboard }));

import { createTerminal } from "./create-terminal";

describe("createTerminal", () => {
  it("creates one terminal with shared options and addons while preserving caller options", () => {
    const container = document.createElement("div");
    const theme = { background: "#fff", foreground: "#111" };
    const linkHandler = vi.fn();

    const result = createTerminal(container, {
      theme,
      cursorBlink: false,
      disableStdin: true,
      convertEol: true,
      fontFamily: "Test Mono",
      fontSize: 15,
      linkHandler,
    });

    expect(result.terminal.options).toEqual({
      allowProposedApi: true,
      cursorBlink: false,
      disableStdin: true,
      convertEol: true,
      scrollOnUserInput: true,
      scrollback: 5000,
      fontFamily: "Test Mono",
      fontSize: 15,
      macOptionIsMeta: true,
      minimumContrastRatio: 4.5,
      theme,
    });
    expect(mocks.terminals[0]!.loadAddon.mock.calls).toEqual([
      [result.fitAddon],
      [mocks.unicodeAddons[0]],
      [mocks.linkAddons[0]],
    ]);
    expect(result.terminal.unicode.activeVersion).toBe("11");
    expect(result.terminal.open).toHaveBeenCalledWith(container);
    expect(mocks.linkAddons[0].linkHandler).toBe(linkHandler);
  });

  it("loads clipboard support only when the caller opts in", () => {
    const container = document.createElement("div");
    const { terminal } = createTerminal(container, { theme: {}, clipboard: true });

    expect(mocks.loadClipboard).toHaveBeenCalledOnce();
    expect(mocks.loadClipboard).toHaveBeenCalledWith(terminal);
  });
});
