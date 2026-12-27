import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MarkdownFileLinkContext } from "./markdown-components";
import { MarkdownPreviewRenderer } from "@/components/task/markdown-preview-content";
import { MarkdownComment } from "@/components/task/simple/markdown-comment";
import { MemoizedMarkdown } from "./memoized-markdown";

const texAnnotationSelector = 'annotation[encoding="application/x-tex"]';
const bareGfmUrl = "https://example.test/$item";
const pricingGuideLabel = "pricing guide";
const escapedDollarLinkSelector = 'a[href="/docs/finish)/$item"]';
const markdownGuideLinkSelector = 'a[href="/docs/$item"]';
const bracketDollarCodeLinkText = "read export V=]$HOME";
const localPricingLinkSelector = 'a[href="/pricing"]';
const markdownGuideLabel = "the guide";
const bracketDollarLink = "[pricing](/reports/[latest]$)";
const bracketDollarAngleLink = "[pricing](</reports/[latest]$>)";
const bracketDollarLinkHref = "/reports/%5Blatest%5D$";
const legacyLinkWithOpenParenDestination = "[legacy](</reports/(latest>)";
const legacyLinkWithOpenParenHref = "/reports/(latest";
const unmatchedParenthesisFormula = "$2 [f](0,1]$";
const unmatchedParenthesisFormulaAnnotation = unmatchedParenthesisFormula.slice(1, -1);

afterEach(cleanup);

// @covers AC-UI-MARKDOWN-MATH-001.3, AC-UI-MARKDOWN-MATH-002.4
describe("sanitized Markdown math renderers", () => {
  it("renders formulas in file previews while stripping executable HTML", () => {
    render(
      <MarkdownFileLinkContext.Provider value={{ onOpenFile: vi.fn() }}>
        <MarkdownPreviewRenderer
          content={[
            "Energy: $E = mc^2$",
            "",
            "$$",
            "\\frac{a}{b}",
            "$$",
            "",
            "$\\href{javascript:alert(1)}{click}$",
            "",
            '[unsafe](javascript:alert("xss"))',
            "",
            '<script>alert("xss")</script>',
          ].join("\n")}
        />
      </MarkdownFileLinkContext.Provider>,
    );

    expect(document.querySelector(".katex")).not.toBeNull();
    expect(document.querySelector(".katex-display")).not.toBeNull();
    expect(document.querySelector('a[href^="javascript:"]')).toBeNull();
    expect(document.querySelector("script")).toBeNull();
  });

  it("renders formulas in sanitized comments", () => {
    render(<MarkdownComment content="Energy: $E = mc^2$" />);

    expect(document.querySelector(".katex")).not.toBeNull();
  });

  // @covers AC-UI-MARKDOWN-MATH-002.6
  it("renders bold currency followed by inline math", () => {
    const view = render(
      <MemoizedMarkdown content="That leaves **$123.45**, or about **$67/day**. Formula: $E = mc^2$." />,
    );

    const paragraph = view.container.querySelector("p");
    expect(paragraph).not.toBeNull();
    expect(Array.from(paragraph!.querySelectorAll("strong"), (node) => node.textContent)).toEqual([
      "$123.45",
      "$67/day",
    ]);
    expect(paragraph!.textContent).toContain("That leaves $123.45, or about $67/day. Formula: ");
    expect(paragraph!.querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraph!.querySelector(texAnnotationSelector)?.textContent).toBe("E = mc^2");
  });
});

