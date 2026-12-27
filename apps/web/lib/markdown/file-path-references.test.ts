import { describe, expect, it } from "vitest";
import { unified } from "unified";
import remarkParse from "remark-parse";
import remarkGfm from "remark-gfm";
import {
  FILE_PATH_ELEMENT,
  parseLocationSuffix,
  remarkFilePathReferences,
  splitPathTokens,
} from "./file-path-references";

const ADR_PATH =
  "/var/lib/kandev/tasks/8ed7efd9/20b7f7f4/catalog/docs/adr/0067-autocomplete-texts.md";

function candidates(text: string): string[] {
  return splitPathTokens(text).flatMap((part) => (part.kind === "path" ? [part.value] : []));
}

describe("splitPathTokens", () => {
  it("keeps trailing sentence punctuation outside the path", () => {
    const parts = splitPathTokens(`ADR draft: ${ADR_PATH}, status Proposed.`);
    expect(parts).toEqual([
      { kind: "text", value: "ADR draft: " },
      { kind: "path", value: ADR_PATH },
      { kind: "text", value: ", status Proposed." },
    ]);
  });

  it.each([
    [`(${ADR_PATH})`, ADR_PATH],
    [`"${ADR_PATH}"`, ADR_PATH],
    [`${ADR_PATH}.`, ADR_PATH],
    [`/repo/src/app.ts:42:7;`, "/repo/src/app.ts:42:7"],
    ["a relative docs/adr/README.md path", "docs/adr/README.md"],
    ["see ./src/app.ts:12.", "./src/app.ts:12"],
    ["(data/playlist-themes/HANDOFF.md)", "data/playlist-themes/HANDOFF.md"],
    ["Read README.md first", "README.md"],
    ["see package.json, then stop", "package.json"],
    ["fixed in README.md:12.", "README.md:12"],
  ])("detects the path in %s", (text, expected) => {
    expect(candidates(text)).toEqual([expected]);
  });

  it.each([
    "see https://example.com/a/b.md for details",
    "and/or the other",
    "a relative docs/adr/ directory",
    "km/h and TCP/IP",
    "see http://localhost:3000/app/main.js",
    "the root / only",
    "/single",
    "the /var/lib/docs/ directory",
    "tools, e.g. a linter, i.e. eslint",
    "version 1.2.3 took 3.14s",
    "app.main://callback",
  ])("ignores %s", (text) => {
    expect(candidates(text)).toEqual([]);
  });

  it("returns the whole string as text when nothing matches", () => {
    expect(splitPathTokens("plain words")).toEqual([{ kind: "text", value: "plain words" }]);
  });
});

describe("parseLocationSuffix", () => {
  it.each([
    ["/a/b.ts", { path: "/a/b.ts", line: 0, column: 0 }],
    ["/a/b.ts:42", { path: "/a/b.ts", line: 42, column: 0 }],
    ["/a/b.ts:42:7", { path: "/a/b.ts", line: 42, column: 7 }],
    ["/a/b.ts:0", { path: "/a/b.ts:0", line: 0, column: 0 }],
    ["/a/notes:x", { path: "/a/notes:x", line: 0, column: 0 }],
  ])("parses %s", (input, expected) => {
    expect(parseLocationSuffix(input)).toEqual(expected);
  });
});

type Node = { type: string; value?: string; data?: { hName?: string }; children?: Node[] };

function transform(markdown: string): Node {
  const processor = unified().use(remarkParse).use(remarkGfm).use(remarkFilePathReferences);
  return processor.runSync(processor.parse(markdown)) as Node;
}

function collectWrapped(node: Node, out: string[] = []): string[] {
  if (node.data?.hName === FILE_PATH_ELEMENT) {
    out.push((node.children ?? []).map((child) => child.value ?? "").join(""));
  }
  for (const child of node.children ?? []) collectWrapped(child, out);
  return out;
}

describe("remarkFilePathReferences", () => {
  it("wraps plain-text absolute paths and keeps the surrounding text", () => {
    const tree = transform(`ADR draft: ${ADR_PATH}, status Proposed`);
    expect(collectWrapped(tree)).toEqual([ADR_PATH]);
  });

  it("wraps paths in list items and emphasis", () => {
    const tree = transform(`- see *${ADR_PATH}*\n- and /repo/src/a.ts`);
    expect(collectWrapped(tree)).toEqual([ADR_PATH, "/repo/src/a.ts"]);
  });

  it("leaves link text, inline code and fenced code alone", () => {
    const tree = transform(
      `[${ADR_PATH}](${ADR_PATH}) and \`${ADR_PATH}\`\n\n\`\`\`\n${ADR_PATH}\n\`\`\``,
    );
    expect(collectWrapped(tree)).toEqual([]);
  });

  it("leaves GFM autolinked URLs alone", () => {
    expect(collectWrapped(transform("see https://example.com/a/b.md"))).toEqual([]);
  });

  it("preserves sliced position offsets on split text and path nodes", () => {
    const source = `ADR draft: ${ADR_PATH}, status Proposed`;
    const tree = transform(source);
    const paragraph = tree.children![0];
    const children = paragraph.children as Array<
      Node & { position?: { start: { offset?: number }; end: { offset?: number } } }
    >;
    expect(children).toHaveLength(3);
    for (const child of children) {
      const text = child.value ?? (child.children ?? []).map((c) => c.value ?? "").join("");
      expect(child.position?.start.offset).toBeDefined();
      expect(source.slice(child.position!.start.offset, child.position!.end.offset)).toBe(text);
    }
  });
});
