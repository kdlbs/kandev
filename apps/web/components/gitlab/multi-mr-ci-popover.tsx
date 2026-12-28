"use client";

import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ChangeRequestTabs,
  changeRequestTabDomId,
  type ChangeRequestTab,
} from "@/components/integrations/change-request-tabs";
import type { TaskMR } from "@/lib/types/gitlab";
import { MRCIPopover } from "./mr-ci-popover";
import { mrKey, mrLink } from "./mr-link";
import { MRStatusIcon, selectChipMR } from "./mr-task-icon";

/** The MR popover body, with one pill per MR when a task links several. */
export function MultiMRCIPopover({
  mrs,
  defaultId,
  taskId,
  enabled,
  canLink,
  onOpenDetailPanel,
  onLink,
  onUnlink,
}: {
  mrs: TaskMR[];
  defaultId?: string;
  taskId: string;
  enabled: boolean;
  canLink: boolean;
  onOpenDetailPanel?: (mr: TaskMR) => void;
  onLink: () => void;
  onUnlink: (associationId: string) => void;
}) {
  const { t } = useTranslation();
  const uid = useId();
  // Pinned when the popover mounts and changed only by a tab. A pinned MR
  // that disappears renders no body rather than another MR, so Merge and
  // Unlink can never act on an MR the user did not see under the pointer.
  const [selectedId, setSelectedId] = useState<string | null>(
    () => defaultId ?? (selectChipMR(mrs) ?? mrs[0])?.id ?? null,
  );
  const selected = mrs.find((mr) => mr.id === selectedId);
  if (!selected && mrs.length <= 1) return null;

  const body = selected ? (
    <MRCIPopover
      key={selected.id}
      mr={selected}
      taskId={taskId}
      enabled={enabled}
      canLink={canLink}
      onOpenDetailPanel={onOpenDetailPanel ? () => onOpenDetailPanel(selected) : undefined}
      onLink={onLink}
      onUnlink={() => onUnlink(selected.id)}
    />
  ) : null;
  if (mrs.length === 1) return body;

  const tabs: ChangeRequestTab[] = mrs.map((mr) => {
    const identity = `${mr.project_path} !${mr.mr_iid}`;
    return {
      key: mrKey(mr),
      label: `!${mr.mr_iid}`,
      accessibleName: identity,
      title: identity,
      icon: <MRStatusIcon mr={mr} className="h-3.5 w-3.5" />,
      testId: `mr-popover-tab-${mrKey(mr)}`,
      link: mrLink(mr, t),
      unlink: {
        run: () => onUnlink(mr.id),
        pending: false,
        testId: `mr-popover-remove-${mrKey(mr)}`,
      },
    };
  });
  const panelId = `${uid}-mr-panel`;
  return (
    <div data-testid="mr-multi-popover" className="flex flex-col gap-2">
      <ChangeRequestTabs
        tabs={tabs}
        selectedKey={selected ? mrKey(selected) : ""}
        onSelect={(key) => setSelectedId(mrs.find((mr) => mrKey(mr) === key)?.id ?? null)}
        uid={uid}
        panelId={panelId}
        ariaLabel={t("gitlab:mergeRequests")}
        testId="mr-multi-popover-tabs"
      />
      {selected ? (
        <div
          role="tabpanel"
          id={panelId}
          aria-labelledby={changeRequestTabDomId(uid, mrKey(selected))}
        >
          {body}
        </div>
      ) : null}
    </div>
  );
}
