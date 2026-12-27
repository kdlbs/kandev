import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import remarkGfm from "remark-gfm";
import remarkParse from "remark-parse";
import { unified, type Plugin } from "unified";
import { remarkMathCompat } from "./remark-math-compat";
import {
  currencyBoundaryCases,
  formattedCurrencyStrongSource,
} from "./remark-math-compat-currency-boundary-cases";

type MarkdownNode = {
  type: string;
  value?: string;
  url?: string;
  title?: string | null;
  children?: MarkdownNode[];
  position?: { start?: { offset?: number }; end?: { offset?: number } };
};

function applyCompat(tree: Record<string, unknown>, source: string) {
  const processor = unified()
    .use(remarkParse)
    .use(remarkGfm)
    .use(remarkMathCompat as Plugin);
  processor.runSync(tree as never, source);
  return tree;
}

function sourceSlice(node: MarkdownNode, source: string): string | null {
  const start = node.position?.start?.offset;
  const end = node.position?.end?.offset;
  return start === undefined || end === undefined ? null : source.slice(start, end);
}

function parseWithCompat(source: string): MarkdownNode {
  const processor = unified()
    .use(remarkParse)
    .use(remarkGfm)
    .use(remarkMathCompat as Plugin);
  return processor.runSync(processor.parse(source), source) as MarkdownNode;
}

function descendants(
  node: MarkdownNode,
  type: string,
  matches: MarkdownNode[] = [],
): MarkdownNode[] {
  if (node.type === type) matches.push(node);
  for (const child of node.children ?? []) descendants(child, type, matches);
  return matches;
}

function textContent(node: MarkdownNode): string {
  return node.value ?? (node.children ?? []).map(textContent).join("");
}

describe("remarkMathCompat", () => {
  // @covers AC-UI-MARKDOWN-MATH-002.6
  it("rejects formatted currency before the parser accepts a math range", () => {
    const source = "That leaves **$123.45**, or about **$67/day**. Formula: $E = mc^2$.";
    const tree = parseWithCompat(source);
    const mathNodes = descendants(tree, "inlineMath");
    const strongNodes = descendants(tree, "strong");

    expect(strongNodes.map(textContent)).toEqual(["$123.45", "$67/day"]);
    expect(strongNodes.map((node) => sourceSlice(node, source))).toEqual(
      formattedCurrencyStrongSource,
    );
    expect(mathNodes.map((node) => sourceSlice(node, source))).toEqual(["$E = mc^2$"]);
  });
});

describe("currency boundary reparsing", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.3, AC-UI-MARKDOWN-MATH-002.6
  it.each(currencyBoundaryCases)(
    "does not consume Markdown that follows $name",
    ({
      source,
      formulas,
      strong,
      emphasis = [],
      delete: deletions = [],
      code,
      links,
      linkUrls,
      linkTitles = [],
      references = [],
      visibleText,
    }) => {
      const tree = parseWithCompat(source);

      expect(descendants(tree, "inlineMath").map((node) => sourceSlice(node, source))).toEqual(
        formulas,
      );
      expect(descendants(tree, "strong").map((node) => sourceSlice(node, source))).toEqual(strong);
      expect(descendants(tree, "emphasis").map((node) => sourceSlice(node, source))).toEqual(
        emphasis,
      );
      expect(descendants(tree, "delete").map((node) => sourceSlice(node, source))).toEqual(
        deletions,
      );
      expect(descendants(tree, "inlineCode").map((node) => node.value)).toEqual(code);
      expect(descendants(tree, "link").map((node) => sourceSlice(node, source))).toEqual(links);
      if (linkUrls) expect(descendants(tree, "link").map((node) => node.url)).toEqual(linkUrls);
      if (linkTitles.length > 0) {
        expect(descendants(tree, "link").map((node) => node.title)).toEqual(linkTitles);
      }
      expect(descendants(tree, "linkReference").map((node) => sourceSlice(node, source))).toEqual(
        references,
      );
      if (visibleText) expect(textContent(tree)).toBe(visibleText);
    },
  );

  it("finishes after an escaped task-description line break following currency", () => {
    const source = `e2e:message("Cost: $100 and $200\\n")`;
    const tree = parseWithCompat(source);

    expect(descendants(tree, "inlineMath")).toHaveLength(0);
    expect(textContent(tree)).toContain("$100 and $200");
  });

  it("parses a literal backslash-n between currency and a dollar code span within the timeout", () => {
    const source =
      "Cost: $100 and $200\\nCost: $100 and $200. Read `export V=$HOME` before proceeding.";
    const script = `
      import { unified } from "unified";
      import remarkGfm from "remark-gfm";
      import remarkParse from "remark-parse";
      import compat from "./lib/markdown/remark-math-compat.ts";

      const { remarkMathCompat } = compat;
      const source = ${JSON.stringify(source)};
      const processor = unified().use(remarkParse).use(remarkGfm).use(remarkMathCompat);
      const tree = processor.parse(source);
      processor.runSync(tree, source);
      const collect = (node, type, nodes = []) => {
        if (node.type === type) nodes.push(node);
        for (const child of node.children ?? []) collect(child, type, nodes);
        return nodes;
      };
      console.log(JSON.stringify({
        inlineCode: collect(tree, "inlineCode").map((node) => node.value),
        inlineMath: collect(tree, "inlineMath").map((node) => node.value),
      }));
    `;

    const output = execFileSync(
      process.execPath,
      ["--import", "tsx", "--input-type=module", "-e", script],
      { cwd: fileURLToPath(new URL("../../", import.meta.url)), encoding: "utf8", timeout: 10_000 },
    );

    expect(JSON.parse(output)).toEqual({ inlineCode: ["export V=$HOME"], inlineMath: [] });
  });
});

