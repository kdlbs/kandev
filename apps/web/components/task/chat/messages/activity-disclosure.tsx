import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useMemo,
  useReducer,
  useRef,
  type ReactNode,
} from "react";
import { TranscriptInspectionContext } from "../chat-motion";
import type { Message } from "@/lib/types/http";
import { TimelineInspection, PendingReveal } from "../timeline-inspection";

type ActivityDisclosureState = {
  open: Set<string>;
  closed: Set<string>;
};

const OpenActivity = createContext<ActivityDisclosureState | null>(null);
export const ActivityGroup = createContext<readonly Message[]>([]);
export const CompactHistory = createContext(false);
export const ActivityEntryId = createContext<string | null>(null);

function expandedFromState(
  state: ActivityDisclosureState | null,
  keys: string[],
  initiallyOpen: boolean,
  local: boolean,
) {
  if (!state) return local;
  if (keys.some((key) => state.open.has(key))) return true;
  return initiallyOpen && !keys.some((key) => state.closed.has(key));
}

function moveOpenGroupToSelectedMember(
  state: ActivityDisclosureState,
  group: readonly Message[],
  id: string,
) {
  if (!group.some((message) => message.id === id)) return;
  for (const message of group) {
    state.open.delete("group:" + message.id);
    state.closed.delete("group:" + message.id);
  }
  state.open.add("group:" + id);
}

function storeDisclosureState(
  state: ActivityDisclosureState | null,
  keys: string[],
  expanded: boolean,
) {
  if (!state) return;
  if (!expanded) {
    for (const key of keys) {
      state.open.delete(key);
      state.closed.add(key);
    }
    return;
  }
  const firstKey = keys[0];
  if (!firstKey) return;
  state.closed.delete(firstKey);
  state.open.add(firstKey);
}

export function ActivityDisclosures({
  sessionId,
  messages,
  nested,
  children,
}: {
  sessionId: string | null;
  messages: Message[];
  nested?: Map<string, Message[]>;
  children: ReactNode;
}) {
  const open = useMemo<ActivityDisclosureState>(
    () => ({ open: new Set(), closed: new Set() }),
    [sessionId],
  );
  const timeline = useContext(TimelineInspection);
  const reveals = useMemo(() => new Map<string, HTMLElement>(), [timeline?.view, sessionId]);
  // A hidden panel drops its read context but still shows projected history.
  const projected = useRef<string | null | undefined>(undefined);
  useLayoutEffect(() => {
    if (timeline) projected.current = sessionId;
    // Lazily loaded members are absent from the window, so only raw history can prune.
    if (projected.current === sessionId || (!open.open.size && !open.closed.size)) return;
    const live = new Set(messages.map((m) => m.id));
    nested?.forEach((entries) => entries.forEach((entry) => live.add(entry.id)));
    for (const values of [open.open, open.closed]) {
      for (const key of values) if (!live.has(key.slice(key.indexOf(":") + 1))) values.delete(key);
    }
  }, [messages, nested, open, timeline, sessionId]);
  return (
    <OpenActivity.Provider value={open}>
      <PendingReveal.Provider value={reveals}>{children}</PendingReveal.Provider>
    </OpenActivity.Provider>
  );
}

// Member IDs let an inspected partial run survive a prepend that changes its first ID.
export function useActivityDisclosure(
  kind: string,
  id: string,
  members?: Message[],
  initiallyOpen = false,
) {
  const open = useContext(OpenActivity);
  const group = useContext(ActivityGroup);
  const inspect = useContext(TranscriptInspectionContext);
  const requests = useContext(PendingReveal);
  // Agent output is unbounded. Only activity groups reveal their full row on load.
  const memberKey = kind === "group" ? "activity:" + id : null;
  useLayoutEffect(
    () => () => {
      if (memberKey) requests?.delete(memberKey);
    },
    [requests, memberKey],
  );
  const keys = useMemo(
    () => members?.map((m) => kind + ":" + m.id) ?? [kind + ":" + id],
    [kind, id, members],
  );
  const [local, toggleLocal] = useReducer(
    (v: boolean, next?: boolean) => next ?? !v,
    initiallyOpen,
    (initial) => expandedFromState(open, keys, initial, initial),
  );
  useLayoutEffect(() => {
    if (initiallyOpen && open) {
      for (const key of keys) {
        if (!open.open.has(key) && !open.closed.has(key)) open.open.add(key);
      }
    }
  }, [open, keys, initiallyOpen]);
  const expanded = expandedFromState(open, keys, initiallyOpen, local);
  const toggle = useCallback(
    (event?: React.MouseEvent<HTMLElement> | boolean) => {
      const nextExpanded = typeof event === "boolean" ? event : !expanded;
      if (memberKey) requests?.delete(memberKey);
      if (event && typeof event !== "boolean") {
        if (memberKey && nextExpanded) requests?.set(memberKey, event.currentTarget);
        inspect?.({
          anchor: event.currentTarget,
          revealGroup: kind === "group" && nextExpanded,
        });
      }
      // Only the last inspected member carries the open group across a split.
      if (nextExpanded && open) moveOpenGroupToSelectedMember(open, group, id);
      storeDisclosureState(open, keys, nextExpanded);
      toggleLocal(nextExpanded);
    },
    [inspect, requests, memberKey, kind, open, keys, expanded, group, id],
  );
  return [expanded, toggle] as const;
}

export function useInspectedActivity() {
  const state = useContext(OpenActivity);
  return (id: string) =>
    !!state && (state.open.has("group:" + id) || state.open.has("thinking:" + id));
}
