import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoizedMarkdown } from "./memoized-markdown";

const texAnnotationSelector = 'annotation[encoding="application/x-tex"]';
const bracketDollarLinkHref = "/reports/%5Blatest%5D$";
const srcUiLinkSelector = 'a[href="25,src/ui%5D$"]';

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

describe("currency review regressions", () => {
  it("preserves prose labels, links, display money, and code labels around currency", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "That leaves **$123.45**, or about **$67/day**. Formula:$E = mc^2$.",
          "Compare ($100 and $200 [pricing](/reports/[latest]$).",
          "Compare ($100 and $200 [pricing](/reports/[latest]$)).",
          "Cost: $100 and $200. Display $$x$$. Read `V=$HOME`.",
          "[Cost $1 and $2, and $2x]$](/pricing)",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);

    const colonParagraph = paragraphs[0];
    expect(
      Array.from(colonParagraph.querySelectorAll("strong"), (node) => node.textContent),
    ).toEqual(["$123.45", "$67/day"]);
    expect(colonParagraph.querySelectorAll(".katex")).toHaveLength(1);
    expect(colonParagraph.querySelector(texAnnotationSelector)?.textContent).toBe("E = mc^2");

    for (const paragraph of paragraphs.slice(1, 3)) {
      expect(paragraph.querySelector(`a[href="${bracketDollarLinkHref}"]`)?.textContent).toBe(
        "pricing",
      );
      expect(paragraph.querySelectorAll(".katex")).toHaveLength(0);
    }

    const displayMoneyParagraph = paragraphs[3];
    expect(displayMoneyParagraph.querySelector("code")?.textContent).toBe("V=$HOME");
    expect(displayMoneyParagraph.querySelectorAll(".katex")).toHaveLength(1);
    expect(displayMoneyParagraph.querySelector(texAnnotationSelector)?.textContent).toBe("x");

    const formulaLink = paragraphs[4].querySelector('a[href="/pricing"]');
    expect(formulaLink?.textContent).toContain("Cost $1 and $2, and");
    expect(formulaLink?.querySelector(texAnnotationSelector)?.textContent).toBe("2x]");
  });

  it("preserves priced link labels, emphasized colon labels, and path-like bracket destinations", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare [monthly costs $100 and $200](/reports/$item).",
          'Compare [monthly costs $100 and $200](/reports/plain "Plan$version").',
          "Cost: $100 and $200. **Rate**:$x^2$.",
          "Compare ($100 and $200 [pricing](/reports/archive]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(4);

    for (const [index, href] of [
      [0, "/reports/$item"],
      [1, "/reports/plain"],
    ] as const) {
      const link = paragraphs[index].querySelector(`a[href="${href}"]`);
      expect(link?.textContent).toBe("monthly costs $100 and $200");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }

    expect(paragraphs[2].querySelector("strong")?.textContent).toBe("Rate");
    expect(paragraphs[2].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[2].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");

    expect(paragraphs[3].querySelector('a[href="/reports/archive%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
  });
});

