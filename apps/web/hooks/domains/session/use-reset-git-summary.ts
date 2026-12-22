import { useMemo } from "react";
import {
  useSessionGitStatus,
  useSessionGitStatusByRepo,
} from "@/hooks/domains/session/use-session-git-status";
import { resetGitSummary, type ResetGitSummary } from "@/components/task/reset-env-git-summary";

/** What resetting the session's workspace would discard or could push, while the dialog is open. */
export function useResetGitSummary(
  sessionId: string | null | undefined,
  open: boolean,
): ResetGitSummary {
  const primary = useSessionGitStatus(sessionId ?? null, { detailActive: open });
  const byRepo = useSessionGitStatusByRepo(sessionId ?? null);
  return useMemo(() => {
    if (byRepo.length > 0) return resetGitSummary(byRepo.map((entry) => entry.status));
    return resetGitSummary(primary ? [primary] : []);
  }, [byRepo, primary]);
}
