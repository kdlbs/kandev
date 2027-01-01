"use client";

import { useState } from "react";
import Link from "@/components/routing/app-link";
import { Button } from "@kandev/ui/button";
import { IconAlertTriangle, IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { formatRelative } from "@/lib/i18n/formats";
import { executorProfileCredentialsPath } from "@/lib/settings/executor-settings-routes";
import type {
  EnvironmentSetupAgentReadiness,
  EnvironmentSetupReadinessResponse,
} from "@/lib/api/domains/environment-setup-api";
import type { TaskCreateEnvironmentSetupReadinessView } from "@/components/task-create-dialog-types";

function warnMessage(
  agent: EnvironmentSetupAgentReadiness,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  const name = agent.agent_name || agent.agent_profile_id;
  switch (agent.state) {
    case "failed":
      return t("task:environmentSetupWarnFailed", { agent: name });
    case "changed":
      return t("task:environmentSetupWarnChanged", { agent: name });
    case "stale":
      return t("task:environmentSetupWarnStale", {
        agent: name,
        time: agent.checked_at ? formatRelative(agent.checked_at) : "",
      });
    case "untested":
      return t("task:environmentSetupWarnUntested", { agent: name });
    default:
      return null;
  }
}

function focusAgentControl(agent: EnvironmentSetupAgentReadiness, startingAgentProfileId?: string) {
  const sourceIds = agent.source_agent_profile_ids ?? [];
  const targetsWorkflow = sourceIds.length > 0 || (agent.step_names ?? []).length > 0;
  if (targetsWorkflow && agent.agent_profile_id !== startingAgentProfileId) {
    const findOverride = (sourceId: string) =>
      Array.from(
        document.querySelectorAll<HTMLElement>(
          '[data-testid^="task-create-workflow-agent-override-"]',
        ),
      )
        .find((element) => element.getAttribute("data-testid")?.endsWith(`-${sourceId}`))
        ?.querySelector<HTMLElement>('[data-testid="agent-profile-selector"]') ?? null;
    let target = sourceIds.map(findOverride).find(Boolean) ?? null;
    if (!target) {
      target =
        document.querySelector<HTMLElement>(
          '[data-testid^="task-create-workflow-agent-override-"] [data-testid="agent-profile-selector"]',
        ) ?? null;
    }
    if (!target) {
      const trigger = document.querySelector<HTMLElement>(
        '[data-testid="task-create-advanced-settings-trigger"]',
      );
      trigger?.click();
      window.setTimeout(() => {
        document
          .querySelector<HTMLElement>(
            '[data-testid^="task-create-workflow-agent-override-"] [data-testid="agent-profile-selector"]',
          )
          ?.focus();
      }, 0);
      return;
    }
    target.scrollIntoView?.({ block: "center" });
    target.focus();
    return;
  }
  const target = document.querySelector<HTMLElement>('[data-testid="agent-profile-selector"]');
  target?.scrollIntoView?.({ block: "center" });
  target?.focus();
}

function ReadinessBlockedRow({
  agent,
  profileId,
  profileName,
  startingAgentProfileId,
}: {
  agent: EnvironmentSetupAgentReadiness;
  profileId: string;
  profileName: string;
  startingAgentProfileId?: string;
}) {
  const { t } = useTranslation();
  const name = agent.agent_name || agent.agent_profile_id;
  const steps = (agent.step_names ?? []).filter(Boolean);
  return (
    <div
      role="alert"
      className="rounded-md border border-destructive/40 bg-destructive/5 p-2.5 text-xs"
      data-testid={`task-create-readiness-${agent.agent_profile_id}`}
      data-readiness-state="missing_credentials"
    >
      <div className="flex items-start gap-2">
        <IconAlertTriangle className="mt-0.5 size-4 shrink-0 text-destructive" />
        <div className="min-w-0 flex-1 space-y-1">
          <div className="font-medium">
            {t("task:environmentSetupBlockedStart", { agent: name, profile: profileName })}
          </div>
          {steps.length > 0 && (
            <div className="text-muted-foreground">
              {t("task:environmentSetupUsedBySteps", { steps: steps.join(", ") })}
            </div>
          )}
          <div className="flex flex-wrap gap-2 pt-1">
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="cursor-pointer max-md:min-h-11"
              onClick={() => focusAgentControl(agent, startingAgentProfileId)}
              data-testid="task-create-readiness-change-agent"
            >
              {t("task:environmentSetupChangeAgent")}
            </Button>
            <Button asChild size="sm" variant="outline" className="cursor-pointer max-md:min-h-11">
              <Link
                href={executorProfileCredentialsPath(profileId)}
                data-testid="task-create-readiness-add-credentials"
              >
                {t("task:environmentSetupAddCredentials")}
              </Link>
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}

function ReadinessWarnRow({
  agent,
  loading,
  onTestAgent,
}: {
  agent: EnvironmentSetupAgentReadiness;
  loading: boolean;
  onTestAgent?: (agentProfileId: string) => void | Promise<void>;
}) {
  const { t } = useTranslation();
  const [testing, setTesting] = useState(false);
  const message = warnMessage(agent, t);
  if (!message) return null;
  const test = async () => {
    if (!onTestAgent || testing) return;
    setTesting(true);
    try {
      await onTestAgent(agent.agent_profile_id);
    } finally {
      setTesting(false);
    }
  };
  return (
    <div
      role="status"
      className="flex flex-wrap items-start justify-between gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-2.5 text-xs"
      data-testid={`task-create-readiness-${agent.agent_profile_id}`}
      data-readiness-state={agent.state}
    >
      <div className="flex min-w-0 items-start gap-2">
        <IconInfoCircle className="mt-0.5 size-4 shrink-0 text-amber-600" />
        <div className="min-w-0">
          <div>{message}</div>
          {agent.step_names && agent.step_names.length > 0 && (
            <div className="text-muted-foreground">
              {t("task:environmentSetupUsedBySteps", { steps: agent.step_names.join(", ") })}
            </div>
          )}
        </div>
      </div>
      {onTestAgent && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          disabled={loading || testing}
          onClick={() => void test()}
          data-testid={`task-create-agent-test-${agent.agent_profile_id}`}
        >
          {testing ? t("task:environmentSetupTestingAgent") : t("task:environmentSetupTestNow")}
        </Button>
      )}
    </div>
  );
}

export function EnvironmentSetupReadinessRows({
  readiness,
}: {
  readiness?: TaskCreateEnvironmentSetupReadinessView;
}) {
  const { t } = useTranslation();
  if (!readiness) return null;
  const response: EnvironmentSetupReadinessResponse | null = readiness.response;
  const rows = (response?.agents ?? []).filter((agent) => agent.blocked || agent.warn);
  if (readiness.error) {
    return (
      <div
        role="alert"
        className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/5 p-2.5 text-xs text-destructive"
        data-testid="task-create-agent-readiness-error"
      >
        <span className="flex min-w-0 items-start gap-2">
          <IconAlertTriangle className="mt-0.5 size-4 shrink-0" />
          {t("task:environmentSetupReadinessError")}
        </span>
        {readiness.onRetry && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="cursor-pointer max-md:min-h-11"
            onClick={() => readiness.onRetry?.()}
            data-testid="task-create-agent-readiness-retry"
          >
            {t("task:environmentSetupTestNow")}
          </Button>
        )}
      </div>
    );
  }
  if (readiness.loading && rows.length === 0) {
    return (
      <div
        role="status"
        className="text-[11px] text-muted-foreground"
        data-testid="task-create-agent-readiness-loading"
      >
        {t("task:environmentSetupCheckingAgents")}
      </div>
    );
  }
  if (rows.length === 0) return null;
  const profileName = readiness.profileName || t("task:thisExecutor");
  return (
    <div className="space-y-2" data-testid="task-create-agent-readiness">
      {rows.map((agent) =>
        agent.blocked ? (
          <ReadinessBlockedRow
            key={agent.agent_profile_id}
            agent={agent}
            profileId={readiness.profileId}
            profileName={profileName}
            startingAgentProfileId={readiness.startingAgentProfileId}
          />
        ) : (
          <ReadinessWarnRow
            key={agent.agent_profile_id}
            agent={agent}
            loading={readiness.loading}
            onTestAgent={readiness.onTestAgent}
          />
        ),
      )}
    </div>
  );
}
