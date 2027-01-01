"use client";

import { Fragment } from "react";
import { IconCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { MessageSendError } from "@/lib/chat/message-send-error";
import { useMessageHandler } from "@/hooks/use-message-handler";
import { useSessionMessageAdmission } from "@/hooks/use-session-message-admission";
import {
  buildFixRequestMessage,
  canAskAgentToFix,
  isFixableReason,
} from "@/lib/needs-you-inbox/fix-request-message";
import type { PRAttentionPR } from "@/lib/types/pr-attention";
import { InboxItemFrame, type InboxItemRowProps } from "./inbox-item-frame";
import { InboxRowDetails } from "./inbox-row-layout";
import type { InboxPRTask } from "./inbox-row-types";

type PRReason = PRAttentionPR["reasons"][number];

function PullRequestReason({ reason }: { reason: PRReason }) {
  const { t, i18n } = useTranslation();
  const needsFix = isFixableReason(reason.kind) && !reason.stale;
  return (
    <span
      className={needsFix ? "text-red-700 dark:text-red-300" : undefined}
      title={t("needsYouInbox:pr.lastObserved", {
        time: new Date(reason.observed_at).toLocaleString(i18n.language),
      })}
    >
      {t(`needsYouInbox:pr.reasons.${reason.kind}`)}
      {reason.stale && <> {t("needsYouInbox:pr.stale")}</>}
      {reason.previous_head_sha && (
        <>
          {" "}
          <span>
            {t("needsYouInbox:pr.previousHead", { sha: reason.previous_head_sha.slice(0, 7) })}
          </span>
        </>
      )}
    </span>
  );
}

function PullRequestName({ pr }: { pr: PRAttentionPR }) {
  const name = `${pr.owner}/${pr.repo} #${pr.number}`;
  if (!pr.url) return <span>{name}</span>;
  return (
    <a
      href={pr.url}
      target="_blank"
      rel="noopener noreferrer"
      className="cursor-pointer break-all underline decoration-muted-foreground/40 underline-offset-2 hover:text-foreground"
    >
      {name}
    </a>
  );
}

function PullRequestDetails({ item }: { item: InboxPRTask }) {
  const { t } = useTranslation();
  return (
    <>
      {item.prs.map((pr) => (
        <Fragment key={pr.association_id}>
          <InboxRowDetails
            parts={[
              <PullRequestName key="name" pr={pr} />,
              ...pr.reasons.map((reason) => (
                <PullRequestReason key={reason.kind} reason={reason} />
              )),
            ]}
          />
        </Fragment>
      ))}
      {item.prs_incomplete && <InboxRowDetails parts={[t("needsYouInbox:pr.incompletePRs")]} />}
    </>
  );
}

function useAskAgentToFix(item: InboxPRTask, onChanged: () => void) {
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
    requirePrimary: true,
    activity: item.fix_session_turn_id ?? "",
  });
  const ask = () => {
    if (!available || !message) return;
    void admission.send({ message }).then(onChanged, (error) => {
      // The refreshed row names the new primary session and needs a new selection.
      if (error instanceof MessageSendError && error.code === "primary-session-changed") {
        onChanged();
      }
    });
  };
  const { status } = admission.state;
  return { available, asked: status === "sent" || status === "queued", status, ask };
}

const ASK_LABEL_KEYS: Readonly<Record<string, string>> = {
  sending: "pr.askingAgent",
  error: "pr.tryAgain",
};

/** The actions are absent from the Snoozed list, where an item can only be restored or opened. */
export function PullRequestInboxRow({
  item,
  hidden = false,
  onChanged,
  navigation,
}: InboxItemRowProps<InboxPRTask>) {
  const { t } = useTranslation();
  const fix = useAskAgentToFix(item, onChanged);
  const offered = fix.available && !hidden;
  return (
    <InboxItemFrame
      item={item}
      hidden={hidden}
      onChanged={onChanged}
      navigation={navigation}
      title={item.task_title || item.task_id}
      details={<PullRequestDetails item={item} />}
      status={
        offered && fix.asked ? (
          <span
            className="inline-flex min-h-7 items-center gap-1 text-xs font-medium text-emerald-700 dark:text-emerald-400"
            role="status"
            data-testid="inbox-agent-asked"
          >
            <IconCheck className="size-3.5" aria-hidden="true" />
            {t("needsYouInbox:pr.agentAsked")}
          </span>
        ) : undefined
      }
      mainAction={
        offered && !fix.asked ? (
          <Button
            type="button"
            variant="outline"
            className="cursor-pointer"
            disabled={fix.status === "sending"}
            onClick={fix.ask}
            data-testid="inbox-ask-agent"
            data-inbox-main-action=""
          >
            {t(`needsYouInbox:${ASK_LABEL_KEYS[fix.status] ?? "pr.askAgentToFix"}`)}
          </Button>
        ) : undefined
      }
      error={
        offered && fix.status === "error" ? (
          <p
            className="mt-0.5 text-xs text-destructive"
            role="alert"
            data-testid="inbox-ask-agent-error"
          >
            {t("needsYouInbox:pr.askFailed")}
          </p>
        ) : undefined
      }
    />
  );
}
