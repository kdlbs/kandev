import type { StoreApi } from "zustand";
import { listTaskSessionMessages } from "@/lib/api/domains/session-api";
import type { Message } from "@/lib/types/http";
import type { AppState } from "@/lib/state/store";
import { compareMessageTimestamps } from "@/lib/state/slices/session/message-timestamp";
import { isWorkspaceRelativePath } from "@/lib/rich-output/validate";
import { defaultSandboxUri, isCanonicalSandboxUri } from "@/lib/rich-output/sandbox-uri";
import { normalizeRichOutput, type RichOutputPresentation } from "@/lib/rich-output/normalize";
import { componentProps } from "@/lib/rich-output/catalog";
import { sandboxPublicationEvidence } from "./assistant-sandbox-publication";

export type SandboxReferenceTarget = {
  path: string;
  repo?: string;
};

export type SandboxReferenceMap = ReadonlyMap<string, SandboxReferenceTarget>;

export type SandboxMessageTarget = Pick<Message, "id" | "session_id" | "turn_id" | "created_at">;

export type AssistantTurnSandboxAnalysis = {
  complete: boolean;
  hydratable: boolean;
  anchorMessageId: string | null;
  map: SandboxReferenceMap;
};

type TurnMessageMeta = {
  historyInitialized?: boolean;
  hasMore?: boolean;
};

type PublishedSandboxEntry = SandboxReferenceTarget & { sandboxUri: string };

type TurnPublication = {
  message: Message;
  entries: PublishedSandboxEntry[];
};

type TurnWindowBase =
  | { status: "complete"; publications: TurnPublication[] }
  | { status: "incomplete"; anchorMessageId: string | null }
  | { status: "invalid" };

const EMPTY_MAP: SandboxReferenceMap = new Map();
const EMPTY_ANALYSIS: AssistantTurnSandboxAnalysis = {
  complete: true,
  hydratable: false,
  anchorMessageId: null,
  map: EMPTY_MAP,
};
const MAX_HYDRATION_PAGES = 10;
const HYDRATION_PAGE_LIMIT = 100;
type HydrationOutcome = "resolved" | "failed" | "stale";
type HydrationEntry = { promise: Promise<HydrationOutcome> };
const inFlightHydrations = new Map<string, HydrationEntry>();
const hydrationGuards = new WeakMap<Promise<HydrationOutcome>, Set<() => boolean>>();
const turnWindowCache = new WeakMap<readonly Message[], Map<string, TurnWindowBase>>();
const turnAnalysisCache = new WeakMap<
  readonly Message[],
  Map<string, AssistantTurnSandboxAnalysis>
>();
const publicationMapCache = new WeakMap<readonly Message[], Map<string, SandboxReferenceMap>>();

type MessageOrder = Pick<Message, "created_at" | "id">;

function compareDurableOrder(left: MessageOrder, right: MessageOrder): number | null {
  const time = compareMessageTimestamps(left.created_at, right.created_at);
  if (time === null) return null;
  if (time !== 0) return time < 0 ? -1 : 1;
  if (left.id === right.id) return 0;
  return left.id < right.id ? -1 : 1;
}

function compareId(left: Message, right: Message): number {
  if (left.id === right.id) return 0;
  return left.id < right.id ? -1 : 1;
}

function sortDurable(messages: readonly Message[]): Message[] {
  return [...messages].sort((left, right) => {
    const time = compareMessageTimestamps(left.created_at, right.created_at);
    if (time !== null && time !== 0) return time;
    return compareId(left, right);
  });
}

function validPublishedTarget(
  pathValue: unknown,
  repoValue: unknown,
): SandboxReferenceTarget | null {
  if (typeof pathValue !== "string" || !isWorkspaceRelativePath(pathValue)) return null;
  if (repoValue === undefined || repoValue === null || repoValue === "") return { path: pathValue };
  if (typeof repoValue !== "string" || !isWorkspaceRelativePath(repoValue)) return null;
  return { path: pathValue, repo: repoValue };
}

