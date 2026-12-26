/* eslint-disable sonarjs/no-duplicate-string -- Shared workspace fixtures repeat across cases. */
import type { ReactNode } from "react";
import ReactMarkdown from "react-markdown";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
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
  const opener = { canOpen: vi.fn(() => true), exists: vi.fn(async () => true), open: vi.fn() };
  const value: MarkdownFileLinkContextValue = {
    sessionId: "s1",
    worktreePath: ROOT,
    onOpenFile: vi.fn(),
    vscodeFileOpener: opener,
    ...overrides,
  };
  const tree = (context: MarkdownFileLinkContextValue) => (
    <MarkdownFileLinkContext.Provider value={context}>
      <ReactMarkdown remarkPlugins={remarkPlugins} components={markdownComponents}>
        {content}
      </ReactMarkdown>
    </MarkdownFileLinkContext.Provider>
  );
  const view = render(tree(value));
  const rerenderWith = (next: Partial<MarkdownFileLinkContextValue>) =>
    view.rerender(tree({ ...value, ...next }));
  return { ...view, opener, value, rerenderWith };
}

type Opened = { item: HTMLElement | null; native: boolean };

/** Hovers a reference, lets the check settle, then right-clicks it. */
async function rightClick(element: Element): Promise<Opened> {
  await act(async () => {
    fireEvent.pointerEnter(element);
  });
  const native = fireEvent.contextMenu(element);
  await act(async () => {});
  return { item: menuItem(), native };
}

function menuItem() {
  return screen.queryByRole("menuitem");
}

function references() {
  return screen.queryAllByTestId("chat-file-reference");
}

afterEach(cleanup);

describe("chat file reference context menu", () => {
  it("opens a plain-text workspace path from the menu without extra inline controls", async () => {
    const { container, opener } = renderMarkdown(`ADR draft: ${ADR}, status Proposed`);

    expect(container.textContent).toBe(`ADR draft: ${ADR}, status Proposed`);
    expect(container.querySelector("button, svg")).toBeNull();
    expect(opener.exists).not.toHaveBeenCalled();
    const { item } = await rightClick(references()[0]);
    expect(item?.textContent).toBe("Open 0067-autocomplete.md in VS Code");
    fireEvent.click(item!);
    expect(opener.open).toHaveBeenCalledWith("catalog/docs/adr/0067-autocomplete.md", 0, 0);
  });

  it.each([
    ["a line and column", `see ${ROOT}/web/src/app.ts:42:7.`, ["web/src/app.ts", 42, 7]],
    ["a relative path", "see catalog/docs/a.md:4 now", ["catalog/docs/a.md", 4, 0]],
    ["a bare filename", "see README.md:12 now", ["README.md", 12, 0]],
    ["inline code", "Updated `catalog/src/suggest.ts:12`.", ["catalog/src/suggest.ts", 12, 0]],
    ["a bare inline-code filename", "Updated `package.json`.", ["package.json", 0, 0]],
  ])("opens %s", async (_label, content, expected) => {
    const { opener } = renderMarkdown(content);

    const { item } = await rightClick(references()[0]);
    fireEvent.click(item!);
    expect(opener.open).toHaveBeenCalledWith(...expected);
  });

  it("keeps the normal click of a Markdown file link", async () => {
    const { container, opener, value } = renderMarkdown("[ADR README](catalog/docs/adr/README.md)");

    const link = container.querySelector("a")!;
    fireEvent.click(link);
    expect(value.onOpenFile).toHaveBeenCalledWith("catalog/docs/adr/README.md");
    const { item } = await rightClick(link);
    fireEvent.click(item!);
    expect(opener.open).toHaveBeenCalledWith("catalog/docs/adr/README.md", 0, 0);
  });

  it("gives a link with an inline-code label one menu for the link destination", async () => {
    const { container, opener } = renderMarkdown("[`src/label.ts`](catalog/src/target.ts)");

    expect(references()).toHaveLength(1);
    const { item } = await rightClick(container.querySelector("code")!);
    fireEvent.click(item!);
    expect(opener.open).toHaveBeenCalledExactlyOnceWith("catalog/src/target.ts", 0, 0);
  });

  it.each([
    ["a path outside the workspace", "see /etc/nginx/nginx.conf now"],
    ["an absolute path under an unlisted root", "see /data/playlist-themes/HANDOFF.md now"],
    ["inline code under an unlisted root", "`/data/wt/roon/docs/handoffs/2026-06-05-handoff.md`"],
    ["a directory", `see ${ROOT}/catalog/docs/ now`],
    ["a URL", "see https://example.com/docs/a.md"],
    ["inline code prose", "`npm run build`"],
    ["a web link", "[site](https://example.com/a.md)"],
    ["a web link with a path label", "[`src/app.ts`](https://example.com/a.md)"],
  ])("leaves %s unchanged", (_label, content) => {
    renderMarkdown(content);
    expect(references()).toHaveLength(0);
  });

  it.each([
    ["the opener cannot map the path", { canOpen: () => false }],
    ["no opener is available", undefined],
  ])("leaves the reference unchanged when %s", (_label, override) => {
    const { container } = renderMarkdown(`ADR draft: ${ADR} and \`catalog/a.ts\``, {
      vscodeFileOpener: override && { exists: async () => true, open: vi.fn(), ...override },
    });
    expect(references()).toHaveLength(0);
    expect(container.textContent).toBe(`ADR draft: ${ADR} and catalog/a.ts`);
  });
});