describe("combined currency boundaries in an assistant reply", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.3, AC-UI-MARKDOWN-MATH-002.6
  it("keeps later formulas, GFM constructs, and source formatting across one reply", () => {
    const content = [
      "Energy: $E = mc^2$",
      "",
      "$$\\frac{a}{b}$$",
      "",
      "$$",
      "\\frac{a + b}{c + d}",
      "$$",
      "",
      "Cost: $100 and $200",
      "",
      "That leaves **$123.45**, or about **$67/day**. Formula: $E = mc^2$.",
      "",
      "Cost: $100 and $200. Read `export V=$HOME` before proceeding.",
      "",
      `Cost: $100 and $200. See [${markdownGuideLabel}](/docs/$item) before proceeding.`,
      "",
      `Cost: $100 and $200. See <${bareGfmUrl}>.`,
      "",
      "Cost: $100 and $200. Rate ~~$x^2$~~ is measured.",
      "",
      "Cost: $100 and $200. Rate ~$x^2$~ is measured.",
      "",
      `Cost: $100 and $200. Open ${bareGfmUrl} and check $x^2$.`,
      "",
      "Price **$20**. Check $2x$\nThis line must still render.",
      "",
      "Before $\\notARealCommand$ after",
      "",
      `Cost: $100 and $200. Open ${bareGfmUrl} for details.`,
    ].join("\n");
    const view = render(<MemoizedMarkdown content={content} onOpenFile={vi.fn()} animateText />);

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(12);
    expect(paragraphs[0].querySelector(texAnnotationSelector)?.textContent).toBe("E = mc^2");
    expect(paragraphs[2].querySelector(texAnnotationSelector)?.textContent).toBe("E = mc^2");
    expect(
      Array.from(paragraphs[2].querySelectorAll("strong"), (node) => node.textContent),
    ).toEqual(["$123.45", "$67/day"]);
    expect(paragraphs[3].querySelector("code")?.textContent).toBe("export V=$HOME");
    expect(paragraphs[4].querySelector(markdownGuideLinkSelector)?.textContent).toBe(
      markdownGuideLabel,
    );
    expect(paragraphs[5].querySelector(`a[href="${bareGfmUrl}"]`)?.textContent).toBe(bareGfmUrl);
    expect(
      paragraphs[6].querySelector("del")?.querySelector(texAnnotationSelector)?.textContent,
    ).toBe("x^2");
    expect(
      paragraphs[7].querySelector("del")?.querySelector(texAnnotationSelector)?.textContent,
    ).toBe("x^2");
    expect(paragraphs[8].querySelector(`a[href="${bareGfmUrl}"]`)?.textContent).toBe(bareGfmUrl);
    expect(paragraphs[8].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraphs[9].querySelector(texAnnotationSelector)?.textContent).toBe("2x");
    expect(paragraphs[9].textContent).toContain("This line must still render.");
    expect(paragraphs[10].textContent).toContain("Before");
    expect(paragraphs[10].textContent).toContain("after");
    expect(paragraphs[11].querySelector(`a[href="${bareGfmUrl}"]`)?.textContent).toBe(bareGfmUrl);
    expect(paragraphs[11].querySelectorAll(".katex")).toHaveLength(0);
  });

  it("renders a task description with an escaped line break after currency", () => {
    const view = render(<MemoizedMarkdown content={`e2e:message("Cost: $100 and $200\\n")`} />);

    const paragraph = view.container.querySelector("p");
    expect(paragraph?.textContent).toContain("$100 and $200");
    expect(paragraph?.querySelectorAll(".katex")).toHaveLength(0);
  });
});

const plainRatePrefix = "$100 and $200. Rate ";

