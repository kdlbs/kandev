import { useLayoutEffect, useMemo, useRef } from "react";
import type { PluginComposerCapability } from "./types";

/** One draft state a composer can compare against and return to. */
export type ComposerDraftSnapshot = {
  /** Equal keys mean the draft has not changed between two snapshots. */
  key: string;
  restore(): boolean;
};

export type NativeComposerDraftOperations = {
  insertLineBreak(): boolean;
  clear(): boolean;
  /** Reads the live draft, not the last render. Null while no editor is mounted. */
  capture(): ComposerDraftSnapshot | null;
};

type NativeComposerOperations = {
  insertText(text: string): boolean;
  focus(): boolean;
  submit(): Promise<boolean>;
  interrupt?: PluginComposerCapability["interrupt"];
  draft?: NativeComposerDraftOperations;
};

export type PluginComposerCapabilityHandle = {
  api: PluginComposerCapability;
  /**
   * Marks the capability usable and returns the matching teardown. Wire this
   * as a layout effect body (`useLayoutEffect(() => handle.attach(), [handle])`) rather
   * than calling `revoke` from a cleanup directly: React StrictMode mounts,
   * unmounts and remounts the same component instance, so a cleanup-only
   * revocation would permanently kill a handle whose composer is still on
   * screen.
   */
  attach(): () => void;
  revoke(): void;
  /** Drops the undo history once the draft has moved past the last recorded change. */
  discardStaleHistory(): void;
};

type RecordedDraftChange = { before: ComposerDraftSnapshot; afterKey: string };

const MAX_RECORDED_CHANGES = 100;

/** Undo history for the draft changes made through one composer capability. */
function createDraftHistory(draft: NativeComposerDraftOperations | undefined) {
  let changes: RecordedDraftChange[] = [];
  return {
    record(change: () => boolean): "changed" | "unchanged" | "failed" {
      const before = draft?.capture();
      if (!change()) return "failed";
      const after = draft?.capture();
      if (!before || !after || before.key === after.key) return "unchanged";
      changes = [...changes, { before, afterKey: after.key }].slice(-MAX_RECORDED_CHANGES);
      return "changed";
    },
    undo(): "undone" | "nothing" | "unavailable" {
      const current = draft?.capture();
      if (!current) return "unavailable";
      const latest = changes.at(-1);
      if (!latest || latest.afterKey !== current.key) return "nothing";
      if (!latest.before.restore()) return "unavailable";
      changes = changes.slice(0, -1);
      return "undone";
    },
    discardStale() {
      const latest = changes.at(-1);
      if (latest && draft?.capture()?.key !== latest.afterKey) changes = [];
    },
    reset() {
      changes = [];
    },
  };
}

function createDraftApi(
  draft: NativeComposerDraftOperations,
  history: ReturnType<typeof createDraftHistory>,
  isActive: () => boolean,
): Pick<PluginComposerCapability, "insertLineBreak" | "undo" | "clear"> {
  return {
    insertLineBreak() {
      if (!isActive()) return { status: "unavailable" };
      const outcome = history.record(() => draft.insertLineBreak());
      return { status: outcome === "failed" ? "unavailable" : "inserted" };
    },
    undo() {
      return { status: isActive() ? history.undo() : "unavailable" };
    },
    clear() {
      if (!isActive()) return { status: "unavailable" };
      const outcome = history.record(() => draft.clear());
      if (outcome === "failed") return { status: "unavailable" };
      return { status: outcome === "changed" ? "cleared" : "nothing" };
    },
  };
}

export function createPluginComposerCapability(
  operations: NativeComposerOperations,
): PluginComposerCapabilityHandle {
  let active = false;
  const history = createDraftHistory(operations.draft);

  const revoke = () => {
    active = false;
  };

  return {
    api: {
      insertText(text) {
        if (!active) return { status: "unavailable" };
        if (!text.trim()) return { status: "ignored" };
        const outcome = history.record(() => operations.insertText(text));
        return { status: outcome === "failed" ? "unavailable" : "inserted" };
      },
      focus() {
        if (!active) return { status: "unavailable" };
        return { status: operations.focus() ? "focused" : "unavailable" };
      },
      async submit() {
        if (!active) return { status: "unavailable" };
        if (!(await operations.submit())) return { status: "blocked" };
        history.reset();
        return { status: "submitted" };
      },
      ...(operations.draft && createDraftApi(operations.draft, history, () => active)),
      ...(operations.interrupt && {
        async interrupt(signal: AbortSignal) {
          if (!active || signal.aborted) return { status: "unavailable" as const };
          return operations.interrupt?.(signal) ?? { status: "unavailable" as const };
        },
      }),
    },
    attach() {
      active = true;
      return revoke;
    },
    revoke,
    discardStaleHistory: history.discardStale,
  };
}

