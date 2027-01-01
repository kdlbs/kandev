import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  resolveMarkdownDomSelection,
  SOURCE_END_ATTR,
  SOURCE_START_ATTR,
} from "@/lib/markdown/source-line-ranges";

const markdownComments = vi.hoisted(() => ({
  touch: false,
  comments: [] as Array<{ id: string; startLine: number; endLine: number }>,
  currentSelection: null as null | {
    startLine: number;
    endLine: number;
    selectedText: string;
    position: { x: number; y: number };
  },
  textSelection: null as unknown,
  showCommentsForRange: vi.fn(),
  openComposer: vi.fn(),
}));

vi.mock("@/components/editors/external-vcs-file-link", () => ({
  ExternalVcsFileLink: (props: Record<string, unknown>) => (
    <span data-testid="external-vcs-file-link-props" data-props={JSON.stringify(props)} />
  ),
  useExternalVcsFileStatus: () => ({ status: "modified" }),
}));

vi.mock("@/hooks/domains/comments/use-markdown-preview-comments", () => ({
  useMarkdownPreviewComments: () => ({
    touch: markdownComments.touch,
    comments: markdownComments.comments,
    commentView: null,
    currentSelection: markdownComments.currentSelection,
    textSelection: markdownComments.textSelection,
    dismissOverlays: vi.fn(),
    dismissForResize: vi.fn(),
    showCommentsForRange: markdownComments.showCommentsForRange,
    closeCommentView: vi.fn(),
    closeComposer: vi.fn(),
    openComposer: markdownComments.openComposer,
    removeComment: vi.fn(),
    submitAndRunComment: vi.fn(),
    submitComment: vi.fn(),
    updateComment: vi.fn(),
  }),
}));

import { isInteractiveSourceClickTarget, MarkdownPreviewContent } from "./markdown-preview-content";

afterEach(() => {
  cleanup();
  markdownComments.touch = false;
  markdownComments.comments = [];
  markdownComments.currentSelection = null;
  markdownComments.textSelection = null;
  markdownComments.showCommentsForRange.mockClear();
  markdownComments.openComposer.mockClear();
});

describe("MarkdownPreviewContent external file action", () => {
  it("keeps the desktop external action available while previewing", () => {
    render(
      <TooltipProvider>
        <MarkdownPreviewContent
          path="README.md"
          content="# Hello"
          sessionId="session-1"
          taskId="task-1"
          repositoryId="repo-1"
          repositoryName="frontend"
          onTogglePreview={vi.fn()}
        />
      </TooltipProvider>,
    );

    const props = JSON.parse(
      screen.getByTestId("external-vcs-file-link-props").dataset.props ?? "{}",
    );
    expect(props).toEqual({
      filePath: "README.md",
      status: "modified",
      taskId: "task-1",
      sessionId: "session-1",
      repositoryName: "frontend",
      size: "sm",
    });
  });

  it("keeps source metadata on the shared table scroll root", () => {
    render(
      <TooltipProvider>
        <MarkdownPreviewContent
          path="table.md"
          content={["| Left | Right |", "| --- | --- |", "| One | Two |"].join("\n")}
          onTogglePreview={vi.fn()}
        />
      </TooltipProvider>,
    );

    const table = screen.getByRole("table");
    const wrapper = table.parentElement;
    expect(wrapper?.classList.contains("markdown-table-scroll")).toBe(true);
    expect(wrapper?.classList.contains("overflow-x-auto")).toBe(true);
    expect(wrapper?.getAttribute("data-md-source-start")).toBe("1");
    expect(wrapper?.getAttribute("data-md-source-end")).toBe("3");
    expect(wrapper?.querySelectorAll(".overflow-x-auto")).toHaveLength(0);
  });
});

const mathContent = [
  "Before formula",
  "",
  "$$\\frac{a}{b}$$",
  "",
  "Between formulas",
  "",
  "$$",
  "\\frac{c}{d}",
  "$$",
  "After formula",
].join("\n");

