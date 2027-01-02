"use client";

import { useTranslation } from "react-i18next";
import {
  IconArrowBackUp,
  IconChevronLeft,
  IconChevronRight,
  IconFlag,
  IconRobot,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@kandev/ui/command";
import { AgentProfileOptionLabel } from "@/components/settings/agent-profile-picker";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import type {
  WorkflowProfileSessionEndPolicy,
  WorkflowProfileSessionStartPolicy,
  WorkflowSessionTarget,
  WorkflowStep,
} from "@/lib/types/http";
import {
  normalizeWorkflowProfileSessionEndPolicy,
  normalizeWorkflowProfileSessionStartPolicy,
} from "@/lib/types/http";
import { cn } from "@/lib/utils";
import type { useHealthyAgentProfiles } from "@/hooks/domains/settings/use-healthy-agent-profiles";
import { hasNoAgentSetup, profileLabel } from "./workflow-step-agent-label";
import { agentRules } from "./workflow-step-agent-rules-shared";

type StartOption = {
  value: WorkflowProfileSessionStartPolicy;
  labelKey: string;
  descriptionKey: string;
  shortLabelKey: string;
};

type EndOption = {
  value: WorkflowProfileSessionEndPolicy;
  labelKey: string;
  descriptionKey: string;
  shortLabelKey: string;
};

const START_OPTIONS: StartOption[] = [
  {
    value: "reuse",
    labelKey: "workflows:profileSessionStartReuse",
    descriptionKey: "workflows:profileSessionStartReuseDescription",
    shortLabelKey: "workflows:profileSessionStartReuseShort",
  },
  {
    value: "new",
    labelKey: "workflows:profileSessionStartNew",
    descriptionKey: "workflows:profileSessionStartNewDescription",
    shortLabelKey: "workflows:profileSessionStartNewShort",
  },
];

const END_OPTIONS: EndOption[] = [
  {
    value: "complete",
    labelKey: "workflows:profileSessionEndComplete",
    descriptionKey: "workflows:profileSessionEndCompleteDescription",
    shortLabelKey: "workflows:profileSessionEndCompleteShort",
  },
  {
    value: "park",
    labelKey: "workflows:profileSessionEndPark",
    descriptionKey: "workflows:profileSessionEndParkDescription",
    shortLabelKey: "workflows:profileSessionEndParkShort",
  },
];

const PROFILE_SESSION_LIFECYCLE_KEY = "workflows:profileSessionLifecycle";
const CHOICE_CLASS = "min-h-11 cursor-pointer";
const CHOICE_ICON_CLASS = "size-4 shrink-0 text-muted-foreground";

export type SelectorView = "profiles" | "session";

export type WorkflowSessionSelectorSurfaceProps = {
  step: WorkflowStep;
  steps: WorkflowStep[];
  profiles: ReturnType<typeof useHealthyAgentProfiles>;
  /** The profile that the workflow gives to steps without their own. */
  defaultAgentProfileId?: string;
  readOnly: boolean;
  profileSelectionDisabled: boolean;
  view: SelectorView;
  setView: (view: SelectorView) => void;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  onSelectProfile: (profileId: string) => void;
  onSelectTarget: (target: WorkflowSessionTarget) => void;
  onClose: () => void;
};

function startOption(value: unknown) {
  const normalized = normalizeWorkflowProfileSessionStartPolicy(value);
  return START_OPTIONS.find((option) => option.value === normalized) ?? START_OPTIONS[0];
}

function endOption(value: unknown) {
  const normalized = normalizeWorkflowProfileSessionEndPolicy(value);
  return END_OPTIONS.find((option) => option.value === normalized) ?? END_OPTIONS[0];
}

function ChoiceText({
  title,
  description,
  tag,
}: {
  title: string;
  description?: string;
  tag?: string;
}) {
  return (
    <span className="min-w-0 flex-1">
      <span className="flex min-w-0 items-center gap-2">
        <span className="truncate">{title}</span>
        {tag && (
          <span className="shrink-0 rounded-full border border-primary/40 px-1.5 text-[11px] leading-4 text-primary">
            {tag}
          </span>
        )}
      </span>
      {description && (
        <span className="block whitespace-normal text-xs text-muted-foreground">{description}</span>
      )}
    </span>
  );
}

/** Earlier steps that hold their own conversation, nearest first. */
function conversationSources(step: WorkflowStep, steps: WorkflowStep[]): WorkflowStep[] {
  const target = step.session_target;
  return steps
    .filter(
      (candidate) =>
        candidate.id !== step.id &&
        candidate.position < step.position &&
        !candidate.session_target &&
        (!hasNoAgentSetup(candidate) ||
          (target?.kind === "step" && target.step_id === candidate.id)),
    )
    .sort((left, right) => right.position - left.position);
}

function ConversationGroup({
  step,
  steps,
  profiles,
  defaultAgentProfileId,
  targetsDisabled,
  onSelectTarget,
}: Pick<
  WorkflowSessionSelectorSurfaceProps,
  "step" | "steps" | "profiles" | "defaultAgentProfileId" | "onSelectTarget"
> & {
  targetsDisabled: boolean;
}) {
  const { t } = useTranslation();
  const selectedTarget = step.session_target;
  const previous = steps
    .filter((candidate) => candidate.position < step.position)
    .sort((left, right) => right.position - left.position)[0];
  const sourceDescription = (source: WorkflowStep) => {
    if (agentRules(source).length > 0) return t("workflows:continueStepDescription");
    const profileId = source.agent_profile_id || defaultAgentProfileId;
    if (!profileId) return t("workflows:continueStepDescription");
    return profileLabel(profileId, profiles) ?? t("workflows:profileUnavailable");
  };

  return (
    <CommandGroup heading={t("workflows:continueConversation")}>
      {conversationSources(step, steps).map((source) => {
        const selected = selectedTarget?.kind === "step" && selectedTarget.step_id === source.id;
        return (
          <CommandItem
            key={source.id}
            value={`${source.id} ${source.name} ${sourceDescription(source)}`}
            disabled={targetsDisabled}
            aria-selected={selected}
            data-checked={selected}
            data-testid={step.id + "-session-target-step-" + source.id}
            onSelect={() => onSelectTarget({ kind: "step", step_id: source.id })}
            className={CHOICE_CLASS}
          >
            <IconArrowBackUp className={CHOICE_ICON_CLASS} aria-hidden="true" />
            <ChoiceText
              title={source.name}
              description={sourceDescription(source)}
              tag={source.id === previous?.id ? t("workflows:previousStepTag") : undefined}
            />
          </CommandItem>
        );
      })}
      <CommandItem
        value={"initial " + t("workflows:firstConversation")}
        disabled={targetsDisabled}
        aria-selected={selectedTarget?.kind === "initial"}
        data-checked={selectedTarget?.kind === "initial"}
        data-testid={step.id + "-session-target-initial"}
        onSelect={() => onSelectTarget({ kind: "initial" })}
        className={CHOICE_CLASS}
      >
        <IconFlag className={CHOICE_ICON_CLASS} aria-hidden="true" />
        <ChoiceText
          title={t("workflows:firstConversation")}
          description={t("workflows:firstConversationDescription")}
        />
      </CommandItem>
    </CommandGroup>
  );
}

function AgentProfileGroup({
  step,
  profiles,
  defaultAgentProfileId,
  readOnly,
  onSelect,
}: Pick<
  WorkflowSessionSelectorSurfaceProps,
  "step" | "profiles" | "defaultAgentProfileId" | "readOnly"
> & {
  onSelect: (profileId: string) => void;
}) {
  const { t } = useTranslation();
  const usesDefault = !step.agent_profile_id && !step.session_target;
  const defaultDescription = defaultAgentProfileId
    ? t("workflows:defaultAgentWorkflowDescription", {
        profile: profileLabel(defaultAgentProfileId, profiles) ?? t("workflows:profileUnavailable"),
      })
    : t("workflows:defaultAgentCurrentDescription");
  return (
    <CommandGroup heading={t("workflows:useAnAgent")}>
      <CommandItem
        value={"none " + t("workflows:defaultAgent")}
        disabled={readOnly}
        aria-selected={usesDefault}
        data-checked={usesDefault}
        data-testid={step.id + "-profile-option-none"}
        onSelect={() => onSelect("")}
        className={CHOICE_CLASS}
      >
        <IconRobot className={CHOICE_ICON_CLASS} aria-hidden="true" />
        <ChoiceText title={t("workflows:defaultAgent")} description={defaultDescription} />
      </CommandItem>
      {profiles.map((profile) => {
        const selected = !step.session_target && step.agent_profile_id === profile.id;
        return (
          <CommandItem
            key={profile.id}
            value={[profile.id, profile.label, profile.agent_name, profile.model]
              .filter(Boolean)
              .join(" ")}
            disabled={readOnly}
            aria-selected={selected}
            data-checked={selected}
            data-testid={step.id + "-profile-option-" + profile.id}
            onSelect={() => onSelect(profile.id)}
            className={CHOICE_CLASS}
          >
            <AgentProfileOptionLabel
              profile={profile}
              label={profile.label || profile.id}
              iconTestId={`${step.id}-profile-icon-${profile.id}`}
            />
          </CommandItem>
        );
      })}
    </CommandGroup>
  );
}

type ProfileOptionListProps = Pick<
  WorkflowSessionSelectorSurfaceProps,
  | "step"
  | "steps"
  | "profiles"
  | "defaultAgentProfileId"
  | "readOnly"
  | "profileSelectionDisabled"
  | "onSelectTarget"
  | "onSelectProfile"
> & { autoFocusSearch: boolean; listClassName: string };

function ProfileOptionList({
  step,
  steps,
  profiles,
  defaultAgentProfileId,
  readOnly,
  profileSelectionDisabled,
  onSelectTarget,
  onSelectProfile,
  autoFocusSearch,
  listClassName,
}: ProfileOptionListProps) {
  const { t } = useTranslation();
  const hasRules = agentRules(step).length > 0;
  return (
    <Command shouldFilter>
      <CommandInput
        autoFocus={autoFocusSearch}
        placeholder={t("workflows:searchStepsAndAgents")}
        aria-label={t("workflows:searchStepsAndAgents")}
      />
      <CommandList
        className={cn("overscroll-contain", listClassName)}
        onWheel={(event) => event.stopPropagation()}
      >
        <CommandEmpty>{t("workflows:noStepsOrAgentsFound")}</CommandEmpty>
        {/* A step cannot have both rules and a conversation, so keep only a saved conversation. */}
        {(!hasRules || step.session_target) && (
          <ConversationGroup
            step={step}
            steps={steps}
            profiles={profiles}
            defaultAgentProfileId={defaultAgentProfileId}
            targetsDisabled={profileSelectionDisabled || hasRules}
            onSelectTarget={onSelectTarget}
          />
        )}
        <AgentProfileGroup
          step={step}
          profiles={profiles}
          defaultAgentProfileId={defaultAgentProfileId}
          readOnly={readOnly || profileSelectionDisabled}
          onSelect={onSelectProfile}
        />
        {hasRules && (
          <p
            className="px-3 pb-2 pt-1 text-xs text-muted-foreground"
            data-testid={step.id + "-session-targets-off"}
          >
            {t("workflows:agentRulesBlockSession")}
          </p>
        )}
      </CommandList>
    </Command>
  );
}

function LifecycleOptionList({
  step,
  readOnly,
  onStartSelect,
  onEndSelect,
}: Pick<WorkflowSessionSelectorSurfaceProps, "step" | "readOnly"> & {
  onStartSelect: (policy: WorkflowProfileSessionStartPolicy) => void;
  onEndSelect: (policy: WorkflowProfileSessionEndPolicy) => void;
}) {
  const { t } = useTranslation();
  const selectedStart = normalizeWorkflowProfileSessionStartPolicy(
    step.profile_session_start_policy,
  );
  const selectedEnd = normalizeWorkflowProfileSessionEndPolicy(step.profile_session_end_policy);

  return (
    <div className="space-y-4 p-3">
      <p className="text-xs leading-relaxed text-muted-foreground">
        {t("workflows:profileSessionLifecycleIntro")}
      </p>
      <fieldset className="space-y-1">
        <legend className="px-1 pb-1 text-xs font-medium text-muted-foreground">
          {t("workflows:profileSessionStartHeading")}
        </legend>
        {START_OPTIONS.map((option) => (
          <button
            key={option.value}
            type="button"
            disabled={readOnly}
            className="flex min-h-11 w-full cursor-pointer flex-col items-start justify-center rounded-md border border-transparent px-3 py-2 text-left hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 data-[selected=true]:border-primary/40 data-[selected=true]:bg-primary/5"
            data-selected={selectedStart === option.value}
            aria-pressed={selectedStart === option.value}
            data-testid={step.id + "-profile-session-start-" + option.value}
            onClick={() => onStartSelect(option.value)}
          >
            <span className="font-medium">{t(option.labelKey)}</span>
            <span className="text-xs leading-relaxed text-muted-foreground">
              {t(option.descriptionKey)}
            </span>
          </button>
        ))}
      </fieldset>
      <fieldset className="space-y-1">
        <legend className="px-1 pb-1 text-xs font-medium text-muted-foreground">
          {t("workflows:profileSessionEndHeading")}
        </legend>
        {END_OPTIONS.map((option) => (
          <button
            key={option.value}
            type="button"
            disabled={readOnly}
            className="flex min-h-11 w-full cursor-pointer flex-col items-start justify-center rounded-md border border-transparent px-3 py-2 text-left hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 data-[selected=true]:border-primary/40 data-[selected=true]:bg-primary/5"
            data-selected={selectedEnd === option.value}
            aria-pressed={selectedEnd === option.value}
            data-testid={step.id + "-profile-session-end-" + option.value}
            onClick={() => onEndSelect(option.value)}
          >
            <span className="font-medium">{t(option.labelKey)}</span>
            <span className="text-xs leading-relaxed text-muted-foreground">
              {t(option.descriptionKey)}
            </span>
          </button>
        ))}
      </fieldset>
    </div>
  );
}

function LifecycleNavigation({
  step,
  onOpen,
}: Pick<WorkflowSessionSelectorSurfaceProps, "step"> & { onOpen: () => void }) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className="flex min-h-11 w-full cursor-pointer items-center gap-3 border-t border-border bg-popover px-3 py-2 text-left text-xs hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      data-testid={step.id + "-profile-session-lifecycle-select"}
      onClick={onOpen}
    >
      <span className="flex min-w-0 flex-1 flex-wrap gap-x-3 gap-y-0.5 text-muted-foreground">
        <span>
          {t("workflows:lifecycleWhenEntering")}{" "}
          <span className="text-foreground">
            {t(startOption(step.profile_session_start_policy).shortLabelKey)}
          </span>
        </span>
        <span>
          {t("workflows:lifecycleWhenLeaving")}{" "}
          <span className="text-foreground">
            {t(endOption(step.profile_session_end_policy).shortLabelKey)}
          </span>
        </span>
      </span>
      <IconChevronRight className={CHOICE_ICON_CLASS} aria-hidden="true" />
    </button>
  );
}