function collectPublishedEntries(presentation: RichOutputPresentation): PublishedSandboxEntry[] {
  const elements = presentation.spec.elements as Record<
    string,
    { type?: string; props?: unknown; children?: unknown }
  >;
  const root = presentation.spec.root as string;
  const entries: PublishedSandboxEntry[] = [];
  const seen = new Set<string>();
  const stack = [root];
  while (stack.length > 0) {
    const id = stack.pop();
    if (!id || seen.has(id) || !Object.hasOwn(elements, id)) continue;
    seen.add(id);
    const element = elements[id];
    if (element?.type === "FilePreview") {
      entries.push(...filePreviewEntries(element.props));
    }
    if (Array.isArray(element?.children)) {
      for (const child of element.children) {
        if (typeof child === "string") stack.push(child);
      }
    }
  }
  return entries;
}

function filePreviewEntries(props: unknown): PublishedSandboxEntry[] {
  const parsed = componentProps.FilePreview.safeParse(props);
  if (!parsed.success) return [];
  const target = validPublishedTarget(parsed.data.path, parsed.data.repo);
  if (!target) return [];
  const explicit = parsed.data.sandboxUri;
  if (explicit !== undefined && !isCanonicalSandboxUri(explicit)) return [];
  const sandboxUri = explicit ?? defaultSandboxUri(parsed.data.path);
  if (!sandboxUri || !isCanonicalSandboxUri(sandboxUri)) return [];
  return [{ sandboxUri, ...target }];
}

function publishedEntriesFromToolCall(message: Message): PublishedSandboxEntry[] {
  const evidence = sandboxPublicationEvidence(message);
  if (!evidence) return [];
  const presentation = normalizeRichOutput(evidence.args, evidence.result);
  return presentation ? collectPublishedEntries(presentation) : [];
}

function sameTarget(left: SandboxReferenceTarget, right: SandboxReferenceTarget): boolean {
  return left.path === right.path && (left.repo ?? "") === (right.repo ?? "");
}

function buildPublishedMap(entries: readonly PublishedSandboxEntry[]): SandboxReferenceMap {
  const targets = new Map<string, SandboxReferenceTarget>();
  const conflicted = new Set<string>();
  for (const entry of entries) {
    if (conflicted.has(entry.sandboxUri) || !isCanonicalSandboxUri(entry.sandboxUri)) continue;
    const existing = targets.get(entry.sandboxUri);
    if (!existing) {
      targets.set(entry.sandboxUri, {
        path: entry.path,
        ...(entry.repo ? { repo: entry.repo } : {}),
      });
      continue;
    }
    if (!sameTarget(existing, entry)) {
      targets.delete(entry.sandboxUri);
      conflicted.add(entry.sandboxUri);
    }
  }
  return targets;
}

function isMessageOrderValid(message: Message): boolean {
  return (
    typeof message.id === "string" &&
    message.id.length > 0 &&
    compareDurableOrder(message, message) !== null
  );
}

function sortedSessionMessages(messages: readonly Message[], sessionId: string): Message[] | null {
  const sessionMessages = messages.filter((message) => message.session_id === sessionId);
  const ids = new Set<string>();
  for (const message of sessionMessages) {
    if (!isMessageOrderValid(message) || ids.has(message.id)) return null;
    ids.add(message.id);
  }
  return sortDurable(sessionMessages);
}

function findTurnBounds(sorted: readonly Message[], turnId: string) {
  const first = sorted.findIndex((message) => message.turn_id === turnId);
  if (first === -1) return null;
  let last = first;
  for (let index = sorted.length - 1; index >= first; index -= 1) {
    if (sorted[index].turn_id === turnId) {
      last = index;
      break;
    }
  }
  return { first, last };
}

function isContiguousTurnBlock(
  sorted: readonly Message[],
  turnId: string,
  first: number,
  last: number,
): boolean {
  for (let index = first; index <= last; index += 1) {
    if (sorted[index].turn_id !== turnId) return false;
  }
  return true;
}

function collectTurnPublications(sorted: readonly Message[], turnId: string): TurnPublication[] {
  const publications: TurnPublication[] = [];
  for (const message of sorted) {
    if (message.turn_id !== turnId) continue;
    const entries = publishedEntriesFromToolCall(message);
    if (entries.length > 0) publications.push({ message, entries });
  }
  return publications;
}

