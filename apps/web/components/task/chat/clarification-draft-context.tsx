import {
  createContext,
  useContext,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type Dispatch,
  type ReactNode,
  type SetStateAction,
} from "react";
import type { ClarificationAnswer, ClarificationAnswerAnnotation, Message } from "@/lib/types/http";
import { useOptionalAppStore, useOptionalAppStoreApi } from "@/components/state-provider";
import {
  answerDraftGeneration,
  answerDraftIdentity,
  canRetainAnswerDrafts,
  answerDraftRevision,
  dismissAnswerDraftPanel,
  hasStartedAnswerDraft,
  isAnswerDraftPanelVisible,
  registerVisibleAnswerDraftPanel,
  readAnswerDraft,
  retireAnswerDraft,
  subscribeAnswerDrafts,
  writeAnswerDraft,
  type AnswerDraftAuth,
  type RetainedAnswerDraft,
} from "@/lib/clarification/answer-draft-cache";
import { findSupersededPendingClarificationGroups } from "@/lib/utils/pending-clarification";
import {
  emptyClarificationPanelSizes,
  isEmptyClarificationPanelSizes,
  type ClarificationPanelSize,
  type ClarificationPanelSizes,
} from "@/hooks/use-resizable-clarification-overlay";
import { hasAnswerAttachmentDraft } from "./use-clarification-answer-attachments";

export type ClarificationDraftQuestion = {
  id: string;
  optionIds: readonly string[];
};

export type ClarificationDraftOptions = {
  questions?: readonly ClarificationDraftQuestion[];
  /** Total questions announced by the bundle metadata. */
  questionTotal?: number;
  /** Only active pending forms use the shared navigation cache. */
  mode?: "active" | "late";
  /** Late forms opened from a transcript retain their unfinished answers. */
  retainLateDraft?: boolean;
  /** The selected retained bundle currently occupies the task question panel. */
  retainedInPanel?: boolean;
};

type ClarificationPanelSizeCache = Map<string, ClarificationPanelSizes>;
const MAX_CACHED_CLARIFICATION_SIZES = 8;
const EMPTY_AUTH: AnswerDraftAuth = { mode: "disabled", authenticated: true, user: null };
const ResizeContext = createContext<ClarificationPanelSizeCache | null>(null);
const DraftContext = createContext<DraftContextValue | null>(null);

type DraftContextValue = {
  /** Application-store owner, or a page-local owner when no store is mounted. */
  owner: object;
  taskId: string | null;
  generation: number;
  retain: boolean;
};

// The task page supplies task identity and local panel sizes. Answer retention
// belongs to the application store (see the answer-draft ownership decision), so
// navigation and provider unmounts keep unfinished answers.
export function ClarificationDraftProvider({
  children,
  taskId,
}: {
  children: ReactNode;
  taskId: string | null;
}) {
  const store = useOptionalAppStoreApi();
  const [pageOwner] = useState<object>(() => ({}));
  const auth = useOptionalAppStore((state) => state.auth, EMPTY_AUTH);
  const [sizes, setSizes] = useState(() => ({
    taskId,
    cache: new Map<string, ClarificationPanelSizes>(),
  }));
  if (sizes.taskId !== taskId) {
    setSizes({ taskId, cache: new Map<string, ClarificationPanelSizes>() });
  }
  const owner = store ?? pageOwner;
  const generation = store ? answerDraftGeneration(store) : 0;
  const retain = canRetainAnswerDrafts(auth);
  const draftContext = useMemo(
    () => ({ owner, taskId, generation, retain }),
    [owner, taskId, generation, retain],
  );
  return (
    <DraftContext.Provider value={draftContext}>
      <ResizeContext.Provider value={sizes.cache}>{children}</ResizeContext.Provider>
    </DraftContext.Provider>
  );
}