describe("MarkdownPreviewContent math source ranges", () => {
  it("keeps display formulas attached to source comments and selections", () => {
    markdownComments.comments = [
      { id: "single-line", startLine: 3, endLine: 3 },
      { id: "multiline", startLine: 7, endLine: 9 },
    ];
    render(
      <TooltipProvider>
        <MarkdownPreviewContent
          path="formula.md"
          content={mathContent}
          sessionId="session-1"
          taskId="task-1"
          repositoryId="repo-1"
          repositoryName="frontend"
          enableComments
          showExternalVcsLink={false}
          onTogglePreview={vi.fn()}
        />
      </TooltipProvider>,
    );

    const preview = screen.getByTestId("markdown-preview");
    const displays = [...preview.querySelectorAll<HTMLElement>(".katex-display")];
    expect(displays).toHaveLength(2);

    const singleLineSource = displays[0].closest<HTMLElement>(`[${SOURCE_START_ATTR}]`);
    const multilineSource = displays[1].closest<HTMLElement>(`[${SOURCE_START_ATTR}]`);
    expect(singleLineSource?.getAttribute(SOURCE_START_ATTR)).toBe("3");
    expect(singleLineSource?.getAttribute(SOURCE_END_ATTR)).toBe("3");
    expect(multilineSource?.getAttribute(SOURCE_START_ATTR)).toBe("7");
    expect(multilineSource?.getAttribute(SOURCE_END_ATTR)).toBe("9");

    const root = preview.querySelector<HTMLElement>(".markdown-body");
    expect(root).not.toBeNull();
    expect(root?.querySelectorAll('[data-testid="markdown-preview-comment-badge"]')).toHaveLength(
      2,
    );
    const range = document.createRange();
    range.selectNodeContents(multilineSource!);
    const selection = window.getSelection()!;
    selection.removeAllRanges();
    selection.addRange(range);

    expect(resolveMarkdownDomSelection(root!, mathContent, selection)).toMatchObject({
      startLine: 7,
      endLine: 9,
    });

    selection.removeAllRanges();
    fireEvent.click(multilineSource!, { clientX: 10, clientY: 20 });
    expect(markdownComments.showCommentsForRange).toHaveBeenCalledWith(
      { startLine: 7, endLine: 9 },
      { x: 10, y: 20 },
    );
  });
});

describe("isInteractiveSourceClickTarget", () => {
  it("treats SVG descendants inside interactive elements as interactive", () => {
    const button = document.createElement("button");
    button.innerHTML = "<svg><path /></svg>";

    expect(isInteractiveSourceClickTarget(button.querySelector("path"))).toBe(true);
  });

  it("ignores plain non-interactive elements", () => {
    expect(isInteractiveSourceClickTarget(document.createElement("span"))).toBe(false);
  });
});

function renderTouchPreview() {
  render(
    <TooltipProvider>
      <MarkdownPreviewContent
        path="README.md"
        content="# Install"
        sessionId="session-1"
        taskId="task-1"
        repositoryId="repo-1"
        repositoryName="frontend"
        enableComments
        showExternalVcsLink={false}
        onTogglePreview={vi.fn()}
      />
    </TooltipProvider>,
  );
}

describe("MarkdownPreviewContent selection comment trigger", () => {
  it("floats the comment button beside the selection with a fine pointer", () => {
    markdownComments.currentSelection = {
      startLine: 1,
      endLine: 1,
      selectedText: "Install",
      position: { x: 40, y: 60 },
    };
    renderTouchPreview();

    const button = screen.getByTestId("markdown-preview-comment-button");
    expect(button.classList.contains("floating-comment-btn")).toBe(true);
    expect(screen.queryByRole("toolbar", { name: "Selection actions" })).toBeNull();
  });

  it("keeps the fine-pointer comment button at the phone hit-target size", () => {
    markdownComments.currentSelection = {
      startLine: 1,
      endLine: 1,
      selectedText: "Install",
      position: { x: 40, y: 60 },
    };
    renderTouchPreview();

    const button = screen.getByTestId("markdown-preview-comment-button");
    expect(button.classList.contains("min-h-11")).toBe(true);
    expect(button.classList.contains("sm:min-h-8")).toBe(true);
  });

  it("docks the comment button in a toolbar on touch", () => {
    markdownComments.touch = true;
    markdownComments.currentSelection = {
      startLine: 1,
      endLine: 1,
      selectedText: "Install",
      position: { x: 40, y: 60 },
    };
    renderTouchPreview();

    const toolbar = screen.getByRole("toolbar", { name: "Selection actions" });
    const button = screen.getByTestId("markdown-preview-comment-button");
    expect(button.parentElement).toBe(toolbar);
    fireEvent.click(button);
    expect(markdownComments.openComposer).toHaveBeenCalledTimes(1);
  });
});
