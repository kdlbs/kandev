type TokenPoint = {
  line: number;
  column: number;
  offset: number;
  _bufferIndex: number;
  _index: number;
};

type MathToken = {
  type: string;
  start: TokenPoint;
  end: TokenPoint;
};

type TokenizerCode = number | null;
type TokenizerState = (code: TokenizerCode) => TokenizerState | undefined;
type MathTokenizerContext = {
  events: Array<[string, MathToken, unknown]>;
  now(): TokenPoint;
  parser: {
    constructs: {
      text: Record<number, MarkdownTextConstruct | MarkdownTextConstruct[] | undefined>;
    };
  };
  previous: TokenizerCode;
  sliceSerialize(token: Pick<MathToken, "start" | "end">): string;
};
type MathTextConstruct = {
  name?: string;
  tokenize: (
    this: MathTokenizerContext,
    effects: unknown,
    ok: TokenizerState,
    nok: TokenizerState,
  ) => TokenizerState | undefined;
};
type MarkdownTextConstruct = MathTextConstruct & {
  previous?: (code: TokenizerCode) => boolean;
};
type MathTokenizerEffects = {
  attempt(
    constructs: MarkdownTextConstruct[],
    ok: TokenizerState,
    nok: TokenizerState,
  ): TokenizerState;
  check(
    constructs: MarkdownTextConstruct[],
    ok: TokenizerState,
    nok: TokenizerState,
  ): TokenizerState;
  consume(code: TokenizerCode): void;
  enter(type: string): MathToken;
  exit(type: string): MathToken;
};
export function configuredTextConstructs(
  context: MathTokenizerContext,
  code: number,
): MarkdownTextConstruct[] {
  const registered = context.parser.constructs.text[code];
  if (!registered) return [];

  const constructs = Array.isArray(registered) ? registered : [registered];
  return constructs.filter(
    (construct) =>
      construct.name !== "mathText" &&
      construct.name !== "attention" &&
      construct.name !== "characterEscape" &&
      construct.name !== "emailAutolink" &&
      (!construct.previous || construct.previous.call(context, context.previous)),
  );
}

function registeredTextConstruct(
  context: MathTokenizerContext,
  code: number,
  name: string,
): MarkdownTextConstruct | undefined {
  const registered = context.parser.constructs.text[code];
  let constructs: MarkdownTextConstruct[];
  if (Array.isArray(registered)) constructs = registered;
  else if (registered) constructs = [registered];
  else constructs = [];
  return constructs.find((construct) => construct.name === name);
}

type ResourceProbeInfo = {
  destination?: MathToken;
  hasTitle: boolean;
};

function resourceProbeInfo(events: MathTokenizerContext["events"]): ResourceProbeInfo {
  let resourceStart = -1;
  for (let index = events.length - 1; index >= 0; index--) {
    const [kind, token] = events[index];
    if (kind === "enter" && token.type === "resource") {
      resourceStart = index;
      break;
    }
  }
  if (resourceStart < 0) return { hasTitle: false };

  let destination: MathToken | undefined;
  let hasTitle = false;
  for (let index = resourceStart + 1; index < events.length; index++) {
    const [kind, token] = events[index];
    if (kind === "exit" && token.type === "resourceDestination") destination = token;
    if (token.type.startsWith("resourceTitle")) hasTitle = true;
  }
  return { destination, hasTitle };
}

const formulaLabelToken =
  /\\(?:[A-Za-z]+)|[A-Za-z](?![A-Za-z])|[^\x00-\x7f]|[0-9_^{}()[\].,+*/-]/uy;

function isFormulaLinkLabel(label: string): boolean {
  const trimmed = label.trim();
  if (trimmed.length === 0 || /\s/u.test(trimmed)) return false;
  let index = 0;
  while (index < trimmed.length) {
    formulaLabelToken.lastIndex = index;
    if (!formulaLabelToken.exec(trimmed)) return false;
    index = formulaLabelToken.lastIndex;
  }
  return true;
}

function hasValidBracesAndCommas(value: string): boolean {
  let braceDepth = 0;
  for (const character of value) {
    if (character === "{") {
      braceDepth++;
    } else if (character === "}") {
      braceDepth--;
      if (braceDepth < 0) return false;
    } else if (character === "," && braceDepth === 0) {
      return false;
    }
  }
  return braceDepth === 0;
}

const texFactorEndpointPattern = /^[\p{L}\p{N}\p{M}\p{S}.+*^_=()\s/{},-]+$/u;

