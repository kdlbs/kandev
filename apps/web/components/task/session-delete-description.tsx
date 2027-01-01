"use client";

import { useTranslation } from "react-i18next";
import { isSessionWorking } from "@/hooks/domains/session/session-action-state";
import type { TaskSessionState } from "@/lib/types/http";

export function SessionDeleteDescription({
  sessionState,
  isPrimary,
  isOnlySession,
}: {
  sessionState: TaskSessionState | null | undefined;
  isPrimary: boolean;
  isOnlySession: boolean;
}) {
  const { t } = useTranslation();

  return (
    <>
      <span>{t("task:thisWillPermanentlyDeleteTheConversation")}</span>
      {isSessionWorking(sessionState) && (
        <span className="mt-2 block font-medium">{t("task:sessionDeleteStopsWorkingAgent")}</span>
      )}
      {isPrimary && !isOnlySession && (
        <span className="mt-2 block font-medium">{t("task:thisIsThePrimarySessionAnother")}</span>
      )}
      {isOnlySession && (
        <span className="mt-2 block font-medium">{t("task:thisIsTheOnlySessionFor")}</span>
      )}
    </>
  );
}
