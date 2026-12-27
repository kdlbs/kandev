/* eslint-disable sonarjs/no-duplicate-string -- Shared workspace fixtures repeat across surface cases. */
import type { ReactNode } from "react";
import ReactMarkdown from "react-markdown";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const openFile = vi.hoisted(() => vi.fn());
const markdownImage = vi.hoisted(() =>
  vi.fn((sessionId: string | null | undefined, path: string | null) => ({
    key: JSON.stringify([sessionId, path]),
    src: path ? "data:image/png;base64,aW1hZ2U=" : undefined,
  })),
);
const appState = vi.hoisted(() => ({
  value: {
    tasks: { activeSessionId: "session-1" },
    taskSessions: {
      items: {
        "session-1": { worktree_path: "/root/.kandev/tasks/example/kandev" },
      } as Record<string, { worktree_path: string }>,
    },
  },
}));

vi.mock("@/components/shared/mermaid-block", () => ({
  MermaidBlock: ({ code }: { code: string }) => <div>{code}</div>,
}));
vi.mock("@/components/task/chat/messages/code-block", () => ({
  CodeBlock: ({ children }: { children: ReactNode }) => <pre>{children}</pre>,
}));
vi.mock("@/components/task/chat/messages/inline-code", () => ({
  InlineCode: ({ children }: { children: ReactNode }) => <code>{children}</code>,
}));
vi.mock("@/hooks/use-panel-actions", () => ({
  usePanelActions: () => ({ openFile }),
}));
vi.mock("@/hooks/use-markdown-image", () => ({
  useMarkdownImage: markdownImage,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof appState.value) => unknown) => selector(appState.value),
}));

import { MarkdownFileLinkContext, markdownComponents, remarkPlugins } from "./markdown-components";

const REJECTED_LABELS = [
  "Sandbox export",
  "Empty destination",
  "Whitespace destination",
  "Unsafe scheme",
];
const CONTENT = [
  "[Sandbox export](sandbox:/mnt/data/preview.png)",
  "[Empty destination]()",
  "[Whitespace destination](<   >)",
  "[Unsafe scheme](javascript:alert(1))",
  "[**Formatted** export](sandbox:/mnt/data/preview.png)",
  "[View image](./preview.png)",
  "[External docs](https://example.com/docs)",
  "[Section](#details)",
  "[Task](/t/task-123)",
  "![Generated preview](./preview.png)",
].join("\n\n");

function Markdown({ children }: { children: string }) {
  return (
    <ReactMarkdown remarkPlugins={remarkPlugins} components={markdownComponents}>
      {children}
    </ReactMarkdown>
  );
}

function renderLinks(mode: "provider" | "fallback", onOpenFile: (path: string) => void) {
  const markdown = <Markdown>{CONTENT}</Markdown>;
  if (mode === "fallback") return render(markdown);
  return render(
    <MarkdownFileLinkContext.Provider
      value={{
        sessionId: "session-1",
        worktreePath: "/root/.kandev/tasks/example/kandev",
        onOpenFile,
      }}
    >
      {markdown}
    </MarkdownFileLinkContext.Provider>,
  );
}

function expectInertDestinations(view: ReturnType<typeof render>) {
  for (const label of REJECTED_LABELS) {
    expect(screen.queryByRole("link", { name: label })).toBeNull();
    const text = screen.getByText(label, { exact: true });
    expect(text.closest("a")).toBeNull();
    expect(text.getAttribute("tabindex")).toBeNull();
    expect((text as HTMLElement).tabIndex).toBeLessThan(0);
  }
  const formatted = screen.getByText("Formatted", { exact: true });
  expect(formatted.tagName).toBe("STRONG");
  expect(formatted.closest("a")).toBeNull();
  expect(formatted.parentElement?.textContent).toBe("Formatted export");

  const anchors = [...view.container.querySelectorAll("a")];
  expect(anchors).toHaveLength(4);
  expect(anchors.some((anchor) => anchor.getAttribute("href") === "")).toBe(false);
  expect(
    anchors.some((anchor) => /^(sandbox:|javascript:)/i.test(anchor.getAttribute("href") ?? "")),
  ).toBe(false);
}

function expectSupportedDestinations(
  mode: "provider" | "fallback",
  onOpenFile: ReturnType<typeof vi.fn>,
) {
  const pngLink = screen.getByRole("link", { name: "View image" });
  expect(pngLink.getAttribute("href")).toBe("./preview.png");
  expect(pngLink.getAttribute("target")).toBe("_self");
  expect(pngLink.getAttribute("rel")).toBeNull();
  pngLink.focus();
  expect(document.activeElement).toBe(pngLink);
  expect(fireEvent.click(pngLink)).toBe(false);
  expect(onOpenFile).toHaveBeenCalledTimes(1);
  expect(onOpenFile).toHaveBeenCalledWith("preview.png");

  const external = screen.getByRole("link", { name: "External docs" });
  expect(external.getAttribute("href")).toBe("https://example.com/docs");
  expect(external.getAttribute("target")).toBe("_blank");
  expect(external.getAttribute("rel")).toBe("noopener noreferrer");

  const fragment = screen.getByRole("link", { name: "Section" });
  expect(fragment.getAttribute("href")).toBe("#details");
  expect(fragment.getAttribute("target")).toBe("_self");
  fireEvent.click(fragment);
  expect(onOpenFile).toHaveBeenCalledTimes(1);

  const taskLink = screen.getByRole("link", { name: "Task" });
  expect(taskLink.getAttribute("href")).toBe("/t/task-123");
  expect(taskLink.getAttribute("target")).toBe("_self");
  taskLink.addEventListener("click", (event) => event.preventDefault());
  fireEvent.click(taskLink);
  expect(onOpenFile).toHaveBeenCalledTimes(1);

  if (mode === "provider") {
    expect(
      screen
        .getByRole("button", { name: "Open Generated preview" })
        .querySelector("img")
        ?.getAttribute("src"),
    ).toBe("data:image/png;base64,aW1hZ2U=");
  } else {
    expect(screen.getByRole("img", { name: "Generated preview" }).getAttribute("src")).toBe(
      "./preview.png",
    );
  }
}

describe("Markdown link destinations", () => {
  afterEach(() => {
    cleanup();
    openFile.mockClear();
  });

  it("keeps rejected links inert beside a working PNG", () => {
    for (const mode of ["provider", "fallback"] as const) {
      cleanup();
      openFile.mockClear();
      const onOpenFile = mode === "provider" ? vi.fn() : openFile;
      const view = renderLinks(mode, onOpenFile);
      expectInertDestinations(view);
      expectSupportedDestinations(mode, onOpenFile);
      view.unmount();
    }
  });
});