export function useClarificationResizeState(bundleKey: string | null) {
  const cache = useContext(ResizeContext);
  const [sizes, setSizes] = useState<ClarificationPanelSizes>(
    () => (bundleKey ? cache?.get(bundleKey) : undefined) ?? emptyClarificationPanelSizes(),
  );
  const lastBundleKey = useRef(bundleKey);

  useLayoutEffect(() => {
    if (lastBundleKey.current !== bundleKey) {
      lastBundleKey.current = bundleKey;
      setSizes((bundleKey ? cache?.get(bundleKey) : undefined) ?? emptyClarificationPanelSizes());
      return;
    }
    if (!cache || !bundleKey) return;
    cache.delete(bundleKey);
    if (isEmptyClarificationPanelSizes(sizes)) return;
    cache.set(bundleKey, sizes);
    while (cache.size > MAX_CACHED_CLARIFICATION_SIZES) {
      cache.delete(cache.keys().next().value!);
    }
  }, [bundleKey, cache, sizes]);

  const setDesktopSize: Dispatch<SetStateAction<ClarificationPanelSize>> = useCallback((value) => {
    setSizes((current) => ({
      ...current,
      desktop: typeof value === "function" ? value(current.desktop) : value,
    }));
  }, []);
  const setPhoneSize: Dispatch<SetStateAction<ClarificationPanelSize>> = useCallback((value) => {
    setSizes((current) => ({
      ...current,
      phone: typeof value === "function" ? value(current.phone) : value,
    }));
  }, []);

  return {
    desktop: sizes.desktop,
    phone: sizes.phone,
    setDesktopSize,
    setPhoneSize,
  };
}

function clampIndex(index: number, questionCount: number): number {
  if (questionCount <= 0) return 0;
  return Math.max(0, Math.min(index, questionCount - 1));
}

// Until every announced question has arrived, answers for questions that are
// not in the current message list are retained. They restore once the bundle
// is complete instead of being filtered out and written back to the cache.
function isBundleComplete(
  questions: readonly ClarificationDraftQuestion[],
  questionTotal: number | undefined,
): boolean {
  return questionTotal === undefined || questions.length >= questionTotal;
}

function bundleLength(
  questions: readonly ClarificationDraftQuestion[],
  questionTotal: number | undefined,
): number {
  return Math.max(questions.length, questionTotal ?? 0);
}

function restoreAnswers(
  answers: readonly ClarificationAnswer[],
  questions: readonly ClarificationDraftQuestion[],
  complete: boolean,
): readonly ClarificationAnswer[] {
  const optionIdsByQuestion = new Map(
    questions.map((question) => [question.id, question.optionIds]),
  );
  return answers.filter((answer) => {
    const optionIds = optionIdsByQuestion.get(answer.question_id);
    if (!optionIds) return !complete;
    return (answer.selected_options ?? []).every((optionId) => optionIds.includes(optionId));
  });
}

function restoreCustomDrafts<T>(
  customDrafts: Record<string, T>,
  questions: readonly ClarificationDraftQuestion[],
  complete: boolean,
): Record<string, T> {
  const questionIds = new Set(questions.map((question) => question.id));
  const restored: Record<string, T> = {};
  for (const [questionId, value] of Object.entries(customDrafts)) {
    if (questionIds.has(questionId) || !complete) restored[questionId] = value;
  }
  return restored;
}

function restoreDraft(
  draft: RetainedAnswerDraft,
  questions: readonly ClarificationDraftQuestion[] | undefined,
  questionTotal: number | undefined,
): RetainedAnswerDraft {
  if (!questions) return draft;
  const complete = isBundleComplete(questions, questionTotal);
  return {
    customDrafts: restoreCustomDrafts(draft.customDrafts, questions, complete),
    annotations: restoreCustomDrafts(draft.annotations ?? {}, questions, complete),
    answers: restoreAnswers(draft.answers, questions, complete),
    activeIndex: clampIndex(
      draft.activeIndex,
      complete ? questions.length : bundleLength(questions, questionTotal),
    ),
  };
}

