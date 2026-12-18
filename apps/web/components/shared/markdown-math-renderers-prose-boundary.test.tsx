import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoizedMarkdown } from "./memoized-markdown";

const texAnnotationSelector = 'annotation[encoding="application/x-tex"]';
const bracketDollarLinkHref = "/reports/%5Blatest%5D$";

afterEach(cleanup);

describe("decoded prose boundaries after currency", () => {
  it("keeps prose closes, later prices, and formulas out of link-boundary math checks", () => {
    const laterInterval = "Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0,1)$ for details.";
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details\\).",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for R&D).",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for R&D ).",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details&#41;.",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $300). Add $400 if needed.",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $ 300). Add $400 if needed.",
          laterInterval,
          "Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $f(1)$ for details.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const paragraph of [...paragraphs.slice(0, 4), ...paragraphs.slice(4, 6)]) {
      expect(paragraph.querySelector(`a[href="${bracketDollarLinkHref}"]`)?.textContent).toBe(
        "pricing",
      );
      expect(paragraph.querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(
      Array.from(paragraphs[6].querySelectorAll(texAnnotationSelector), (node) => node.textContent),
    ).toEqual(["2 [f](0,1]", "[0,1)"]);
    expect(paragraphs[6].querySelector("a")).toBeNull();
    expect(
      Array.from(paragraphs[7].querySelectorAll(texAnnotationSelector), (node) => node.textContent),
    ).toEqual(["2 [f](0,1]", "f(1)"]);
    expect(paragraphs[7].querySelector("a")).toBeNull();
  });

  it("counts escaped and character-reference prose openers around numeric TeX", () => {
    const formula = "$2 [f](0,1]$";
    const view = render(
      <MemoizedMarkdown
        content={[
          `Cost: \\($100 and $200, and ${formula} ).`,
          `Cost: &#40;$100 and $200, and ${formula} ).`,
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(2);
    for (const paragraph of paragraphs) {
      expect(
        Array.from(paragraph.querySelectorAll(texAnnotationSelector), (node) => node.textContent),
      ).toEqual([formula.slice(1, -1)]);
      expect(paragraph.querySelector("a")).toBeNull();
    }
  });
});