describe("chat file reference existence", () => {
  it("keeps the browser menu for a missing file and finds it once it is created", async () => {
    const { opener } = renderMarkdown("see catalog/docs/new.md now");
    opener.exists.mockResolvedValueOnce(false);

    expect(await rightClick(references()[0])).toEqual({ item: null, native: true });
    const { item, native } = await rightClick(references()[0]);
    expect(native).toBe(false);
    expect(item?.hasAttribute("data-disabled")).toBe(false);
  });

  it("disables the action until the file is confirmed", async () => {
    const { opener } = renderMarkdown("see catalog/docs/a.md now");
    let confirm = (_exists: boolean) => {};
    opener.exists.mockReturnValueOnce(new Promise((resolve) => (confirm = resolve)));

    const { item } = await rightClick(references()[0]);
    expect(item?.hasAttribute("data-disabled")).toBe(true);
    await act(async () => confirm(true));
    expect(menuItem()?.hasAttribute("data-disabled")).toBe(false);
  });

  it("checks again when the opener changes", async () => {
    const { rerenderWith } = renderMarkdown("see catalog/docs/a.md now");
    await act(async () => {
      fireEvent.pointerEnter(references()[0]);
    });
    const next = { canOpen: () => true, exists: vi.fn(async () => false), open: vi.fn() };
    rerenderWith({ vscodeFileOpener: next });

    fireEvent.contextMenu(references()[0]);
    await act(async () => {});
    expect(next.exists).toHaveBeenCalledWith("catalog/docs/a.md");
    expect(menuItem()).toBeNull();
    expect(references()[0].hasAttribute("data-disabled")).toBe(true);
  });

  it("keeps a confirmed item enabled while revalidating on re-hover", async () => {
    const { opener } = renderMarkdown("see catalog/docs/a.md now");
    await rightClick(references()[0]);
    expect(menuItem()?.hasAttribute("data-disabled")).toBe(false);

    let settle = (_exists: boolean) => {};
    opener.exists.mockReturnValueOnce(new Promise((resolve) => (settle = resolve)));
    await act(async () => {
      fireEvent.pointerEnter(references()[0]);
    });
    expect(menuItem()?.hasAttribute("data-disabled")).toBe(false);
    await act(async () => settle(false));
    expect(menuItem()).toBeNull();
  });

  it("closes the menu when a fast right-click resolves to a missing file", async () => {
    const { opener } = renderMarkdown("see catalog/docs/gone.md now");
    let settle = (_exists: boolean) => {};
    opener.exists.mockReturnValueOnce(new Promise((resolve) => (settle = resolve)));

    const { item } = await rightClick(references()[0]);
    expect(item?.hasAttribute("data-disabled")).toBe(true);
    await act(async () => settle(false));
    expect(menuItem()).toBeNull();
  });
});