const numericTexAfterCurrencyCases = [
  {
    name: "numeric bracket formula after plain prices",
    source: "Cost: $100 and $200. Check $2[x+1]$ for the rate.",
    formula: "2[x+1]",
    strong: [],
  },
  {
    name: "escaped percent after plain prices",
    source: "Cost: $100 and $200. Check $2\\%$ for the rate.",
    formula: "2\\%",
    strong: [],
  },
  {
    name: "escaped braces after plain prices",
    source: "Cost: $100 and $200. Check $2\\{x\\}$ for the rate.",
    formula: "2\\{x\\}",
    strong: [],
  },
  {
    name: "TeX spacing after plain prices",
    source: "Cost: $100 and $200. Check $2~x$ for the rate.",
    formula: "2~x",
    strong: [],
  },
  {
    name: "numeric bracket formula after formatted prices",
    source: "That leaves **$123.45**, or about **$67/day**. Check $2[x+1]$ for the rate.",
    formula: "2[x+1]",
    strong: ["$123.45", "$67/day"],
  },
  {
    name: "numeric bracket formula after a comma and conjunction following currency",
    source: "Cost: $100 and $200, and $2[x+1]$ is the multiplier.",
    formula: "2[x+1]",
    strong: [],
  },
  {
    name: "numeric bracket formula with internal spacing after currency",
    source: "Cost: $100 and $200, and $2 [x+1]$ is the multiplier.",
    formula: "2 [x+1]",
    strong: [],
  },
  {
    name: "numeric bracket formula with a spaced decimal coefficient after currency",
    source: "Cost: $100 and $200, and $2.5 [x+1]$ is the multiplier.",
    formula: "2.5 [x+1]",
    strong: [],
  },
  {
    name: "sized numeric bracket formula after a comma and conjunction following currency",
    source: "Cost: $100 and $200, and $2\\left[x+1\\right]$ is the multiplier.",
    formula: "2\\left[x+1\\right]",
    strong: [],
  },
  {
    name: "half-open interval after a comma and conjunction following currency",
    source: "Cost: $100 and $200, and $2[0,1)$ is a scaled interval.",
    formula: "2[0,1)",
    strong: [],
  },
  {
    name: "sized half-open interval after a comma and conjunction following currency",
    source: "Cost: $100 and $200, and $2\\left[0,1\\right)$ is a scaled interval.",
    formula: "2\\left[0,1\\right)",
    strong: [],
  },
  {
    name: "bracketed numeric formula followed by a parenthesized TeX group",
    source: "Cost: $100 and $200, and $2[x+1](y)$ is the multiplier.",
    formula: "2[x+1](y)",
    strong: [],
  },
  {
    name: "numeric bracket formula after a price comparison connector",
    source: "Compare $100 to $200 or $2[x+1]$ times the unit cost.",
    formula: "2[x+1]",
    strong: [],
  },
  {
    name: "numeric bracket formula after formatted prices and a conjunction",
    source: "That leaves **$123.45**, or about **$67/day**, and $2[x+1]$ is the multiplier.",
    formula: "2[x+1]",
    strong: ["$123.45", "$67/day"],
  },
  {
    name: "numeric bracket formula without prices",
    source: "Use $2[x+1]$ to calculate the rate.",
    formula: "2[x+1]",
    strong: [],
  },
];

describe("ambiguous currency delimiters in chat Markdown", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.6
  it.each(numericTexAfterCurrencyCases)("preserves $name", ({ source, formula, strong }) => {
    const view = render(<MemoizedMarkdown content={source} onOpenFile={vi.fn()} />);

    const paragraph = view.container.querySelector("p");
    expect(paragraph).not.toBeNull();
    expect(Array.from(paragraph!.querySelectorAll("strong"), (node) => node.textContent)).toEqual(
      strong,
    );
    expect(paragraph!.querySelector('annotation[encoding="application/x-tex"]')?.textContent).toBe(
      formula,
    );
    expect(paragraph!.querySelectorAll(".katex")).toHaveLength(1);
  });

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.3
  it("preserves links and inline code immediately after currency", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: $100 and $200 [pricing guide](/docs/$item).",
          "Cost: $100 and $200 [read `export V=$HOME`](https://example.test/pricing).",
          "Cost: $100 and $200 [pricing guide](/docs/finish\\)/$item).",
          "Cost: $100 and $200 [read `export V=]$HOME`](/pricing).",
          "Cost: $100 and $200[read `export V=]$HOME`](/pricing).",
          "Cost: $100 and $200.50 [pricing guide](/docs/finish\\)/$item).",
          "Cost: $100 and $200.50 [read `export V=]$HOME`](/pricing).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(7);
    expect(paragraphs[0].querySelector(markdownGuideLinkSelector)?.textContent).toBe(
      pricingGuideLabel,
    );
    expect(paragraphs[1].querySelector('a[href="https://example.test/pricing"]')?.textContent).toBe(
      "read export V=$HOME",
    );
    expect(paragraphs[1].querySelector("code")?.textContent).toBe("export V=$HOME");
    expect(paragraphs[2].querySelector(escapedDollarLinkSelector)?.textContent).toBe(
      pricingGuideLabel,
    );
    expect(paragraphs[3].querySelector(localPricingLinkSelector)?.textContent).toBe(
      bracketDollarCodeLinkText,
    );
    expect(paragraphs[3].querySelector("code")?.textContent).toBe("export V=]$HOME");
    expect(paragraphs[4].querySelector(localPricingLinkSelector)?.textContent).toBe(
      bracketDollarCodeLinkText,
    );
    expect(paragraphs[4].querySelector("code")?.textContent).toBe("export V=]$HOME");
    expect(paragraphs[5].querySelector(escapedDollarLinkSelector)?.textContent).toBe(
      pricingGuideLabel,
    );
    expect(paragraphs[6].querySelector(localPricingLinkSelector)?.textContent).toBe(
      bracketDollarCodeLinkText,
    );
    expect(paragraphs[6].querySelector("code")?.textContent).toBe("export V=]$HOME");
    expect(paragraphs.map((paragraph) => paragraph.querySelectorAll(".katex").length)).toEqual(
      Array.from({ length: 7 }, () => 0),
    );
  });

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.6
  it("keeps numeric formulas after ordinary conjunctions and comma-separated prices", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: $100 and $200. The coefficient is about $2[x+1]$.",
          "Cost: $100 and $200. The ratio tends to $2[x+1]$.",
          "Estimates: **$15**, **$25**, **$35** ($x^2$ in the model).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(3);
    expect(
      paragraphs.map((paragraph) =>
        Array.from(paragraph.querySelectorAll(texAnnotationSelector), (node) => node.textContent),
      ),
    ).toEqual([["2[x+1]"], ["2[x+1]"], ["x^2"]]);
    expect(
      paragraphs.map((paragraph) =>
        Array.from(paragraph.querySelectorAll("strong"), (node) => node.textContent),
      ),
    ).toEqual([[], [], ["$15", "$25", "$35"]]);
  });
});

