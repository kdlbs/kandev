import remarkMath from "remark-math";
import type { Plugin } from "unified";

type MarkdownNode = {
  type: string;
  value?: string;
  children?: MarkdownNode[];
  data?: Record<string, unknown>;
  position?: {
    start?: { offset?: number };
    end?: { offset?: number };
  };
};

import { guardSingleDollarTokenizer, type MathExtension } from "./remark-math-compat-tokenizer";

function sourceSlice(node: MarkdownNode, source: string): string | null {
  const start = node.position?.start?.offset;
  const end = node.position?.end?.offset;
  if (start === undefined || end === undefined) return null;
  return source.slice(start, end);
}

function displayMathNode(node: MarkdownNode): MarkdownNode {
  return {
    type: "math",
    value: node.value,
    position: node.position,
    data: {
      hName: "pre",
      hChildren: [
        {
          type: "element",
          tagName: "code",
          properties: { className: ["language-math", "math-display"] },
          children: [{ type: "text", value: node.value ?? "" }],
        },
      ],
    },
  };
}

function isSingleLineDisplay(node: MarkdownNode, raw: string, parent: MarkdownNode): boolean {
  return (
    node.type === "inlineMath" &&
    parent.type === "paragraph" &&
    parent.children?.length === 1 &&
    raw.startsWith("$$") &&
    raw.endsWith("$$") &&
    !raw.includes("\n")
  );
}

function transformChildren(node: MarkdownNode, source: string): void {
  if (!node.children) return;

  const transformed: MarkdownNode[] = [];
  for (const child of node.children) {
    if (child.type === "paragraph" && child.children?.length === 1) {
      const onlyChild = child.children[0];
      const raw = sourceSlice(onlyChild, source);
      if (raw && isSingleLineDisplay(onlyChild, raw, child)) {
        transformed.push(displayMathNode(onlyChild));
        continue;
      }
    }

    transformChildren(child, source);
    transformed.push(child);
  }
  node.children = transformed;
}

/** Install math with a tokenizer guard that leaves currency candidates to Markdown. */
export const remarkMathCompat: Plugin = function () {
  remarkMath.call(this);
  const data = this.data() as unknown as { micromarkExtensions?: MathExtension[] };
  const extensions = data.micromarkExtensions ?? [];
  const mathExtension = extensions[extensions.length - 1];
  const registeredMathText = mathExtension?.text?.[36];
  const mathText = Array.isArray(registeredMathText)
    ? registeredMathText.find((construct) => construct.name === "mathText")
    : registeredMathText;

  if (!mathText) throw new Error("remark-math did not register its inline tokenizer");
  guardSingleDollarTokenizer(mathText);

  return (tree, file) => transformChildren(tree as unknown as MarkdownNode, file.toString());
};
