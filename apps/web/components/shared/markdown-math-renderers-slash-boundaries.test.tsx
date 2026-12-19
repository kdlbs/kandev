import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoizedMarkdown } from "./memoized-markdown";

const texAnnotationSelector = 'annotation[encoding="application/x-tex"]';
const shortReportLinkSelector = 'a[href="qa/12,report%5D$"]';
const srcUiLinkSelector = 'a[href="25,src/ui%5D$"]';
const abCdAnnotation = "2 [f](0,ab/cd]";
const qa1ReportHref = "qa1/12,report%5D$";
const planReportHref = "qa1/12,plan%5D$";
const qa1ShortReportHref = "qa1/7,report%5D$";
const greekReportHref = "qa1/12,%CF%80%CE%BB%CE%AC%CE%BD%CE%BF%5D$";
const unversionedReportHref = "qa/7,report%5D$";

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
      [2, abCdAnnotation],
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

describe("currency clause connector and serial list boundaries", () => {
  it("routes explicit or/then/and formulas to math and serial third-price links to Markdown", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, or $2 [f](0,ab/cd]$).",
          "Cost: ($100 and $200, then $2 [f](0,ab/cd]$).",
          "Cost: ($100 and $200, and $2 [f](0,ab/cd]$).",
          "Cost: ($100 and $200, or $2 [f](0,1]$).",
          "Compare $100 and $200, and $300 [pricing](25,src/ui]$).",
          "Compare $100, $200, and $300 [pricing](25,src/ui]$). Later $x^2$.",
          "Compare $100 and $300 [pricing](25,src/ui]$).",
          'Compare $100 and $200, and $300 [pricing](25,src/ui]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, annotation] of [
      [0, abCdAnnotation],
      [1, abCdAnnotation],
      [2, abCdAnnotation],
      [3, "2 [f](0,1]"],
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

describe("currency unlabeled formula and labeled price list boundaries", () => {
  it("keeps unlabeled estimate formulas as math and labeled serial third-price links as anchors", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Estimate ($100 and $200, and $2 [f](0,ab/cd]$).",
          "Estimate: ($100 and $200, and $2 [f](0,ab/cd]$).",
          "Prices: $100 and $200, or $300 [pricing](qa/12,report]$).",
          "Prices: $100, $200, or $300 [pricing](qa/12,report]$). Later $x^2$.",
          'Prices: $100 and $200, or $300 [pricing](qa/12,report]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(5);
    for (const index of [0, 1]) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(
        abCdAnnotation,
      );
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const index of [2, 4]) {
      expect(paragraphs[index].querySelector(shortReportLinkSelector)?.textContent).toBe("pricing");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[3].querySelector(shortReportLinkSelector)?.textContent).toBe("pricing");
    expect(paragraphs[3].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency completed report path and unfinished prose boundaries", () => {
  it("keeps zero/one relative paths and unfinished-prose report links intact", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare $100 and $200 [pricing](0,docs/ui]$).",
          "Compare $100 and $200 [pricing](1,docs/ui]$). Later $x^2$.",
          "Compare $100 and $200 [pricing](2,docs/ui]$).",
          'Compare $100 and $200 [pricing](0,docs/ui]$ "Rate sheet").',
          "Compare ($100 and $200, or $300 [pricing](qa/12,report]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa/12,report]$) for details).",
          "Compare $100 and $200, or $300 [pricing](qa/12,report]$) for details.",
          "Cost: ($100 and $200, and $2 [f](2,ab/cd]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, href] of [
      [0, "0,docs/ui%5D$"],
      [2, "2,docs/ui%5D$"],
      [3, "0,docs/ui%5D$"],
    ] as const) {
      console.log("DEBUGIDX", index, paragraphs[index].innerHTML);
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[1].querySelector("a")?.getAttribute("href")).toBe("1,docs/ui%5D$");
    expect(paragraphs[1].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    for (const index of [4, 5, 6]) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe("qa/12,report%5D$");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[7].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[7].querySelector(texAnnotationSelector)?.textContent).toBe("2 [f](2,ab/cd]");
    expect(paragraphs[7].querySelector("a")).toBeNull();
  });
});

describe("currency coefficient quotient and alphanumeric report boundaries", () => {
  it("keeps algebraic quotients as math and alphanumeric report links intact", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](x,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,x]$).",
          "Cost: ($100 and $200, and $2 [f](x,2ab/cd]$).",
          "Cost: ($100 and $200, and $2 [f](2,ab/2]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/12,report2]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa/12,report2]$) for details).",
          "Compare $100 and $200, or $300 [pricing](qa/12,report2]$) for details.",
          'Compare $100 and $200 [pricing](qa/12,report2]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, annotation] of [
      [0, "2 [f](x,ab/2]"],
      [1, "2 [f](ab/2,x]"],
      [2, "2 [f](x,2ab/cd]"],
      [3, "2 [f](2,ab/2]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const index of [4, 5, 6, 7]) {
      const link = paragraphs[index].querySelector("a");
      expect(link?.getAttribute("href")).toBe("qa/12,report2%5D$");
      expect(link?.textContent).toBe("pricing");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
  });
});