describe("numeric TeX that resembles Markdown links after currency", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.3
  it("keeps numeric TeX distinct from link syntax", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: $100 and $200, and $2 [f](x)$ is the scaled value.",
          "Cost: $100 and $200, and $2 [0,1](x)$ is the scaled value.",
          "Cost: $100 and $200.50 [pricing-guide](/docs/finish\\)/$item).",
          "Cost: $100 and $200 [config$version][docs].",
          "Cost: $100 and $200, and $2 [f](0,1]$ is the scaled value.",
          "Cost: ($100 and $200, and $2 [f](0,1]$).",
          "Cost: ($100 and $200, and $2 [f](0,1]$ ).",
          "Cost: $100 and $200[pricing](/reports/[latest]$).",
          "Cost: $100 and $200[read `notes](/docs/$item).",
          "Cost: $100 and $200.50 [pricing guide](</docs/finish)/$item>).",
          'Cost: $100 and $200.50 [pricing guide](/docs/rates "Rate) version$item").',
          "",
          "[docs]: /pricing",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(11);
    expect(
      paragraphs.map((paragraph) =>
        Array.from(paragraph.querySelectorAll(texAnnotationSelector), (node) => node.textContent),
      ),
    ).toEqual([
      ["2 [f](x)"],
      ["2 [0,1](x)"],
      [],
      [],
      [unmatchedParenthesisFormulaAnnotation],
      [unmatchedParenthesisFormulaAnnotation],
      [unmatchedParenthesisFormulaAnnotation],
      [],
      [],
      [],
      [],
    ]);
    expect(paragraphs[0].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[1].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[2].querySelector(escapedDollarLinkSelector)?.textContent).toBe(
      "pricing-guide",
    );
    expect(paragraphs[3].querySelector('a[href="/pricing"]')?.textContent).toBe("config$version");
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[6].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[7].querySelector('a[href="/reports/%5Blatest%5D$"]')?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[7].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[8].querySelector(markdownGuideLinkSelector)?.textContent).toBe("read `notes");
    expect(paragraphs[8].querySelector("code")).toBeNull();
    expect(paragraphs[8].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[9].querySelector(escapedDollarLinkSelector)?.textContent).toBe(
      pricingGuideLabel,
    );
    expect(paragraphs[10].querySelector('a[href="/docs/rates"]')?.textContent).toBe(
      pricingGuideLabel,
    );
  });
});

describe("links and formulas in prose groups after currency", () => {
  it("keeps link destination dollars literal beside a prose close", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          `Compare the plans ($100 and $200${bracketDollarLink}).`,
          `Compare the plans ($100 and $200 ${bracketDollarLink}).`,
          `Compare the plans ($100 and $200 ${bracketDollarLink} for details).`,
          `Compare the plans ($100 and $200 ${bracketDollarLink} ).`,
          `Compare the plans ($100 and $200 ${bracketDollarAngleLink} for details).`,
          `Compare \`(\` ${legacyLinkWithOpenParenDestination} with $100 and $200${bracketDollarLink}.`,
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(6);
    for (const paragraph of paragraphs.slice(0, 5)) {
      expect(paragraph.querySelector(`a[href="${bracketDollarLinkHref}"]`)?.textContent).toBe(
        "pricing",
      );
      expect(paragraph.querySelectorAll(".katex")).toHaveLength(0);
    }
    expect(paragraphs[5].querySelector("code")?.textContent).toBe("(");
    expect(
      paragraphs[5].querySelector(`a[href="${legacyLinkWithOpenParenHref}"]`)?.textContent,
    ).toBe("legacy");
    expect(paragraphs[5].querySelector(`a[href="${bracketDollarLinkHref}"]`)?.textContent).toBe(
      "pricing",
    );
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(0);
  });
});

