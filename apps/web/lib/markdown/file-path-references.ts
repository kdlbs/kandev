/** Custom element name for a plain-text absolute path detected in Markdown. */
export const FILE_PATH_ELEMENT = "kandev-file-path";

export type PathTextPart = { kind: "text" | "path"; value: string };

// A candidate starts at a boundary, so URLs (`https://a/b`) and words (`and/or`) never match.
const ABSOLUTE_PATH_PATTERN = /(^|[\s(["'])(\/[^\s`/]+(?:\/[^\s`/]+)+)/g;
const TRAILING_PUNCTUATION = /[,.;:!?)\]'"]+$/;
const LOCATION_SUFFIX = /^(.+?):(\d+)(?::(\d+))?$/;

/** Splits text into plain text and absolute-path candidates. */
export function splitAbsolutePathTokens(text: string): PathTextPart[] {
  const parts: PathTextPart[] = [];
  let cursor = 0;
  for (const match of text.matchAll(ABSOLUTE_PATH_PATTERN)) {
    const path = match[2].replace(TRAILING_PUNCTUATION, "");
    if (!path.includes("/", 1)) continue;
    const start = (match.index ?? 0) + match[1].length;
    // A trailing slash marks a directory.
    if (text[start + path.length] === "/") continue;
    if (start > cursor) parts.push({ kind: "text", value: text.slice(cursor, start) });
    parts.push({ kind: "path", value: path });
    cursor = start + path.length;
  }
  if (cursor < text.length) parts.push({ kind: "text", value: text.slice(cursor) });
  return parts;
}

/** Splits a positive `:line[:column]` suffix from a path reference. */
export function parseLocationSuffix(reference: string): {
  path: string;
  line: number;
  column: number;
} {
  const match = LOCATION_SUFFIX.exec(reference);
  const line = match ? Number(match[2]) : 0;
  if (!match || line <= 0) return { path: reference, line: 0, column: 0 };
  const column = Number(match[3] ?? 0);
  return { path: match[1], line, column: column > 0 ? column : 0 };
}

type MdastNode = {
  type: string;
  value?: string;
  data?: Record<string, unknown>;
  children?: MdastNode[];
};

const OPAQUE_NODE_TYPES = new Set([
  "link",
  "linkReference",
  "inlineCode",
  "code",
  "html",
  "definition",
  "math",
  "inlineMath",
]);

function wrapPathText(node: MdastNode): MdastNode[] {
  const parts = splitAbsolutePathTokens(node.value ?? "");
  if (!parts.some((part) => part.kind === "path")) return [node];
  return parts.map((part) =>
    part.kind === "text"
      ? { type: "text", value: part.value }
      : {
          type: "kandevFilePath",
          data: { hName: FILE_PATH_ELEMENT },
          children: [{ type: "text", value: part.value }],
        },
  );
}

function visitChildren(node: MdastNode): void {
  if (!node.children || OPAQUE_NODE_TYPES.has(node.type)) return;
  node.children = node.children.flatMap((child) => {
    if (child.type === "text") return wrapPathText(child);
    visitChildren(child);
    return [child];
  });
}

/** Remark plugin wrapping plain-text absolute paths in a `kandev-file-path` element. */
export function remarkFilePathReferences() {
  return (tree: MdastNode) => visitChildren(tree);
}
