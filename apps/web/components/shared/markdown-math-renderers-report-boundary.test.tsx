import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoizedMarkdown } from "./memoized-markdown";

const texAnnotationSelector = 'annotation[encoding="application/x-tex"]';
const unversionedReportHref = "qa/7,report%5D$";
const qtrHref = "qa1/12,qtr%5D$";
const versionedReportHref = "qa1/12,report%5D$";
const variableProductAnnotation = "2 [ab](ab/2,xyr]";

afterEach(cleanup);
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
      [13, qtrHref],
      [14, qtrHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, href, annotation] of [
      [8, qtrHref, "x^2"],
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
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(versionedReportHref);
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
    expect(paragraphs[9].querySelector("a")?.getAttribute("href")).toBe(versionedReportHref);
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

describe("currency abbreviation boundaries and alphanumeric path segments", () => {
  it("keeps versioned abbreviation reports, rejects near-alphabet products, and preserves alphanumeric segment links", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $300 [pricing](qa1/12,cfg]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,qtr]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,config]$).",
          'Compare ($100 and $200, or $300 [pricing](qa1/12,cfg]$ "Price sheet").',
          "Cost: ($100 and $200, and $2 [f](ab/2,uvwz]$).",
          "Cost: ($100 and $200, and $2 [f](uvwz,ab/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,uvwx]$).",
          "Compare $100 and $200 [pricing](25,src1/ui2]$).",
          "Compare $100 and $200 [pricing](25,src1/ui2]$). Later $x^2$.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(9);
    for (const [index, annotation] of [
      [4, "2 [f](ab/2,uvwz]"],
      [5, "2 [f](uvwz,ab/2]"],
      [6, "2 [f](ab/2,uvwx]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [0, "qa1/12,cfg%5D$"],
      [1, qtrHref],
      [2, "qa1/12,config%5D$"],
      [3, "qa1/12,cfg%5D$"],
      [7, "25,src1/ui2%5D$"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[8].querySelector("a")?.getAttribute("href")).toBe("25,src1/ui2%5D$");
    expect(paragraphs[8].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
  });
});

describe("currency or-list KPI abbreviation and word-like function endpoint", () => {
  it("keeps the KPI link and the ratio formula at sentence end", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $300 [pricing](qa/7,kpi]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,ratio]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(2);
    expect(paragraphs[0].querySelector("a")?.getAttribute("href")).toBe("qa/7,kpi%5D$");
    expect(paragraphs[0].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[1].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[1].querySelector(texAnnotationSelector)?.textContent).toBe(
      "2 [f](ab/2,ratio]",
    );
    expect(paragraphs[1].querySelector("a")).toBeNull();
  });
});

