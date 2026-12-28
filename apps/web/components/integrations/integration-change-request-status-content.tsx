"use client";

import {
  IconCircleCheckFilled,
  IconCircleXFilled,
  IconLoader2,
  IconPointFilled,
} from "@tabler/icons-react";
import { useEffect, useId, useRef, useState } from "react";
import { DrawerClose } from "@kandev/ui/drawer";
import { Button } from "@kandev/ui/button";
import { t } from "@/lib/i18n";
import {
  ChangeRequestCIPopoverFrame,
  ChangeRequestCommentsRow,
  ChangeRequestPopoverFooter,
  ChangeRequestReviewRow,
  type ChangeRequestCheckCounts,
} from "./change-request-ci-anatomy";
import { ChangeRequestCheckRows } from "./change-request-check-rows";
import type { ChangeRequestLink, ChangeRequestUnlinkAction } from "./change-request-link-menu";
import { ChangeRequestPopoverHeader } from "./change-request-popover-header";
import {
  ChangeRequestTabs,
  changeRequestTabDomId,
  type ChangeRequestTab,
} from "./change-request-tabs";
import type {
  IntegrationChangeRequestPipelineState,
  IntegrationChangeRequestStatusItem,
} from "./integration-change-request-status-types";

export function PipelineStatusGlyph({ state }: { state: IntegrationChangeRequestPipelineState }) {
  if (state === "success") {
    return <IconCircleCheckFilled className="h-3.5 w-3.5 text-green-500" aria-hidden="true" />;
  }
  if (state === "failure") {
    return <IconCircleXFilled className="h-3.5 w-3.5 text-red-500" aria-hidden="true" />;
  }
  if (state === "pending") {
    return (
      <IconLoader2
        className="h-3.5 w-3.5 text-yellow-500 animate-spin [animation-duration:3s]"
        aria-hidden="true"
      />
    );
  }
  return <IconPointFilled className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />;
}

function countsFor(item: IntegrationChangeRequestStatusItem): ChangeRequestCheckCounts {
  const counts = { passed: 0, pending: 0, failed: 0 };
  item.pipelineRows?.forEach((row) => {
    if (row.state === "success") counts.passed += 1;
    else if (row.state === "pending") counts.pending += 1;
    else if (row.state === "failure") counts.failed += 1;
  });
  return counts;
}

function itemLink(item: IntegrationChangeRequestStatusItem): ChangeRequestLink {
  return {
    url: item.url,
    openLabel: t("integrations:openExternally"),
    actionsLabel: t("integrations:pullRequestActions"),
    unlinkLabel: t("integrations:unlinkPullRequestNumber", { number: item.number }),
  };
}

/** Provider unlinks are aborted when the host-owned disclosure goes away. */
function useAbortableUnlinks() {
  const controllers = useRef(new Map<string, AbortController>());
  const [pending, setPending] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    const active = controllers.current;
    return () => {
      active.forEach((controller) => controller.abort());
      active.clear();
    };
  }, []);

  const run = async (id: string, unlink: (signal: AbortSignal) => void | Promise<void>) => {
    if (controllers.current.has(id)) return;
    const controller = new AbortController();
    controllers.current.set(id, controller);
    setPending(new Set(controllers.current.keys()));
    try {
      await unlink(controller.signal);
    } finally {
      controllers.current.delete(id);
      if (!controller.signal.aborted) setPending(new Set(controllers.current.keys()));
    }
  };

  return (item: IntegrationChangeRequestStatusItem): ChangeRequestUnlinkAction | undefined => {
    const { onUnlink } = item;
    if (!onUnlink) return undefined;
    return {
      run: () => void run(item.id, onUnlink),
      pending: pending.has(item.id),
      testId: `pr-popover-remove-${item.id}`,
    };
  };
}

function StatusChecks({ item }: { item: IntegrationChangeRequestStatusItem }) {
  if (item.error) {
    return <div className="px-1 py-2 text-xs text-destructive">{item.error}</div>;
  }
  const rows = item.pipelineRows ?? [];
  // Say nothing about checks until the first load answers.
  if (item.loading && rows.length === 0) return null;
  return (
    <ChangeRequestCheckRows
      counts={countsFor(item)}
      rows={rows}
      emptyLabel={t("integrations:noChecksHaveStarted")}
    />
  );
}