describe("currency continuation math", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.3, AC-UI-MARKDOWN-MATH-002.6
  it("preserves formulas after whitespace, signed, and multiple prices", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: $ 100 and $200. Rate ($x^2$) is measured.",
          "Cost: $-10.00 and $200. Rate ($x^2$) is measured.",
          "Literal $ padded $word and ($x^2$).",
          "Price **$20**. Check $2x$.",
          "Estimates: **$15** and **$25** and **$35** ($x^2$ in the model).",
          "Cost: $100 and $200. Rate *$x^2$* is measured.",
          "Cost: $100 and $200. Rate _$x^2$_ is measured.",
          "Cost: $100 and $200. Rate “$x^2$” is measured.",
          "Cost: $ 100 and $200. Rate “$x^2$” is measured.",
          "Cost: $100 and $200. See [$x^2$](/calc).",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(10);
    expect(
      paragraphs.map((paragraph) =>
        Array.from(paragraph.querySelectorAll(texAnnotationSelector), (node) => node.textContent),
      ),
    ).toEqual([
      ["x^2"],
      ["x^2"],
      ["x^2"],
      ["2x"],
      ["x^2"],
      ["x^2"],
      ["x^2"],
      ["x^2"],
      ["x^2"],
      ["x^2"],
    ]);
    expect(
      paragraphs.map((paragraph) =>
        Array.from(paragraph.querySelectorAll("strong"), (node) => node.textContent),
      ),
    ).toEqual([[], [], [], ["$20"], ["$15", "$25", "$35"], [], [], [], [], []]);
    expect(paragraphs.map((paragraph) => paragraph.querySelectorAll("em").length)).toEqual([
      0, 0, 0, 0, 0, 1, 1, 0, 0, 0,
    ]);
    expect(paragraphs[5].textContent).toContain(plainRatePrefix);
    expect(paragraphs[6].textContent).toContain(plainRatePrefix);
    expect(paragraphs[7].textContent).toContain("$100 and $200. Rate “");
    expect(paragraphs[7].textContent).toContain("” is measured.");
    expect(paragraphs[8].textContent).toContain("$ 100 and $200. Rate “");
    expect(paragraphs[8].textContent).toContain("” is measured.");
    expect(paragraphs[9].querySelector('a[href="/calc"]')).not.toBeNull();
  });
});

const tokenizerWhitespaceCases = [
  {
    name: "LF soft breaks",
    content: "Price **$20**. Check $2x$\nThis line must still render.",
    continuation: "This line must still render.",
  },
  {
    name: "CRLF soft breaks",
    content: "Price **$20**. Check $2x$\r\nContinue the same paragraph.",
    continuation: "Continue the same paragraph.",
  },
  {
    name: "tabs",
    content: "Price **$20**. Check $2x$\tand continue.",
    continuation: "and continue.",
  },
];

