import { IconArrowUpRight, IconGitPullRequest } from "@tabler/icons-react";
import { getPRLifecycleAccessibleLabel, isPRDraft } from "@/components/github/pr-task-icon";
import { useTranslation } from "react-i18next";
import { useActiveTaskRepositoryRoots } from "@/hooks/domains/session/use-task-repository-roots";
import { RootContextMenuIfAvailable } from "./root-context-menu";
import { ChangesPanelGroupHeader } from "./changes-panel-group-header";
import type { RootPullRequest } from "./changes-root-pull-requests";
import type { ChangesTimelineRow } from "./changes-timeline-model";

function PullRequestLink({ pr, unassigned }: { pr: RootPullRequest; unassigned?: boolean }) {
  const { t } = useTranslation();
  const status = getPRLifecycleAccessibleLabel(pr, t);
  let color = "text-muted-foreground";
  if (pr.state === "merged") color = "text-purple-700 dark:text-purple-400";
  else if (pr.state === "open" && !isPRDraft(pr)) color = "text-emerald-700 dark:text-emerald-400";
  return (
    <a
      href={pr.pr_url}
      target="_blank"
      rel="noopener noreferrer"
      title={pr.pr_url}
      className="inline-flex min-w-0 items-center gap-1 min-h-6 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 text-xs cursor-pointer hover:underline"
    >
      <IconGitPullRequest className="size-3.5 shrink-0" />
      {unassigned && (
        <span className="truncate">
          {pr.owner}/{pr.repo}
        </span>
      )}
      <span>#{pr.pr_number}</span>
      <IconArrowUpRight className="size-3 shrink-0 text-muted-foreground" />
      {status && <span className={color}>{status}</span>}
    </a>
  );
}

export function UnassignedPullRequests({ links }: { links: RootPullRequest[] }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col items-start gap-1 py-1 text-xs">
      <span className="text-muted-foreground">{t("task:pullRequests")}</span>
      {links.map((pr) => (
        <PullRequestLink key={pr.pr_url} pr={pr} unassigned />
      ))}
    </div>
  );
}

export function ChangesRootHeader({
  row,
  displayName,
  onToggle,
  touchMode,
}: {
  row: Extract<ChangesTimelineRow, { kind: "repository" }>;
  displayName: string;
  onToggle: () => void;
  touchMode: boolean;
}) {
  const roots = useActiveTaskRepositoryRoots();
  const root =
    roots.byTrackerName.get(row.repositoryName) ??
    (!row.repositoryName && roots.roots.length === 1 ? roots.roots[0] : undefined);
  const duplicate =
    root &&
    roots.roots.some((other) => other !== root && other.repositoryName === root.repositoryName);
  const label = duplicate ? root.displayLabel : root?.repositoryName || displayName;
  return (
    <div className="-mx-[var(--changes-gutter)] flex min-h-8 min-w-0 flex-wrap items-center justify-between gap-x-2 bg-muted px-[var(--changes-gutter)] shadow-[inset_0_-1px] shadow-foreground/10">
      <RootContextMenuIfAvailable root={root} surface="changes">
        <ChangesPanelGroupHeader
          className="flex-1 basis-24"
          label={label}
          title={root?.displayLabel ?? label}
          collapsed={row.collapsed}
          onToggle={onToggle}
          testId="changes-repo-header"
          touchMode={touchMode}
        />
      </RootContextMenuIfAvailable>
      {row.links.map((pr) => (
        <PullRequestLink key={pr.pr_url} pr={pr} />
      ))}
    </div>
  );
}
