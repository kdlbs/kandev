import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { useAgentProjectHistory } from "@/hooks/domains/agent-projects/use-agent-projects";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import type { Task } from "@/lib/types/http";

export function AgentProjectReportDialog({ task, projectId }: { task: Task; projectId: string }) {
  const params = useSearchParams();
  const reportId = params.get("report");
  const router = useRouter();
  const { t } = useTranslation();
  const history = useAgentProjectHistory(task.workspace_id, projectId, Boolean(reportId));
  const report = history.items.find(
    (item) => item.report_id === reportId && item.worker_task_id === task.id,
  );
  useEffect(() => {
    if (reportId && !report && history.nextCursor && !history.loading && !history.error) {
      void history.loadMore();
    }
  }, [reportId, report, history]);
  if (!reportId) return null;
  function close() {
    const url = new URL(window.location.href);
    url.searchParams.delete("report");
    router.replace(url.pathname + url.search + url.hash);
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent className="max-h-[80dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="break-words">{task.title}</DialogTitle>
          <DialogDescription>
            {report
              ? t("projects:revision", { generation: report.generation })
              : t("projects:openReport")}
          </DialogDescription>
        </DialogHeader>
        {report ? (
          <>
            <p className="whitespace-pre-wrap break-words text-sm">{report.summary}</p>
            {report.artifacts.map((artifact) => (
              <code className="break-all text-xs" key={artifact}>
                {artifact}
              </code>
            ))}
          </>
        ) : (
          <p role="status">
            {!history.error && (history.loading || history.nextCursor)
              ? t("common:loading")
              : t("projects:historyLoadFailed")}
          </p>
        )}
      </DialogContent>
    </Dialog>
  );
}
