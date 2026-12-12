"use client";

import { useState, useEffect, useCallback, useRef } from "react";
import { clampTaskTitleInput } from "@/lib/task-title";
import type { TaskPriority } from "@/lib/types/http";
import type { StoredFileAttachment } from "@/lib/stored-chat-draft-attachments";
import type { OfficeTaskStatus } from "@/lib/state/slices/office/types";

export const OFFICE_TASK_CREATION_STATUSES = [
  "backlog",
  "todo",
  "in_progress",
] as const satisfies readonly OfficeTaskStatus[];

export type IssueDraft = {
  title: string;
  description: string;
  assigneeId: string;
  projectId: string;
  status: string;
  priority: TaskPriority;
  /** Ready staged descriptors only; file bytes never enter browser storage. */
  attachments?: StoredFileAttachment[];
};

type IssueDraftDefaults = {
  projectId?: string;
  assigneeId?: string;
  status?: OfficeTaskStatus;
  priority?: TaskPriority;
};

type IssueDraftState = {
  draft: IssueDraft;
  edited: boolean;
};

const EMPTY_DRAFT: IssueDraft = {
  title: "",
  description: "",
  assigneeId: "",
  projectId: "",
  status: "todo",
  priority: "medium",
  attachments: [],
};

function draftKey(workspaceId: string | null, parentTaskId?: string) {
  const base = `kandev:issue-draft:${workspaceId ?? "none"}`;
  return parentTaskId ? `${base}:${parentTaskId}` : base;
}

export function useIssueDraft(
  workspaceId: string | null,
  parentTaskId?: string,
  defaults?: IssueDraftDefaults,
) {
  const key = draftKey(workspaceId, parentTaskId);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [state, setState] = useState<IssueDraftState>(() => ({
    draft: readDraft(key, defaults),
    edited: false,
  }));
  const stateRef = useRef(state);
  stateRef.current = state;

  // Debounced save to localStorage
  useEffect(() => {
    if (!state.edited) return;
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      storeDraft(key, state.draft);
    }, 800);
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, [state, key]);

  // A keyed session can unmount between debounced writes (workspace or parent
  // switch). Flush the outgoing owner once so recent edits are not lost.
  useEffect(
    () => () => {
      if (timerRef.current) clearTimeout(timerRef.current);
      if (stateRef.current.edited) storeDraft(key, stateRef.current.draft);
    },
    [key],
  );

  const updateDraft = useCallback((patch: Partial<IssueDraft>) => {
    setState((current) => {
      const draft = { ...current.draft, ...patch };
      return JSON.stringify(draft) === JSON.stringify(current.draft)
        ? current
        : { draft, edited: true };
    });
  }, []);

  const clearDraft = useCallback(() => {
    if (timerRef.current) clearTimeout(timerRef.current);
    const reset = { draft: draftWithDefaults(defaults), edited: false };
    stateRef.current = reset;
    setState(reset);
    try {
      localStorage.removeItem(key);
    } catch {
      // ignore
    }
  }, [key, defaults]);

  return { draft: state.draft, updateDraft, clearDraft };
}

function readDraft(key: string, defaults?: IssueDraftDefaults): IssueDraft {
  try {
    const stored = localStorage.getItem(key);
    if (stored) {
      const parsed = JSON.parse(stored) as Partial<IssueDraft>;
      const draft = {
        ...EMPTY_DRAFT,
        ...parsed,
        title: clampTaskTitleInput(parsed.title ?? ""),
        attachments: Array.isArray(parsed.attachments) ? parsed.attachments : [],
      };
      if (JSON.stringify(draft) !== JSON.stringify(EMPTY_DRAFT)) return draft;
    }
  } catch {
    // Browser storage can be unavailable.
  }
  return draftWithDefaults(defaults);
}

function storeDraft(key: string, draft: IssueDraft): void {
  try {
    localStorage.setItem(key, JSON.stringify(draft));
  } catch {
    // Browser storage can be unavailable.
  }
}

function draftWithDefaults(defaults?: IssueDraftDefaults): IssueDraft {
  return {
    ...EMPTY_DRAFT,
    projectId: defaults?.projectId ?? "",
    assigneeId: defaults?.assigneeId ?? "",
    status: defaults?.status ?? EMPTY_DRAFT.status,
    priority: defaults?.priority ?? EMPTY_DRAFT.priority,
  };
}