describe("tokenizer whitespace after inline math", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.6
  it.each(tokenizerWhitespaceCases)(
    "keeps chat content visible after $name",
    ({ content, continuation }) => {
      const view = render(<MemoizedMarkdown content={content} />);

      const paragraphs = view.container.querySelectorAll("p");
      expect(paragraphs).toHaveLength(1);
      expect(
        Array.from(paragraphs[0].querySelectorAll("strong"), (node) => node.textContent),
      ).toEqual(["$20"]);
      expect(paragraphs[0].querySelector(texAnnotationSelector)?.textContent).toBe("2x");
      expect(paragraphs[0].textContent).toContain(continuation);
    },
  );

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2
  it("keeps GFM strikethrough around a formula after currency", () => {
    const view = render(
      <MemoizedMarkdown content="Cost: $100 and $200. Rate ~~$x^2$~~ is measured." />,
    );

    const paragraph = view.container.querySelector("p");
    expect(paragraph?.textContent).toContain("$100 and $200. Rate ");
    expect(paragraph?.textContent).toContain(" is measured.");
    expect(paragraph?.querySelector("del")?.querySelector(texAnnotationSelector)?.textContent).toBe(
      "x^2",
    );
    expect(paragraph?.querySelectorAll(".katex")).toHaveLength(1);
  });

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2
  it("keeps single-tilde GFM strikethrough around a formula after currency", () => {
    const view = render(
      <MemoizedMarkdown content="Cost: $100 and $200. Rate ~$x^2$~ is measured." />,
    );

    const paragraph = view.container.querySelector("p");
    expect(paragraph?.textContent).toContain("$100 and $200. Rate ");
    expect(paragraph?.textContent).toContain(" is measured.");
    expect(paragraph?.querySelector("del")?.querySelector(texAnnotationSelector)?.textContent).toBe(
      "x^2",
    );
    expect(paragraph?.querySelectorAll(".katex")).toHaveLength(1);
  });

  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.3
  it("keeps a bare GFM URL containing a dollar before later inline math", () => {
    const view = render(
      <MemoizedMarkdown
        content="Cost: $100 and $200. Open https://example.test/$item and check $x^2$."
        onOpenFile={vi.fn()}
      />,
    );

    const paragraph = view.container.querySelector("p");
    expect(paragraph?.textContent).toContain("$100 and $200. Open ");
    expect(paragraph?.textContent).toContain(" and check ");
    expect(paragraph?.querySelector('a[href="https://example.test/$item"]')?.textContent).toBe(
      "https://example.test/$item",
    );
    expect(paragraph?.querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraph?.querySelectorAll(".katex")).toHaveLength(1);
  });
});

describe("sanitized Markdown math renderers", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.3, AC-UI-MARKDOWN-MATH-002.6
  it("keeps later formulas, code spans, and links after currency literals", () => {
    const view = render(
      <MemoizedMarkdown
        content={[
          "Cost: $100 and $200. Rate ($x^2$) is measured.",
          "That leaves **$123.45**, or about **$67/day** ($x^2$ is the rate).",
          "Cost: $100 and $200. Read `$HOME` before proceeding.",
          "Cost: $100 and $200. Read [$item](/manual) before proceeding.",
          "Cost: $100 and $200. Read `export V=$HOME` before proceeding.",
          `Cost: $100 and $200. See [${markdownGuideLabel}](/docs/$item) before proceeding.`,
          "Cost: $100 and $200. See <https://example.test/$item>.",
        ].join("\n\n")}
        onOpenFile={vi.fn()}
      />,
    );

    const paragraphs = Array.from(view.container.querySelectorAll("p"));
    expect(paragraphs).toHaveLength(7);
    expect(paragraphs[0].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[0].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(
      Array.from(paragraphs[1].querySelectorAll("strong"), (node) => node.textContent),
    ).toEqual(["$123.45", "$67/day"]);
    expect(paragraphs[1].querySelectorAll(".katex")).toHaveLength(1);
    expect(paragraphs[1].querySelector(texAnnotationSelector)?.textContent).toBe("x^2");
    expect(paragraphs[2].querySelector("code")?.textContent).toBe("$HOME");
    expect(paragraphs[2].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[3].querySelector('a[href="/manual"]')?.textContent).toBe("$item");
    expect(paragraphs[3].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[4].querySelector("code")?.textContent).toBe("export V=$HOME");
    expect(paragraphs[4].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[5].querySelector(markdownGuideLinkSelector)?.textContent).toBe(
      markdownGuideLabel,
    );
    expect(paragraphs[5].querySelectorAll(".katex")).toHaveLength(0);
    expect(paragraphs[6].querySelector('a[href="https://example.test/$item"]')?.textContent).toBe(
      "https://example.test/$item",
    );
    expect(paragraphs[6].querySelectorAll(".katex")).toHaveLength(0);
  });

  // @covers AC-UI-MARKDOWN-MATH-001.5, AC-UI-MARKDOWN-MATH-001.6
  it("does not add chat motion spans inside generated KaTeX markup", () => {
    const view = render(<MemoizedMarkdown content="Ready" animateText />);

    view.rerender(<MemoizedMarkdown content="Ready $E = mc^2$" animateText />);

    expect(view.container.querySelector(".katex")).not.toBeNull();
    expect(view.container.querySelector(".katex [data-chat-text-motion]")).toBeNull();
  });
});
