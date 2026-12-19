import { parenthesisCharacterReference } from "./remark-math-compat-prose-context";
import {
  cjkLetterPattern,
  codePointCharacter,
  findIntervalSeparator,
  hasAlphabetRun,
  hasLeadingPathSyntax,
  hasValidBracesAndCommas,
  isHighSurrogate,
  isLowSurrogate,
  isProbeFormattingDelimiter,
  isProbeProseCharacter,
  isProbeWhitespace,
  isYearLikeEndpoint,
  precedingProseConnector,
  reportFilenameShapePattern,
} from "./remark-math-compat-link-shape-helpers";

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

type TextConstructProbe = {
  context: MathTokenizerContext;
  effects: MathTokenizerEffects;
  closeData(): void;
  consume(code: TokenizerCode): TokenizerState | undefined;
  code: number;
  construct?: MarkdownTextConstruct;
  onSuccess(nextCode: TokenizerCode, source?: string): TokenizerState | undefined;
  captureSource?: boolean;
};

function scanTextConstruct({
  context,
  effects,
  closeData,
  consume,
  code,
  construct,
  onSuccess,
  captureSource = false,
}: TextConstructProbe): TokenizerState | undefined {
  if (!construct) return consume(code);
  const start = context.now();
  closeData();
  return effects.attempt(
    [construct],
    (nextCode) =>
      onSuccess(
        nextCode,
        captureSource ? context.sliceSerialize({ start, end: context.now() }) : undefined,
      ),
    (nextCode) => consume(nextCode ?? code),
  )(code);
}

function createProbeDataConsumer(
  probeEffects: MathTokenizerEffects,
  nextState: () => TokenizerState,
) {
  let dataToken: MathToken | undefined;
  const closeData = () => {
    if (dataToken) probeEffects.exit("data");
    dataToken = undefined;
  };
  const consume = (code: TokenizerCode): TokenizerState | undefined => {
    dataToken ??= probeEffects.enter("data");
    probeEffects.consume(code);
    return nextState();
  };
  return { closeData, consume };
}

