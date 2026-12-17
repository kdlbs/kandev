"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconCircleDashedX, IconHourglass } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { cn } from "@/lib/utils";
import type {
  TaskEnvironmentConflictOrigin,
  TaskEnvironmentSourceDisposition,
} from "@/lib/types/task-environment";
import { EnvironmentHint } from "./environment-hint";

// i18n-exempt: fixed mask glyphs, the accessible name is translated.
export const MASK = "••••••";

type EnvironmentRowProps = {
  name: string;
  value?: ReactNode;
  states?: ReactNode;
  actions?: ReactNode;
  pending?: boolean;
  testId?: string;
};

/**
 * One environment entry. Desktop: key, value, state icons, and actions on one
 * line, actions on hover or focus. Coarse pointers: key and states, then value
 * and always-visible actions.
 */
export function EnvironmentRow({
  name,
  value,
  states,
  actions,
  pending,
  testId,
}: EnvironmentRowProps) {
  const { t } = useTranslation();
  return (
    <div
      className={cn(
        "group/row mx-1 flex min-h-7 items-center gap-2 rounded-[5px] py-0.5 pr-1 pl-9 hover:bg-muted/60 focus-within:bg-muted/60",
        "pointer-coarse:mx-2 pointer-coarse:grid pointer-coarse:grid-cols-[minmax(0,1fr)_auto] pointer-coarse:gap-x-2 pointer-coarse:gap-y-0 pointer-coarse:py-1 pointer-coarse:pl-6",
        pending && "bg-warning/11 hover:bg-warning/16 focus-within:bg-warning/16",
      )}
      data-testid={testId}
      data-pending={pending ? "" : undefined}
    >
      <code
        className="max-w-[55%] min-w-[7.5rem] shrink-0 truncate font-mono text-xs font-normal text-foreground/80 pointer-coarse:col-start-1 pointer-coarse:row-start-1 pointer-coarse:max-w-none pointer-coarse:min-w-0 pointer-coarse:text-[13px]"
        title={name}
      >
        {name}
      </code>
      <span className="flex min-w-0 flex-1 items-center gap-1 truncate font-mono text-xs text-muted-foreground pointer-coarse:col-start-1 pointer-coarse:row-start-2 pointer-coarse:text-[13px]">
        {value}
      </span>
      <span className="flex shrink-0 items-center gap-1 pointer-coarse:col-start-2 pointer-coarse:row-start-1 pointer-coarse:justify-self-end pointer-coarse:gap-0">
        {pending && <PendingHint />}
        {states}
      </span>
      {actions && (
        <span
          className="ml-auto flex shrink-0 items-center opacity-0 group-hover/row:opacity-100 group-focus-within/row:opacity-100 pointer-coarse:col-start-2 pointer-coarse:row-start-2 pointer-coarse:ml-0 pointer-coarse:justify-self-end pointer-coarse:opacity-100"
          aria-label={t("task:envPanelRowActions", { name })}
          role="group"
        >
          {actions}
        </span>
      )}
    </div>
  );
}

function PendingHint() {
  const { t } = useTranslation();
  return (
    <EnvironmentHint
      label={t("task:envPanelPendingLabel")}
      description={t("task:envPanelPendingInfo")}
      className="text-warning"
      testId="env-row-pending"
    >
      <IconHourglass aria-hidden />
    </EnvironmentHint>
  );
}

export function MaskedValue() {
  const { t } = useTranslation();
  return (
    <span className="font-mono text-xs" aria-label={t("task:envPanelMaskedValue")}>
      {MASK}
    </span>
  );
}

/** A reference to a stored secret, shown in place of a value. */
export function SecretReference({ icon, name }: { icon: ReactNode; name: string }) {
  return (
    <span className="flex min-w-0 items-center gap-1 text-foreground">
      {icon}
      <span className="truncate">{name}</span>
    </span>
  );
}

export function MissingReference() {
  const { t } = useTranslation();
  return (
    <span className="flex min-w-0 items-center gap-1 text-destructive">
      <EnvironmentHint
        label={t("task:envPanelMissingSecret")}
        description={t("task:envPanelMissingSecretDetail")}
        testId="env-row-missing"
      >
        <IconCircleDashedX aria-hidden />
      </EnvironmentHint>
      <span className="truncate">{t("task:envPanelMissingSecret")}</span>
    </span>
  );
}

/** Generic reference state that never exposes an inaccessible identifier. */
export function ReferenceUnavailable({ loading = false }: { loading?: boolean }) {
  const { t } = useTranslation();
  return (
    <span role="status" className="truncate font-sans text-muted-foreground">
      {t(loading ? "task:envPanelLoading" : "task:envPanelNotVisible")}
    </span>
  );
}

function useOriginLabel() {
  const { t } = useTranslation();
  return (origin: TaskEnvironmentConflictOrigin) => {
    if (origin.kind === "repository") {
      return t("task:envPanelOriginRepository", { name: origin.name ?? "" });
    }
    if (origin.kind === "executor_profile") return t("task:envPanelOriginExecutorProfile");
    if (origin.kind === "agent_profile") return t("task:envPanelOriginAgentProfile");
    return t("task:envPanelOriginOther");
  };
}

/** Conflict state icon naming every source that defines the key. */
export function ConflictHint({ origins }: { origins: TaskEnvironmentConflictOrigin[] }) {
  const { t } = useTranslation();
  const label = useOriginLabel();
  return (
    <EnvironmentHint
      label={t("task:envPanelConflict", { origins: origins.map(label).join(", ") })}
      description={t("task:envPanelConflictNotice")}
      className="text-destructive"
      testId="env-row-conflict"
    >
      <IconAlertTriangle aria-hidden />
    </EnvironmentHint>
  );
}

const DISPOSITION_COPY: Record<TaskEnvironmentSourceDisposition, string> = {
  selected: "task:envPanelDispositionSelected",
  excluded: "task:envPanelDispositionExcluded",
  overridden: "task:envPanelDispositionOverridden",
  conflicting: "task:envPanelDispositionConflicting",
};

export function SourceDisposition({
  disposition,
  testId,
}: {
  disposition: TaskEnvironmentSourceDisposition | undefined;
  testId: string;
}) {
  const { t } = useTranslation();
  if (!disposition) return null;
  return (
    <span
      role="status"
      className="rounded border border-border px-1 text-[10px] leading-4 text-muted-foreground"
      data-testid={testId}
    >
      {t(DISPOSITION_COPY[disposition])}
    </span>
  );
}

/** Text conflict mark for editors, where explanations stay visible. */
export function ConflictBadge({ origins }: { origins: TaskEnvironmentConflictOrigin[] }) {
  const { t } = useTranslation();
  const label = useOriginLabel();
  return (
    <Badge variant="destructive" title={t("task:envPanelConflictNotice")}>
      {t("task:envPanelConflict", { origins: origins.map(label).join(", ") })}
    </Badge>
  );
}
