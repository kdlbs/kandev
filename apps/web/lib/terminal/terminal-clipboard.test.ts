import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ClipboardSelectionType } from "@xterm/addon-clipboard";
import type { Terminal } from "@xterm/xterm";

const copy = vi.hoisted(() => vi.fn());
vi.mock("@/lib/utils/copy-to-clipboard", () => ({ copyToClipboard: copy }));

import { createTerminalClipboardProvider } from "./terminal-clipboard";

describe("terminal clipboard provider", () => {
  beforeEach(() => {
    copy.mockReset().mockResolvedValue(true);
  });

  it("copies nonempty text only from the focused terminal", () => {
    const textarea = document.createElement("textarea");
    document.body.append(textarea);
    const terminal = { textarea } as unknown as Terminal;
    const provider = createTerminalClipboardProvider(terminal);
    textarea.focus();

    expect(provider.writeText("c" as ClipboardSelectionType, "copied text")).toBeUndefined();
    expect(copy).toHaveBeenCalledOnce();
    expect(copy).toHaveBeenCalledWith("copied text");
    textarea.remove();
  });

  it("does not write for an unfocused terminal, unsupported selection, or empty text", () => {
    const textarea = document.createElement("textarea");
    const other = document.createElement("button");
    document.body.append(textarea, other);
    const provider = createTerminalClipboardProvider({ textarea } as unknown as Terminal);
    other.focus();

    provider.writeText("c" as ClipboardSelectionType, "unfocused");
    textarea.focus();
    provider.writeText("p" as ClipboardSelectionType, "primary");
    provider.writeText("c" as ClipboardSelectionType, "");
    provider.writeText("" as ClipboardSelectionType, "");

    expect(copy).not.toHaveBeenCalled();
    textarea.remove();
    other.remove();
  });

  it("returns empty text for every clipboard query", () => {
    const provider = createTerminalClipboardProvider({} as Terminal);

    expect(provider.readText("c" as ClipboardSelectionType)).toBe("");
    expect(provider.readText("p" as ClipboardSelectionType)).toBe("");
    expect(copy).not.toHaveBeenCalled();
  });

  it("returns without waiting for a refused clipboard write so terminal output continues", () => {
    copy.mockResolvedValue(false);
    const textarea = document.createElement("textarea");
    document.body.append(textarea);
    const provider = createTerminalClipboardProvider({ textarea } as unknown as Terminal);
    textarea.focus();

    const result = provider.writeText("c" as ClipboardSelectionType, "text");

    expect(result).toBeUndefined();
    expect(copy).toHaveBeenCalledWith("text");
    textarea.remove();
  });
});
