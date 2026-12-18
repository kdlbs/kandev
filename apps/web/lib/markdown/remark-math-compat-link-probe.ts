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

export function numericBracketLinkProbe(
  context: MathTokenizerContext,
  setLinkEnd: (endOffset: number) => void,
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
      const linkEnd: TokenizerState = (code) => {
        setLinkEnd(this.now().offset);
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
