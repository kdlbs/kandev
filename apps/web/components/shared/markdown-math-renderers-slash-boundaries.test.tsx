import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoizedMarkdown } from "./memoized-markdown";

const texAnnotationSelector = 'annotation[encoding="application/x-tex"]';
const shortReportLinkSelector = 'a[href="qa/12,report%5D$"]';
const srcUiLinkSelector = 'a[href="25,src/ui%5D$"]';

afterEach(cleanup);
describe("currency symbolic quotient and short report ID boundaries", () => {
  it("keeps symbolic quotients as math and short-ID report links complete", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,abc/de]$).",
          "Cost: ($100 and $200, and $2 [f](abc/de,1]$).",
          "Cost: ($100 and $200, and $2 [f](0,ab/cd]$).",
          "Compare $100 and $200 [pricing](qa/12,report]$).",
          "Compare $100 and $200 [pricing](qa/12,report]$). Later $x^2$.",
          "Compare $100 and $200 [pricing](qa/2025,report]$).",
          "Compare $100 and $200 [pricing](./qa/12,report]$).",
          'Compare $100 and $200 [pricing](qa/12,report]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, annotation] of [
      [0, "2 [f](0,abc/de]"],
      [1, "2 [f](abc/de,1]"],
      [2, "2 [f](0,ab/cd]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [3, "qa/12,report%5D$"],
      [5, "qa/2025,report%5D$"],
      [6, "./qa/12,report%5D$"],
      [7, "qa/12,report%5D$"],
    ] as const) {
      const link = paragraphs[index].querySelector("a");
      expect(link?.getAttribute("href")).toBe(href);
      expect(link?.textContent).toBe("pricing");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[4].querySelector(shortReportLinkSelector)?.textContent).toBe("pricing");
    expect(paragraphs[4].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency numeric prefix ownership boundaries", () => {
  it("uses opening role for one- and two-digit formula coefficients and price delimiters", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $12 [f](0,1]$).",
          "Cost: ($100 and $200, and $12.5 [f](0,1]$).",
          "Cost: ($100 and $200, and $2 [f](0,1]$).",
          "Cost: ($100 and $200, and $2.5 [f](0,1]$).",
          "Compare $100 and $7 [pricing](25,src/ui]$).",
          "Compare $100 and $7.25 [pricing](25,src/ui]$). Later $x^2$.",
          "Compare $100 and $70 [pricing](25,src/ui]$).",
          'Compare $100 and $7 [pricing](25,src/ui]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, annotation] of [
      [0, "12 [f](0,1]"],
      [1, "12.5 [f](0,1]"],
      [2, "2 [f](0,1]"],
      [3, "2.5 [f](0,1]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const index of [4, 6, 7]) {
      expect(paragraphs[index].querySelector(srcUiLinkSelector)?.textContent).toBe("pricing");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[5].querySelector(srcUiLinkSelector)?.textContent).toBe("pricing");
    expect(paragraphs[5].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});
