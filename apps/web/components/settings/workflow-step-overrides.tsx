"use client";

import { Fragment, type ReactNode } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { IconChevronRight, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { AgentLogo } from "@/components/agent-logo";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { useHealthyAgentProfiles } from "@/hooks/domains/settings/use-healthy-agent-profiles";
import type { AvailableAgent, WorkflowStep } from "@/lib/types/http";
import type { ConfigureSessionRule } from "@/lib/types/workflow-actions";
import { cn } from "@/lib/utils";
import { STEP_ICON_BUTTON_CLASS, STEP_TEXT_ACTION_CLASS } from "./workflow-pipeline-editor-helpers";
import {
  buildAgentChoices,
  configureSessionAction,
  withoutConfigureSession,
} from "./workflow-session-config-shared";

const CARRY_DESCRIPTION_KEYS = {
  keep: "workflows:sessionOverrideKeep",
  restore_original: "workflows:sessionOverrideRestoreOriginal",
  restore_user_settings: "workflows:sessionOverrideRestoreUser",
} as const;

function overrideDescription(
  rule: ConfigureSessionRule,
  agents: AvailableAgent[],
  t: TFunction,
): string {
  if (rule.operation !== "set") return t(CARRY_DESCRIPTION_KEYS[rule.operation]);
  const config = agents.find((agent) => agent.name === rule.agent_name)?.model_config;
  const model = config?.available_models?.find((item) => item.id === rule.model)?.name;
  const options = Object.entries(rule.config_options ?? {}).map(([id, value]) => {
    const option = config?.config_options?.find((item) => item.id === id);
    return option?.options?.find((item) => item.value === value)?.name ?? value;
  });
  return [model ?? rule.model, ...options].filter(Boolean).join(" / ");
}

/** Shows the step's agent overrides beside the agent choice, with their editor below. */
export function SessionOverrideSummary({
  step,
  open,
  onOpenChange,
  onUpdate,
  readOnly,
  editor,
}: {
  step: WorkflowStep;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
  editor: ReactNode;
}) {
  const { t } = useTranslation();
  const families = buildAgentChoices(useHealthyAgentProfiles());
  const agents = useAvailableAgents().items;
  const action = configureSessionAction(step);
  if (!action) return editor;
  const rules = action.config?.rules ?? [];

  return (
    <div
      className="rounded-md border border-border/70 px-3 py-2 text-sm"
      data-testid="session-override-summary"
    >
      <div className="flex items-center gap-1">
        <h4 className="min-w-0 flex-1 font-medium">{t("workflows:sessionOverrideTitle")}</h4>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn(STEP_TEXT_ACTION_CLASS, "text-primary")}
          aria-expanded={open}
          onClick={() => onOpenChange(!open)}
          data-testid="session-override-edit"
        >
          {t(open ? "workflows:stepRuleDone" : "workflows:sessionOverrideEdit")}
          {!open && <IconChevronRight className="size-3.5" aria-hidden="true" />}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={STEP_ICON_BUTTON_CLASS}
          disabled={readOnly}
          aria-label={t("workflows:sessionOverrideRemove")}
          onClick={() => onUpdate(withoutConfigureSession(step))}
          data-testid="session-override-remove"
        >
          <IconX className="size-4" aria-hidden="true" />
        </Button>
      </div>
      {!open && (
        <dl className="grid grid-cols-[max-content_minmax(0,1fr)] gap-x-6 gap-y-1 pb-1">
          {rules.map((rule) => (
            <Fragment key={rule.agent_name}>
              <dt className="flex items-center gap-2 text-muted-foreground">
                <AgentLogo agentName={rule.agent_name} size={14} className="shrink-0" />
                {families.find((family) => family.name === rule.agent_name)?.label ??
                  rule.agent_name}
              </dt>
              <dd className="min-w-0 break-words">{overrideDescription(rule, agents, t)}</dd>
            </Fragment>
          ))}
        </dl>
      )}
      <div hidden={!open}>{editor}</div>
    </div>
  );
}
