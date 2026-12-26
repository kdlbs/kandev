/** Custom element name for a plain-text file path detected in Markdown. */
export const FILE_PATH_ELEMENT = "kandev-file-path";

export type PathTextPart = { kind: "text" | "path"; value: string };

// A candidate starts at a boundary and has no empty segment, so URLs (`https://a/b`) never match.
const PATH_PATTERN = /(^|[\s(["'])(\/?[^\s`/(["'][^\s`/]*(?:\/[^\s`/]+)*)/g;
// Relative candidates need a file extension, which keeps prose like `and/or` out.
const FILE_EXTENSION = /\.[A-Za-z0-9]{1,8}$/;
// A bare filename needs a longer stem, which keeps `e.g` and `1.2` out.
const BARE_FILENAME = /^.{2,}\.[A-Za-z][A-Za-z0-9]{0,7}$/;
const TRAILING_PUNCTUATION = /[,.;:!?)\]'"]+$/;
const LOCATION_SUFFIX = /^(.+?):(\d+)(?::(\d+))?$/;

function isPathCandidate(path: string): boolean {
  if (path.startsWith("/")) return path.includes("/", 1);
  const name = parseLocationSuffix(path).path;
  return (name.includes("/") ? FILE_EXTENSION : BARE_FILENAME).test(name);
}

/** Splits text into plain text and file-path candidates. */
export function splitPathTokens(text: string): PathTextPart[] {
  const parts: PathTextPart[] = [];
  let cursor = 0;
  for (const match of text.matchAll(PATH_PATTERN)) {
    const path = match[2].replace(TRAILING_PUNCTUATION, "");
    if (!isPathCandidate(path)) continue;
    const start = (match.index ?? 0) + match[1].length;
    // A slash after the match marks a directory or a URL scheme.
    if (text[(match.index ?? 0) + match[0].length] === "/") continue;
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

type MdastPosition = {
  start: { offset?: number; line?: number; column?: number };
  end: { offset?: number; line?: number; column?: number };
};

type MdastNode = {
  type: string;
  value?: string;
  data?: object;
  position?: MdastPosition;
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

function slicePosition(
  baseOffset: number | undefined,
  start: number,
  end: number,
): MdastPosition | undefined {
  if (baseOffset === undefined) return undefined;
  return {
    start: { offset: baseOffset + start },
    end: { offset: baseOffset + end },
  };
}

function wrapPathText(node: MdastNode): MdastNode[] {
  const value = node.value ?? "";
  const parts = splitPathTokens(value);
  if (!parts.some((part) => part.kind === "path")) return [node];
  const baseOffset = node.position?.start.offset;
  let offset = 0;
  return parts.map((part) => {
    const start = offset;
    const end = start + part.value.length;
    offset = end;
    const position = slicePosition(baseOffset, start, end);
    if (part.kind === "text") {
      return position
        ? { type: "text", value: part.value, position }
        : { type: "text", value: part.value };
    }
    const textChild: MdastNode = position
      ? { type: "text", value: part.value, position }
      : { type: "text", value: part.value };
    return {
      type: "kandevFilePath",
      data: { hName: FILE_PATH_ELEMENT },
      ...(position ? { position } : {}),
      children: [textChild],
    };
  });
}

function visitChildren(node: MdastNode): void {
  if (!node.children || OPAQUE_NODE_TYPES.has(node.type)) return;
  node.children = node.children.flatMap((child) => {
    if (child.type === "text") return wrapPathText(child);
    visitChildren(child);
    return [child];
  });
}

/** Remark plugin wrapping plain-text file paths in a `kandev-file-path` element. */
export function remarkFilePathReferences() {
  return (tree: MdastNode) => visitChildren(tree);
}