describe("remarkMathCompat", () => {
  // @covers AC-UI-MARKDOWN-MATH-001.1, AC-UI-MARKDOWN-MATH-002.2, AC-UI-MARKDOWN-MATH-002.5
  it("keeps valid single-dollar math and original source positions", () => {
    const source = "$100$ and $2x$ and $x$2 and $E = mc^2$";
    const tree = parseWithCompat(source);
    const mathNodes = descendants(tree, "inlineMath");

    expect(mathNodes.map((node) => sourceSlice(node, source))).toEqual([
      "$100$",
      "$2x$",
      "$x$",
      "$E = mc^2$",
    ]);
    expect(mathNodes.map((node) => node.value)).toEqual(["100", "2x", "x", "E = mc^2"]);
    expect(textContent(tree)).toBe("100 and 2x and x2 and E = mc^2");
  });

  // @covers AC-UI-MARKDOWN-MATH-002.1, AC-UI-MARKDOWN-MATH-002.5
  it("keeps a currency range literal at its original source range", () => {
    const source = "Cost: $100 and $200";
    const tree = parseWithCompat(source);
    const textNodes = descendants(tree, "text");

    expect(descendants(tree, "inlineMath")).toHaveLength(0);
    expect(textNodes.map((node) => sourceSlice(node, source)).join("")).toBe(source);
    expect(textNodes.map((node) => node.value).join("")).toBe(source);
  });

  // @covers AC-UI-MARKDOWN-MATH-001.2
  it("promotes a paragraph-only single-line double-dollar node to display math", () => {
    const source = "$$\\frac{a}{b}$$";
    const node = {
      type: "inlineMath",
      value: "\\frac{a}{b}",
      position: { start: { offset: 0 }, end: { offset: source.length } },
    };
    const tree = {
      type: "root",
      children: [{ type: "paragraph", children: [node] }],
    };

    applyCompat(tree, source);

    const display = (tree.children as Array<Record<string, unknown>>)[0];
    expect(display).toMatchObject({
      type: "math",
      position: node.position,
      data: {
        hName: "pre",
        hChildren: [
          {
            type: "element",
            tagName: "code",
            properties: { className: ["language-math", "math-display"] },
          },
        ],
      },
    });
  });

  // @covers AC-UI-MARKDOWN-MATH-002.2
  it("does not change an embedded double-dollar expression", () => {
    const source = "Before $$x$$ after";
    const node = {
      type: "inlineMath",
      value: "x",
      position: { start: { offset: 7 }, end: { offset: 12 } },
    };
    const tree = {
      type: "root",
      children: [
        {
          type: "paragraph",
          children: [
            {
              type: "text",
              value: "Before ",
              position: { start: { offset: 0 }, end: { offset: 7 } },
            },
            node,
            {
              type: "text",
              value: " after",
              position: { start: { offset: 12 }, end: { offset: 18 } },
            },
          ],
        },
      ],
    };

    applyCompat(tree, source);

    expect((tree.children as Array<{ children: unknown[] }>)[0].children[1]).toBe(node);
  });
});

describe("currency rejection line tracking", () => {
  it("keeps formula lines after many price pairs without depending on prior offset counts", () => {
    const count = 64;
    const prices = "That leaves $123.45 and $67. ".repeat(count).trim();
    const source = `Estimate (${prices}\n${"Ordinary prose.\n$2x$ is visible.\n".repeat(count)}).`;
    const tree = parseWithCompat(source);

    expect(descendants(tree, "inlineMath").map((node) => node.value)).toEqual(
      Array(count).fill("2x"),
    );
  });
});
