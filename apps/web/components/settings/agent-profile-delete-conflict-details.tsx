import { Trans, useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import type {
  ActiveSessionInfo,
  AgentProfileDeleteConflict,
  AutomationReference,
  DynamicProfileReference,
  RoutingTierReference,
  UtilityAgentReference,
  WatcherReference,
} from "@/lib/types/agent-profile-errors";
import { groupSessionsByWorkspace } from "@/lib/settings/agent-profile-delete-conflict";
import { AgentProfileDeleteTasks } from "@/components/settings/agent-profile-delete-tasks";

const WATCHER_KIND_LABEL_KEYS: Record<WatcherReference["kind"], string> = {
  linear: "agents:watcherKindLinear",
  jira: "agents:watcherKindJira",
  github_issue: "agents:watcherKindGithubIssue",
  github_review: "agents:watcherKindGithubReview",
};

export function ProfileDeleteConflictDetails({
  conflict,
  workspaceLabels,
  providerLabels,
  failedTaskIds,
  disabled,
}: {
  conflict: AgentProfileDeleteConflict | null;
  workspaceLabels: Map<string, string>;
  providerLabels: Map<string, string>;
  failedTaskIds: string[];
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const sessions = conflict?.activeSessions ?? [];
  const tasks = sessions.filter((session) => !session.is_ephemeral);
  const quickChats = sessions.filter((session) => session.is_ephemeral);
  const watchers = conflict?.watchers ?? [];
  const routingTiers = conflict?.routingTiers ?? [];
  const automations = conflict?.automations ?? [];
  const utilityAgents = conflict?.utilityAgents ?? [];
  const dynamicProfiles = conflict?.dynamicProfiles ?? [];
  const hasHardBlockers = routingTiers.length > 0;
  const hasOnlyTaskBlockers = isOnlyTaskConflict(tasks.length, [
    quickChats,
    watchers,
    routingTiers,
    automations,
    utilityAgents,
    dynamicProfiles,
  ]);
  const finalMessage = profileDeleteFinalMessage(hasHardBlockers, hasOnlyTaskBlockers, t);

  return (
    <>
      <p>
        {hasOnlyTaskBlockers
          ? t("agents:profileInUseTasksIntro", { count: tasks.length })
          : t("agents:profileInUseIntro")}
      </p>
      <ProfileDeleteConflictSections
        hasOnlyTaskBlockers={hasOnlyTaskBlockers}
        tasks={tasks}
        quickChats={quickChats}
        watchers={watchers}
        routingTiers={routingTiers}
        automations={automations}
        dynamicProfiles={dynamicProfiles}
        utilityAgents={utilityAgents}
        workspaceLabels={workspaceLabels}
        providerLabels={providerLabels}
        failedTaskIds={failedTaskIds}
        disabled={disabled}
      />
      {finalMessage ? <p>{finalMessage}</p> : null}
    </>
  );
}

function ProfileDeleteConflictSections({
  hasOnlyTaskBlockers,
  tasks,
  quickChats,
  watchers,
  routingTiers,
  automations,
  dynamicProfiles,
  utilityAgents,
  workspaceLabels,
  providerLabels,
  failedTaskIds,
  disabled,
}: {
  hasOnlyTaskBlockers: boolean;
  tasks: ActiveSessionInfo[];
  quickChats: ActiveSessionInfo[];
  watchers: WatcherReference[];
  routingTiers: RoutingTierReference[];
  automations: AutomationReference[];
  dynamicProfiles: DynamicProfileReference[];
  utilityAgents: UtilityAgentReference[];
  workspaceLabels: Map<string, string>;
  providerLabels: Map<string, string>;
  failedTaskIds: string[];
  disabled: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      <AgentProfileDeleteTasks
        title={t("agents:conflictTasksTitle")}
        titleHidden={hasOnlyTaskBlockers}
        sessions={tasks}
        fallback={t("agents:untitledTask")}
        workspaceLabels={workspaceLabels}
        failedTaskIds={failedTaskIds}
        disabled={disabled}
      />
      <SessionConflictSection
        title={t("agents:conflictQuickChatsTitle")}
        sessions={quickChats}
        fallback={t("agents:untitledQuickChat")}
        workspaceLabels={workspaceLabels}
      />
      <WatcherConflictSection watchersByKind={groupWatchersByKind(watchers)} />
      <RoutingTierConflictSection
        routingTiers={routingTiers}
        workspaceLabels={workspaceLabels}
        providerLabels={providerLabels}
      />
      <AutomationConflictSection automations={automations} workspaceLabels={workspaceLabels} />
      <DynamicProfileConflictSection dynamicProfiles={dynamicProfiles} />
      <UtilityAgentConflictSection utilityAgents={utilityAgents} />
    </>
  );
}

function isOnlyTaskConflict(taskCount: number, otherBlockers: unknown[][]): boolean {
  return taskCount > 0 && otherBlockers.every((blockers) => blockers.length === 0);
}

function profileDeleteFinalMessage(
  hasHardBlockers: boolean,
  hasOnlyTaskBlockers: boolean,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  if (hasHardBlockers) return t("agents:changeTierMappingsFirst");
  if (!hasOnlyTaskBlockers) return t("agents:deleteAnywayConsequences");
  return null;
}

// Dynamic profiles route through this profile as one of their candidates.
// Deleting it leaves those routes pointing at a profile that no longer
// exists, so the user must see them before choosing "Delete anyway".
function DynamicProfileConflictSection({
  dynamicProfiles,
}: {
  dynamicProfiles: DynamicProfileReference[];
}) {
  const { t } = useTranslation();
  if (dynamicProfiles.length === 0) return null;
  return (
    <div className="space-y-1" data-testid="profile-conflict-dynamic-profiles">
      <p className="text-sm font-medium text-foreground">
        {t("agents:conflictDynamicProfilesTitle")}
      </p>
      <ul className="list-disc list-inside space-y-0.5">
        {dynamicProfiles.map((profile) => (
          <li key={profile.id} className="text-sm">
            {profile.name || profile.id}
          </li>
        ))}
      </ul>
    </div>
  );
}

function UtilityAgentConflictSection({
  utilityAgents,
}: {
  utilityAgents: UtilityAgentReference[];
}) {
  const { t } = useTranslation();
  if (utilityAgents.length === 0) return null;
  return (
    <div className="space-y-1" data-testid="profile-conflict-utility-agents">
      <p className="text-sm font-medium text-foreground">
        {t("agents:conflictUtilityAgentsTitle")}
      </p>
      <ul className="list-disc list-inside space-y-0.5">
        {utilityAgents.map((agent) => (
          <li key={agent.id} className="text-sm">
            {agent.name || agent.id}
          </li>
        ))}
      </ul>
    </div>
  );
}

function SessionConflictSection({
  title,
  sessions,
  fallback,
  workspaceLabels,
}: {
  title: string;
  sessions: ActiveSessionInfo[];
  fallback: string;
  workspaceLabels: Map<string, string>;
}) {
  const { t } = useTranslation();
  if (sessions.length === 0) return null;
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium text-foreground">{title}</p>
      {groupSessionsByWorkspace(sessions, (id) => workspaceLabels.get(id)).map((group) => (
        <div
          key={group.workspaceId}
          className="space-y-0.5 pl-2"
          data-testid="profile-conflict-workspace-group"
        >
          <h3
            className="text-xs font-medium break-words"
            data-testid="profile-conflict-workspace-name"
          >
            {group.workspaceName ||
              workspaceLabels.get(group.workspaceId) ||
              t("agents:conflictUnknownWorkspace")}
          </h3>
          <ul className="list-disc list-inside space-y-0.5 pl-2">
            {group.sessions.map((s) => (
              <li key={s.task_id} className="text-sm">
                {s.task_title || fallback}
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}

function WatcherConflictSection({
  watchersByKind,
}: {
  watchersByKind: Record<string, WatcherReference[]>;
}) {
  const { t } = useTranslation();
  const entries = Object.entries(watchersByKind);
  if (entries.length === 0) return null;
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium text-foreground">{t("agents:conflictWatchersTitle")}</p>
      <ul className="list-disc list-inside space-y-0.5">
        {entries.map(([kind, items]) => (
          <li key={kind} className="text-sm">
            <span className="font-medium">
              {watcherKindLabel(t, kind as WatcherReference["kind"])}:
            </span>{" "}
            {items.map((w) => w.label || w.id).join(", ")}
          </li>
        ))}
      </ul>
    </div>
  );
}

// Enabled automations bound to this profile. Listed separately from sessions
// because nothing is running: an automation is a standing instruction, and the
// damage shows up on its next firing rather than now.
function AutomationConflictSection({
  automations,
  workspaceLabels,
}: {
  automations: AutomationReference[];
  workspaceLabels: Map<string, string>;
}) {
  const { t } = useTranslation();
  if (automations.length === 0) return null;
  return (
    <div className="space-y-1" data-testid="delete-conflict-automations">
      <p className="text-sm font-medium text-foreground">{t("agents:conflictAutomationsTitle")}</p>
      <ul className="list-disc list-inside space-y-0.5">
        {automations.map((ref) => (
          <li key={ref.id} className="text-sm">
            <Trans
              i18nKey="agents:conflictAutomationRow"
              values={{
                name: ref.name,
                workspace: formatLookupLabel(workspaceLabels, ref.workspace_id),
              }}
            >
              <span className="font-medium" />
            </Trans>
          </li>
        ))}
      </ul>
    </div>
  );
}

function RoutingTierConflictSection({
  routingTiers,
  workspaceLabels,
  providerLabels,
}: {
  routingTiers: RoutingTierReference[];
  workspaceLabels: Map<string, string>;
  providerLabels: Map<string, string>;
}) {
  const { t } = useTranslation();
  if (routingTiers.length === 0) return null;
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium text-foreground">{t("agents:conflictTierMappingsTitle")}</p>
      <ul className="list-disc list-inside space-y-0.5">
        {routingTiers.map((ref) => (
          <li key={`${ref.workspace_id}-${ref.provider_id}-${ref.tier}`} className="text-sm">
            <Trans
              i18nKey="agents:conflictTierMappingRow"
              values={{
                tier: formatRoutingTier(ref.tier),
                workspace: formatLookupLabel(workspaceLabels, ref.workspace_id),
                provider: formatLookupLabel(providerLabels, ref.provider_id),
              }}
            >
              <span className="font-medium" />
            </Trans>
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * The watcher `kind` is the wire enum; only its label is copy. An unknown kind
 * echoes the raw value rather than inventing one.
 */
function watcherKindLabel(t: TFunction, kind: WatcherReference["kind"]): string {
  const key = WATCHER_KIND_LABEL_KEYS[kind];
  return key ? t(key) : kind;
}

/**
 * `tier` is a routing wire value (`fast`, `heavy`, …), not copy — it is
 * title-cased for display and never translated.
 */
function formatRoutingTier(tier: string): string {
  return tier.charAt(0).toUpperCase() + tier.slice(1);
}

function formatLookupLabel(labels: Map<string, string>, id: string): string {
  const label = labels.get(id);
  return label && label !== id ? `${label} (${id})` : id;
}

function groupWatchersByKind(watchers: WatcherReference[]): Record<string, WatcherReference[]> {
  return watchers.reduce<Record<string, WatcherReference[]>>((acc, w) => {
    (acc[w.kind] ??= []).push(w);
    return acc;
  }, {});
}
