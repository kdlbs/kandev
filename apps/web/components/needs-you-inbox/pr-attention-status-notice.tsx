import { useEffect, useState, type MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import type { PRAttentionWorkspaceState } from "@/lib/state/slices/pr-attention/types";
import {
  isPRAttentionNoticeHidden,
  prAttentionNoticeKey,
  setPRAttentionNoticeHidden,
} from "@/lib/needs-you-inbox/pr-attention-notice-preference";

export function PRAttentionStatusNotice(props: {
  entry: PRAttentionWorkspaceState;
  identity: string;
  workspaceId: string;
  canManage: boolean;
  onRetry: () => void;
}) {
  const noticeClass = props.entry.status === "error" ? "read_error" : props.entry.health.state;
  const storageKey = prAttentionNoticeKey(
    props.identity,
    props.workspaceId,
    `${noticeClass}:${props.entry.health.category ?? ""}`,
  );
  return (
    <ScopedStatusNotice
      key={storageKey}
      {...props}
      storageKey={storageKey}
      noticeClass={noticeClass}
    />
  );
}
function StatusExplanation({
  entry,
  message,
  coolingDown,
}: {
  entry: PRAttentionWorkspaceState;
  message: string;
  coolingDown: boolean;
}) {
  const { t, i18n } = useTranslation();
  return (
    <>
      <p>{t(`needsYouInbox:pr.health.${message}`)}</p>
      {entry.retryAt && coolingDown && (
        <p>
          {t("needsYouInbox:pr.retryAfter", {
            time: new Date(entry.retryAt).toLocaleTimeString(i18n.language),
          })}
        </p>
      )}
      {entry.health.observed_at && (
        <p>
          {t("needsYouInbox:pr.lastObserved", {
            time: new Date(entry.health.observed_at).toLocaleString(i18n.language),
          })}
        </p>
      )}
    </>
  );
}

function ScopedStatusNotice({
  entry,
  workspaceId,
  canManage,
  onRetry,
  storageKey,
  noticeClass,
}: {
  entry: PRAttentionWorkspaceState;
  workspaceId: string;
  canManage: boolean;
  onRetry: () => void;
  storageKey: string;
  noticeClass: string;
}) {
  const { t } = useTranslation();
  const coolingDown = useRetryDeadline(entry.retryAt);
  const [expanded, setExpanded] = useState(() => !isPRAttentionNoticeHidden(storageKey));
  const config = noticeClass === "not_configured" || noticeClass === "auth_required";
  const category =
    entry.status === "error" ? "unavailable" : (entry.health.category ?? "unavailable");
  let message: string = category;
  if (entry.status === "ready" && entry.health.state === "ready") message = "incomplete";
  if (config) message = noticeClass;
  const disabled = entry.status === "loading" || coolingDown;
  // Safari does not focus a clicked button, so keep the place for the keyboard.
  const toggle = (event: MouseEvent<HTMLButtonElement>) => {
    setPRAttentionNoticeHidden(storageKey, expanded);
    setExpanded(!expanded);
    event.currentTarget.focus();
  };
  return (
    <div
      className="flex flex-wrap items-center gap-x-2 gap-y-1 px-2.5 text-xs text-muted-foreground"
      data-testid="pr-attention-status"
      data-read-status={entry.status}
    >
      <p role="status" className="font-medium">
        {t("needsYouInbox:pr.statusUnavailable")}
      </p>
      {expanded && <StatusExplanation entry={entry} message={message} coolingDown={coolingDown} />}
      <div className="flex flex-wrap items-center gap-x-2">
        {expanded && config && canManage && (
          <Button asChild variant="outline" className="cursor-pointer">
            <Link
              href={`/settings/workspaces/${encodeURIComponent(workspaceId)}/integrations/github`}
            >
              {t("needsYouInbox:pr.settings")}
            </Link>
          </Button>
        )}
        {expanded && (
          <Button
            variant="outline"
            className="cursor-pointer"
            disabled={disabled}
            onClick={onRetry}
          >
            {t("needsYouInbox:pr.retry")}
          </Button>
        )}
        <Button
          variant="ghost"
          className="cursor-pointer aria-expanded:bg-transparent"
          aria-expanded={expanded}
          onClick={toggle}
        >
          {expanded ? t("needsYouInbox:pr.hide") : t("needsYouInbox:pr.details")}
        </Button>
      </div>
    </div>
  );
}

function useRetryDeadline(retryAt?: string) {
  const [now, setNow] = useState(Date.now);
  const deadline = retryAt ? Date.parse(retryAt) : 0;
  useEffect(() => {
    const remaining = deadline - Date.now();
    if (remaining <= 0) return;
    const timer = setTimeout(() => setNow(Date.now()), Math.min(remaining, 2_147_483_647));
    return () => clearTimeout(timer);
  }, [deadline, now]);
  return deadline > Math.max(now, Date.now());
}
