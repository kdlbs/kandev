import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useMemo,
  useReducer,
  type ReactNode,
} from "react";
import { TranscriptInspectionContext } from "../chat-motion";
import type { Message } from "@/lib/types/http";

const OpenActivity = createContext<Set<string> | null>(null);
export const CompactHistory = createContext(false);
export const ActivityEntryId = createContext<string | null>(null);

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
  const open = useMemo(() => new Set<string>(), [sessionId]);
  useLayoutEffect(() => {
    if (!open.size) return;
    const live = new Set(messages.map((m) => m.id));
    nested?.forEach((entries) => entries.forEach((entry) => live.add(entry.id)));
    for (const key of open) if (!live.has(key.slice(key.indexOf(":") + 1))) open.delete(key);
  }, [messages, nested, open]);
  return <OpenActivity.Provider value={open}>{children}</OpenActivity.Provider>;
}

// Member IDs let an inspected partial run survive a prepend that changes its first ID.
export function useActivityDisclosure(
  kind: string,
  id: string,
  members?: Message[],
  initiallyOpen = false,
) {
  const open = useContext(OpenActivity);
  const inspect = useContext(TranscriptInspectionContext);
  const keys = useMemo(
    () => members?.map((m) => kind + ":" + m.id) ?? [kind + ":" + id],
    [kind, id, members],
  );
  const [local, toggleLocal] = useReducer((v: boolean) => !v, initiallyOpen);
  useLayoutEffect(() => {
    if (initiallyOpen) for (const key of keys) open?.add(key);
  }, [open, keys, initiallyOpen]);
  const expanded = open ? keys.some((k) => open.has(k)) : local;
  const toggle = useCallback(() => {
    inspect?.();
    for (const key of keys) {
      if (expanded) open?.delete(key);
      else open?.add(key);
    }
    toggleLocal();
  }, [inspect, open, keys, expanded]);
  return [expanded, toggle] as const;
}
