"use client";

import { useTranslation } from "react-i18next";
import { IconKey, IconRobot, IconServer, IconSquareKey } from "@tabler/icons-react";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflict } from "@/lib/types/task-environment";
import {
  EnvironmentGroup,
  EnvironmentGroupNote,
  ReadOnlyHint,
  SettingsLink,
} from "./environment-group";
import { EnvironmentHint } from "./environment-hint";
import { ConflictHint, EnvironmentRow, MaskedValue, SecretReference } from "./environment-row";
import { filterGroupRows } from "./environment-filter";
import type { ProfileSource } from "./environment-profiles";
import { buildProfileRows, type ProfileRow } from "./environment-sources-model";
import { useEnvironmentView } from "./environment-view-context";

type ProfileKind = "executor_profile" | "agent_profile";

const GROUP_COPY: Record<ProfileKind, { title: string; none: string; rank: 1 | 2 }> = {
  executor_profile: {
    title: "task:envPanelGroupExecutorProfile",
    none: "task:envPanelNoExecutorProfile",
    rank: 1,
  },
  agent_profile: {
    title: "task:envPanelGroupAgentProfile",
    none: "task:envPanelNoAgentProfile",
    rank: 2,
  },
};

function ProfileValue({ row }: { row: ProfileRow }) {
  const { t } = useTranslation();
  if (row.source === "secret") {
    const label = row.secretName
      ? t("task:envPanelSourceSecret", { name: row.secretName })
      : t("task:envPanelSourceSecretUnknown");
    return (
      <SecretReference
        name={row.secretName ?? ""}
        icon={
          <EnvironmentHint
            label={label}
            className="-mx-0.5 text-muted-foreground pointer-coarse:-mx-3.5"
          >
            <IconKey aria-hidden />
          </EnvironmentHint>
        }
      />
    );
  }
  if (row.source === "workspace_slot") {
    return (
      <SecretReference
        name=""
        icon={
          <EnvironmentHint
            label={t("task:envPanelSourceWorkspaceSlot")}
            className="-mx-0.5 text-muted-foreground pointer-coarse:-mx-3.5"
          >
            <IconSquareKey aria-hidden />
          </EnvironmentHint>
        }
      />
    );
  }
  return <MaskedValue />;
}

function ProfileRows({
  kind,
  rows,
  pendingKeys,
}: {
  kind: ProfileKind;
  rows: ProfileRow[];
  pendingKeys: Set<string>;
}) {
  return (
    <>
      {rows.map((row) => (
        <EnvironmentRow
          key={row.key}
          name={row.key}
          testId={`env-${kind}-${row.key}`}
          pending={pendingKeys.has(row.key)}
          value={<ProfileValue row={row} />}
          states={row.conflict && <ConflictHint origins={row.conflict} />}
        />
      ))}
    </>
  );
}

function ProfileStatusNote({ kind, source }: { kind: ProfileKind; source: ProfileSource }) {
  const { t } = useTranslation();
  if (source.status === "loading") {
    return <EnvironmentGroupNote>{t("task:envPanelLoading")}</EnvironmentGroupNote>;
  }
  if (source.status === "none") {
    return <EnvironmentGroupNote>{t(GROUP_COPY[kind].none)}</EnvironmentGroupNote>;
  }
  if (source.status === "not_visible") {
    return <EnvironmentGroupNote>{t("task:envPanelNotVisible")}</EnvironmentGroupNote>;
  }
  return <EnvironmentGroupNote>{t("task:envPanelNoEnvVars")}</EnvironmentGroupNote>;
}

/** Read-only executor or agent profile environment with a link to its Settings page. */
export function ProfileGroup({
  kind,
  source,
  secrets,
  conflicts,
}: {
  kind: ProfileKind;
  source: ProfileSource;
  secrets: SecretListItem[];
  conflicts: TaskEnvironmentConflict[];
}) {
  const { t } = useTranslation();
  const { filter, pendingKeys } = useEnvironmentView();
  const copy = GROUP_COPY[kind];
  const kindLabel = t(copy.title);
  const ready = source.status === "ready";
  const rows = ready ? buildProfileRows(source.envVars, secrets, conflicts, kind) : [];
  const visible = filterGroupRows(
    rows,
    (row) => ({ pending: pendingKeys.has(row.key), conflict: Boolean(row.conflict) }),
    filter,
  );
  if (visible.hidden) return null;
  const Icon = kind === "executor_profile" ? IconServer : IconRobot;
  return (
    <EnvironmentGroup
      id={kind.replace("_", "-")}
      title={ready ? source.name : kindLabel}
      icon={
        <span role="img" aria-label={kindLabel} title={kindLabel}>
          <Icon aria-hidden />
        </span>
      }
      rank={copy.rank}
      count={{ matched: visible.rows.length, total: visible.total }}
      pendingCount={rows.filter((row) => pendingKeys.has(row.key)).length}
      info={t("task:envPanelImpactProfile")}
      states={<ReadOnlyHint description={t("task:envPanelProfileReadOnly")} />}
      actions={ready && <SettingsLink href={source.href} name={source.name} />}
      defaultOpen={kind === "executor_profile"}
    >
      {visible.rows.length > 0 ? (
        <ProfileRows kind={kind} rows={visible.rows} pendingKeys={pendingKeys} />
      ) : (
        <ProfileStatusNote kind={kind} source={source} />
      )}
    </EnvironmentGroup>
  );
}
