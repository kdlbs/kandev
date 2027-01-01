"use client";

import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useMessageHandler } from "@/hooks/use-message-handler";
import { useSessionMessageAdmission } from "@/hooks/use-session-message-admission";
import {
  buildFixRequestMessage,
  canAskAgentToFix,
} from "@/lib/needs-you-inbox/fix-request-message";
import type { InboxPRTask } from "./inbox-row-types";

export function PRDetails({ item }: { item: InboxPRTask }) {
  const { t, i18n } = useTranslation();
  return (
    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
      {item.prs.map((pr) => (
        <span
          key={pr.association_id}
          className="flex min-w-0 flex-wrap items-center gap-1.5 text-xs"
        >
          {pr.url ? (
            <a
              href={pr.url}
              target="_blank"
              rel="noopener noreferrer"
              className="break-all underline underline-offset-4"
            >
              {pr.owner}/{pr.repo} #{pr.number}
            </a>
          ) : (
            <span>
              {pr.owner}/{pr.repo} #{pr.number}
            </span>
          )}
          {pr.reasons.map((reason) => (
            <Badge
              key={reason.kind}
              variant="secondary"
              className="h-auto min-h-5 max-w-full flex-wrap whitespace-normal text-left"
              title={t("needsYouInbox:pr.lastObserved", {
                time: new Date(reason.observed_at).toLocaleString(i18n.language),
              })}
            >
              {t(`needsYouInbox:pr.reasons.${reason.kind}`)}
              {reason.stale && <span className="ml-1">{t("needsYouInbox:pr.stale")}</span>}
              {reason.previous_head_sha && (
                <span className="ml-1">
                  {t("needsYouInbox:pr.previousHead", {
                    sha: reason.previous_head_sha.slice(0, 7),
                  })}
                </span>
              )}
            </Badge>
          ))}
        </span>
      ))}
      {item.prs_incomplete && (
        <span className="text-xs text-muted-foreground">{t("needsYouInbox:pr.incompletePRs")}</span>
      )}
    </div>
  );
}

export function PullRequestAskAction({
  item,
  onChanged,
}: {
  item: InboxPRTask;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const message = buildFixRequestMessage(item.prs);
  const available = canAskAgentToFix(item.fix_session_id, item.prs) && message !== null;
  const key = available
    ? JSON.stringify(["pr-fix", item.task_id, item.revision, item.fix_session_id, message])
    : null;
  const { handleSendMessageWithOutcome } = useMessageHandler({
    resolvedSessionId: item.fix_session_id || null,
    taskId: item.task_id,
    sessionModel: null,
    activeModel: null,
  });
  const admission = useSessionMessageAdmission({
    key,
    taskId: item.task_id,
    sessionId: item.fix_session_id || null,
    handler: handleSendMessageWithOutcome,
    unavailableMessage: t("task:sessionNotAvailableForInput"),
    failureMessage: t("needsYouInbox:pr.askFailed"),
    failureCode: "pr-fix-message-admission-failed",
  });
  const ask = () => {
    if (!available || !message) return;
    void admission.send({ message }).then(onChanged, () => undefined);
  };

  if (!available) return null;
  if (admission.state.status === "sent" || admission.state.status === "queued") {
    return (
      <span
        className="text-xs font-medium text-emerald-600 dark:text-emerald-400"
        role="status"
        data-testid="inbox-agent-asked"
      >
        {t("needsYouInbox:pr.agentAsked")}
      </span>
    );
  }
  let askLabel = t("needsYouInbox:pr.askAgentToFix");
  if (admission.state.status === "sending") askLabel = t("needsYouInbox:pr.askingAgent");
  else if (admission.state.status === "error") askLabel = t("needsYouInbox:pr.tryAgain");

  return (
    <div className="flex flex-col items-end gap-1">
      <Button
        type="button"
        variant="outline"
        className="cursor-pointer"
        disabled={admission.state.status === "sending"}
        onClick={ask}
        data-testid="inbox-ask-agent"
        data-inbox-main-action=""
      >
        {askLabel}
      </Button>
      {admission.state.status === "error" && (
        <p
          className="max-w-40 text-right text-xs text-destructive"
          role="alert"
          data-testid="inbox-ask-agent-error"
        >
          {t("needsYouInbox:pr.askFailed")}
        </p>
      )}
    </div>
  );
}
