"use client";

import { useTranslation } from "react-i18next";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflict } from "@/lib/types/task-environment";
import { EnvironmentGroup, EnvironmentGroupNote } from "./environment-group";
import { ConflictBadge, EnvironmentRow, MaskedValue } from "./environment-row";
import type { ProfileSource } from "./environment-profiles";
import { buildProfileRows, type ProfileRow } from "./environment-sources-model";

type ProfileKind = "executor_profile" | "agent_profile";

const GROUP_COPY: Record<ProfileKind, { title: string; scope: string; none: string }> = {
  executor_profile: {
    title: "task:envPanelGroupExecutorProfile",
    scope: "task:envPanelScopeExecutorProfile",
    none: "task:envPanelNoExecutorProfile",
  },
  agent_profile: {
    title: "task:envPanelGroupAgentProfile",
    scope: "task:envPanelScopeAgentProfile",
    none: "task:envPanelNoAgentProfile",
  },
};

function useRowDetail() {
  const { t } = useTranslation();
  return (row: ProfileRow) => {
    if (row.source === "secret") {
      return row.secretName
        ? t("task:envPanelSourceSecret", { name: row.secretName })
        : t("task:envPanelSourceSecretUnknown");
    }
    if (row.source === "workspace_slot") return t("task:envPanelSourceWorkspaceSlot");
    return t("task:envPanelSourceLiteral");
  };
}

function ProfileRows({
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
  const detail = useRowDetail();
  if (source.status === "loading") {
    return <EnvironmentGroupNote>{t("task:envPanelLoading")}</EnvironmentGroupNote>;
  }
  if (source.status === "none")
    return <EnvironmentGroupNote>{t(GROUP_COPY[kind].none)}</EnvironmentGroupNote>;
  if (source.status === "not_visible") {
    return <EnvironmentGroupNote>{t("task:envPanelNotVisible")}</EnvironmentGroupNote>;
  }
  const rows = buildProfileRows(source.envVars, secrets, conflicts, kind);
  if (rows.length === 0)
    return <EnvironmentGroupNote>{t("task:envPanelNoEnvVars")}</EnvironmentGroupNote>;
  return (
    <>
      {rows.map((row) => (
        <EnvironmentRow
          key={row.key}
          name={row.key}
          testId={`env-${kind}-${row.key}`}
          detail={detail(row)}
          badges={row.conflict ? <ConflictBadge origins={row.conflict} /> : undefined}
          value={<MaskedValue />}
        />
      ))}
    </>
  );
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
  const copy = GROUP_COPY[kind];
  const name = source.status === "ready" ? source.name : undefined;
  return (
    <EnvironmentGroup
      id={kind.replace("_", "-")}
      title={name ? t("task:envPanelGroupWithName", { group: t(copy.title), name }) : t(copy.title)}
      scope={t(copy.scope)}
      impact={t("task:envPanelImpactProfile")}
      readOnly
      settingsHref={source.status === "ready" ? source.href : undefined}
      defaultOpen={false}
    >
      <ProfileRows kind={kind} source={source} secrets={secrets} conflicts={conflicts} />
    </EnvironmentGroup>
  );
}
