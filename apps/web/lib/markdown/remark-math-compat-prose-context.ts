type SourceToken = {
  type: string;
  start: { offset: number };
  end: { offset: number };
};

type ProseContext<Token extends SourceToken> = {
  events: Array<[string, Token, unknown]>;
  sliceSerialize(token: Pick<Token, "start" | "end">): string;
};

function isPriorProseToken(kind: string, token: SourceToken, beforeOffset: number): boolean {
  return (
    kind === "enter" &&
    (token.type === "data" ||
      token.type === "characterEscape" ||
      token.type === "characterReference") &&
    token.start.offset < beforeOffset &&
    token.end.offset <= beforeOffset
  );
}

function advanceEscapedParenthesis(source: string, depth: number): number {
  if (source === "\\(") return depth + 1;
  if (source === "\\)" && depth > 0) return depth - 1;
  return depth;
}

function advanceParenthesisDepth(source: string, depth: number, tokenType: string): number {
  if (tokenType === "characterEscape") return advanceEscapedParenthesis(source, depth);
  if (tokenType === "characterReference") {
    const character = parenthesisCharacterReference(source);
    return advanceParenthesisCharacter(character, depth);
  }

  let escaped = false;
  for (const character of source) {
    if (escaped) {
      escaped = false;
    } else if (character === "\\") {
      escaped = true;
    } else if (character === "(") {
      depth++;
    } else if (character === ")" && depth > 0) {
      depth--;
    }
  }
  return depth;
}

export function parenthesisCharacterReference(source: string): string | undefined {
  if (source === "&lpar;") return "(";
  if (source === "&rpar;") return ")";

  const numeric = source.match(/^&#(?:([0-9]+)|[xX]([0-9a-fA-F]+));$/u);
  if (!numeric) return undefined;

  const codePoint = Number.parseInt(numeric[1] ?? numeric[2], numeric[1] ? 10 : 16);
  if (codePoint === 40) return "(";
  if (codePoint === 41) return ")";
  return undefined;
}

function advanceParenthesisCharacter(character: string | undefined, depth: number): number {
  if (character === "(") return depth + 1;
  if (character === ")" && depth > 0) return depth - 1;
  return depth;
}

export function unmatchedProseParenthesisDepth<Token extends SourceToken>(
  context: ProseContext<Token>,
  beforeOffset: number,
): number {
  const seen = new Set<string>();
  let depth = 0;

  for (const [kind, token] of context.events) {
    if (!isPriorProseToken(kind, token, beforeOffset)) continue;

    const range = `${token.start.offset}:${token.end.offset}`;
    if (seen.has(range)) continue;
    seen.add(range);
    depth = advanceParenthesisDepth(context.sliceSerialize(token), depth, token.type);
  }

  return depth;
}
