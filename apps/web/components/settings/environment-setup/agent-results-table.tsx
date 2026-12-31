"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { IconAlertTriangle, IconRefresh } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { formatRelative } from "@/lib/i18n/formats";
import type {
  EnvironmentSetupAgentLevel,
  EnvironmentSetupAgentResult,
} from "@/lib/api/domains/environment-setup-api";
import { executorProfileCredentialsPath } from "@/lib/settings/executor-settings-routes";

export function agentSettingsHref(agentId?: string | null): string {
  return agentId ? `/settings/agents/${encodeURIComponent(agentId)}` : "/settings/agents";
}

function levelLabelKey(level: EnvironmentSetupAgentLevel): string {
  if (level === "passed") return "executors:environmentSetupLevelYes";
  if (level === "failed") return "executors:environmentSetupLevelNo";
  return "executors:environmentSetupLevelNotRun";
}

function levelTone(level: EnvironmentSetupAgentLevel): string {
  if (level === "passed") return "text-emerald-600";
  if (level === "failed") return "text-destructive";
  return "text-muted-foreground";
}

function LevelCell({ labelKey, level }: { labelKey: string; level: EnvironmentSetupAgentLevel }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 items-center justify-between gap-2 sm:block">
      <span className="text-[11px] text-muted-foreground sm:hidden">{t(labelKey)}</span>
      <span className={`text-xs ${levelTone(level)}`}>{t(levelLabelKey(level))}</span>
    </div>
  );
}

function resultFailed(result: EnvironmentSetupAgentResult): boolean {
  return (
    result.installed === "failed" || result.signed_in === "failed" || result.prompted === "failed"
  );
}

function AgentResultActions({
  result,
  profileId,
  onTestAgain,
}: {
  result: EnvironmentSetupAgentResult;
  profileId?: string;
  onTestAgain?: (agentProfileId: string) => void | Promise<void>;
}) {
  const { t } = useTranslation();
  const agentId = useAppStore(
    (state) =>
      state.agentProfiles.items.find((profile) => profile.id === result.agent_profile_id)
        ?.agent_id ?? null,
  );
  const credentialsHref = profileId
    ? executorProfileCredentialsPath(profileId)
    : agentSettingsHref(agentId);
  return (
    <div className="flex flex-wrap gap-2 sm:justify-end">
      {result.signed_in === "failed" && (
        <Button
          asChild
          size="sm"
          variant="outline"
          className={settingsActionClassName("cursor-pointer")}
        >
          <Link href={credentialsHref} data-testid="environment-setup-agent-add-credentials">
            {t("executors:environmentSetupAddCredentials")}
          </Link>
        </Button>
      )}
      {onTestAgain && !result.unsupported && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className={settingsActionClassName("cursor-pointer")}
          onClick={() => void onTestAgain(result.agent_profile_id)}
          data-testid={`environment-setup-test-agent-${result.agent_profile_id}`}
        >
          <IconRefresh className="mr-1 size-3.5" />
          {t("executors:environmentSetupTestAgain")}
        </Button>
      )}
    </div>
  );
}

