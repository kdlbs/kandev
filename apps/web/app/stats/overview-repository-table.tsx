"use client";

import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { RepositoryStatsDTO } from "@/lib/types/http";
import { formatStatCount, formatStatDuration } from "./stats-format";

type RepositorySortKey = "name" | "completed" | "time" | "insertions";
type SortDirection = "asc" | "desc";

function sortRepositories(
  repositories: RepositoryStatsDTO[],
  key: RepositorySortKey,
  direction: SortDirection,
): RepositoryStatsDTO[] {
  const sign = direction === "asc" ? 1 : -1;
  return [...repositories].sort((left, right) => {
    if (key === "name") return sign * left.repository_name.localeCompare(right.repository_name);
    const leftValue = repositorySortValue(left, key);
    const rightValue = repositorySortValue(right, key);
    return (
      sign * (leftValue - rightValue) || left.repository_name.localeCompare(right.repository_name)
    );
  });
}

function repositorySortValue(repository: RepositoryStatsDTO, key: RepositorySortKey): number {
  if (key === "completed") return repository.completed_tasks / Math.max(repository.total_tasks, 1);
  if (key === "time") return repository.total_duration_ms;
  return repository.total_insertions + repository.total_deletions;
}

const SORT_LABELS: Record<RepositorySortKey, string> = {
  name: "stats:repository",
  completed: "stats:completion",
  time: "stats:agentTime",
  insertions: "stats:codeChanges",
};

