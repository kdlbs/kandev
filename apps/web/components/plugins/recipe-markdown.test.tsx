import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Markdown } from "./recipe-markdown";

afterEach(cleanup);

describe("recipe Markdown", () => {
  it("renders headings, lists, emphasis, inline code, code blocks, and GFM tables", () => {
    const content = [
      "# Weekly brief",
      "",
      "Status is **on track** with `2` open items.",
      "",
      "- First item",
      "- Second item",
      "",
      "| Area | Owner |",
      "| --- | --- |",
      "| Docs | Sam |",
      "",
      "```ts",
      "const ok = true;",
      "```",
    ].join("\n");

    const { container } = render(<Markdown content={content} />);
    const root = screen.getByTestId("recipe-markdown");
    expect(root.className).toContain("markdown-body");
    expect(root.className).toContain("min-w-0");
    expect(root.className).toContain("break-words");
    expect(screen.getByRole("heading", { level: 1, name: "Weekly brief" })).toBeTruthy();
    expect(screen.getByText("on track").tagName).toBe("STRONG");
    expect(screen.getByText("2").tagName).toBe("CODE");
    expect(screen.getByText("First item")).toBeTruthy();
    expect(screen.getByText("Second item")).toBeTruthy();
    expect(screen.getByRole("columnheader", { name: "Area" })).toBeTruthy();
    expect(screen.getByRole("cell", { name: "Sam" })).toBeTruthy();
    expect(container.querySelector("pre code")?.textContent).toContain("const ok = true;");
    expect(container.querySelector("table")?.parentElement?.className).toContain("overflow-x-auto");
  });

  it("disables raw HTML tags and renders them safely as text or strips them", () => {
    const content = [
      "<script>window.__xss = 1;</script>",
      "",
      '<img src="https://evil.example/pixel.png" onerror="window.__xss = 2" />',
      "",
      '<iframe src="https://evil.example/frame"></iframe>',
    ].join("\n");

    const { container } = render(<Markdown content={content} />);
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("iframe")).toBeNull();
    expect((window as { __xss?: number }).__xss).toBeUndefined();
  });

  it("blocks markdown images so no remote image loads occur", () => {
    const { container } = render(
      <Markdown content={"![Chart](https://evil.example/track.png)\n\nSafe paragraph."} />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getByText("Safe paragraph.")).toBeTruthy();
  });

  it("allows only http and https links and keeps unsafe or relative links inert", () => {
    const content = [
      "[Docs](https://example.com/docs)",
      "[Local](http://example.com/page)",
      "[JS](javascript:alert(1))",
      "[Data](data:text/html,<script>alert(1)</script>)",
      "[VB](vbscript:msgbox(1))",
      "[Sandbox](sandbox:/mnt/data/out.png)",
      "[Relative](./secret.md)",
      "[Root](/t/task-123)",
      "[Hash](#section)",
    ].join("\n\n");

    const { container } = render(<Markdown content={content} />);
    const docs = screen.getByRole("link", { name: "Docs" });
    expect(docs.getAttribute("href")).toBe("https://example.com/docs");
    expect(docs.getAttribute("target")).toBe("_blank");
    expect(docs.getAttribute("rel")).toBe("noopener noreferrer");

    const http = screen.getByRole("link", { name: "Local" });
    expect(http.getAttribute("href")).toBe("http://example.com/page");
    expect(http.getAttribute("target")).toBe("_blank");
    expect(http.getAttribute("rel")).toBe("noopener noreferrer");

    for (const label of ["JS", "Data", "VB", "Sandbox", "Relative", "Root", "Hash"]) {
      expect(screen.queryByRole("link", { name: label })).toBeNull();
      expect(screen.getByText(label).closest("a")).toBeNull();
    }
    expect(container.querySelectorAll("a")).toHaveLength(2);
  });

  it("renders emptyText when content is blank and null when both are empty", () => {
    const { rerender, container } = render(<Markdown content="   " emptyText="No notes yet" />);
    expect(screen.getByText("No notes yet")).toBeTruthy();
    expect(screen.queryByTestId("recipe-markdown")).toBeNull();

    rerender(<Markdown content="  " />);
    expect(container.firstChild).toBeNull();
  });
});