type DraftAnnotations = Record<string, readonly ClarificationAnswerAnnotation[]>;

type DraftState = {
  scopeKey: string | null;
  generation: number;
  /** True once the form has taken over the restored answers. */
  consumedAnswers: boolean;
  customDrafts: Record<string, string>;
  annotations: DraftAnnotations;
  activeIndex: number;
  pendingAnswers: readonly ClarificationAnswer[];
  /** Answers captured from the previous form identity, ignored for persistence. */
  staleAnswers: Record<string, ClarificationAnswer> | null;
  panelDismissed: boolean;
};

function draftStateFor(
  scopeKey: string | null,
  generation: number,
  restored: RetainedAnswerDraft | undefined,
  answers: Record<string, ClarificationAnswer>,
  panelDismissed: boolean,
): DraftState {
  return {
    scopeKey,
    generation,
    consumedAnswers: false,
    customDrafts: restored?.customDrafts ?? {},
    annotations: restored?.annotations ?? {},
    activeIndex: restored?.activeIndex ?? 0,
    pendingAnswers: restored?.answers ?? [],
    staleAnswers: answers,
    panelDismissed: panelDismissed || Boolean(restored?.panelDismissed),
  };
}

function nextDraftState(
  state: DraftState,
  scope: {
    scopeKey: string | null;
    generation: number;
    restored: RetainedAnswerDraft | undefined;
    answers: Record<string, ClarificationAnswer>;
    panelDismissed: boolean;
  },
): DraftState | null {
  // A scope or authority-generation change quarantines the current answer map
  // and starts the form empty. The overlay clears the group's answers so a
  // fresh interaction can still be retained under the new generation.
  if (state.scopeKey !== scope.scopeKey || state.generation !== scope.generation) {
    return draftStateFor(
      scope.scopeKey,
      scope.generation,
      scope.restored,
      scope.answers,
      scope.panelDismissed,
    );
  }
  return null;
}

function visibleDraft(
  state: DraftState,
  questions: readonly ClarificationDraftQuestion[] | undefined,
  questionTotal: number | undefined,
): { customDrafts: Record<string, string>; annotations: DraftAnnotations; activeIndex: number } {
  if (!questions) {
    return {
      customDrafts: state.customDrafts,
      annotations: state.annotations,
      activeIndex: state.activeIndex,
    };
  }
  const complete = isBundleComplete(questions, questionTotal);
  return {
    customDrafts: complete
      ? restoreCustomDrafts(state.customDrafts, questions, true)
      : state.customDrafts,
    annotations: complete
      ? restoreCustomDrafts(state.annotations, questions, true)
      : state.annotations,
    activeIndex: clampIndex(
      state.activeIndex,
      complete ? questions.length : bundleLength(questions, questionTotal),
    ),
  };
}

function liveAnswersConsumed(
  state: DraftState,
  answers: Record<string, ClarificationAnswer>,
): boolean {
  if (state.consumedAnswers) return true;
  return state.staleAnswers !== answers && Object.keys(answers).length > 0;
}

function persistedAnswers(
  state: DraftState,
  answers: Record<string, ClarificationAnswer>,
  consumedAnswers: boolean,
  questions: readonly ClarificationDraftQuestion[] | undefined,
  questionTotal: number | undefined,
): readonly ClarificationAnswer[] {
  const liveAnswers = Object.values(answers);
  let base: readonly ClarificationAnswer[];
  if (state.staleAnswers !== answers && liveAnswers.length > 0) {
    base = liveAnswers;
  } else {
    base = consumedAnswers ? [] : state.pendingAnswers;
  }
  if (!questions || isBundleComplete(questions, questionTotal)) return base;
  const known = new Set(questions.map((question) => question.id));
  const retained = state.pendingAnswers.filter(
    (answer) =>
      !known.has(answer.question_id) &&
      !base.some((candidate) => candidate.question_id === answer.question_id),
  );
  return retained.length > 0 ? [...base, ...retained] : base;
}

