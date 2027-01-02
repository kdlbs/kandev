"use client";

import { IconArrowDown, IconArrowUp } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { RepositoryStatsDTO } from "@/lib/types/http";
import { LinesChanged } from "./lines-changed";
import { formatStatCount, formatStatDuration } from "./stats-format";

type RepositorySortKey = "name" | "completed" | "time" | "insertions";
type SortDirection = "asc" | "desc";

const SORT_KEYS: RepositorySortKey[] = ["name", "completed", "time", "insertions"];
const SORT_LABELS: Record<RepositorySortKey, string> = {
  name: "stats:repository",
  completed: "stats:completedColumn",
  time: "stats:agentTime",
  insertions: "stats:linesChanged",
};

function sortRepositories(
  repositories: RepositoryStatsDTO[],
  key: RepositorySortKey,
  direction: SortDirection,
): RepositoryStatsDTO[] {
  const sign = direction === "asc" ? 1 : -1;
  return [...repositories].sort((left, right) => {
    if (key === "name") return sign * left.repository_name.localeCompare(right.repository_name);
    const difference = repositorySortValue(left, key) - repositorySortValue(right, key);
    return sign * difference || left.repository_name.localeCompare(right.repository_name);
  });
}

function repositorySortValue(repository: RepositoryStatsDTO, key: RepositorySortKey): number {
  if (key === "completed") return completedShare(repository);
  if (key === "time") return repository.total_duration_ms;
  return repository.total_insertions + repository.total_deletions;
}

function completedShare(repository: RepositoryStatsDTO): number {
  return repository.completed_tasks / Math.max(repository.total_tasks, 1);
}

export function RepositoriesTable({ repositories }: { repositories: RepositoryStatsDTO[] }) {
  const { t } = useTranslation();
  const [sortKey, setSortKey] = useState<RepositorySortKey>("time");
  const [direction, setDirection] = useState<SortDirection>("desc");
  const sorted = useMemo(
    () => sortRepositories(repositories, sortKey, direction),
    [repositories, sortKey, direction],
  );
  const toggleDirection = () => setDirection((current) => (current === "asc" ? "desc" : "asc"));
  const selectSort = (next: RepositorySortKey) => {
    if (sortKey === next) {
      toggleDirection();
      return;
    }
    setSortKey(next);
    setDirection(next === "name" ? "asc" : "desc");
  };

  if (repositories.length === 0) {
    return <p className="py-4 text-sm text-muted-foreground">{t("stats:noRepositoryStatsYet")}</p>;
  }

  return (
    <div data-testid="stats-repositories">
      <RepositorySortControls
        sortKey={sortKey}
        direction={direction}
        onSelectSort={selectSort}
        onToggleDirection={toggleDirection}
      />
      <RepositoryDesktopTable
        repositories={sorted}
        sortKey={sortKey}
        direction={direction}
        onSort={selectSort}
      />
      <ul className="divide-y border-t md:hidden">
        {sorted.map((repository) => (
          <RepositoryMobileRow key={repository.repository_id} repository={repository} />
        ))}
      </ul>
    </div>
  );
}

function DirectionIcon({ direction }: { direction: SortDirection }) {
  const Arrow = direction === "asc" ? IconArrowUp : IconArrowDown;
  return <Arrow className="size-3" aria-hidden="true" />;
}

