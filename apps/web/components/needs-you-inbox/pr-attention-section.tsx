import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useAppStore } from "@/components/state-provider";
import { selectPRAttention } from "@/lib/needs-you-inbox/attention-count";
import { hasScope, SCOPE } from "@/lib/types/team-access";
import { PRAttentionRow } from "./pr-attention-row";
import { PRAttentionStatusNotice } from "./pr-attention-status-notice";
function isPRAttentionSectionIncomplete(entry: ReturnType<typeof selectPRAttention>) {
  return (
    !entry.complete ||
    entry.hasMore ||
    entry.status === "error" ||
    (entry.health.state !== "ready" && entry.health.state !== "not_configured")
  );
}

export function PRAttentionSection() {
  const { t } = useTranslation();
  const entry = useAppStore(selectPRAttention);
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const identity = useAppStore((s) => `${s.auth.mode}|${s.auth.user?.id ?? ""}`);
  const canManage = useAppStore((s) =>
    hasScope(
      s.workspaces.items.find((w) => w.id === s.workspaces.activeId)?.scopes,
      SCOPE.workspaceManage,
    ),
  );
  const retry = useAppStore((s) => s.requestPRAttentionRetry);
  const more = useAppStore((s) => s.requestPRAttentionLoadMore);
  const incomplete = isPRAttentionSectionIncomplete(entry);
  if (!workspaceId) return null;
  if (!incomplete && entry.health.state === "not_configured" && entry.tasks.length === 0) {
    return null;
  }
  return (
    <section className="space-y-3" aria-label={t("needsYouInbox:pr.heading")}>
      <h2 className="text-sm font-medium">
        {t("needsYouInbox:pr.heading")}{" "}
        <span className="text-muted-foreground">
          {entry.count > 0 ? entry.count : ""}
          {incomplete ? " !" : ""}
        </span>
      </h2>
      {incomplete && (
        <PRAttentionStatusNotice
          entry={entry}
          identity={identity}
          workspaceId={workspaceId}
          canManage={canManage}
          onRetry={retry}
        />
      )}
      {entry.tasks.length > 0 && (
        <div className="divide-y divide-border overflow-hidden rounded-lg border border-border">
          {entry.tasks.map((task) => (
            <PRAttentionRow key={task.task_id} task={task} />
          ))}
        </div>
      )}
      {entry.status === "loading" && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("common:loading")}
        </p>
      )}
      {entry.loadMoreError && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("needsYouInbox:pr.loadMoreError")}
        </p>
      )}
      {entry.hasMore && entry.nextCursor && (
        <Button
          variant="outline"
          className={controlSizingClassName("standard", "cursor-pointer")}
          disabled={entry.loadingMore}
          onClick={more}
        >
          {t("needsYouInbox:pr.loadMore")}
        </Button>
      )}
    </section>
  );
}