function hasAnnotations(annotations: DraftAnnotations): boolean {
  return Object.values(annotations).some((list) => list.length > 0);
}

function hasMeaningfulCustomText(customDrafts: Record<string, string>): boolean {
  return Object.values(customDrafts).some((text) => text.trim().length > 0);
}

function draftWriteContext(
  context: DraftContextValue | null,
  bundleKey: string | null,
  mode: "active" | "late" | undefined,
  retainLateDraft: boolean,
) {
  const identity =
    context?.taskId &&
    bundleKey &&
    context.retain &&
    ((mode ?? "active") === "active" || retainLateDraft)
      ? answerDraftIdentity(context.taskId, bundleKey)
      : null;
  return {
    identity,
    // Without a task provider the form keeps today's component-local lifetime:
    // a bundle change still resets the visible draft.
    scopeKey: identity ?? (bundleKey ? `local:${bundleKey}` : null),
    owner: context?.owner ?? null,
    generation: context?.generation ?? 0,
  };
}

export function useClarificationDraft(
  bundleKey: string | null,
  answers: Record<string, ClarificationAnswer>,
  settled: boolean,
  options?: ClarificationDraftOptions,
) {
  const context = useContext(DraftContext);
  const questions = options?.questions;
  const questionTotal = options?.questionTotal;
  const { identity, scopeKey, owner, generation } = draftWriteContext(
    context,
    bundleKey,
    options?.mode,
    options?.retainLateDraft ?? false,
  );
  const saved = useMemo(
    () => (identity && owner ? readAnswerDraft(owner, identity) : undefined),
    [identity, owner, generation],
  );
  const restored = useMemo(
    () => (saved ? restoreDraft(saved, questions, questionTotal) : undefined),
    [saved, questions, questionTotal],
  );
  const dismissPanelOnMount = options?.mode === "late" && !options.retainedInPanel;
  const scope = { scopeKey, generation, restored, answers, panelDismissed: dismissPanelOnMount };
  const [state, setState] = useScopedDraftState(scope);
  const setters = useDraftSetters(setState);
  const visible = useDraftPersistence({
    state,
    setState,
    identity,
    owner,
    generation,
    settled,
    answers,
    questions,
    questionTotal,
    heldInPanel: options?.retainedInPanel ?? false,
  });

  const dismissPanel = useCallback(() => {
    if (!identity || !owner) return;
    dismissAnswerDraftPanel(owner, identity, generation);
  }, [generation, identity, owner]);

  return {
    customDrafts: visible.customDrafts,
    setCustomDrafts: setters.setCustomDrafts,
    annotations: visible.annotations,
    setAnnotations: setters.setAnnotations,
    rawActiveIndex: visible.activeIndex,
    setActiveIndex: setters.setActiveIndex,
    savedAnswers: state.pendingAnswers.length > 0 ? state.pendingAnswers : undefined,
    generation,
    dismissPanel,
  };
}

type DraftScope = {
  scopeKey: string | null;
  generation: number;
  restored: RetainedAnswerDraft | undefined;
  answers: Record<string, ClarificationAnswer>;
  panelDismissed: boolean;
};

function useScopedDraftState(scope: DraftScope) {
  const [state, setState] = useState(() =>
    draftStateFor(
      scope.scopeKey,
      scope.generation,
      scope.restored,
      scope.answers,
      scope.panelDismissed,
    ),
  );
  const adjusted = nextDraftState(state, scope);
  if (adjusted) setState(adjusted);
  return [state, setState] as const;
}