export function SelectorSurface({
  step,
  steps,
  profiles,
  defaultAgentProfileId,
  readOnly,
  profileSelectionDisabled,
  view,
  setView,
  onUpdate,
  onSelectProfile,
  onSelectTarget,
}: WorkflowSessionSelectorSurfaceProps) {
  const { t } = useTranslation();
  if (view === "session") {
    return (
      <div className="min-w-0">
        <div className="flex items-center gap-2 border-b border-border px-3 py-2">
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="h-9 w-9 shrink-0 cursor-pointer"
            aria-label={t("common:back")}
            onClick={() => setView("profiles")}
          >
            <IconChevronLeft className="h-4 w-4" aria-hidden="true" />
          </Button>
          <div className="min-w-0">
            <p className="font-medium">{t(PROFILE_SESSION_LIFECYCLE_KEY)}</p>
            <p className="truncate text-xs text-muted-foreground">
              {t("workflows:profileSessionLifecycleIntro")}
            </p>
          </div>
        </div>
        <div className="max-h-[min(70vh,32rem,calc(var(--radix-popover-content-available-height)-4rem))] overflow-y-auto overscroll-contain">
          <LifecycleOptionList
            step={step}
            readOnly={readOnly}
            onStartSelect={(policy) => onUpdate({ profile_session_start_policy: policy })}
            onEndSelect={(policy) => onUpdate({ profile_session_end_policy: policy })}
          />
        </div>
      </div>
    );
  }

  return (
    <div className="min-w-0">
      <ProfileOptionList
        step={step}
        steps={steps}
        profiles={profiles}
        defaultAgentProfileId={defaultAgentProfileId}
        readOnly={readOnly}
        profileSelectionDisabled={profileSelectionDisabled}
        onSelectTarget={onSelectTarget}
        onSelectProfile={onSelectProfile}
        autoFocusSearch
        listClassName="max-h-[min(60vh,26rem,calc(var(--radix-popover-content-available-height)-6.5rem))]"
      />
      <LifecycleNavigation step={step} onOpen={() => setView("session")} />
    </div>
  );
}