/**
 * Word-boundary spacing rule every composer adapter applies to an inserted
 * transcript, so the TipTap chat composer and the plain-textarea creation
 * composers behave identically: the text is trimmed, and a single space is
 * added when the character immediately before the insertion point is not
 * already whitespace. Returns "" for an insertion the caller should ignore.
 */
export function composerInsertionText(text: string, charBefore: string): string {
  const trimmed = text.trim();
  if (!trimmed) return "";
  const needsLeadingSpace = charBefore !== "" && !/\s/.test(charBefore);
  return needsLeadingSpace ? ` ${trimmed}` : trimmed;
}

/**
 * The key that distinguishes one mounted composer from another, for
 * `useStablePluginComposerCapability`. Every part matters: composers are not
 * remounted when the user switches task or session, so dropping a segment
 * lets a handle captured on one conversation act on the next.
 */
export function composerIdentity(
  surface: string,
  taskId: string | null,
  sessionId: string | null,
): string {
  return `${surface}:${taskId ?? ""}:${sessionId ?? ""}`;
}

/**
 * Builds the `PluginComposerCapability` a mounted composer hands to its
 * plugin action slot.
 *
 * The returned object is stable across ordinary re-renders. That is the whole
 * point: a plugin action is inherently asynchronous (record, upload,
 * transcribe, then insert and maybe submit), so it holds the capability across
 * many host re-renders. Rebuilding it whenever `disabled`, `submittable` or the
 * native submit callback changed would revoke the object the plugin is still
 * holding and turn a completed transcription into `unavailable`.
 *
 * Liveness comes from the operations ref instead: each render republishes the
 * current closures, so `submit()` revalidates the native gate at call time
 * rather than against a snapshot taken when the plugin first got the object.
 * The ref is published in a layout effect so a handler running after paint
 * cannot read the previous render's gate.
 *
 * `identity` is what stops that stability from becoming a leak. A composer is
 * not remounted when the user switches task or session — task chat's container
 * is keyed only by its clarification key — so without it, a handle captured
 * while recording on one session would happily insert into the next one, which
 * the composer contract forbids. Pass whatever distinguishes one mounted
 * composer from another (surface, task, session); changing it revokes the old
 * handle and issues a new one, while ordinary disabled/submittable re-renders
 * leave it alone.
 */
export function useStablePluginComposerCapability(
  operations: NativeComposerOperations,
  identity: string,
): PluginComposerCapability {
  const latest = useRef(operations);
  const supportsInterrupt = Boolean(operations.interrupt);
  const supportsDraft = Boolean(operations.draft);
  useLayoutEffect(() => {
    latest.current = operations;
  });

  const handle = useMemo(
    () =>
      createPluginComposerCapability({
        insertText: (text) => latest.current.insertText(text),
        focus: () => latest.current.focus(),
        submit: () => latest.current.submit(),
        ...(supportsInterrupt && {
          interrupt: async (signal: AbortSignal) =>
            latest.current.interrupt?.(signal) ?? { status: "unavailable" as const },
        }),
        ...(supportsDraft && {
          draft: {
            insertLineBreak: () => latest.current.draft?.insertLineBreak() ?? false,
            clear: () => latest.current.draft?.clear() ?? false,
            capture: () => latest.current.draft?.capture() ?? null,
          },
        }),
      }),
    [identity, supportsInterrupt, supportsDraft],
  );
  // Revoke the previous scope before layout observers can call through the
  // operations ref for a newly mounted session.
  useLayoutEffect(() => handle.attach(), [handle]);
  // Without this, typing over an inserted draft and sending it could bring the
  // draft back to a recorded state and let undo resurrect sent text.
  useLayoutEffect(() => handle.discardStaleHistory());

  return handle.api;
}
