"use client";

import { useState } from "react";
import {
  IconChevronDown,
  IconChevronRight,
  IconCircleCheck,
  IconCircleDot,
  IconCircleX,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  ChangeRequestCheckRowItem,
  type ChangeRequestCheckCounts,
  type ChangeRequestCheckRow,
} from "./change-request-ci-anatomy";

type Bucket = {
  kind: "failed" | "in_progress" | "passed";
  state: ChangeRequestCheckRow["state"];
  labelKey: string;
  count: (counts: ChangeRequestCheckCounts) => number;
};

// Problems first. Labels are catalog keys because this table is built at module load.
const BUCKETS: Bucket[] = [
  {
    kind: "failed",
    state: "failure",
    labelKey: "integrations:checksFailed",
    count: (c) => c.failed,
  },
  {
    kind: "in_progress",
    state: "pending",
    labelKey: "integrations:checksRunning",
    count: (c) => c.pending,
  },
  {
    kind: "passed",
    state: "success",
    labelKey: "integrations:checksPassed",
    count: (c) => c.passed,
  },
];

function BucketIcon({ kind }: { kind: Bucket["kind"] }) {
  if (kind === "passed") return <IconCircleCheck className="h-4 w-4 shrink-0 text-emerald-500" />;
  if (kind === "failed") return <IconCircleX className="h-4 w-4 shrink-0 text-red-500" />;
  return <IconCircleDot className="h-4 w-4 shrink-0 text-yellow-500 motion-safe:animate-pulse" />;
}

function CheckBucketRow({
  bucket,
  count,
  rows,
  onAddToChat,
  listPassed,
}: {
  listPassed?: boolean;
  bucket: Bucket;
  count: number;
  rows: ChangeRequestCheckRow[];
  onAddToChat?: () => void;
}) {
  const { t } = useTranslation();
  // Open by default: the popover fixes its height when it opens, so rows that
  // appear only on request would scroll inside too small a frame.
  const [open, setOpen] = useState(true);
  const expandable = (listPassed || bucket.kind !== "passed") && rows.length > 0;
  const Chevron = open ? IconChevronDown : IconChevronRight;
  const summary = (
    <>
      <BucketIcon kind={bucket.kind} />
      <span className="min-w-0 flex-1 text-left">
        <span className="block truncate text-xs font-medium">{t(bucket.labelKey)}</span>
        {expandable && !open ? (
          <span className="block truncate text-[11px] text-muted-foreground">
            {rows.map((row) => row.label).join(", ")}
          </span>
        ) : null}
      </span>
      <span
        data-testid="pr-check-group-count"
        className="text-xs tabular-nums text-muted-foreground"
      >
        {count}
      </span>
    </>
  );
  return (
    <div data-testid="pr-check-group" data-kind={bucket.kind} className="flex flex-col">
      <div className="flex min-h-9 items-center gap-2 px-1 [@media(pointer:coarse)]:min-h-12">
        {expandable ? (
          <button
            type="button"
            data-testid="pr-check-group-toggle"
            aria-expanded={open}
            onClick={() => setOpen((value) => !value)}
            className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 self-stretch rounded py-1.5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {summary}
            <Chevron className="h-3.5 w-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          </button>
        ) : (
          <div className="flex min-w-0 flex-1 items-center gap-2 py-1.5">{summary}</div>
        )}
        {onAddToChat && rows.length > 0 ? (
          <Button
            type="button"
            variant="link"
            size="sm"
            data-testid="pr-check-group-add-context"
            className="h-auto shrink-0 cursor-pointer px-0 text-xs [@media(pointer:coarse)]:min-h-11"
            onClick={onAddToChat}
          >
            {t("integrations:addToChat")}
          </Button>
        ) : null}
      </div>
      {open && expandable ? (
        <div className="flex flex-col pb-1 pl-6">
          {rows.map((row) => (
            <ChangeRequestCheckRowItem key={row.id} row={row} />
          ))}
        </div>
      ) : null}
    </div>
  );
}

/** One row per check outcome, with workflows disclosed on request. */
export function ChangeRequestCheckRows({
  counts,
  rows,
  emptyLabel,
  skippedLabel,
  onAddFailuresToChat,
  listPassed,
}: {
  /** List passed rows too; by default they are summarized as a count. */
  listPassed?: boolean;
  counts: ChangeRequestCheckCounts;
  rows: readonly ChangeRequestCheckRow[];
  emptyLabel: string;
  skippedLabel?: string;
  onAddFailuresToChat?: () => void;
}) {
  if (counts.passed + counts.pending + counts.failed === 0 && rows.length === 0) {
    return (
      <div data-testid="pr-checks-section">
        <div data-testid="pr-checks-empty" className="px-1 py-2 text-xs text-muted-foreground">
          {emptyLabel}
        </div>
      </div>
    );
  }
  return (
    <div data-testid="pr-checks-section" className="flex flex-col divide-y divide-border/50">
      {BUCKETS.map((bucket) => {
        const bucketRows = rows.filter((row) => row.state === bucket.state);
        const count = bucket.count(counts);
        if (count === 0 && bucketRows.length === 0) return null;
        return (
          <CheckBucketRow
            key={bucket.kind}
            bucket={bucket}
            count={count}
            rows={bucketRows}
            listPassed={listPassed}
            onAddToChat={bucket.kind === "failed" ? onAddFailuresToChat : undefined}
          />
        );
      })}
      {skippedLabel ? (
        <div
          data-testid="pr-checks-skipped-count"
          className="px-1 py-1.5 text-[11px] leading-snug text-muted-foreground"
        >
          {skippedLabel}
        </div>
      ) : null}
    </div>
  );
}