function StatusCard({
  item,
  unlink,
}: {
  item: IntegrationChangeRequestStatusItem;
  unlink?: ChangeRequestUnlinkAction;
}) {
  const title = `#${item.number} ${item.title || t("integrations:untitledPullRequest")}`;
  return (
    <ChangeRequestCIPopoverFrame>
      <ChangeRequestPopoverHeader
        title={title}
        link={itemLink(item)}
        unlink={unlink}
        externalLabel={t("integrations:viewPullRequestExternally", { number: item.number })}
        onOpenDetails={item.onOpenReview}
        openDetailsLabel={t("integrations:openDetails", { title })}
      />
      <div className="flex flex-col divide-y divide-border/50">
        <StatusChecks item={item} />
        {item.review ? <ChangeRequestReviewRow {...item.review} /> : null}
        {item.unresolvedComments ? (
          <ChangeRequestCommentsRow count={item.unresolvedComments} />
        ) : null}
      </div>
      <ChangeRequestPopoverFooter updatedAt={item.updatedAt} />
    </ChangeRequestCIPopoverFrame>
  );
}

export function IntegrationChangeRequestStatusContent({
  item,
  mobile,
  contained = true,
}: {
  item: IntegrationChangeRequestStatusItem;
  mobile: boolean;
  contained?: boolean;
}) {
  const unlinkFor = useAbortableUnlinks();
  const content = <StatusCard item={item} unlink={unlinkFor(item)} />;
  if (!contained) return content;
  return (
    <div
      data-testid="integration-change-request-status-scroll-body"
      className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden overscroll-contain p-2.5"
      data-vaul-no-drag={mobile ? "" : undefined}
    >
      {content}
    </div>
  );
}

export function IntegrationChangeRequestMultiStatusContent({
  items,
  mobile,
  contained = true,
}: {
  items: readonly IntegrationChangeRequestStatusItem[];
  mobile: boolean;
  contained?: boolean;
}) {
  const uid = useId();
  const unlinkFor = useAbortableUnlinks();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const item =
    items.find((candidate) => candidate.id === selectedId) ??
    items.find((candidate) => candidate.status === "failure") ??
    items[0];
  const panelId = `${uid}-change-request-panel`;
  const tabs: ChangeRequestTab[] = items.map((candidate) => {
    const identity = [candidate.repositoryLabel, `#${candidate.number}`, candidate.title]
      .filter(Boolean)
      .join(" ");
    return {
      key: candidate.id,
      label: `#${candidate.number}`,
      accessibleName: `#${candidate.number} ${candidate.title}`,
      title: identity,
      icon: <PipelineStatusGlyph state={candidate.status ?? "neutral"} />,
      testId: `pr-popover-tab-${candidate.id}`,
      link: itemLink(candidate),
      unlink: unlinkFor(candidate),
    };
  });
  return (
    <div
      data-testid={contained ? "integration-change-request-status-scroll-body" : undefined}
      className={
        contained
          ? "flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto overflow-x-hidden overscroll-contain p-2.5"
          : "flex min-h-0 flex-col gap-2"
      }
      data-vaul-no-drag={mobile ? "" : undefined}
    >
      <ChangeRequestTabs
        tabs={tabs}
        selectedKey={item.id}
        onSelect={setSelectedId}
        uid={uid}
        panelId={panelId}
        ariaLabel={t("integrations:pullRequests")}
        testId="integration-change-request-status-tabs"
      />
      <div role="tabpanel" id={panelId} aria-labelledby={changeRequestTabDomId(uid, item.id)}>
        <StatusCard key={item.id} item={item} unlink={unlinkFor(item)} />
        {mobile ? (
          <DrawerClose asChild>
            <Button
              type="button"
              variant="outline"
              className="mt-2 h-11 w-full cursor-pointer"
              onClick={item.onOpenReview}
            >
              {t("integrations:openReviewNumber", { number: item.number })}
            </Button>
          </DrawerClose>
        ) : null}
      </div>
    </div>
  );
}
