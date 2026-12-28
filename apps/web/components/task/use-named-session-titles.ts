import { useShallow } from "zustand/react/shallow";
import { useAppStore } from "@/components/state-provider";
import type { TaskSession } from "@/lib/types/http";
import { selectSessionTabTitle } from "./session-tab-title";

/** Keep each session switcher's existing fallback for unnamed sessions. */
export function useNamedSessionTitles(sessions: TaskSession[]) {
  return useAppStore(
    useShallow((state) => {
      const titles: Record<string, string> = {};
      for (const session of sessions) {
        if (!session.name) continue;
        titles[session.id] = selectSessionTabTitle(state, session.id, session) ?? session.name;
      }
      return titles;
    }),
  );
}