function RepositorySortControls({
  sortKey,
  direction,
  onSelectSort,
  onToggleDirection,
}: {
  sortKey: RepositorySortKey;
  direction: SortDirection;
  onSelectSort: (key: RepositorySortKey) => void;
  onToggleDirection: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="mb-1 flex items-center gap-1 md:hidden">
      <Select value={sortKey} onValueChange={(value) => onSelectSort(value as RepositorySortKey)}>
        <SelectTrigger aria-label={t("stats:sortRepositories")}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {SORT_KEYS.map((key) => (
            <SelectItem key={key} value={key}>
              {t(SORT_LABELS[key])}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="cursor-pointer"
        aria-label={t("stats:sortDirection")}
        onClick={onToggleDirection}
      >
        <DirectionIcon direction={direction} />
      </Button>
    </div>
  );
}

function RepositoryDesktopTable({
  repositories,
  sortKey,
  direction,
  onSort,
}: {
  repositories: RepositoryStatsDTO[];
  sortKey: RepositorySortKey;
  direction: SortDirection;
  onSort: (key: RepositorySortKey) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="hidden overflow-x-auto md:block">
      <table className="w-full min-w-[32rem] text-left text-xs">
        <thead className="text-muted-foreground">
          <tr className="border-b">
            {SORT_KEYS.map((key) => (
              <th
                key={key}
                scope="col"
                aria-sort={sortKey === key ? `${direction}ending` : "none"}
                className={`pb-1 pr-4 font-normal last:pr-0 ${key === "time" || key === "insertions" ? "text-right" : ""}`}
              >
                <button
                  type="button"
                  className="inline-flex min-h-7 cursor-pointer items-center gap-1 rounded-sm outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:min-h-11"
                  onClick={() => onSort(key)}
                  aria-label={t("stats:sortBy", { field: t(SORT_LABELS[key]) })}
                  aria-pressed={sortKey === key}
                >
                  {t(SORT_LABELS[key])}
                  {sortKey === key && <DirectionIcon direction={direction} />}
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {repositories.map((repository) => (
            <tr key={repository.repository_id} className="border-b last:border-b-0">
              <th scope="row" className="w-2/5 max-w-0 py-2 pr-4 text-left font-normal">
                <span className="block truncate" title={repository.repository_name}>
                  {repository.repository_name}
                </span>
              </th>
              <td className="whitespace-nowrap py-2 pr-4 tabular-nums">
                <span className="flex items-center gap-2">
                  <CompletionBar share={completedShare(repository)} />
                  {completedText(repository, t)}
                </span>
              </td>
              <td className="whitespace-nowrap py-2 pr-4 text-right tabular-nums">
                {formatStatDuration(repository.total_duration_ms).exact}
              </td>
              <td className="whitespace-nowrap py-2 text-right tabular-nums">
                <LinesChanged
                  insertions={repository.total_insertions}
                  deletions={repository.total_deletions}
                />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function CompletionBar({ share }: { share: number }) {
  return (
    <span className="h-1 w-16 shrink-0 overflow-hidden rounded-full bg-muted" aria-hidden="true">
      <span
        className="block h-full rounded-full bg-primary"
        style={{ width: `${Math.min(100, share * 100)}%` }}
      />
    </span>
  );
}

function completedText(
  repository: RepositoryStatsDTO,
  t: (key: string, options?: Record<string, unknown>) => string,
): string {
  return t("stats:completedOfTotal", {
    completed: formatStatCount(repository.completed_tasks).exact,
    total: formatStatCount(repository.total_tasks).exact,
  });
}

function RepositoryMobileRow({ repository }: { repository: RepositoryStatsDTO }) {
  const { t } = useTranslation();
  return (
    <li
      className="flex min-w-0 items-center justify-between gap-3 py-2.5"
      data-testid="stats-repository-row"
    >
      <div className="min-w-0">
        <div data-testid="stats-repository-name" className="truncate text-sm">
          {repository.repository_name}
        </div>
        <div className="mt-0.5 flex flex-wrap gap-x-2 text-xs tabular-nums text-muted-foreground">
          <span>{t("stats:completedTasksText", { text: completedText(repository, t) })}</span>
          <LinesChanged
            insertions={repository.total_insertions}
            deletions={repository.total_deletions}
          />
        </div>
      </div>
      <span className="shrink-0 text-sm tabular-nums">
        {formatStatDuration(repository.total_duration_ms).short}
      </span>
    </li>
  );
}
