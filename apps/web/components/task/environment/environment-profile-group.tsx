"use client";

import { useTranslation } from "react-i18next";
import { IconKey, IconRobot, IconServer, IconSquareKey } from "@tabler/icons-react";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflict, TaskEnvironmentSource } from "@/lib/types/task-environment";
import {
  EnvironmentGroup,
  EnvironmentGroupNote,
  EnvironmentRetryAction,
  ReadOnlyHint,
  SettingsLink,
} from "./environment-group";
import { EnvironmentHint } from "./environment-hint";
import {
  ConflictHint,
  EnvironmentRow,
  MaskedValue,
  MissingReference,
  ReferenceUnavailable,
  SecretReference,
  SourceDisposition,
} from "./environment-row";
import { filterGroupRows } from "./environment-filter";
import type { ProfileSource } from "./environment-profiles";
import {
  buildProfileRows,
  type ProfileRow,
  type SecretMetadataStatus,
} from "./environment-sources-model";
import { useEnvironmentView } from "./environment-view-context";

type ProfileKind = "executor_profile" | "agent_profile";

const GROUP_COPY: Record<
  ProfileKind,
  { title: string; none: string; impact: string; settingsHref: string; rank: 1 | 2 }
> = {
  executor_profile: {
    title: "task:envPanelGroupExecutorProfile",
    none: "task:envPanelNoExecutorProfile",
    impact: "task:envPanelImpactExecutorProfile",
    settingsHref: "/settings/executors",
    rank: 1,
  },
  agent_profile: {
    title: "task:envPanelGroupAgentProfile",
    none: "task:envPanelNoAgentProfile",
    impact: "task:envPanelImpactAgentProfile",
    settingsHref: "/settings/agents",
    rank: 2,
  },
};

function useReferenceLabel(row: ProfileRow): string {
  const { t } = useTranslation();
  if (row.source === "workspace_slot") return t("task:envPanelSourceWorkspaceSlot");
  return row.secretName
    ? t("task:envPanelSourceSecret", { name: row.secretName })
    : t("task:envPanelSourceSecretUnknown");
}

function ProfileValue({ row }: { row: ProfileRow }) {
  const label = useReferenceLabel(row);
  if (row.source === "literal") return <MaskedValue />;
  if (row.source === "secret" && row.secretStatus === "missing") return <MissingReference />;
  if (row.source === "secret" && row.secretStatus !== "ready") {
    return <ReferenceUnavailable loading={row.secretStatus === "loading"} />;
  }
  const Icon = row.source === "workspace_slot" ? IconSquareKey : IconKey;
  return (
    <SecretReference
      name={row.source === "secret" ? (row.secretName ?? "") : ""}
      icon={
        <EnvironmentHint
          label={label}
          className="-mx-0.5 text-muted-foreground pointer-coarse:-mx-3.5"
        >
          <Icon aria-hidden />
        </EnvironmentHint>
      }
    />
  );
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
          states={
            (row.conflict || row.disposition) && (
              <>
                {row.conflict && <ConflictHint origins={row.conflict} />}
                <SourceDisposition
                  disposition={row.disposition}
                  testId={`env-disposition-${kind}-${row.key}`}
                />
              </>
            )
          }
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
  secretStatus,
  conflicts,
  sources,
  retry,
  retrySecretMetadata,
}: {
  kind: ProfileKind;
  source: ProfileSource;
  secrets: SecretListItem[];
  secretStatus: SecretMetadataStatus;
  conflicts: TaskEnvironmentConflict[];
  sources: TaskEnvironmentSource[];
  retry: () => void;
  retrySecretMetadata: () => void;
}) {
  const { t } = useTranslation();
  const { filter, pendingKeys } = useEnvironmentView();
  const copy = GROUP_COPY[kind];
  const kindLabel = t(copy.title);
  const ready = source.status === "ready";
  const rows = ready
    ? buildProfileRows(source.envVars, secrets, conflicts, kind, { secretStatus, sources })
    : [];
  const secretMetadataUnavailable = rows.some((row) => row.secretStatus === "not_visible");
  const visible = filterGroupRows(
    rows,
    (row) => ({
      pending: pendingKeys.has(row.key),
      conflict: Boolean(row.conflict),
      missing: row.secretStatus === "missing",
    }),
    filter,
  );
  if (visible.hidden && source.status === "ready" && !secretMetadataUnavailable) return null;
  const Icon = kind === "executor_profile" ? IconServer : IconRobot;
  return (
    <EnvironmentGroup
      id={kind.replace("_", "-")}
      title={ready ? source.name : kindLabel}
      kind={ready ? kindLabel : undefined}
      icon={
        <span role="img" aria-label={kindLabel} title={kindLabel}>
          <Icon aria-hidden />
        </span>
      }
      rank={copy.rank}
      count={{ matched: visible.rows.length, total: visible.total }}
      pendingCount={rows.filter((row) => pendingKeys.has(row.key)).length}
      info={ready ? t(copy.impact, { name: source.name }) : undefined}
      states={<ReadOnlyHint description={t("task:envPanelProfileReadOnly")} />}
      actions={
        <>
          {source.status === "not_visible" && (
            <EnvironmentRetryAction onRetry={retry} testId={`env-retry-${kind}`} />
          )}
          {secretMetadataUnavailable && (
            <EnvironmentRetryAction
              onRetry={retrySecretMetadata}
              testId={`env-retry-secret-metadata-${kind}`}
            />
          )}
          <SettingsLink
            href={ready ? source.href : copy.settingsHref}
            name={ready ? source.name : kindLabel}
          />
        </>
      }
    >
      {visible.rows.length > 0 ? (
        <ProfileRows kind={kind} rows={visible.rows} pendingKeys={pendingKeys} />
      ) : (
        <ProfileStatusNote kind={kind} source={source} />
      )}
    </EnvironmentGroup>
  );
}