function evaluateTurnWindowBase({
  messages,
  sessionId,
  turnId,
  historyComplete,
}: {
  messages: readonly Message[];
  sessionId: string;
  turnId: string;
  historyComplete: boolean;
}): TurnWindowBase {
  const sorted = sortedSessionMessages(messages, sessionId);
  if (!sorted) return { status: "invalid" };
  const bounds = findTurnBounds(sorted, turnId);
  if (!bounds) {
    return historyComplete
      ? { status: "complete", publications: [] }
      : { status: "incomplete", anchorMessageId: sorted[0]?.id ?? null };
  }
  if (!isContiguousTurnBlock(sorted, turnId, bounds.first, bounds.last)) {
    return { status: "invalid" };
  }
  if (bounds.first === 0 && !historyComplete) {
    return { status: "incomplete", anchorMessageId: sorted[0]?.id ?? null };
  }
  return { status: "complete", publications: collectTurnPublications(sorted, turnId) };
}

function cachedTurnWindowBase({
  messages,
  sessionId,
  turnId,
  historyComplete,
}: {
  messages: readonly Message[];
  sessionId: string;
  turnId: string;
  historyComplete: boolean;
}): TurnWindowBase {
  let byKey = turnWindowCache.get(messages);
  if (!byKey) {
    byKey = new Map();
    turnWindowCache.set(messages, byKey);
  }
  const key = `${sessionId}\u0000${turnId}\u0000${historyComplete ? "1" : "0"}`;
  const cached = byKey.get(key);
  if (cached) return cached;
  const evaluated = evaluateTurnWindowBase({ messages, sessionId, turnId, historyComplete });
  byKey.set(key, evaluated);
  return evaluated;
}

function truncationPossible(meta: TurnMessageMeta | undefined): boolean {
  if (!meta) return false;
  return meta.hasMore === true || meta.historyInitialized === false;
}

function cachedAnalysis(
  messages: readonly Message[],
  key: string,
  compute: () => AssistantTurnSandboxAnalysis,
): AssistantTurnSandboxAnalysis {
  let byKey = turnAnalysisCache.get(messages);
  if (!byKey) {
    byKey = new Map();
    turnAnalysisCache.set(messages, byKey);
  }
  const cached = byKey.get(key);
  if (cached) return cached;
  const analysis = compute();
  byKey.set(key, analysis);
  return analysis;
}

function cachedPublicationMap(
  messages: readonly Message[],
  key: string,
  entries: readonly PublishedSandboxEntry[],
): SandboxReferenceMap {
  let byKey = publicationMapCache.get(messages);
  if (!byKey) {
    byKey = new Map();
    publicationMapCache.set(messages, byKey);
  }
  const cached = byKey.get(key);
  if (cached) return cached;
  const map = buildPublishedMap(entries);
  byKey.set(key, map);
  return map;
}

function baseTurnAnalysis(
  base: TurnWindowBase,
  {
    comment,
    messages,
    sessionId,
    turnId,
    historyComplete,
  }: {
    comment: SandboxMessageTarget;
    messages: readonly Message[];
    sessionId: string;
    turnId: string;
    historyComplete: boolean;
  },
): AssistantTurnSandboxAnalysis {
  if (base.status === "invalid") return EMPTY_ANALYSIS;
  if (base.status === "incomplete") {
    return {
      complete: false,
      hydratable: Boolean(base.anchorMessageId),
      anchorMessageId: base.anchorMessageId,
      map: EMPTY_MAP,
    };
  }
  const entries = base.publications.flatMap((publication) => {
    const order = compareDurableOrder(publication.message, comment);
    return order !== null && order < 0 ? publication.entries : [];
  });
  const mapKey = `${sessionId}\u0000${turnId}\u0000${historyComplete ? "1" : "0"}\u0000${
    entries.length
  }`;
  return {
    complete: true,
    hydratable: false,
    anchorMessageId: null,
    map: cachedPublicationMap(messages, mapKey, entries),
  };
}