describe("currency digit-product and versioned report boundaries", () => {
  it("keeps digit-bearing algebraic products as math and versioned report paths as links", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](xy2,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,xy2]$).",
          "Cost: ($100 and $200, and $2 [f](xy,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,xy]$).",
          "Cost: ($100 and $200, and $2 [f](xy,2ab/cd]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa/12,report-2]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa/12,report_2]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$) for details).",
          'Compare $100 and $200 [pricing](qa1/12,report]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(11);
    for (const [index, annotation] of [
      [0, "2 [f](xy2,ab/2]"],
      [1, "2 [f](ab/2,xy2]"],
      [2, "2 [f](xy,ab/2]"],
      [3, "2 [f](ab/2,xy]"],
      [4, "2 [f](xy,2ab/cd]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [5, qa1ReportHref],
      [7, "qa/12,report-2%5D$"],
      [8, "qa/12,report_2%5D$"],
      [9, qa1ReportHref],
      [10, qa1ReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[6].querySelector("a")?.getAttribute("href")).toBe(qa1ReportHref);
    expect(paragraphs[6].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency multi-digit denominators and one-digit report IDs", () => {
  it("keeps multi-digit denominator formulas as math and one-digit report links as anchors", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](0,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](ab/12,1]$).",
          "Cost: ($100 and $200, and $2 [f](x,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](0,ab/10]$).",
          "Cost: ($100 and $200, and $2 [f](0,a/12]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/7,report]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa1/7,report]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report-2]$) for details. Later $x^2$.",
          'Compare $100 and $200 [pricing](qa1/7,report]$ "Rate sheet").',
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(9);
    for (const [index, annotation] of [
      [0, "2 [f](0,ab/12]"],
      [1, "2 [f](ab/12,1]"],
      [2, "2 [f](x,ab/12]"],
      [3, "2 [f](0,ab/10]"],
      [4, "2 [f](0,a/12]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [5, qa1ShortReportHref],
      [8, qa1ShortReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[6].querySelector("a")?.getAttribute("href")).toBe(qa1ShortReportHref);
    expect(paragraphs[6].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraphs[7].querySelector("a")?.getAttribute("href")).toBe("qa/7,report-2%5D$");
    expect(paragraphs[7].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency command endpoints and short report filenames", () => {
  it("keeps command and product formulas as math and short report filenames as anchors", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](\\alpha,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,\\alpha]$).",
          "Cost: ($100 and $200, and $2 [f](αβ,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,αβ]$).",
          "Cost: ($100 and $200, and $2 [f](abcde,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,abcde]$).",
          "Cost: ($100 and $200, and $2 [f](abcd,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](\\pi,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](α,ab/2]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,plan]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,plan]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa/12,spec]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/7,plan]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,plans]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,plan]$) for details).",
          'Compare $100 and $200 [pricing](qa1/12,plan]$ "Price sheet").',
          "Compare ($100 and $200, or $300 [pricing](qa1/12,資料]$) for details. Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(17);
    for (const [index, annotation] of [
      [0, "2 [f](\\alpha,ab/2]"],
      [1, "2 [f](ab/2,\\alpha]"],
      [2, "2 [f](αβ,ab/2]"],
      [3, "2 [f](ab/2,αβ]"],
      [4, "2 [f](abcde,ab/2]"],
      [5, "2 [f](ab/2,abcde]"],
      [6, "2 [f](abcd,ab/2]"],
      [7, "2 [f](\\pi,ab/2]"],
      [8, "2 [f](α,ab/2]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [9, planReportHref],
      [14, planReportHref],
      [15, planReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, href, annotation] of [
      [10, planReportHref, "x^2"],
      [11, "qa/12,spec%5D$", "x^2"],
      [12, "qa1/7,plan%5D$", "x^2"],
      [13, "qa1/12,plans%5D$", "x^2"],
      [16, "qa1/12,%E8%B3%87%E6%96%99%5D$", "x^2"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
    }
  });
});

describe("currency product denominators and localized report names", () => {
  it("keeps multi-digit denominator products as math and localized or plain-ID reports as anchors", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](xy,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](ab/12,xy]$).",
          "Cost: ($100 and $200, and $2 [f](xy2,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](abcde,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](ab/12,αβ]$).",
          "Cost: ($100 and $200, and $2 [f](αβ,ab/12]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/7,report]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,πλάνο]$) for details.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,πλάνο]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](λογ/12,report]$) for details. Later $x^2$.",
          'Compare ($100 and $200, or $300 [pricing](qa1/12,πλάνο]$ "Price sheet") for details.',
          "Compare ($100 and $200, or $300 [pricing](qa1/12,πλάνο]$) for details).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,資料]$) for details. Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(15);
    for (const [index, annotation] of [
      [0, "2 [f](xy,ab/12]"],
      [1, "2 [f](ab/12,xy]"],
      [2, "2 [f](xy2,ab/12]"],
      [3, "2 [f](abcde,ab/12]"],
      [4, "2 [f](ab/12,αβ]"],
      [5, "2 [f](αβ,ab/12]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [6, unversionedReportHref],
      [9, greekReportHref],
      [12, greekReportHref],
      [13, greekReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, href, annotation] of [
      [7, unversionedReportHref, "x^2"],
      [8, qa1ShortReportHref, "x^2"],
      [10, greekReportHref, "x^2"],
      [11, "%CE%BB%CE%BF%CE%B3/12,report%5D$", "x^2"],
      [14, "qa1/12,%E8%B3%87%E6%96%99%5D$", "x^2"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
    }
  });
});

describe("currency non-consecutive products and abbreviated report filenames", () => {
  it("keeps products as math and abbreviated report filenames as anchors", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](ux,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](ab/12,ux]$).",
          "Cost: ($100 and $200, and $2 [f](ux,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](αθ,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](ab/12,αθ]$).",
          "Cost: ($100 and $200, and $2 [f](uv,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](αβ,ab/12]$).",
          "Cost: ($100 and $200, and $2 [f](\\alpha\\theta,ab/12]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,qtr]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,cfg]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,ui]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,abc]$) for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,quarter]$) for details. Later $x^2$.",
          'Compare ($100 and $200, or $300 [pricing](qa1/12,qtr]$ "Price sheet") for details.',
          "Compare ($100 and $200, or $300 [pricing](qa1/12,qtr]$) for details).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(15);
    for (const [index, annotation] of [
      [0, "2 [f](ux,ab/12]"],
      [1, "2 [f](ab/12,ux]"],
      [2, "2 [f](ux,ab/2]"],
      [3, "2 [f](αθ,ab/12]"],
      [4, "2 [f](ab/12,αθ]"],
      [5, "2 [f](uv,ab/12]"],
      [6, "2 [f](αβ,ab/12]"],
      [7, "2 [f](\\alpha\\theta,ab/12]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [13, "qa1/12,qtr%5D$"],
      [14, "qa1/12,qtr%5D$"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, href, annotation] of [
      [8, "qa1/12,qtr%5D$", "x^2"],
      [9, "qa1/12,cfg%5D$", "x^2"],
      [10, "qa1/12,ui%5D$", "x^2"],
      [11, "qa1/12,abc%5D$", "x^2"],
      [12, "qa1/12,quarter%5D$", "x^2"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
    }
  });
});

describe("currency Unicode continuation and baseline precedence", () => {
  it("keeps localized continuations as links and trailing-prose formulas as math", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$) για λεπτομέρειες. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$)詳細はこちら。 Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$)\u00a0for details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$) élément. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$) подробности. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$)\u202ffor details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$)\u3000for details. Later $x^2$.",
          "Cost: ($100 and $200, and $2 [f](0,x/2]$) is expected.",
          "Cost: ($100 and $200, and $2 [f](0,ab/2]$) is expected.",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(10);
    for (let index = 0; index < 7; index++) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe("qa1/12,report%5D$");
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    }
    for (const [index, annotation] of [
      [7, "2 [f](0,x/2]"],
      [8, "2 [f](0,ab/2]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[9].querySelector("a")?.getAttribute("href")).toBe("qa1/12,report%5D$");
    expect(paragraphs[9].querySelectorAll(".katex")).toHaveLength(0);
  });
});

describe("currency arithmetic endpoints and native unversioned reports", () => {
  it("keeps arithmetic formulas as math and unversioned resources through ordinary and localized prose", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: ($100 and $200, and $2 [f](ab/2,x-y]$).",
          "Cost: ($100 and $200, and $2 [f](x-y,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,x_{1}]$).",
          "Cost: ($100 and $200, and $2 [f](x+y,ab/2]$) is expected.",
          "Cost: ($100 and $200, and $2 [f](x+y,ab/2]$) είναι σωστό.",
          "Cost: ($100 and $200, and $2 [f](xy,ab1/2]$).",
          "Cost: ($50, and $2 [f](xy,ab1/2]$).",
          "Cost: ($100 and $200, and $2 [f](x,\\frac{ab}{2}]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$) **for details**. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$) 2026 details. Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$)𠮷田の資料。 Later $x^2$.",
          "Compare ($100 and $200, or $300 [pricing](qa/7,report]$)田中の資料。 Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(13);
    for (const [index, annotation] of [
      [0, "2 [f](ab/2,x-y]"],
      [1, "2 [f](x-y,ab/2]"],
      [2, "2 [f](ab/2,x_{1}]"],
      [3, "2 [f](x+y,ab/2]"],
      [4, "2 [f](x+y,ab/2]"],
      [5, "2 [f](xy,ab1/2]"],
      [6, "2 [f](xy,ab1/2]"],
      [7, "2 [f](x,\\frac{ab}{2}]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    expect(paragraphs[8].querySelector("a")?.getAttribute("href")).toBe(unversionedReportHref);
    expect(paragraphs[8].querySelectorAll(".katex")).toHaveLength(0);
    for (const [index, href, annotation] of [
      [9, unversionedReportHref, "x^2"],
      [10, unversionedReportHref, "x^2"],
      [11, unversionedReportHref, "x^2"],
      [12, unversionedReportHref, "x^2"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
    }
  });
});
