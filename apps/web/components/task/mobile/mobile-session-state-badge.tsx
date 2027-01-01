"use client";

import { IconLoader2 } from "@tabler/icons-react";
import { CompositorSpin } from "@kandev/ui/compositor-spin";
import { formatTaskSessionStateLabel } from "@/lib/ui/state-labels";
import { getSessionStateIcon } from "@/lib/ui/state-icons";
import { useTranslation } from "react-i18next";
import { useSessionPendingInput, type PendingInput } from "@/hooks/use-task-pending-input";
import type { ForegroundActivity, TaskSessionState } from "@/lib/types/http";
import { t } from "@/lib/i18n";

// The mobile sessions section reads the per-session substate through the same
// shared vocabulary as the desktop session switcher and the reopen menu
// `getSessionStateIcon` carries background-running
// as a spinner distinct — by SHAPE and MOTION, not hue alone — from generating
// (a static dot) and from done (a check), so the three read apart even in a
// grayscale scan. The label reinforces the distinction in words: while spawned
// background work runs, the row reads "Working in background" rather than the
// bare "Running", so background is never confused with generating.
// A catalog key, not copy: `t()` at module scope would freeze at the boot locale.
const BACKGROUND_RUNNING_LABEL_KEY = "task:workingInBackground";

function sessionStateLabel(
  state: TaskSessionState,
  foregroundActivity: ForegroundActivity | null,
  pending: PendingInput,
  parkedOnBackgroundWork: boolean,
): { label: string; isReady: boolean } {
  const notReady = (label: string) => ({ label, isReady: false });
  const canRequestInput = state === "RUNNING" || state === "WAITING_FOR_INPUT";
  if (canRequestInput && pending.permission) return notReady(t("task:approval"));
  if (canRequestInput && pending.clarification) {
    return notReady(t("task:question"));
  }
  if (canRequestInput && foregroundActivity === "generating") {
    return notReady(formatTaskSessionStateLabel("RUNNING"));
  }
  if (canRequestInput && foregroundActivity === "background") {
    return notReady(t(BACKGROUND_RUNNING_LABEL_KEY));
  }
  if (canRequestInput && parkedOnBackgroundWork) {
    return notReady(t(BACKGROUND_RUNNING_LABEL_KEY));
  }
  return state === "WAITING_FOR_INPUT"
    ? { label: t("task:sessionStatusReady"), isReady: true }
    : notReady(formatTaskSessionStateLabel(state));
}

function isGeneratingState(
  state: TaskSessionState,
  foregroundActivity: ForegroundActivity | null,
  pending: PendingInput,
  parkedOnBackgroundWork: boolean,
): boolean {
  if (pending.permission || pending.clarification || parkedOnBackgroundWork) return false;
  if (foregroundActivity === "background") return false;
  if (state === "WAITING_FOR_INPUT") return foregroundActivity === "generating";
  return state === "RUNNING";
}

export function StateBadge({
  sessionId,
  state,
  foregroundActivity,
  parkedOnBackgroundWork,
  testId,
  recovering,
  hideReady,
}: {
  sessionId: string;
  state: TaskSessionState | null;
  foregroundActivity: ForegroundActivity | null;
  parkedOnBackgroundWork: boolean;
  testId?: string;
  recovering: boolean;
  hideReady?: boolean;
}) {
  // Re-renders the labels on a locale change.
  useTranslation();
  const pending = useSessionPendingInput(sessionId);
  if (!state || (recovering && !pending.permission && !pending.clarification)) return null;
  const { label, isReady } = sessionStateLabel(
    state,
    foregroundActivity,
    pending,
    parkedOnBackgroundWork,
  );
  if (!label) return null;
  // "Ready" is plain text: the waiting icon reads as a request for attention.
  if (isReady && hideReady) return null;
  const isGenerating = isGeneratingState(
    state,
    foregroundActivity,
    pending,
    parkedOnBackgroundWork,
  );
  return (
    <span
      data-testid={testId}
      title={label}
      className="flex items-center gap-1 whitespace-nowrap text-[11px] leading-4 text-muted-foreground shrink-0"
    >
      {isGenerating ? (
        <CompositorSpin className="h-3 w-3 shrink-0 text-emerald-500">
          <IconLoader2 className="size-full" />
        </CompositorSpin>
      ) : (
        !isReady &&
        getSessionStateIcon(state, "h-3 w-3 shrink-0", {
          foregroundActivity,
          hasPendingClarification: pending.clarification,
          hasPendingPermission: pending.permission,
          parkedOnBackgroundWork,
        })
      )}
      {label}
    </span>
  );
}