/** Resolves the earlier same-turn messages that can authorize published names. */
export function analyzeAssistantTurnWindow({
  comment,
  messages,
  meta,
}: {
  comment: SandboxMessageTarget;
  messages: readonly Message[];
  meta?: TurnMessageMeta;
}): AssistantTurnSandboxAnalysis {
  const turnId = comment.turn_id;
  if (!turnId || !comment.session_id || compareDurableOrder(comment, comment) === null) {
    return EMPTY_ANALYSIS;
  }
  const sessionId = comment.session_id;
  const historyComplete = !truncationPossible(meta);
  const key = `${sessionId}\u0000${turnId}\u0000${historyComplete ? "1" : "0"}\u0000${
    comment.created_at
  }\u0000${comment.id}`;
  return cachedAnalysis(messages, key, () => {
    const base = cachedTurnWindowBase({
      messages,
      sessionId,
      turnId,
      historyComplete,
    });
    return baseTurnAnalysis(base, {
      comment,
      messages,
      sessionId,
      turnId,
      historyComplete,
    });
  });
}

function mergeFetchedMessages(
  existing: readonly Message[],
  fetched: readonly Message[],
): Message[] {
  const byId = new Map<string, Message>();
  for (const message of existing) byId.set(message.id, message);
  for (const message of fetched) {
    if (!byId.has(message.id)) byId.set(message.id, message);
  }
  return sortDurable([...byId.values()]);
}

function commitFetchedWindow({
  store,
  sessionId,
  existing,
  fetched,
  hasMore,
  reachedStart,
}: {
  store: StoreApi<AppState>;
  sessionId: string;
  existing: readonly Message[];
  fetched: readonly Message[];
  hasMore: boolean;
  reachedStart: boolean;
}): void {
  const state = store.getState();
  const ordered = sortDurable(fetched);
  const oldestCursor = ordered[0]?.id ?? existing[0]?.id ?? null;
  const meta = {
    hasMore,
    oldestCursor,
    ...(reachedStart ? { historyInitialized: true } : {}),
  };
  if (typeof state.prependMessages === "function") {
    state.prependMessages(sessionId, ordered, meta);
    return;
  }
  if (ordered.length > 0) {
    state.mergeMessages(sessionId, mergeFetchedMessages(existing, ordered));
  }
  if (typeof state.setMessagesMetadata === "function") {
    state.setMessagesMetadata(sessionId, meta);
  }
}

function validateFetchedPage({
  rows,
  sessionId,
  cursor,
}: {
  rows: readonly Message[];
  sessionId: string;
  cursor: Message;
}): Message[] | null {
  if (rows.length > HYDRATION_PAGE_LIMIT) return null;
  const ids = new Set<string>();
  for (const row of rows) {
    if (!row || row.session_id !== sessionId || !isMessageOrderValid(row) || ids.has(row.id)) {
      return null;
    }
    const order = compareDurableOrder(row, cursor);
    if (order === null || order >= 0) return null;
    ids.add(row.id);
  }
  return sortDurable(rows);
}

type OlderTurnPagesResult = {
  fetched: Message[];
  hasMore: boolean;
  reachedStart: boolean;
};

function completedAtStart({
  existing,
  accumulated,
  sessionId,
  turnId,
}: {
  existing: readonly Message[];
  accumulated: readonly Message[];
  sessionId: string;
  turnId: string;
}): OlderTurnPagesResult | null {
  const evaluation = evaluateTurnWindowBase({
    messages: [...existing, ...accumulated],
    sessionId,
    turnId,
    historyComplete: true,
  });
  if (evaluation.status !== "complete") return null;
  return { fetched: [...accumulated], hasMore: false, reachedStart: true };
}

function evaluateFetchedPages({
  existing,
  accumulated,
  sessionId,
  turnId,
  hasMore,
}: {
  existing: readonly Message[];
  accumulated: readonly Message[];
  sessionId: string;
  turnId: string;
  hasMore: boolean;
}): OlderTurnPagesResult | "continue" | null {
  const evaluation = evaluateTurnWindowBase({
    messages: [...existing, ...accumulated],
    sessionId,
    turnId,
    historyComplete: !hasMore,
  });
  if (evaluation.status === "invalid") return null;
  if (!hasMore) {
    return evaluation.status === "complete"
      ? { fetched: [...accumulated], hasMore: false, reachedStart: true }
      : null;
  }
  return evaluation.status === "complete"
    ? { fetched: [...accumulated], hasMore: true, reachedStart: false }
    : "continue";
}

