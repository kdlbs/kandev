"use client";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconPlus, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from "@kandev/ui/select";
import { useHealthyAgentProfiles } from "@/hooks/domains/settings/use-healthy-agent-profiles";
import { cn } from "@/lib/utils";
import type { WorkflowStep } from "@/lib/types/http";
import type { AgentRule } from "@/lib/types/workflow-actions";
import { AgentProfilePicker } from "./agent-profile-picker";
import { buildAgentChoices, configureSessionAction } from "./workflow-session-config-shared";
import { agentRules, withAgentRules } from "./workflow-step-agent-rules-shared";
import { HelpTip, workflowPhraseControlClassName } from "./workflow-pipeline-editor-helpers";

type Props = {
  step: WorkflowStep;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
};
const target = "cursor-pointer min-h-7 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

function agentRulesConflictKey(step: WorkflowStep) {
  if (step.session_target) return "workflows:agentRulesOffForTarget";
  if (configureSessionAction(step)) return "workflows:agentRulesOffForOverrides";
  return undefined;
}

export function WorkflowStepAgentRules({ step, onUpdate, readOnly }: Props) {
  const { t } = useTranslation();
  const profiles = useHealthyAgentProfiles().filter((p) => p.enabled !== false);
  const families = buildAgentChoices(profiles);
  const rules = agentRules(step);
  const unused = families.filter((f) => !rules.some((r) => r.initial_agent_name === f.name));
  const save = (next: AgentRule[]) => onUpdate(withAgentRules(step, next));
  function add() {
    const family = unused[0]?.name;
    const profile = profiles.find((p) => p.agent_name !== family) ?? profiles[0];
    if (family && profile)
      save([...rules, { initial_agent_name: family, agent_profile_id: profile.id }]);
  }
  function update(index: number, change: Partial<AgentRule>) {
    save(rules.map((r, i) => (i === index ? { ...r, ...change } : r)));
  }
  return (
    <div
      className={cn(
        "min-w-0 space-y-2 text-sm",
        rules.length > 0 && "border-l-2 border-primary/30 pl-3",
      )}
      data-testid="agent-rules"
    >
      {rules.map((rule, i) => {
        const family = rule.initial_agent_name;

        return (
          <div
            key={i}
            className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-2 md:flex md:flex-wrap"
          >
            <span className="col-span-2">{t("workflows:agentRuleWhen")}</span>
            <RuleFamily
              family={family}
              index={i}
              readOnly={readOnly}
              families={families.filter((f) => f.name === family || unused.includes(f))}
              onChange={(name) => update(i, { initial_agent_name: name })}
            />
            <span className="col-span-2">{t("workflows:agentRuleUse")}</span>
            <div className="col-span-2 min-w-0 md:max-w-72">
              <AgentProfilePicker
                profiles={profiles}
                value={rule.agent_profile_id}
                onValueChange={(id) => update(i, { agent_profile_id: id })}
                disabled={readOnly}
                ariaLabel={t("workflows:agentProfile")}
                testId={`agent-rule-profile-${i}`}
                triggerClassName={workflowPhraseControlClassName(
                  false,
                  cn(target, "[&_svg]:opacity-100"),
                )}
                unavailableLabel={t("workflows:agentRuleUnavailable", {
                  name: rule.agent_profile_id,
                })}
              />
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className={
                target +
                " col-start-2 row-start-2 size-7 max-md:size-11 [@media(pointer:coarse)]:size-11"
              }
              disabled={readOnly}
              onClick={() => save(rules.filter((_, idx) => idx !== i))}
              aria-label={t("workflows:agentRuleRemove")}
            >
              <IconX className="size-4" />
            </Button>
          </div>
        );
      })}
      {rules.length > 0 && (
        <p className="text-xs text-muted-foreground">{t("workflows:agentRuleFallback")}</p>
      )}
      <AddAgentRule step={step} disabled={readOnly || !unused.length} onAdd={add} />
    </div>
  );
}

function AddAgentRule({
  step,
  disabled,
  onAdd,
}: {
  step: WorkflowStep;
  disabled: boolean;
  onAdd: () => void;
}) {
  const { t } = useTranslation();
  const conflictKey = agentRulesConflictKey(step);
  if (conflictKey) {
    return (
      <p className="text-xs text-muted-foreground" data-testid="agent-rules-off">
        {t(conflictKey)}
      </p>
    );
  }
  return (
    <div className="flex items-center gap-1">
      <Button
        type="button"
        variant="ghost"
        size="sm"
        data-testid="add-agent-rule"
        className={target}
        disabled={disabled}
        onClick={onAdd}
      >
        <IconPlus className="size-4" />
        {t("workflows:agentRuleAdd")}
      </Button>
      <HelpTip testId={step.id + "-agent-rule-help"} text={t("workflows:agentRuleHelp")} />
    </div>
  );
}

function RuleFamily({
  family,
  index,
  readOnly,
  families,
  onChange,
}: {
  family: string;
  index: number;
  readOnly: boolean;
  families: ReturnType<typeof buildAgentChoices>;
  onChange: (name: string) => void;
}) {
  const { t } = useTranslation();
  const available = families.some((f) => f.name === family);
  return (
    <Select value={family} disabled={readOnly} onValueChange={(name) => onChange(name)}>
      <SelectTrigger
        data-testid={`agent-rule-family-${index}`}
        aria-label={t("workflows:agentRuleWhen")}
        className={workflowPhraseControlClassName(false, cn(target, "gap-1.5 [&>svg]:hidden"))}
      >
        <SelectValue />
        <span className="flex shrink-0 items-center">
          <IconChevronDown className="size-3.5" />
        </span>
      </SelectTrigger>
      <SelectContent>
        {!available && (
          <SelectItem disabled value={family}>
            {t("workflows:agentRuleUnavailable", { name: family })}
          </SelectItem>
        )}
        {families.map((f) => (
          <SelectItem key={f.name} value={f.name}>
            {f.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
