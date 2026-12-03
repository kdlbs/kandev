import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { PRAttentionTask } from "@/lib/types/pr-attention";
import { InboxOpenTaskLink } from "./inbox-open-task-link";
export function PRAttentionRow({ task }: { task: PRAttentionTask }) {
  const { t, i18n } = useTranslation();
  return (
    <article className="min-w-0 space-y-2 p-4" data-testid="pr-attention-row">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="min-w-0 break-words text-sm font-medium">{task.task_title}</h3>
        <Button
          asChild
          variant="outline"
          className={controlSizingClassName("standard", "cursor-pointer")}
        >
          <InboxOpenTaskLink taskId={task.task_id}>
            {t("needsYouInbox:pr.openTask")}
          </InboxOpenTaskLink>
        </Button>
      </div>
      {task.prs.map((pr) => (
        <div key={pr.association_id} className="flex min-w-0 flex-wrap items-center gap-2 text-xs">
          {pr.url ? (
            <a
              href={pr.url}
              target="_blank"
              rel="noopener noreferrer"
              className="cursor-pointer break-all underline underline-offset-4 max-md:py-3 [@media(pointer:coarse)]:py-3"
            >
              {pr.owner}/{pr.repo} #{pr.number}
            </a>
          ) : (
            <span className="break-all">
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
        </div>
      ))}
      {task.prs_incomplete && (
        <p className="text-xs text-muted-foreground">{t("needsYouInbox:pr.incompletePRs")}</p>
      )}
    </article>
  );
}
