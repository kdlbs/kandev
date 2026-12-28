import { useShallow } from "zustand/react/shallow";
import { useAppStore } from "@/components/state-provider";
import type { TaskSession } from "@/lib/types/http";
import { selectKnownModelTitle, selectSessionTabTitle } from "./session-tab-title";

/**
 * Titles for a session switcher, keyed by session id. An unnamed session whose
 * model is unknown has no entry, so each switcher keeps its own profile fallback.
 */
export function useSessionTitles(sessions: TaskSession[], includeModelInName = true) {
  return useAppStore(
    useShallow((state) => {
      const titles: Record<string, string> = {};
      for (const session of sessions) {
        const title = session.name
          ? (selectSessionTabTitle(state, session.id, session, includeModelInName) ?? session.name)
          : selectKnownModelTitle(state, session.id, session);
        if (title) titles[session.id] = title;
      }
      return titles;
    }),
  );
}