function AgentResultRow({
  result,
  profileId,
  onTestAgain,
}: {
  result: EnvironmentSetupAgentResult;
  profileId?: string;
  onTestAgain?: (agentProfileId: string) => void | Promise<void>;
}) {
  const { t } = useTranslation();
  const profile = useAppStore((state) =>
    state.agentProfiles.items.find((item) => item.id === result.agent_profile_id),
  );
  const agentId = profile?.agent_id;
  const agentName = profile?.label ?? result.agent_profile_id;
  if (result.unsupported) {
    return (
      <div
        className="flex min-w-0 flex-wrap items-start justify-between gap-2 py-3"
        data-testid="environment-setup-agent-result"
        data-agent-id={result.agent_profile_id}
      >
        <div className="min-w-0">
          <div className="truncate text-xs font-medium">{agentName}</div>
          <div className="text-[11px] text-muted-foreground">
            {t("executors:environmentSetupCannotBeTested")}
          </div>
          {result.message && (
            <div className="mt-1 break-words text-[11px] text-muted-foreground">
              {result.message}
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="outline">{t("executors:environmentSetupUnsupported")}</Badge>
          <Link
            href={agentSettingsHref(agentId)}
            className="inline-flex min-h-9 cursor-pointer items-center text-xs text-primary hover:underline max-md:min-h-11"
          >
            {t("executors:environmentSetupOpenAgentSettings")}
          </Link>
        </div>
      </div>
    );
  }
  const failed = resultFailed(result);
  return (
    <div
      className="grid min-w-0 gap-2 py-3 sm:grid-cols-[minmax(0,1.3fr)_repeat(3,minmax(0,0.6fr))_minmax(0,1.4fr)] sm:items-center sm:gap-3"
      data-testid="environment-setup-agent-result"
      data-agent-id={result.agent_profile_id}
      data-agent-status={failed ? "failed" : "passed"}
    >
      <div className="flex min-w-0 items-start justify-between gap-2 sm:block">
        <div className="min-w-0">
          <div className="truncate text-xs font-medium">{agentName}</div>
          <div className="text-[11px] text-muted-foreground">
            {formatRelative(result.checked_at)}
          </div>
        </div>
        {failed && (
          <Badge variant="destructive" className="gap-1 sm:hidden">
            <IconAlertTriangle className="size-3" />
            {t("executors:environmentSetupNeedsAttention")}
          </Badge>
        )}
      </div>
      <LevelCell labelKey="executors:environmentSetupColumnInstalled" level={result.installed} />
      <LevelCell labelKey="executors:environmentSetupColumnSignedIn" level={result.signed_in} />
      <LevelCell labelKey="executors:environmentSetupColumnPrompted" level={result.prompted} />
      <div className="min-w-0 space-y-1">
        {failed && (
          <div className="flex items-start gap-1 text-[11px] text-destructive">
            <IconAlertTriangle className="mt-0.5 size-3 shrink-0" />
            {t("executors:environmentSetupNeedsAttentionDescription")}
          </div>
        )}
        {result.message && (
          <div className="break-words text-[11px] text-muted-foreground">{result.message}</div>
        )}
        <AgentResultActions result={result} profileId={profileId} onTestAgain={onTestAgain} />
      </div>
    </div>
  );
}

type AgentResultsTableProps = {
  results: EnvironmentSetupAgentResult[];
  running?: boolean;
  profileId?: string;
  onTestAgain?: (agentProfileId: string) => void | Promise<void>;
  onTestAll?: () => void | Promise<void>;
};

export function AgentResultsTable({
  results,
  running = false,
  profileId,
  onTestAgain,
  onTestAll,
}: AgentResultsTableProps) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-3" data-testid="environment-setup-agent-results">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 className="text-sm font-medium">{t("executors:environmentSetupAgentsTitle")}</h3>
          <p className="text-[11px] text-muted-foreground">
            {t("executors:environmentSetupAgentQuotaNotice")}
          </p>
        </div>
        {onTestAll && results.length > 0 && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            disabled={running}
            onClick={() => void onTestAll()}
            data-testid="environment-setup-test-all-agents"
          >
            <IconRefresh className="mr-1 size-3.5" />
            {t("executors:environmentSetupTestAgents")}
          </Button>
        )}
      </div>
      {results.length === 0 ? (
        <p className="text-xs text-muted-foreground">
          {t("executors:environmentSetupNoAgentResults")}
        </p>
      ) : (
        <>
          <div className="hidden grid-cols-[minmax(0,1.3fr)_repeat(3,minmax(0,0.6fr))_minmax(0,1.4fr)] gap-3 border-b border-border/70 pb-2 text-[11px] text-muted-foreground sm:grid">
            <span>{t("executors:environmentSetupColumnAgent")}</span>
            <span>{t("executors:environmentSetupColumnInstalled")}</span>
            <span>{t("executors:environmentSetupColumnSignedIn")}</span>
            <span>{t("executors:environmentSetupColumnPrompted")}</span>
            <span />
          </div>
          <div className="divide-y divide-border/70">
            {results.map((result) => (
              <AgentResultRow
                key={result.agent_profile_id}
                result={result}
                profileId={profileId}
                onTestAgain={onTestAgain}
              />
            ))}
          </div>
        </>
      )}
    </div>
  );
}