function useDraftSetters(setState: Dispatch<SetStateAction<DraftState>>) {
  const setCustomDrafts: Dispatch<SetStateAction<Record<string, string>>> = useCallback((value) => {
    setState((current) => ({
      ...current,
      customDrafts: typeof value === "function" ? value(current.customDrafts) : value,
    }));
  }, []);
  const setAnnotations: Dispatch<SetStateAction<DraftAnnotations>> = useCallback((value) => {
    setState((current) => ({
      ...current,
      annotations: typeof value === "function" ? value(current.annotations) : value,
    }));
  }, []);
  const setActiveIndex: Dispatch<SetStateAction<number>> = useCallback((value) => {
    setState((current) => ({
      ...current,
      activeIndex: typeof value === "function" ? value(current.activeIndex) : value,
    }));
  }, []);
  return { setCustomDrafts, setAnnotations, setActiveIndex };
}

function useDraftPersistence({
  state,
  setState,
  identity,
  owner,
  generation,
  settled,
  answers,
  questions,
  questionTotal,
  heldInPanel,
}: {
  state: DraftState;
  setState: Dispatch<SetStateAction<DraftState>>;
  identity: string | null;
  owner: object | null;
  generation: number;
  settled: boolean;
  answers: Record<string, ClarificationAnswer>;
  questions: readonly ClarificationDraftQuestion[] | undefined;
  questionTotal: number | undefined;
  heldInPanel: boolean;
}) {
  const consumedAnswers = liveAnswersConsumed(state, answers);
  const answersToPersist = persistedAnswers(
    state,
    answers,
    consumedAnswers,
    questions,
    questionTotal,
  );
  const visible = visibleDraft(state, questions, questionTotal);
  const { customDrafts, annotations, activeIndex } = visible;
  const hasContent =
    hasMeaningfulCustomText(customDrafts) ||
    hasAnnotations(annotations) ||
    answersToPersist.length > 0 ||
    activeIndex > 0;
  // An emptied form keeps its place: the panel stays open for a rewrite, and a
  // closed panel does not reopen.
  const keepsPlace = heldInPanel || state.panelDismissed;

  useEffect(() => {
    if (!consumedAnswers || state.consumedAnswers) return;
    setState((current) => ({ ...current, consumedAnswers }));
  }, [consumedAnswers, setState, state.consumedAnswers]);
  useLayoutEffect(() => {
    if (!identity || !owner) return;
    if (settled || (!hasContent && !keepsPlace)) {
      retireAnswerDraft(owner, identity, generation);
      return;
    }
    writeAnswerDraft(owner, identity, generation, {
      customDrafts,
      annotations,
      activeIndex,
      answers: answersToPersist,
      panelDismissed: state.panelDismissed,
      heldInPanel,
    });
  }, [
    answersToPersist,
    activeIndex,
    annotations,
    customDrafts,
    generation,
    hasContent,
    heldInPanel,
    identity,
    keepsPlace,
    owner,
    settled,
    state.panelDismissed,
  ]);

  return { customDrafts, annotations, activeIndex, answersToPersist };
}

/** Stable cache key shared by the panel, selector, and transcript entry. */
export function clarificationDraftBundleKey(sessionId: string | null, pendingId: string): string {
  return JSON.stringify([sessionId, pendingId]);
}

function belongsInPanel(draft: RetainedAnswerDraft | undefined): boolean {
  return Boolean(draft && (draft.heldInPanel || hasStartedAnswerDraft(draft)));
}

type StartedClarificationGroup = {
  group: readonly Message[];
  /** False while the bundle still belongs to the current turn. */
  superseded: boolean;
};

function startedGroupCandidates(
  messages: readonly Message[],
  currentTurnId: string | null | undefined,
  hasActiveQuestion: boolean,
): Message[][] {
  // Without an active question, a bundle from the current turn qualifies too.
  const activeTurnId = hasActiveQuestion || currentTurnId === undefined ? currentTurnId : null;
  return findSupersededPendingClarificationGroups(messages, activeTurnId);
}

const NO_STARTED_GROUP: StartedClarificationGroup = { group: [], superseded: false };