export function MobileSelectorSurface({
  step,
  steps,
  profiles,
  defaultAgentProfileId,
  readOnly,
  profileSelectionDisabled,
  view,
  setView,
  onUpdate,
  onSelectProfile,
  onSelectTarget,
  onClose,
}: WorkflowSessionSelectorSurfaceProps) {
  const { t } = useTranslation();
  if (view === "session") {
    return (
      <MobilePickerSheet
        open
        onOpenChange={(open) => !open && onClose()}
        title={t(PROFILE_SESSION_LIFECYCLE_KEY)}
        description={t("workflows:profileSessionLifecycleIntro")}
        contentTestId={step.id + "-profile-session-lifecycle-content"}
        fixedContent={
          <div className="border-b border-border px-3 py-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-9 cursor-pointer"
              aria-label={t("common:back")}
              onClick={() => setView("profiles")}
            >
              <IconChevronLeft className="mr-1 h-4 w-4" aria-hidden="true" />
              {t("common:back")}
            </Button>
          </div>
        }
      >
        <LifecycleOptionList
          step={step}
          readOnly={readOnly}
          onStartSelect={(policy) => onUpdate({ profile_session_start_policy: policy })}
          onEndSelect={(policy) => onUpdate({ profile_session_end_policy: policy })}
        />
      </MobilePickerSheet>
    );
  }

  return (
    <MobilePickerSheet
      open
      onOpenChange={(open) => !open && onClose()}
      title={t("workflows:agentProfile")}
      description={t("workflows:sessionTargetAndProfileDescription")}
      contentTestId={step.id + "-profile-picker-content"}
      bodyClassName="pb-2"
      fixedFooter={<LifecycleNavigation step={step} onOpen={() => setView("session")} />}
    >
      <ProfileOptionList
        step={step}
        steps={steps}
        profiles={profiles}
        defaultAgentProfileId={defaultAgentProfileId}
        readOnly={readOnly}
        profileSelectionDisabled={profileSelectionDisabled}
        onSelectTarget={onSelectTarget}
        onSelectProfile={onSelectProfile}
        autoFocusSearch={false}
        listClassName="max-h-none overflow-visible"
      />
    </MobilePickerSheet>
  );
}