describe("currency fraction and unit label boundaries", () => {
  it("keeps fractional TeX, relative links, and unit labels rendering", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,1/2]$).",
          "Cost: ($100 and $200, and $2 [f](0,1/2]$ ).",
          "Compare ($100 and $200 [pricing](archive]$).",
          "Compare ($100 and $200 [pricing](#archive]$).",
          "Cost: $100 and $200. **Rate (%)**:$x^2$.",
          "Cost: $100 and $200. Rate (%):$x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(6);

    for (const paragraph of paragraphs.slice(0, 2)) {
      expect(paragraph.querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraph.querySelector(texAnnotationSelector)?.textContent).toBe("2 [f](0,1/2]");
      expect(paragraph.querySelector("a")).toBeNull();
    }
    expect(paragraphs[2].querySelector('a[href="archive%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[2].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[3].querySelector('a[href="#archive%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);

    expect(paragraphs[4].querySelector("strong")?.textContent).toBe("Rate (%)");
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[4].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[5].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency symbolic TeX and short relative links", () => {
  it("keeps TeX commands, short relative links, and percent-unit labels", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,\\pi]$).",
          "Cost: ($100 and $200, and $2 [f](0,\\frac{1}{2}]$).",
          "Cost: ($100 and $200, and $2 [f](0,1/n]$).",
          "Compare ($100 and $200 [pricing](2026]$).",
          "Compare ($100 and $200 [pricing](q]$).",
          "Cost: $100 and $200. **Rate %**:$x^2$.",
          "Cost: $100 and $200. Rate %:$x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(7);

    for (const [index, annotation] of [
      [0, "2 [f](0,\\pi]"],
      [1, "2 [f](0,\\frac{1}{2}]"],
      [2, "2 [f](0,1/n]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[3].querySelector('a[href="2026%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[4].querySelector('a[href="q%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(0);

    expect(paragraphs[5].querySelector("strong")?.textContent).toBe("Rate %");
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[5].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraphs[6].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[6].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency coordinate and escaped unit boundaries", () => {
  it("keeps coordinate intervals, comma paths, and escaped percent labels", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0.5,1]$).",
          "Cost: ($100 and $200, and $2 [f](1/2,1]$).",
          "Compare ($100 and $200 [pricing](2025,archive/prices]$).",
          "Compare ($100 and $200 [pricing](2025,report]$).",
          "Cost: $100 and $200. **Rate \\%**:$x^2$.",
          "Cost: ($100 and $200, and $2 [f](0,\\sqrt[3]{8}]$).",
          "Compare ($100 and $200 [pricing](2025,q/1]$).",
          "Cost: $100 and $200. **r\\%**:$x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, annotation] of [
      [0, "2 [f](0.5,1]"],
      [1, "2 [f](1/2,1]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[2].querySelector('a[href="2025,archive/prices%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[2].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[3].querySelector('a[href="2025,report%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[4].querySelector("strong")?.textContent).toBe("Rate %");
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[4].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");

    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[5].querySelector(texAnnotationSelector)?.textContent).toBe(
      "2 [f](0,\\sqrt[3]{8}]",
    );
    expect(paragraphs[6].querySelector('a[href="2025,q/1%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[6].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[7].querySelector("strong")?.textContent).toBe("r%");
    expect(paragraphs[7].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[7].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency retry ownership boundaries", () => {
  it("keeps real links after second rejections while preserving one-price formulas", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare (**$100** and **$200**, or $300 [pricing](/reports/$item)).",
          "Compare ($100 and $200, or $300 [pricing](/reports/[latest]$)).",
          "Compare ($100 and $200 and $300 [pricing](/reports/$item)). Formula: $x^2$.",
          "Budget: ($100; scale by $2 [f](0,\\sqrt{9}]$).",
          "Budget: ($100 and $2 [f](0,1]$).",
          "Budget: (**$100** and $2 [f](0,\\pi]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(6);
    expect(paragraphs[0].querySelectorAll("strong")).toHaveLength(2);
    expect(paragraphs[0].querySelector('a[href="/reports/$item"]')?.textContent).toBe("pricing");
    expect(paragraphs[0].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[1].querySelector('a[href="/reports/%5Blatest%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[1].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[2].querySelector('a[href="/reports/$item"]')?.textContent).toBe("pricing");
    expect(paragraphs[2].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[3].querySelector(texAnnotationSelector)?.textContent).toBe(
      "2 [f](0,\\sqrt{9}]",
    );
    expect(paragraphs[3].querySelector("a")).toBeNull();
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[4].querySelector(texAnnotationSelector)?.textContent).toBe("2 [f](0,1]");
    expect(paragraphs[4].querySelector("a")).toBeNull();
    expect(paragraphs[5].querySelectorAll("strong")).toHaveLength(1);
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[5].querySelector(texAnnotationSelector)?.textContent).toBe("2 [f](0,\\pi]");
    expect(paragraphs[5].querySelector("a")).toBeNull();
  });
});

describe("currency destination ownership boundaries", () => {
  it("preserves complete Markdown links and symbolic TeX interval endpoints", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          'Compare ($100 and $200 [pricing](2025,1]$ "Rate sheet")).',
          "Compare ($100 and $200 [pricing](2025,archive\\(draft\\)/prices]$)).",
          "Cost: ($100 and $200, and $2 [f](0,x/y]$).",
          "Cost: ($100 and $200, and $2 [f](0,ab]$).",
          "Cost: ($100 and $200, and $2 [f](0,x_{1,2}]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);
    expect(paragraphs[0].querySelector('a[href="2025,1%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[0].querySelectorAll(".katex")).toHaveLength(0);
    expect(
      paragraphs[1].querySelector('a[href="2025,archive(draft)/prices%5D$"]')?.textContent,
    ).toBe("pricing");
    expect(paragraphs[1].querySelectorAll(".katex")).toHaveLength(0);
    for (const [index, annotation] of [
      [2, "2 [f](0,x/y]"],
      [3, "2 [f](0,ab]"],
      [4, "2 [f](0,x_{1,2}]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
  });

  it("keeps rich TeX labels and complete relative links with short labels", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f + g](0,1]$).",
          "Cost: ($100 and $200, and $2 [x=y](0,1]$).",
          "Cost: ($100 and $200, and $2 [ab](0,1]$).",
          "Compare ($100 and $200 [A](reports/2025,archive]$)).",
          "Compare ($100 and $200 [1](reports/2025,archive]$)).",
          "Compare ($100 and $200 [料金](reports/2025,archive]$)).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(6);
    for (const [index, annotation] of [
      [0, "2 [f + g](0,1]"],
      [1, "2 [x=y](0,1]"],
      [2, "2 [ab](0,1]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, label] of [
      [3, "A"],
      [4, "1"],
      [5, "料金"],
    ] as const) {
      expect(
        paragraphs[index].querySelector('a[href="reports/2025,archive%5D$"]')?.textContent,
      ).toBe(label);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
  });
});

describe("currency source context boundaries", () => {
  it("uses formula and link context for ambiguous numeric and path destinations", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Timeline ($100 and $200, and $2 [f](2025,2030]$).",
          "Cost: ($100 and $200, and $2 [f](1000,2500]$).",
          "Cost: ($100 and $200, and $2 [f](0,ab/cd]$).",
          "Compare ($100 and $200 [pricing](export.csv,archive]$)).",
          "Compare ($100 and $200 [pricing](資料/2025,料金]$)).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);
    for (const [index, annotation] of [
      [0, "2 [f](2025,2030]"],
      [1, "2 [f](1000,2500]"],
      [2, "2 [f](0,ab/cd]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[3].querySelector('a[href="export.csv,archive%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
    expect(
      paragraphs[4].querySelector('a[href="%E8%B3%87%E6%96%99/2025,%E6%96%99%E9%87%91%5D$"]')
        ?.textContent,
    ).toBe("pricing");
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(0);
  });
});

describe("currency fraction and three-price link boundaries", () => {
  it("preserves numeric denominator fractions and three-price relative links", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,x/2]$).",
          "Cost: ($100 and $200, and $2 [f](x/2,1]$).",
          "Cost: ($100 and $200, and $2 [f](ab/cd,1]$).",
          "Timeline ($100, and $2 [f](2025,2030]$).",
          "Compare ($100 and $200, or $300 [pricing](25,report/summary]$)).",
          "Compare ($100 and $200, or $300 [pricing](25,資料/料金]$)).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(6);
    for (const [index, annotation] of [
      [0, "2 [f](0,x/2]"],
      [1, "2 [f](x/2,1]"],
      [2, "2 [f](ab/cd,1]"],
      [3, "2 [f](2025,2030]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[4].querySelector('a[href="25,report/summary%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(0);
    expect(
      paragraphs[5].querySelector('a[href="25,%E8%B3%87%E6%96%99/%E6%96%99%E9%87%91%5D$"]')
        ?.textContent,
    ).toBe("pricing");
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(0);
  });
});

describe("currency path segment boundaries", () => {
  it("preserves TeX quotient endpoints and short-directory relative links", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,abc/d]$).",
          "Cost: ($100 and $200, and $2 [f](0,\\mathrm{USD}/h]$).",
          "Compare ($100 and $200 [pricing](0,abc/d]$)).",
          "Compare ($100 and $200 [pricing](qa/2025,archive]$)).",
          "Compare ($100 and $200 [pricing](ui/2025,archive]$)). Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);
    for (const [index, annotation] of [
      [0, "2 [f](0,abc/d]"],
      [1, "2 [f](0,\\mathrm{USD}/h]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[2].querySelector('a[href="0,abc/d%5D$"]')?.textContent).toBe("pricing");
    expect(paragraphs[2].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[3].querySelector('a[href="qa/2025,archive%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[4].querySelector('a[href="ui/2025,archive%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[4].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency subscript and short-segment boundaries", () => {
  it("preserves TeX groups and fractions while keeping src/ui links", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,x_{peak}]$).",
          "Cost: ($100 and $200, and $2 [f](0,ab/2]$).",
          "Cost: ($100, and $2 [f](0,x/2]$).",
          "Compare ($100 and $200, or $300 [pricing](25,src/ui]$)).",
          "Compare ($100 and $200, or $300 [pricing](25,src/ui]$)). Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);
    for (const [index, annotation] of [
      [0, "2 [f](0,x_{peak}]"],
      [1, "2 [f](0,ab/2]"],
      [2, "2 [f](0,x/2]"],
      [4, "x^2"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
    }
    expect(paragraphs[3].querySelector(srcUiLinkSelector)?.textContent).toBe("pricing");
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[4].querySelector(srcUiLinkSelector)?.textContent).toBe("pricing");
  });
});

describe("currency surrounding-prose boundaries", () => {
  it("preserves links across prose punctuation and formulas across nested groups", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200 [pricing](qa/2025,archive]$) for details).",
          "Compare $100 and $200 [pricing](qa/2025,archive]$).",
          "Compare ($100 and $200 [pricing](qa/2025,archive]$), then select a rate).",
          "Cost: (Plan ($100 and $200, and $2 [f](0,x/2]$)).",
          "Compare ($100 and $200 [pricing](qa/2025,archive]$) for details). Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);
    for (const index of [0, 1, 2]) {
      expect(paragraphs[index].querySelector('a[href="qa/2025,archive%5D$"]')?.textContent).toBe(
        "pricing",
      );
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[3].querySelector(texAnnotationSelector)?.textContent).toBe("2 [f](0,x/2]");
    expect(paragraphs[3].querySelector("a")).toBeNull();
    expect(paragraphs[4].querySelector('a[href="qa/2025,archive%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[4].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency product and short-directory boundaries", () => {
  it("keeps four-letter products and left fractions as math while preserving short-directory links", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,abcd]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,1]$).",
          "Cost: ($100 and $200, and $2 [f](0,abc]$).",
          "Compare $100 and $200 [pricing](25,src/ui]$).",
          "Compare ($100 and $200 [pricing](25,src/ui]$) for details.",
          "Compare $100 and $200 [pricing](25,src/ui]$). Later $x^2$.",
          "Compare ($100 and $200 [pricing](25,src/ui]$) for details).",
          'Compare $100 and $200 [pricing](25,src/ui]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, annotation] of [
      [0, "2 [f](0,abcd]"],
      [1, "2 [f](ab/2,1]"],
      [2, "2 [f](0,abc]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const index of [3, 4, 6, 7]) {
      expect(paragraphs[index].querySelector(srcUiLinkSelector)?.textContent).toBe("pricing");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[5].querySelector(srcUiLinkSelector)?.textContent).toBe("pricing");
    expect(paragraphs[5].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});