/**
 * Selects the newest pending bundle with an answer held in memory that the
 * active question no longer covers. The session can report no active question
 * before its new turn arrives; the bundle stays selected through that gap so
 * its form keeps its cursor.
 */
export function useStartedClarificationGroup(
  messages: readonly Message[],
  taskId: string | null,
  sessionId: string | null,
  currentTurnId: string | null | undefined,
  hasActiveQuestion: boolean,
): StartedClarificationGroup {
  const context = useContext(DraftContext);
  const owner = context?.owner;
  const subscribe = useCallback(
    (listener: () => void) => (owner ? subscribeAnswerDrafts(owner, listener) : () => {}),
    [owner],
  );
  const getRevision = useCallback(() => (owner ? answerDraftRevision(owner) : 0), [owner]);
  const revision = useSyncExternalStore(subscribe, getRevision, () => 0);

  return useMemo(() => {
    if (!owner || !context?.retain || !taskId || !sessionId) return NO_STARTED_GROUP;
    const candidates = startedGroupCandidates(messages, currentTurnId, hasActiveQuestion);
    for (const group of candidates) {
      const first = group[0];
      if (first.session_id !== sessionId) continue;
      const metadata = first.metadata as { pending_id?: string } | undefined;
      if (!metadata?.pending_id) continue;
      const identity = answerDraftIdentity(
        taskId,
        clarificationDraftBundleKey(sessionId, metadata.pending_id),
      );
      const draft = readAnswerDraft(owner, identity);
      if (draft?.panelDismissed) continue;
      if (
        belongsInPanel(draft) ||
        hasAnswerAttachmentDraft(taskId, sessionId, metadata.pending_id)
      ) {
        return { group, superseded: first.turn_id !== currentTurnId };
      }
    }
    return NO_STARTED_GROUP;
  }, [
    context?.retain,
    currentTurnId,
    hasActiveQuestion,
    messages,
    owner,
    revision,
    sessionId,
    taskId,
  ]);
}

/** Registers the retained form so its transcript entry cannot open a duplicate. */
export function useRegisterRetainedClarificationPanel(bundleKey: string | null, enabled: boolean) {
  const context = useContext(DraftContext);
  useEffect(() => {
    if (!enabled || !context?.owner || !context.taskId || !bundleKey) return;
    const identity = answerDraftIdentity(context.taskId, bundleKey);
    return registerVisibleAnswerDraftPanel(context.owner, identity);
  }, [bundleKey, context, enabled]);
}

/** Lets a transcript row hide its late form while the selected panel owns it. */
export function useIsRetainedClarificationPanelVisible(bundleKey: string | null): boolean {
  const context = useContext(DraftContext);
  const owner = context?.owner;
  const identity =
    context?.taskId && bundleKey ? answerDraftIdentity(context.taskId, bundleKey) : null;
  const subscribe = useCallback(
    (listener: () => void) => (owner ? subscribeAnswerDrafts(owner, listener) : () => {}),
    [owner],
  );
  const getVisible = useCallback(
    () => Boolean(owner && identity && isAnswerDraftPanelVisible(owner, identity)),
    [identity, owner],
  );
  return useSyncExternalStore(subscribe, getVisible, () => false);
}

/**
 * Drops the previous authority's local answers when the answer cache starts a
 * new generation. The hook's own text/position reset happens during render; the
 * group answers live above it, so the overlay clears them here before admitting
 * fresh input under the current generation.
 */
export function useClarificationAuthorityReset(
  generation: number,
  answers: Record<string, ClarificationAnswer>,
  clearAnswer: (questionId: string) => void,
) {
  const appliedGeneration = useRef(generation);
  useEffect(() => {
    if (appliedGeneration.current === generation) return;
    appliedGeneration.current = generation;
    for (const questionId of Object.keys(answers)) clearAnswer(questionId);
  }, [answers, clearAnswer, generation]);
}