function isTeXFactorEndpoint(endpoint: string): boolean {
  const trimmed = endpoint.trim();
  if (trimmed.length === 0) return false;
  if (/\\[A-Za-z]/u.test(trimmed)) return true;
  if (trimmed.includes("\\")) return false;
  if (trimmed.startsWith("/") || trimmed.endsWith("/")) return false;
  return texFactorEndpointPattern.test(trimmed) && hasValidBracesAndCommas(trimmed);
}

function findIntervalSeparator(body: string): number {
  let depth = 0;
  for (let index = 0; index < body.length; index++) {
    const character = body[index];
    if (character === "\\") {
      index++;
      continue;
    }
    if (character === "{" || character === "(") {
      depth++;
    } else if (character === "}" || character === ")") {
      depth--;
    } else if (depth === 0 && (character === "," || character === ";")) {
      return index;
    }
  }
  return -1;
}

function isTeXFactorDestination(source: string, label: string, hasTitle: boolean): boolean {
  if (hasTitle || !isFormulaLinkLabel(label)) return false;
  const destination = source.endsWith("$") ? source.slice(0, -1) : source;
  if (!destination.endsWith("]")) return false;
  const body = destination.slice(0, -1);
  const separator = findIntervalSeparator(body);
  if (separator <= 0 || separator >= body.length - 1) return false;
  return (
    isTeXFactorEndpoint(body.slice(0, separator)) && isTeXFactorEndpoint(body.slice(separator + 1))
  );
}

export function numericBracketLinkProbe(
  context: MathTokenizerContext,
  setLinkEnd: (
    endOffset: number,
    destinationEndOffset: number | undefined,
    destinationIsTeXFactor: boolean,
  ) => void,
): MarkdownTextConstruct | undefined {
  const labelStart = registeredTextConstruct(context, 91, "labelStartLink");
  const labelEnd = registeredTextConstruct(context, 93, "labelEnd");
  const codeText = registeredTextConstruct(context, 96, "codeText");
  if (!labelStart || !labelEnd || !codeText) return undefined;
  const labelEndConstruct = labelEnd;
  const codeTextConstruct = codeText;

  return {
    name: "numericBracketLinkProbe",
    tokenize(effects, ok, nok) {
      const probeEffects = effects as MathTokenizerEffects;
      let bracketDepth = 1;
      let escapeNext = false;
      let labelText: MathToken | undefined;
      let labelStartPoint: TokenPoint | undefined;
      let labelEndPoint: TokenPoint | undefined;
      const linkEnd: TokenizerState = (code) => {
        const { destination, hasTitle } = resourceProbeInfo(this.events);
        const label =
          labelStartPoint && labelEndPoint
            ? this.sliceSerialize({ start: labelStartPoint, end: labelEndPoint })
            : "";
        setLinkEnd(
          this.now().offset,
          destination?.end.offset,
          destination !== undefined &&
            isTeXFactorDestination(this.sliceSerialize(destination), label, hasTitle),
        );
        return ok(code);
      };
      const tokenizeLabelEnd = (code: TokenizerCode) => {
        const state = labelEndConstruct.tokenize.call(this, effects, linkEnd, nok);
        return state?.(code);
      };

      function consumeLabelCharacter(code: number): void {
        labelText ??= probeEffects.enter("data");
        probeEffects.consume(code);
      }

      const scanLabel = (code: TokenizerCode): TokenizerState | undefined => {
        if (code === null) return nok(code);
        labelStartPoint ??= this.now();
        if (escapeNext) {
          escapeNext = false;
          consumeLabelCharacter(code);
          return scanLabel;
        }
        if (code === 92) {
          escapeNext = true;
          consumeLabelCharacter(code);
          return scanLabel;
        }
        if (code === 96) {
          if (labelText) {
            probeEffects.exit("data");
            labelText = undefined;
          }
          return probeEffects.attempt([codeTextConstruct], scanLabel, () => {
            consumeLabelCharacter(96);
            return scanLabel;
          })(code);
        }
        if (code === 91) {
          bracketDepth++;
          consumeLabelCharacter(code);
          return scanLabel;
        }
        if (code === 93) {
          if (bracketDepth === 1) labelEndPoint = this.now();
          bracketDepth--;
          if (bracketDepth > 0) {
            probeEffects.consume(code);
            return scanLabel;
          }
          if (labelText) probeEffects.exit("data");
          return tokenizeLabelEnd(code);
        }
        consumeLabelCharacter(code);
        return scanLabel;
      };

      return labelStart.tokenize.call(this, effects, scanLabel, nok);
    },
  };
}