async function fetchOlderTurnPages({
  sessionId,
  comment,
  anchorMessageId,
  existing,
}: {
  sessionId: string;
  comment: SandboxMessageTarget;
  anchorMessageId: string;
  existing: readonly Message[];
}): Promise<OlderTurnPagesResult | null> {
  const turnId = comment.turn_id;
  if (!turnId) return null;
  let cursor = existing.find((message) => message.id === anchorMessageId);
  if (!cursor) return null;
  let accumulated: Message[] = [];
  for (let page = 0; page < MAX_HYDRATION_PAGES; page += 1) {
    const response = await listTaskSessionMessages(sessionId, {
      before: cursor.id,
      limit: HYDRATION_PAGE_LIMIT,
      sort: "desc",
      include_turns: true,
    });
    const rows = response.messages ?? [];
    const hasMore = response.has_more ?? false;
    if (rows.length === 0) {
      if (hasMore) return null;
      return completedAtStart({ existing, accumulated, sessionId, turnId });
    }
    const orderedPage = validateFetchedPage({ rows, sessionId, cursor });
    if (!orderedPage) return null;
    accumulated = [...orderedPage, ...accumulated];
    const outcome = evaluateFetchedPages({
      existing,
      accumulated,
      sessionId,
      turnId,
      hasMore,
    });
    if (outcome !== "continue") return outcome;
    cursor = orderedPage[0];
  }
  return null;
}

async function runHydration({
  sessionId,
  comment,
  anchorMessageId,
  store,
  isCurrent,
}: {
  sessionId: string;
  comment: SandboxMessageTarget;
  anchorMessageId: string;
  store: StoreApi<AppState>;
  isCurrent: () => boolean;
}): Promise<HydrationOutcome> {
  try {
    const existing = store.getState().messages.bySession[sessionId] ?? [];
    const result = await fetchOlderTurnPages({
      sessionId,
      comment,
      anchorMessageId,
      existing,
    });
    if (!isCurrent()) return "stale";
    if (!result) return "failed";
    if (result.fetched.length === 0 && !result.reachedStart) return "failed";
    const finalEvaluation = evaluateTurnWindowBase({
      messages: [...existing, ...result.fetched],
      sessionId,
      turnId: comment.turn_id ?? "",
      historyComplete: result.reachedStart,
    });
    if (finalEvaluation.status !== "complete") return "failed";
    commitFetchedWindow({
      store,
      sessionId,
      existing,
      fetched: result.fetched,
      hasMore: result.hasMore,
      reachedStart: result.reachedStart,
    });
    return "resolved";
  } catch {
    return "failed";
  }
}

/** Fetches older authorized pages until this turn's contiguous boundary is visible. */
export function hydrateAssistantTurnSandboxWindow({
  sessionId,
  comment,
  anchorMessageId,
  store,
  isCurrent = () => true,
}: {
  sessionId: string;
  comment: SandboxMessageTarget;
  anchorMessageId: string;
  store: StoreApi<AppState>;
  isCurrent?: () => boolean;
}): Promise<HydrationOutcome> {
  const key = `${sessionId}\u0000${comment.turn_id ?? ""}\u0000${anchorMessageId}`;
  const existing = inFlightHydrations.get(key);
  if (existing) {
    const previous = existing.promise;
    const guards = hydrationGuards.get(previous);
    guards?.add(isCurrent);
    return previous;
  }
  const guards = new Set<() => boolean>([isCurrent]);
  const promise = runHydration({
    sessionId,
    comment,
    anchorMessageId,
    store,
    isCurrent: () => [...guards].some((guard) => guard()),
  }).finally(() => {
    hydrationGuards.delete(promise);
    if (inFlightHydrations.get(key)?.promise === promise) inFlightHydrations.delete(key);
  });
  hydrationGuards.set(promise, guards);
  inFlightHydrations.set(key, { promise });
  return promise;
}
