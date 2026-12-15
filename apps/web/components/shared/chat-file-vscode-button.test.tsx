/* eslint-disable sonarjs/no-duplicate-string -- Shared workspace fixtures repeat across cases. */
import type { ReactNode } from "react";
import ReactMarkdown from "react-markdown";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/components/shared/mermaid-block", () => ({ MermaidBlock: () => null }));
vi.mock("@/components/task/chat/messages/code-block", () => ({
  CodeBlock: ({ children }: { children: ReactNode }) => <pre>{children}</pre>,
}));
vi.mock("@/components/task/chat/messages/inline-code", () => ({
  InlineCode: ({ children }: { children: ReactNode }) => <code data-kind="inline">{children}</code>,
}));
vi.mock("@/hooks/use-panel-actions", () => ({ usePanelActions: () => ({ openFile: vi.fn() }) }));
vi.mock("@/hooks/use-markdown-image", () => ({ useMarkdownImage: () => ({}) }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ tasks: { activeSessionId: null }, taskSessions: { items: {} } }),
}));

import {
  MarkdownFileLinkContext,
  markdownComponents,
  remarkPlugins,
  type MarkdownFileLinkContextValue,
} from "./markdown-components";

const ROOT = "/var/lib/kandev/tasks/t1/s1";
const ADR = `${ROOT}/catalog/docs/adr/0067-autocomplete.md`;

function renderMarkdown(content: string, overrides: Partial<MarkdownFileLinkContextValue> = {}) {
  const opener = { canOpen: vi.fn(() => true), open: vi.fn() };
  const value: MarkdownFileLinkContextValue = {
    sessionId: "s1",
    worktreePath: ROOT,
    onOpenFile: vi.fn(),
    vscodeFileOpener: opener,
    ...overrides,
  };
  const view = render(
    <MarkdownFileLinkContext.Provider value={value}>
      <ReactMarkdown remarkPlugins={remarkPlugins} components={markdownComponents}>
        {content}
      </ReactMarkdown>
    </MarkdownFileLinkContext.Provider>,
  );
  return { ...view, opener, value };
}

function vscodeButtons() {
  return screen.queryAllByTestId("chat-file-vscode-button");
}

afterEach(cleanup);

describe("chat file reference VS Code affordance", () => {
  it("opens a plain-text workspace path and keeps the sentence text", () => {
    const { container, opener } = renderMarkdown(`ADR draft: ${ADR}, status Proposed`);

    expect(container.textContent).toBe(`ADR draft: ${ADR}, status Proposed`);
    expect(vscodeButtons()).toHaveLength(1);
    fireEvent.click(vscodeButtons()[0]);
    expect(opener.open).toHaveBeenCalledWith("catalog/docs/adr/0067-autocomplete.md", 0, 0);
  });

  it("forwards a line and column suffix", () => {
    const { opener } = renderMarkdown(`see ${ROOT}/web/src/app.ts:42:7.`);

    fireEvent.click(vscodeButtons()[0]);
    expect(opener.open).toHaveBeenCalledWith("web/src/app.ts", 42, 7);
  });

  it("adds the icon beside inline code paths without nesting it in the code", () => {
    const { container, opener } = renderMarkdown("Updated `catalog/src/suggest.ts:12`.");

    const code = container.querySelector("code[data-kind=inline]");
    expect(code?.textContent).toBe("catalog/src/suggest.ts:12");
    expect(code?.querySelector("button")).toBeNull();
    fireEvent.click(vscodeButtons()[0]);
    expect(opener.open).toHaveBeenCalledWith("catalog/src/suggest.ts", 12, 0);
  });

  it("adds the icon beside Markdown file links without changing the link", () => {
    const { container, opener, value } = renderMarkdown("[ADR README](catalog/docs/adr/README.md)");

    const link = container.querySelector("a");
    expect(link?.querySelector("button")).toBeNull();
    fireEvent.click(link!);
    expect(value.onOpenFile).toHaveBeenCalledWith("catalog/docs/adr/README.md");
    expect(opener.open).not.toHaveBeenCalled();
    fireEvent.click(vscodeButtons()[0]);
    expect(opener.open).toHaveBeenCalledWith("catalog/docs/adr/README.md", 0, 0);
  });

  it.each([
    ["a path outside the workspace", "see /etc/nginx/nginx.conf now"],
    ["an absolute path under an unlisted root", "see /data/playlist-themes/HANDOFF.md now"],
    ["inline code under an unlisted root", "`/data/wt/roon/docs/handoffs/2026-06-05-handoff.md`"],
    ["a relative plain-text path", "see catalog/docs/adr/README.md now"],
    ["a directory", `see ${ROOT}/catalog/docs/ now`],
    ["a URL", "see https://example.com/docs/a.md"],
    ["inline code prose", "`npm run build`"],
    ["a web link", "[site](https://example.com/a.md)"],
  ])("shows no icon for %s", (_label, content) => {
    renderMarkdown(content);
    expect(vscodeButtons()).toHaveLength(0);
  });

  it("shows no icon when the opener cannot map the path", () => {
    renderMarkdown(`ADR draft: ${ADR}`, {
      vscodeFileOpener: { canOpen: () => false, open: vi.fn() },
    });
    expect(vscodeButtons()).toHaveLength(0);
  });

  it("renders the original text only when no opener is available", () => {
    const { container } = renderMarkdown(`ADR draft: ${ADR} and \`catalog/a.ts\``, {
      vscodeFileOpener: undefined,
    });

    expect(vscodeButtons()).toHaveLength(0);
    expect(container.textContent).toBe(`ADR draft: ${ADR} and catalog/a.ts`);
  });

  it("names the button for the file it opens", () => {
    renderMarkdown(`ADR draft: ${ADR}`);
    expect(vscodeButtons()[0].getAttribute("aria-label")).toContain("0067-autocomplete.md");
  });
});