export function RepositoriesTable({ repositories }: { repositories: RepositoryStatsDTO[] }) {
  const { t } = useTranslation();
  const [sortKey, setSortKey] = useState<RepositorySortKey>("time");
  const [direction, setDirection] = useState<SortDirection>("desc");
  const [expanded, setExpanded] = useState<string | null>(null);
  const sorted = useMemo(
    () => sortRepositories(repositories, sortKey, direction),
    [repositories, sortKey, direction],
  );

  const selectSort = (next: RepositorySortKey) => {
    if (sortKey === next) setDirection((current) => (current === "asc" ? "desc" : "asc"));
    else {
      setSortKey(next);
      setDirection(next === "name" ? "asc" : "desc");
    }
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
        onToggleDirection={() => setDirection((current) => (current === "asc" ? "desc" : "asc"))}
      />
      <RepositoryDesktopTable
        repositories={sorted}
        sortKey={sortKey}
        direction={direction}
        onSort={selectSort}
      />
      <RepositoryMobileList
        repositories={sorted}
        expanded={expanded}
        onExpandedChange={setExpanded}
      />
    </div>
  );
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
    <div className="mb-3 md:hidden">
      <div className="flex items-center gap-2">
        <Select value={sortKey} onValueChange={(value) => onSelectSort(value as RepositorySortKey)}>
          <SelectTrigger aria-label={t("stats:sortRepositories")} className="min-h-11 flex-1">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {(Object.keys(SORT_LABELS) as RepositorySortKey[]).map((key) => (
              <SelectItem key={key} value={key}>
                {t(SORT_LABELS[key])}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button
          type="button"
          variant="outline"
          className="min-h-11 px-3"
          aria-label={t("stats:sortDirection")}
          onClick={onToggleDirection}
        >
          {direction === "asc" ? "↑" : "↓"}
        </Button>
      </div>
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
      <table className="w-full min-w-[560px] text-left text-sm">
        <thead className="border-b text-xs text-muted-foreground">
          <tr>
            {Object.keys(SORT_LABELS).map((key) => (
              <th
                key={key}
                scope="col"
                className={`pb-2 ${key === "time" || key === "insertions" ? "text-right" : ""}`}
              >
                <RepositorySortButton
                  sortKey={key as RepositorySortKey}
                  activeSortKey={sortKey}
                  direction={direction}
                  label={t(SORT_LABELS[key as RepositorySortKey])}
                  onSort={onSort}
                />
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {repositories.map((repository) => (
            <tr key={repository.repository_id} className="border-b last:border-b-0">
              <th scope="row" className="py-3 pr-4 text-left font-medium">
                {repository.repository_name}
              </th>
              <td className="py-3 tabular-nums">
                {formatStatCount(repository.completed_tasks).exact} /{" "}
                {formatStatCount(repository.total_tasks).exact}
              </td>
              <td className="py-3 text-right tabular-nums">
                {formatStatDuration(repository.total_duration_ms).exact}
              </td>
              <td className="py-3 text-right tabular-nums">
                <span className="text-emerald-600 dark:text-emerald-400">
                  +{formatStatCount(repository.total_insertions).exact}
                </span>
                <span className="ml-2 text-red-600 dark:text-red-400">
                  −{formatStatCount(repository.total_deletions).exact}
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function RepositorySortButton({
  sortKey,
  activeSortKey,
  direction,
  label,
  onSort,
}: {
  sortKey: RepositorySortKey;
  activeSortKey: RepositorySortKey;
  direction: SortDirection;
  label: string;
  onSort: (key: RepositorySortKey) => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      className="h-8 px-2 text-xs"
      onClick={() => onSort(sortKey)}
      aria-label={t("stats:sortBy", { field: label })}
      aria-pressed={activeSortKey === sortKey}
    >
      {label}
      {activeSortKey === sortKey && (
        <span aria-hidden="true">{direction === "asc" ? " ↑" : " ↓"}</span>
      )}
    </Button>
  );
}

function RepositoryMobileList({
  repositories,
  expanded,
  onExpandedChange,
}: {
  repositories: RepositoryStatsDTO[];
  expanded: string | null;
  onExpandedChange: (repositoryId: string | null) => void;
}) {
  return (
    <div className="space-y-2 md:hidden">
      {repositories.map((repository) => (
        <RepositoryMobileRow
          key={repository.repository_id}
          repository={repository}
          expanded={expanded === repository.repository_id}
          onToggle={() =>
            onExpandedChange(
              expanded === repository.repository_id ? null : repository.repository_id,
            )
          }
        />
      ))}
    </div>
  );
}

function RepositoryMobileRow({
  repository,
  expanded,
  onToggle,
}: {
  repository: RepositoryStatsDTO;
  expanded: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const detailId = `repository-lines-${repository.repository_id}`;
  return (
    <div className="rounded-sm border px-3 py-2" data-testid="stats-repository-row">
      <button
        type="button"
        className="flex min-h-11 w-full items-center gap-2 text-left"
        aria-expanded={expanded}
        aria-controls={detailId}
        onClick={onToggle}
      >
        {expanded ? (
          <IconChevronDown aria-hidden="true" className="h-4 w-4 shrink-0" />
        ) : (
          <IconChevronRight aria-hidden="true" className="h-4 w-4 shrink-0" />
        )}
        <span
          data-testid="stats-repository-name"
          className="min-w-0 flex-1 truncate text-sm font-medium"
        >
          {repository.repository_name}
        </span>
        <span className="shrink-0 text-xs tabular-nums">
          {formatStatCount(repository.completed_tasks).exact}/
          {formatStatCount(repository.total_tasks).exact}
        </span>
        <span className="shrink-0 text-xs tabular-nums">
          {formatStatDuration(repository.total_duration_ms).short}
        </span>
      </button>
      {expanded && (
        <div id={detailId} className="ml-6 border-t pt-2 text-xs text-muted-foreground">
          <span>{t("stats:linesChanged")}: </span>
          <span className="text-emerald-600 dark:text-emerald-400">
            +{formatStatCount(repository.total_insertions).exact}
          </span>
          <span className="ml-2 text-red-600 dark:text-red-400">
            −{formatStatCount(repository.total_deletions).exact}
          </span>
        </div>
      )}
    </div>
  );
}
