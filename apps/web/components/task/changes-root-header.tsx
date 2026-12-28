import { useCallback, useLayoutEffect, useRef, useState } from "react";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@kandev/ui/dropdown-menu";
import {
  IconArrowUpRight,
  IconGitPullRequest,
  IconGitMerge,
  IconGitPullRequestClosed,
  IconGitPullRequestDraft,
} from "@tabler/icons-react";
import { getPRLifecycleAccessibleLabel, isPRDraft } from "@/components/github/pr-task-icon";
import { useTranslation } from "react-i18next";
import { useActiveTaskRepositoryRoots } from "@/hooks/domains/session/use-task-repository-roots";
import { RootContextMenuIfAvailable } from "./root-context-menu";
import { ChangesPanelGroupHeader } from "./changes-panel-group-header";
import { unassignedRootPullRequestLabel, type RootPullRequest } from "./changes-root-pull-requests";
import type { ChangesTimelineRow } from "./changes-timeline-model";

function UnassignedLink({ pr }: { pr: RootPullRequest }) {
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
      <span className="truncate">{unassignedRootPullRequestLabel(pr)}</span>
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
        <UnassignedLink key={pr.pr_url} pr={pr} />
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
  const toggle = useRef<HTMLButtonElement>(null);
  const roots = useActiveTaskRepositoryRoots();
  const root =
    roots.byTrackerName.get(row.repositoryName) ??
    (!row.repositoryName && roots.roots.length === 1 ? roots.roots[0] : undefined);
  const duplicate =
    root &&
    roots.roots.some((other) => other !== root && other.repositoryName === root.repositoryName);
  const label = duplicate ? root.displayLabel : root?.repositoryName || displayName;
  return (
    <div className="relative -mx-[var(--changes-gutter)] flex min-h-8 min-w-0 items-center gap-2 px-[var(--changes-gutter)]">
      <RootContextMenuIfAvailable root={root} surface="changes">
        <ChangesPanelGroupHeader
          ref={toggle}
          className="-ml-0.75 flex-1 gap-1.75"
          label={label}
          title={root?.displayLabel ?? label}
          collapsed={row.collapsed}
          onToggle={onToggle}
          testId="changes-repo-header"
          touchMode={touchMode}
        />
      </RootContextMenuIfAvailable>
      {row.links.length > 0 && <RootLinks links={row.links} toggle={toggle} />}
    </div>
  );
}

function StatusIcon({ pr }: { pr: RootPullRequest }) {
  if (pr.state === "merged")
    return <IconGitMerge className="size-3.5 text-purple-700 dark:text-purple-400" />;
  if (pr.state === "closed")
    return <IconGitPullRequestClosed className="size-3.5 text-red-600 dark:text-red-400" />;
  if (isPRDraft(pr)) return <IconGitPullRequestDraft className="size-3.5 text-muted-foreground" />;
  return (
    <IconGitPullRequest
      className={
        pr.state === "open"
          ? "size-3.5 text-emerald-700 dark:text-emerald-400"
          : "size-3.5 text-muted-foreground"
      }
    />
  );
}

const linkWidth = "max-md:min-w-11 [@media(pointer:coarse)]:min-w-11";

function PRLink({ pr, menu = false }: { pr: RootPullRequest; menu?: boolean }) {
  const { t } = useTranslation();
  const label = [`#${pr.pr_number}`, getPRLifecycleAccessibleLabel(pr, t), pr.pr_title]
    .filter(Boolean)
    .join(" ");
  const link = (
    <a
      href={pr.pr_url}
      target="_blank"
      rel="noopener noreferrer"
      title={label}
      aria-label={label}
      className={`${linkWidth} inline-flex min-h-6 cursor-pointer items-center gap-1 text-xs hover:underline focus-visible:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11`}
    >
      <StatusIcon pr={pr} />
      <span>#{pr.pr_number}</span>
      {menu && <span className="truncate text-muted-foreground">{pr.pr_title}</span>}
    </a>
  );
  return menu ? (
    <DropdownMenuItem asChild className="w-full">
      {link}
    </DropdownMenuItem>
  ) : (
    link
  );
}

const countStyle = `${linkWidth} inline-flex min-w-6 items-center justify-center px-1.5 tabular-nums`;

function fittingCount(strip: HTMLElement) {
  const width = strip.getBoundingClientRect().width;
  const parts = Array.from(strip.children);
  const gap = parseFloat(getComputedStyle(strip).columnGap);
  let used = 0;
  // Fit counts links that leave enough room for the overflow trigger.
  let fit = 0;
  for (const [index, part] of parts.entries()) {
    const [link, more] = part.children;
    if (used + more.getBoundingClientRect().width <= width) fit = index;
    used += link.getBoundingClientRect().width;
    if (used > width) return fit;
    used += gap;
  }
  return parts.length;
}

function RootLinks({
  links,
  toggle,
}: {
  links: RootPullRequest[];
  toggle: React.RefObject<HTMLButtonElement | null>;
}) {
  const { t } = useTranslation();
  const linksContainer = useRef<HTMLDivElement>(null);
  const measure = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const setTriggerRef = useCallback(
    (element: HTMLButtonElement | null) => {
      const previous = trigger.current;
      if (!element && previous?.matches(":focus, [data-state=open]")) toggle.current?.focus();
      trigger.current = element;
    },
    [toggle],
  );
  const [visible, setVisible] = useState(links.length);
  useLayoutEffect(() => {
    const strip = measure.current!;
    function update() {
      const count = fittingCount(strip);
      const focusedLink = linksContainer.current?.querySelector<HTMLAnchorElement>("a:focus");
      const focusedIndex = links.findIndex((pr) => pr.pr_url === focusedLink?.getAttribute("href"));
      if (focusedLink && (focusedIndex < 0 || focusedIndex >= count)) toggle.current?.focus();
      if (count === links.length && trigger.current?.matches(":focus, [data-state=open]"))
        toggle.current?.focus();
      setVisible(count);
    }
    update();
    const observer = new ResizeObserver(update);
    observer.observe(strip);
    for (const part of strip.children) observer.observe(part);
    return () => observer.disconnect();
  }, [links, toggle]);
  const hidden = links.slice(visible);
  return (
    <div
      ref={linksContainer}
      className="flex shrink-0 items-center gap-2 whitespace-nowrap text-xs"
    >
      {/* Reserve 6.5rem for the toggle plus the gap. Each number includes the icon and its gap. */}
      <div
        aria-hidden="true"
        ref={measure}
        className="invisible absolute inset-x-[var(--changes-gutter)] ml-26 flex gap-2 overflow-hidden"
      >
        {links.map((pr, index) => (
          <span key={pr.pr_url} className="flex shrink-0">
            <span className={`${linkWidth} pl-4.5`}>#{pr.pr_number}</span>
            <span className={countStyle}>+{links.length - index}</span>
          </span>
        ))}
      </div>
      {links.slice(0, visible).map((pr) => (
        <PRLink key={pr.pr_url} pr={pr} />
      ))}
      {hidden.length > 0 && (
        <DropdownMenu>
          <DropdownMenuTrigger
            ref={setTriggerRef}
            aria-label={`${t("task:pullRequests")} +${hidden.length}`}
            className={`${countStyle} min-h-6 cursor-pointer rounded-md bg-muted text-muted-foreground hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11`}
          >
            +{hidden.length}
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-64">
            {hidden.map((pr) => (
              <PRLink key={pr.pr_url} pr={pr} menu />
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  );
}
