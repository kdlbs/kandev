import { useState, type ReactNode } from "react";
import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const markdownSpy = vi.fn();
const SANDBOX_LABEL = "Sandbox export";
const PREVIEW_PATH = "preview.png";
const REPLAY_CONTENT = [
  `[${SANDBOX_LABEL}](sandbox:/mnt/data/${PREVIEW_PATH})`,
  `[View image](./${PREVIEW_PATH})`,
].join("\n\n");

vi.mock("react-markdown", async () => {
  const actual = await vi.importActual<typeof import("react-markdown")>("react-markdown");
  const { createElement } = await vi.importActual<typeof import("react")>("react");
  type MockAnchor = (props: { href?: string; children?: ReactNode }) => ReactNode;
  return {
    default: ({ children, components }: { children: string; components?: { a?: MockAnchor } }) => {
      markdownSpy(children);
      const links = [...children.matchAll(/\[([^\]]+)\]\(([^)]+)\)/g)];
      const Anchor = components?.a;
      if (links.length > 0 && Anchor) {
        return createElement(
          "div",
          { "data-testid": "md" },
          links.map((match, index) => {
            const [, label, rawHref] = match;
            return createElement(
              "p",
              { key: index },
              createElement(Anchor, { href: actual.defaultUrlTransform(rawHref) }, label),
            );
          }),
        );
      }
      return createElement("div", { "data-testid": "md" }, children);
    },
  };
});

// Use the real component overrides so replay tests exercise MarkdownLink itself.
vi.mock("@/components/shared/markdown-components", async () => {
  const actual = await vi.importActual<typeof import("./markdown-components")>(
    "@/components/shared/markdown-components",
  );
  return { ...actual };
});

let cacheableMarkdownComponents: typeof import("./memoized-markdown").cacheableMarkdownComponents;
let MemoizedMarkdown: typeof import("./memoized-markdown").MemoizedMarkdown;
import { markdownComponents } from "./markdown-components";

function Parent({ content }: { content: string }) {
  const [tick, setTick] = useState(0);
  return (
    <div data-tick={tick}>
      <button onClick={() => setTick((t) => t + 1)}>tick</button>
      <MemoizedMarkdown content={content} />
    </div>
  );
}

beforeEach(async () => {
  vi.resetModules();
  ({ MemoizedMarkdown, cacheableMarkdownComponents } = await import("./memoized-markdown"));
});

afterEach(() => {
  cleanup();
  markdownSpy.mockClear();
});

describe("MemoizedMarkdown", () => {
  it("does not re-render markdown when the parent re-renders with same content", () => {
    const { getByText } = render(<Parent content="hello world" />);
    expect(markdownSpy).toHaveBeenCalledTimes(1);
    fireEvent.click(getByText("tick"));
    fireEvent.click(getByText("tick"));
    expect(markdownSpy).toHaveBeenCalledTimes(1);
  });

  it("re-renders markdown when content changes", () => {
    const { rerender } = render(<MemoizedMarkdown content="hello world" />);
    expect(markdownSpy).toHaveBeenCalledTimes(1);
    rerender(<MemoizedMarkdown content="second" />);
    expect(markdownSpy).toHaveBeenCalledTimes(2);
  });

  it("reuses unchanged Markdown after a task transcript unmounts and returns", () => {
    const first = render(<MemoizedMarkdown content="A completed delivery review" />);
    first.unmount();
    const second = render(<MemoizedMarkdown content="A completed delivery review" />);

    expect(second.getByText("A completed delivery review")).toBeTruthy();
    expect(markdownSpy).toHaveBeenCalledTimes(1);
  });

  it("reuses user prompts that explicitly pass the standard renderers", () => {
    const props = { content: "A prompt without entity mentions", components: markdownComponents };
    const first = render(<MemoizedMarkdown {...props} />);
    first.unmount();
    const second = render(<MemoizedMarkdown {...props} />);
    expect(second.getByText(props.content)).toBeTruthy();
    expect(markdownSpy).toHaveBeenCalledOnce();
  });

  it("reuses registered static overrides and keeps their cache separate", () => {
    const components = cacheableMarkdownComponents({ a: "a" });
    const content = "Agent reply with a custom task-link renderer";
    const first = render(<MemoizedMarkdown content={content} components={components} />);
    first.unmount();
    const second = render(<MemoizedMarkdown content={content} components={components} />);
    expect(second.getByText(content)).toBeTruthy();
    expect(markdownSpy).toHaveBeenCalledOnce();

    second.rerender(<MemoizedMarkdown content={content} />);
    expect(markdownSpy).toHaveBeenCalledTimes(2);
  });

  it("evicts old renderings when many distinct messages have been visited", () => {
    const content = "Old delivery rendering with bounded retention";
    const view = render(<MemoizedMarkdown content={content} />);
    for (let index = 0; index < 256; index++) {
      view.rerender(<MemoizedMarkdown content={`Other delivery rendering ${index}`} />);
    }
    markdownSpy.mockClear();
    view.rerender(<MemoizedMarkdown content={content} />);
    expect(markdownSpy).toHaveBeenCalledOnce();
  });

  it("bounds retained content size as well as entry count", () => {
    const content = `First large message ${"a".repeat(200_000)}`;
    const view = render(<MemoizedMarkdown content={content} />);
    view.rerender(<MemoizedMarkdown content={"b".repeat(200_000)} />);
    view.rerender(<MemoizedMarkdown content={"c".repeat(200_000)} />);
    markdownSpy.mockClear();
    view.rerender(<MemoizedMarkdown content={content} />);
    expect(markdownSpy).toHaveBeenCalledOnce();
  });

  it("does not retain an individual oversized message", () => {
    const content = "Oversized delivery message ".repeat(25_000);
    const first = render(<MemoizedMarkdown content={content} />);
    first.unmount();
    render(<MemoizedMarkdown content={content} />);
    expect(markdownSpy).toHaveBeenCalledTimes(2);
  });
});

describe("MemoizedMarkdown link replay", () => {
  it("keeps stripped links inert and rebinds valid links on replay", () => {
    const firstOpen = vi.fn();
    const secondOpen = vi.fn();
    const first = render(
      <MemoizedMarkdown
        content={REPLAY_CONTENT}
        worktreePath="/workspace/first"
        onOpenFile={firstOpen}
      />,
    );
    expect(first.getByText(SANDBOX_LABEL)).toBeTruthy();
    expect(first.queryByRole("link", { name: SANDBOX_LABEL })).toBeNull();
    fireEvent.click(first.getByRole("link", { name: "View image" }));
    expect(firstOpen).toHaveBeenCalledTimes(1);
    expect(firstOpen).toHaveBeenCalledWith(PREVIEW_PATH);
    expect(secondOpen).not.toHaveBeenCalled();
    first.unmount();

    const second = render(
      <MemoizedMarkdown
        content={REPLAY_CONTENT}
        worktreePath="/workspace/second"
        onOpenFile={secondOpen}
      />,
    );
    expect(second.getByText(SANDBOX_LABEL)).toBeTruthy();
    expect(second.queryByRole("link", { name: SANDBOX_LABEL })).toBeNull();
    fireEvent.click(second.getByRole("link", { name: "View image" }));
    expect(secondOpen).toHaveBeenCalledTimes(1);
    expect(secondOpen).toHaveBeenCalledWith(PREVIEW_PATH);
    expect(firstOpen).toHaveBeenCalledTimes(1);
    expect(markdownSpy).toHaveBeenCalledOnce();
  });
});