function proseGroupCloseProbe(
  context: MathTokenizerContext,
  initialDepth: number,
  mathTextConstruct?: MarkdownTextConstruct,
): MarkdownTextConstruct {
  const characterEscape = registeredTextConstruct(context, 92, "characterEscape");
  const characterReference = registeredTextConstruct(context, 38, "characterReference");

  return {
    name: "proseGroupCloseProbe",
    tokenize(effects, ok, nok) {
      const probeEffects = effects as MathTokenizerEffects;
      let depth = initialDepth;
      const { closeData, consume } = createProbeDataConsumer(probeEffects, () => scan);
      const success: TokenizerState = (code) => {
        closeData();
        return ok(code);
      };

      const scanParenthesis = (code: number): TokenizerState | undefined => {
        depth += code === 40 ? 1 : -1;
        return depth === 0 ? success(code) : consume(code);
      };

      const constructProbe = { context, effects: probeEffects, closeData, consume };

      const scanCharacterEscape = (code: number): TokenizerState | undefined =>
        scanTextConstruct({
          ...constructProbe,
          code,
          construct: characterEscape,
          onSuccess: (nextCode, escaped) => {
            if (escaped === "\\(") depth++;
            if (escaped === "\\)") {
              depth--;
              if (depth === 0) return success(nextCode);
            }
            return scan(nextCode);
          },
          captureSource: true,
        });

      const scanCharacterReference = (code: number): TokenizerState | undefined => {
        return scanTextConstruct({
          ...constructProbe,
          code,
          construct: characterReference,
          onSuccess: (nextCode, reference) => {
            const decoded = parenthesisCharacterReference(reference ?? "");
            if (decoded === "(") depth++;
            if (decoded === ")") {
              depth--;
              if (depth === 0) return success(nextCode);
            }
            return scan(nextCode);
          },
          captureSource: true,
        });
      };

      const scanMath = (code: number): TokenizerState | undefined =>
        scanTextConstruct({
          ...constructProbe,
          code,
          construct: mathTextConstruct,
          onSuccess: (nextCode) => scan(nextCode),
        });

      const scanMarkdownConstruct = (code: number): TokenizerState | undefined => {
        const constructs = configuredTextConstructs(context, code).filter(
          (construct) => construct.name !== "characterReference",
        );
        if (constructs.length === 0) return consume(code);
        closeData();
        return probeEffects.attempt(constructs, scan, consume)(code);
      };

      function scan(code: TokenizerCode): TokenizerState | undefined {
        if (code === null) {
          closeData();
          return nok(code);
        }
        if (code < 0) {
          return consume(code);
        }
        if (code === 36 && mathTextConstruct) return scanMath(code);
        if (code === 92) return scanCharacterEscape(code);
        if (code === 38) return scanCharacterReference(code);
        if (code === 40 || code === 41) return scanParenthesis(code);
        return scanMarkdownConstruct(code);
      }

      return scan;
    },
  };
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

function stripTeXGroups(value: string): string {
  const removalDelta = new Int32Array(value.length + 1);
  const openBraces: number[] = [];
  for (let index = 0; index < value.length; index++) {
    const character = value[index];
    if (character === "\\") {
      index++;
      continue;
    }
    if (character === "{") {
      openBraces.push(index);
      continue;
    }
    if (character === "}" && openBraces.length > 0) {
      const openIndex = openBraces.pop() ?? index;
      removalDelta[openIndex]++;
      removalDelta[index + 1]--;
    }
  }

  let result = "";
  let removalDepth = 0;
  for (let index = 0; index < value.length; index++) {
    removalDepth += removalDelta[index];
    if (removalDepth === 0) result += value[index];
  }
  return result;
}

function hasTeXCommand(endpoint: string): boolean {
  return /\\[A-Za-z]/u.test(endpoint);
}

function hasSlashWordSegment(endpoint: string): boolean {
  if (hasTeXCommand(endpoint)) return false;
  const withoutGroups = stripTeXGroups(endpoint);
  if (!withoutGroups.includes("/")) return false;
  const letterSegments = withoutGroups.split("/").filter((segment) => /\p{L}/u.test(segment));
  return (
    letterSegments.some((segment) => /^\p{L}{2,}$/u.test(segment)) ||
    (letterSegments.length >= 2 && letterSegments.every((segment) => segment.length >= 2))
  );
}

function hasPathWordText(value: string): boolean {
  if (hasTeXCommand(value)) return false;
  const withoutGroups = stripTeXGroups(value);
  return (
    /[A-Za-z]{3,}/u.test(withoutGroups) || (withoutGroups.match(/[^\x00-\x7f]/gu)?.length ?? 0) >= 2
  );
}

function hasDottedWordSegment(endpoint: string): boolean {
  if (hasTeXCommand(endpoint)) return false;
  return /\p{L}\.[\p{L}\p{N}]|[\p{L}\p{N}]\.\p{L}/u.test(stripTeXGroups(endpoint));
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

function intervalEndpoints(source: string): { left: string; right: string } | undefined {
  const destination = source.endsWith("$") ? source.slice(0, -1) : source;
  if (!destination.endsWith("]")) return undefined;
  const body = destination.slice(0, -1);
  if (hasLeadingPathSyntax(body)) return undefined;
  const separator = findIntervalSeparator(body);
  if (separator <= 0 || separator >= body.length - 1) return undefined;
  return { left: body.slice(0, separator), right: body.slice(separator + 1) };
}

function hasReportFilenameStructure(endpoint: string): boolean {
  const other = stripTeXGroups(endpoint.trim());
  if (!reportFilenameShapePattern.test(other) || /^\p{L}$/u.test(other)) return false;
  if (!/[-_.]/u.test(other)) return true;
  return other.split(/[-_.]/).some((segment) => (segment.match(/\p{L}/gu)?.length ?? 0) >= 2);
}

function hasReportPathEndpoints(slashEndpoint: string, otherEndpoint: string): boolean {
  if (hasTeXCommand(slashEndpoint) || hasTeXCommand(otherEndpoint)) return false;
  const segments = stripTeXGroups(slashEndpoint).split("/");
  const hasDirectory = segments.some((segment) =>
    /^(?=.*\p{L}{2})\p{L}[\p{L}\p{N}]*$/u.test(segment),
  );
  const hasNumericId = segments.some((segment) => /^\d+$/u.test(segment));
  return hasDirectory && hasNumericId && hasReportFilenameStructure(otherEndpoint);
}

function hasReportPathShape(left: string, right: string): boolean {
  return hasReportPathEndpoints(left, right) || hasReportPathEndpoints(right, left);
}

function hasAbbreviatedReportFilename(endpoint: string): boolean {
  if (!hasReportFilenameStructure(endpoint)) return false;
  const other = stripTeXGroups(endpoint.trim());
  if (cjkLetterPattern.test(other)) return true;
  const letters = other.match(/\p{L}/gu) ?? [];
  return letters.length >= 3 && !hasAlphabetRun(letters.join(""));
}

function hasVersionedReportEndpoint(slashEndpoint: string, otherEndpoint: string): boolean {
  if (hasTeXCommand(slashEndpoint) || hasTeXCommand(otherEndpoint)) return false;
  const segments = stripTeXGroups(slashEndpoint).split("/");
  const directory = segments.find((segment) => /^(?=.*\p{L}{2})\p{L}[\p{L}\p{N}]*$/u.test(segment));
  const hasNumericId = segments.some((segment) => /^\d+$/u.test(segment));
  if (!directory || !hasNumericId || !hasAbbreviatedReportFilename(otherEndpoint)) return false;
  const other = stripTeXGroups(otherEndpoint.trim());
  return /\d/u.test(directory) || /[-_]/u.test(other) || cjkLetterPattern.test(other);
}

function hasStandaloneReportEndpoint(
  slashEndpoint: string,
  otherEndpoint: string,
  preferUnversionedReport: boolean,
): boolean {
  if (!hasReportPathEndpoints(slashEndpoint, otherEndpoint)) return false;
  if (hasVersionedReportEndpoint(slashEndpoint, otherEndpoint)) return true;
  return preferUnversionedReport && hasAbbreviatedReportFilename(otherEndpoint);
}

function hasClearPathShape(left: string, right: string, preferUnversionedReport: boolean): boolean {
  return (
    hasDottedWordSegment(left) ||
    hasDottedWordSegment(right) ||
    (isYearLikeEndpoint(left) && (right.includes("/") || hasPathWordText(right))) ||
    hasStandaloneReportEndpoint(left, right, preferUnversionedReport) ||
    hasStandaloneReportEndpoint(right, left, preferUnversionedReport)
  );
}

function hasReportPathDestination(source: string): boolean {
  const endpoints = intervalEndpoints(source);
  return endpoints !== undefined && hasReportPathShape(endpoints.left, endpoints.right);
}

function proseContinuationProbe(): MarkdownTextConstruct {
  return {
    name: "proseContinuationProbe",
    tokenize(effects, ok, nok) {
      const probeEffects = effects as MathTokenizerEffects;
      const { closeData, consume } = createProbeDataConsumer(probeEffects, () => scan);
      let pendingHighSurrogate: number | undefined;
      const success: TokenizerState = (code) => {
        closeData();
        return ok(code);
      };
      const failure: TokenizerState = (code) => {
        closeData();
        return nok(code);
      };
      function scan(code: TokenizerCode): TokenizerState | undefined {
        if (code === null) return failure(code);
        if (pendingHighSurrogate !== undefined) {
          const high = pendingHighSurrogate;
          pendingHighSurrogate = undefined;
          if (!isLowSurrogate(code)) return failure(code);
          const character = String.fromCharCode(high, code);
          return isProbeProseCharacter(character) ? success(code) : failure(code);
        }
        if (isHighSurrogate(code)) {
          pendingHighSurrogate = code;
          return consume(code);
        }
        if (isLowSurrogate(code)) return failure(code);
        if (isProbeWhitespace(code) || isProbeFormattingDelimiter(code)) return consume(code);
        const character = codePointCharacter(code);
        if (character !== undefined && isProbeProseCharacter(character)) return success(code);
        return failure(code);
      }
      return scan;
    },
  };
}

function isTeXFactorDestination(
  source: string,
  hasTitle: boolean,
  hasLinkContext: boolean,
  explicitMathOpener: boolean,
  preferUnversionedReport: boolean,
): boolean {
  if (hasTitle || hasLinkContext) return false;
  const endpoints = intervalEndpoints(source);
  if (!endpoints) return false;
  const { left, right } = endpoints;
  if (hasClearPathShape(left, right, preferUnversionedReport)) return false;
  if (!isTeXFactorEndpoint(left) || !isTeXFactorEndpoint(right)) return false;
  if (hasSlashWordSegment(left) || hasSlashWordSegment(right)) return explicitMathOpener;
  return true;
}

function isTeXFactorResource(
  source: string | undefined,
  hasTitle: boolean,
  hasLinkContext: boolean,
  explicitMathOpener: boolean,
  preferUnversionedReport: boolean,
): boolean {
  return (
    source !== undefined &&
    isTeXFactorDestination(
      source,
      hasTitle,
      hasLinkContext,
      explicitMathOpener,
      preferUnversionedReport,
    )
  );
}

type NumericBracketLabelProbe = {
  context: MathTokenizerContext;
  probeEffects: MathTokenizerEffects;
  labelStart: MarkdownTextConstruct;
  labelEndConstruct: MarkdownTextConstruct;
  codeTextConstruct: MarkdownTextConstruct;
  linkEnd: TokenizerState;
  nok: TokenizerState;
};

function scanNumericBracketLabel({
  context,
  probeEffects,
  labelStart,
  labelEndConstruct,
  codeTextConstruct,
  linkEnd,
  nok,
}: NumericBracketLabelProbe): TokenizerState | undefined {
  let bracketDepth = 1;
  let escapeNext = false;
  let labelText: MathToken | undefined;
  const tokenizeLabelEnd = (code: TokenizerCode) => {
    const state = labelEndConstruct.tokenize.call(context, probeEffects, linkEnd, nok);
    return state?.(code);
  };
  const consumeLabelCharacter = (code: number): void => {
    labelText ??= probeEffects.enter("data");
    probeEffects.consume(code);
  };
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
  return labelStart.tokenize.call(context, probeEffects, scanLabel, nok);
}

type NumericBracketProbeOptions = {
  openingOffset: number;
  proseDepth: number;
  mathTextConstruct: MarkdownTextConstruct | undefined;
  explicitMathOpener: boolean;
};

export function numericBracketLinkProbe(
  context: MathTokenizerContext,
  { openingOffset, proseDepth, mathTextConstruct, explicitMathOpener }: NumericBracketProbeOptions,
  setLinkEnd: (
    endOffset: number,
    destinationEndOffset: number | undefined,
    hasOuterProseClose: boolean,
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
      const linkEnd: TokenizerState = (code) => {
        const endOffset = this.now().offset;
        const { destination, hasTitle } = resourceProbeInfo(this.events);
        const destinationEndOffset = destination?.end.offset;
        const destinationSource = destination ? this.sliceSerialize(destination) : undefined;
        const reportPathDestination =
          destinationSource !== undefined && hasReportPathDestination(destinationSource);
        const preferUnversionedReport =
          precedingProseConnector(context.events, openingOffset, (token) =>
            context.sliceSerialize(token),
          ) === "or";
        const finish = (nextCode: TokenizerCode, hasLinkContext: boolean) => {
          const destinationIsTeXFactor = isTeXFactorResource(
            destinationSource,
            hasTitle,
            hasLinkContext,
            explicitMathOpener,
            preferUnversionedReport,
          );
          setLinkEnd(endOffset, destinationEndOffset, hasLinkContext, destinationIsTeXFactor);
          return ok(nextCode);
        };
        if (proseDepth <= 0 || code === null) return finish(code, false);
        const closeProbe = proseGroupCloseProbe(context, proseDepth, mathTextConstruct);
        const continuationProbe = proseContinuationProbe();
        return probeEffects.check(
          [closeProbe],
          (nextCode) => finish(nextCode, true),
          (nextCode) =>
            probeEffects.check(
              [continuationProbe],
              (continuationCode) => finish(continuationCode, reportPathDestination),
              (continuationCode) => finish(continuationCode, false),
            )(nextCode),
        )(code);
      };
      return scanNumericBracketLabel({
        context: this,
        probeEffects,
        labelStart,
        labelEndConstruct,
        codeTextConstruct,
        linkEnd,
        nok,
      });
    },
  };
}
