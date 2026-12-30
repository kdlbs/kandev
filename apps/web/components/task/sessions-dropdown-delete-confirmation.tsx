"use client";

import { useTranslation } from "react-i18next";
import { InlineConfirmActions } from "@/components/confirmation/inline-confirm-actions";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { TaskSession } from "@/lib/types/http";
import { SessionDeleteDescription } from "./session-delete-description";

/** Confirms deletion under its dropdown row, without stacking a second overlay. */
export function DropdownSessionDeleteConfirmation({
  session,
  agentLabel,
  isPrimary,
  isOnlySession,
  onClose,
  onConfirm,
}: {
  session: Pick<TaskSession, "id" | "state">;
  agentLabel: string;
  isPrimary: boolean;
  isOnlySession: boolean;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  return (
    // Menu content intercepts Tab and arrow keys, which would make Delete unreachable.
    <div className="px-2 pb-2" onKeyDown={(event) => event.stopPropagation()}>
      <InlineConfirmActions
        density={isMobile ? "touch" : "compact"}
        testId={`dropdown-session-delete-confirmation-${session.id}`}
        ariaLabel={t("task:deleteSession")}
        description={
          <SessionDeleteDescription
            sessionState={session.state}
            isPrimary={isPrimary}
            isOnlySession={isOnlySession}
          />
        }
        cancelLabel={t("common:cancel")}
        confirmLabel={t("task:delete")}
        confirmAriaLabel={t("task:delete2", { name: agentLabel })}
        onCancel={onClose}
        onClose={onClose}
        onConfirm={onConfirm}
      />
    </div>
  );
}
