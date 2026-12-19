"use client";

import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { IconHourglass } from "@tabler/icons-react";
import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";
import { hasRecord, type PendingState } from "./environment-pending";

function pendingKeyChangeLabel(key: TaskEnvironmentKeyChange): string {
  if (key.change === "added") return "task:envPanelPendingAdded";
  if (key.change === "removed") return "task:envPanelPendingRemoved";
  if (key.cause === "secret_value") return "task:envPanelPendingSecretRotated";
  if (key.cause === "definition") return "task:envPanelPendingDefinitionChanged";
  return "task:envPanelPendingChanged";
}

function PendingKeyList({ keys }: { keys: TaskEnvironmentKeyChange[] }) {
  const { t } = useTranslation();
  return (
    <p>
      <span className="font-semibold">
        {t("task:envPanelPendingNotice", { count: keys.length })}
      </span>{" "}
      {keys.map((key, index) => (
        <span key={key.key}>
          {index > 0 && ", "}
          <code className="font-mono text-[11.5px]" data-testid="env-apply-notice-key">
            {key.key}
          </code>{" "}
          <span
            data-testid="env-apply-notice-key-change"
            data-change={key.change}
            data-cause={key.cause ?? "unknown"}
          >
            {t(pendingKeyChangeLabel(key))}
          </span>
        </span>
      ))}
    </p>
  );
}

/** Lists only changes from a verified record for the active session. */
export function EnvironmentApplyNotice({
  pending,
  children,
}: {
  pending: PendingState;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  if (!hasRecord(pending) || pending.keys.length === 0) return null;
  return (
    <div
      className="mx-2 mt-2 mb-1 space-y-1.5 rounded-md border border-warning/40 bg-warning/9 py-2 px-2.5 text-xs leading-relaxed"
      role="status"
      data-testid="env-apply-notice"
    >
      <div className="flex gap-2">
        <IconHourglass className="mt-0.5 size-3.5 shrink-0 text-warning" aria-hidden />
        <div className="min-w-0 flex-1 space-y-1">
          <p className="font-semibold">{t("task:envPanelApplyNotice")}</p>
          <p className="text-muted-foreground">{t("task:envPanelPendingInfo")}</p>
          <PendingKeyList keys={pending.keys} />
          {children}
        </div>
      </div>
    </div>
  );
}