describe("currency connector variants and internal-run filenames", () => {
  it("keeps report links across connector variants and preserves run-bearing filenames and short folders", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, and $300 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, *or* $300 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, then $300 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or\n$300 [pricing](qa/7,report]$).",
          "Cost: ($100 and $200, or $2 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, or $2 [f](xyr,ab/2]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,defect]$).",
          "Compare ($100 and $200, or $300 [pricing](qa1/12,report-def]$).",
          "Compare $100 and $200 [pricing](25,src1/x/ui2]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(9);
    for (let index = 0; index < 4; index++) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe("qa/7,report%5D$");
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, annotation] of [
      [4, "2 [f](ab/2,xyr]"],
      [5, "2 [f](xyr,ab/2]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
    for (const [index, href] of [
      [6, "qa1/12,defect%5D$"],
      [7, "qa1/12,report-def%5D$"],
      [8, "25,src1/x/ui2%5D$"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
  });
});

describe("ordinary report labels and native formula prose boundaries", () => {
  it("keeps formatted report labels as links and native prose formulas as math", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $300 [pricing guide](qa/7,report]$).",
          "Compare ($100 and $200, or $300 [A](qa1/12,report]$).",
          "Compare ($100 and $200, or $300 [**pricing**](qa/7,report]$).",
          "Compare ($100 and $200, or $300 [pricing-guide](qa/7,report]$).",
          "Cost: ($100 and $200, and $2 [ab](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $2 [x+y](ab/2,xyr]$).",
          "Estimate (continued\n$2 [ab](ab/2,xyr]$).",
          "Estimate (\t$2 [ab](ab/2,xyr]$).",
          "Estimate ( $2 [ab](ab/2,xyr]$).",
          "Estimate follows.\n$2 [ab](ab/2,xyr]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(11);
    for (const [index, href] of [
      [0, unversionedReportHref],
      [1, versionedReportHref],
      [2, unversionedReportHref],
      [3, unversionedReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, annotation] of [
      [4, variableProductAnnotation],
      [5, "2 [f](ab/2,xyr]"],
      [6, "2 [x+y](ab/2,xyr]"],
      [7, variableProductAnnotation],
      [8, variableProductAnnotation],
      [9, variableProductAnnotation],
      [10, variableProductAnnotation],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
  });
});

describe("label-independent report filenames and formula prose boundaries", () => {
  it("keeps short report labels as links and uppercase or compound formula labels as math", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $300 [ui](qa/7,report]$).",
          "Compare ($100 and $200, or $300 [id](qa/7,report]$).",
          "Compare ($100 and $200, or $300 [a](qa1/12,report]$).",
          "Cost: ($100 and $200, and $2 [F](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $2 [Γ](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $2 [2x+y](ab/2,xyr]$).",
          "Estimate ($100 and $200. Formula:\n$2 [F](ab/2,xyr]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(7);
    for (const [index, href] of [
      [0, unversionedReportHref],
      [1, unversionedReportHref],
      [2, versionedReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, annotation] of [
      [3, "2 [F](ab/2,xyr]"],
      [4, "2 [Γ](ab/2,xyr]"],
      [5, "2 [2x+y](ab/2,xyr]"],
      [6, "2 [F](ab/2,xyr]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
  });
});

describe("resource filename independence and multiline rejected prices", () => {
  it("keeps report filenames as links and symbolic intervals as math", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $300 [pricing](qa/7,revenue]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/7,overview]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/7,audit]$).",
          "Compare ($100 and $200, or $300 [pricing](qa/7,πλάνο]$).",
          "Cost: ($100 and $200, and $2 [f](uv/2,avg]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,beta]$).",
          "Cost: ($100 and $200, and $2 [f](avg,uv/2]$).",
          "Cost: ($100 and $200, and $2 [f](ab1/2,uvwz]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(8);
    for (const [index, href] of [
      [0, "qa/7,revenue%5D$"],
      [1, "qa/7,overview%5D$"],
      [2, "qa/7,audit%5D$"],
      [3, "qa/7,%CF%80%CE%BB%CE%AC%CE%BD%CE%BF%5D$"],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, annotation] of [
      [4, "2 [f](uv/2,avg]"],
      [5, "2 [f](ab/2,beta]"],
      [6, "2 [f](avg,uv/2]"],
      [7, "2 [f](ab1/2,uvwz]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
  });

  it("keeps a report link after multiline rejected prices", () => {
    const view = render(
      <MemoizedMarkdown
        content={"Compare ($100 and\n$200. Report:\n$300 [pricing](qa/7,report]$)."}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraph = view.container.querySelector("p");
    expect(paragraph?.querySelector("a")?.getAttribute("href")).toBe(unversionedReportHref);
    expect(paragraph?.querySelectorAll(".katex")).toHaveLength(0);
  });
});

describe("candidate amount width independence", () => {
  it("keeps report links and symbolic formulas across amounts and decimals", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Compare ($100 and $200, or $9 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or $9.99 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or $99 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or $99.99 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or $100 [pricing](qa/7,report]$).",
          "Compare ($100 and $200, or $30 [pricing](qa/7,plan]$).",
          "Compare ($100 and $200, or $125 [pricing](qa/7,plan]$).",
          "Cost: ($100 and $200, and $2 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $99 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $99.5 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $100 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $100.5 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $125 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $1000 [f](ab/2,xyr]$).",
          "Cost: ($100 and $200, and $002 [f](ab/2,xyr]$).",
          "Compare ($100 and\n$200. Report:\n$99 [pricing](qa/7,report]$).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );
    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(16);
    for (const [index, href] of [
      [0, unversionedReportHref],
      [1, unversionedReportHref],
      [2, unversionedReportHref],
      [3, unversionedReportHref],
      [4, unversionedReportHref],
      [5, "qa/7,plan%5D$"],
      [6, "qa/7,plan%5D$"],
      [15, unversionedReportHref],
    ] as const) {
      expect(paragraphs[index].querySelector("a")?.getAttribute("href")).toBe(href);
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(0);
    }
    for (const [index, annotation] of [
      [7, "2 [f](ab/2,xyr]"],
      [8, "99 [f](ab/2,xyr]"],
      [9, "99.5 [f](ab/2,xyr]"],
      [10, "100 [f](ab/2,xyr]"],
      [11, "100.5 [f](ab/2,xyr]"],
      [12, "125 [f](ab/2,xyr]"],
      [13, "1000 [f](ab/2,xyr]"],
      [14, "002 [f](ab/2,xyr]"],
    ] as const) {
      expect(paragraphs[index].querySelectorAll(".katex")).toHaveLength(1);
      expect(paragraphs[index].querySelector(texAnnotationSelector)?.textContent).toBe(annotation);
      expect(paragraphs[index].querySelector("a")).toBeNull();
    }
  });
});
