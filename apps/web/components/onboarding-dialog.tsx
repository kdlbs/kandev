"use client";

import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { useAppStore } from "@/components/state-provider";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
  DialogDescription,
} from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import {
  IconArrowRight,
  IconArrowLeft,
  IconCheck,
  IconX,
  IconLoader2,
  IconCommand,
  IconSearch,
  IconHome,
  IconGitCommit,
  IconTerminal2,
  IconArrowDown,
} from "@tabler/icons-react";
import { Kbd } from "@kandev/ui/kbd";
import { listAvailableAgents, listWorkflowTemplates } from "@/lib/api";
import { listAgentsAction } from "@/app/actions/agents";
import { backendReloadCoordinator } from "@/lib/platform/backend-reload-coordinator";
import { StepAgents } from "@/components/onboarding/step-agents";
import { buildAgentSettings, type AgentSetting } from "@/components/onboarding/agent-settings";
import {
  TOTAL_ONBOARDING_STEPS,
  useOnboardingActions,
} from "@/components/onboarding/use-onboarding-actions";
import type { AvailableAgent, ToolStatus, WorkflowTemplate } from "@/lib/types/http";
import { Trans, useTranslation } from "react-i18next";
import { getExecutorIcon, getExecutorLabel } from "@/lib/executor-icons";
import { cn } from "@/lib/utils";

interface OnboardingDialogProps {
  open: boolean;
  onComplete: () => void;
}

const TOTAL_STEPS = TOTAL_ONBOARDING_STEPS;

// Catalog keys, not resolved copy: `t()` at module scope would freeze at the
// boot locale. `id` stays untranslated so the React key is locale-independent.
const RUNTIMES = [
  {
    id: "worktree",
    descriptionKey: "common:onboardingExecutorWorktreeDescription",
    setupKey: "common:onboardingExecutorBuiltIn",
    recommendationKey: "common:onboardingExecutorRecommended",
  },
  {
    id: "local",
    descriptionKey: "common:onboardingExecutorLocalDescription",
    setupKey: "common:onboardingExecutorBuiltIn",
  },
  {
    id: "local_docker",
    descriptionKey: "common:onboardingExecutorDockerDescription",
    setupKey: "common:onboardingExecutorDockerSetup",
  },
  {
    id: "ssh",
    descriptionKey: "common:onboardingExecutorSshDescription",
    setupKey: "common:onboardingExecutorHostSetup",
  },
  {
    id: "sprites",
    descriptionKey: "common:onboardingExecutorSpritesDescription",
    setupKey: "common:onboardingExecutorProviderSetup",
  },
  {
    id: "k8s",
    descriptionKey: "common:onboardingExecutorKubernetesDescription",
    setupKey: "common:onboardingExecutorClusterSetup",
  },
];

const STEP_TITLE_KEYS = [
  "common:onboardingStepAgentsTitle",
  "common:onboardingStepExecutorsTitle",
  "common:onboardingStepWorkflowsTitle",
  "common:onboardingStepCommandPanelTitle",
];
const STEP_DESCRIPTION_KEYS = [
  "common:onboardingStepAgentsDescription",
  "common:onboardingStepExecutorsDescription",
  "common:onboardingStepWorkflowsDescription",
  "common:onboardingStepCommandPanelDescription",
];

export { buildAgentSettings };

function stepBodyTestId(step: number): string | undefined {
  if (step === 0) return "onboarding-agent-body";
  if (step === 1) return "onboarding-executor-body";
  return undefined;
}

type OnboardingFooterProps = {
  step: number;
  onSkip: () => void;
  onBack: () => void;
  onNext: () => void;
  onGetStarted: () => void;
  isBusy: boolean;
  isModelConfigPending?: boolean;
};

function OnboardingStepDots({ step }: { step: number }) {
  return (
    <div className="flex shrink-0 justify-center gap-1.5 pb-2">
      {Array.from({ length: TOTAL_STEPS }).map((_, i) => (
        <div
          key={i}
          data-testid="onboarding-step-dot"
          className={`h-1.5 rounded-full motion-safe:transition-[width,background-color] ${i === step ? "w-6 bg-primary" : "w-1.5 bg-muted-foreground/30"}`}
        />
      ))}
    </div>
  );
}

function useOnboardingResources(open: boolean) {
  const [availableAgents, setAvailableAgents] = useState<AvailableAgent[]>([]);
  const sharedAvailableAgents = useAppStore((state) => state.availableAgents.items);
  const setSharedAvailableAgents = useAppStore((state) => state.setAvailableAgents);
  const [tools, setTools] = useState<ToolStatus[]>([]);
  const [agentSettings, setAgentSettings] = useState<Record<string, AgentSetting>>({});
  const [templates, setTemplates] = useState<WorkflowTemplate[]>([]);
  const [loadingAgents, setLoadingAgents] = useState(true);
  const [loadingTemplates, setLoadingTemplates] = useState(true);

  const refreshAgents = useCallback(async () => {
    const response = await listAvailableAgents({ cache: "no-store" });
    const agents = response.agents ?? [];
    setAvailableAgents(agents);
    setSharedAvailableAgents(agents, response.tools ?? []);
    setTools(response.tools ?? []);
    return agents;
  }, [setSharedAvailableAgents]);

  useEffect(() => {
    if (!open || sharedAvailableAgents.length === 0) return;
    setAvailableAgents(sharedAvailableAgents);
  }, [open, sharedAvailableAgents]);

  useEffect(() => {
    if (!open) return;
    queueMicrotask(() => {
      setLoadingAgents(true);
      setLoadingTemplates(true);
    });
  }, [open]);

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    let timeoutId: ReturnType<typeof setTimeout> | undefined;

    // Poll while any agent is still in the "probing" state — the host-utility
    // probes async at boot and the dialog can open before they all resolve.
    // Without re-polling, agents that flip status mid-session stay stuck on
    // the initial badge in the UI. Re-poll on transient fetch errors too:
    // a single 500 shouldn't strand the dialog on stale probing status.
    let lastSawProbing = true;
    const pollOnce = (firstRun: boolean) => {
      Promise.all([refreshAgents(), firstRun ? listAgentsAction() : Promise.resolve(null)])
        .then(([agents, savedRes]) => {
          if (cancelled) return;
          if (savedRes) {
            const fetchedSettings = buildAgentSettings(agents, savedRes.agents ?? []);
            setAgentSettings((currentSettings) => {
              const nextSettings = { ...fetchedSettings };
              for (const [agentName, currentSetting] of Object.entries(currentSettings)) {
                if (
                  currentSetting.dirty &&
                  nextSettings[agentName]?.profileId === currentSetting.profileId
                ) {
                  nextSettings[agentName] = currentSetting;
                }
              }
              return nextSettings;
            });
          }
          lastSawProbing = agents.some((a) => a.model_config.status === "probing");
        })
        .catch(() => {
          // Keep polling on transient errors — backend may be momentarily
          // unreachable while still resolving probes.
        })
        .finally(() => {
          if (cancelled) return;
          if (firstRun) setLoadingAgents(false);
          if (lastSawProbing) {
            timeoutId = setTimeout(() => pollOnce(false), 2000);
          }
        });
    };

    pollOnce(true);
    listWorkflowTemplates()
      .then((res) => {
        if (!cancelled) setTemplates(res.templates ?? []);
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setLoadingTemplates(false);
      });

    return () => {
      cancelled = true;
      if (timeoutId) clearTimeout(timeoutId);
    };
  }, [open, refreshAgents]);

  return {
    availableAgents,
    tools,
    agentSettings,
    setAgentSettings,
    templates,
    loadingAgents,
    loadingTemplates,
    refreshAgents,
  };
}

function OnboardingFooter({
  step,
  onSkip,
  onBack,
  onNext,
  onGetStarted,
  isBusy,
  isModelConfigPending,
}: OnboardingFooterProps) {
  const { t } = useTranslation();
  return (
    <DialogFooter className="shrink-0">
      <div className="flex w-full items-center justify-between">
        <Button
          variant="ghost"
          size="sm"
          onClick={onSkip}
          disabled={isBusy}
          className="cursor-pointer"
        >
          <IconX className="mr-1.5 h-3.5 w-3.5" />
          {t("common:skip")}
        </Button>
        <div className="flex gap-2">
          {step > 0 && (
            <Button variant="outline" onClick={onBack} disabled={isBusy} className="cursor-pointer">
              <IconArrowLeft className="mr-1.5 h-4 w-4" />
              {t("common:back")}
            </Button>
          )}
          {step < TOTAL_STEPS - 1 ? (
            <Button
              onClick={onNext}
              disabled={isBusy || isModelConfigPending}
              className="cursor-pointer"
            >
              {t("common:next")}
              <IconArrowRight className="ml-1.5 h-4 w-4" />
            </Button>
          ) : (
            <Button
              onClick={onGetStarted}
              disabled={isBusy || isModelConfigPending}
              className="cursor-pointer"
            >
              <IconCheck className="mr-1.5 h-4 w-4" />
              {t("common:getStarted")}
            </Button>
          )}
        </div>
      </div>
    </DialogFooter>
  );
}

export function OnboardingDialog({ open, onComplete }: OnboardingDialogProps) {
  const { t } = useTranslation();
  const reloadRequired = useSyncExternalStore(
    backendReloadCoordinator.subscribe,
    backendReloadCoordinator.getSnapshot,
    backendReloadCoordinator.getSnapshot,
  ).reloadRequired;
  const [step, setStep] = useState(0);
  const [pendingProfiles, setPendingProfiles] = useState<Record<string, boolean>>({});
  const onModelResolutionChange = useCallback((profileId: string, pending: boolean) => {
    setPendingProfiles((current) =>
      current[profileId] === pending ? current : { ...current, [profileId]: pending },
    );
  }, []);
  const isModelConfigPending = Object.values(pendingProfiles).some(Boolean);

  const {
    availableAgents,
    tools,
    agentSettings,
    setAgentSettings,
    templates,
    loadingAgents,
    loadingTemplates,
    refreshAgents,
  } = useOnboardingResources(open);
  const { handleSkip, handleNext, handleBack, handleGetStarted, updateSetting, isSaving } =
    useOnboardingActions({
      step,
      setStep,
      onComplete,
      agentSettings,
      setAgentSettings,
      isModelConfigPending,
    });

  return (
    <Dialog open={open && !reloadRequired} onOpenChange={() => {}}>
      <DialogContent
        className={cn(
          "sm:max-w-3xl motion-reduce:data-open:zoom-in-100 motion-reduce:data-closed:zoom-out-100",
          (step === 0 || step === 1) &&
            "flex max-h-[min(720px,calc(100dvh_-_2rem))] flex-col overflow-hidden",
        )}
        showCloseButton={false}
      >
        <DialogHeader className="shrink-0">
          <DialogTitle className="text-center text-2xl">{t(STEP_TITLE_KEYS[step])}</DialogTitle>
          <DialogDescription className="text-center">
            {t(STEP_DESCRIPTION_KEYS[step])}
          </DialogDescription>
        </DialogHeader>
        <div
          data-testid={stepBodyTestId(step)}
          className={
            step === 0 || step === 1 ? "min-h-0 flex-1 overflow-y-auto py-4" : "py-4 min-h-[220px]"
          }
        >
          {step === 0 && (
            <StepAgents
              availableAgents={availableAgents}
              tools={tools}
              agentSettings={agentSettings}
              loading={loadingAgents}
              onRefreshAgents={refreshAgents}
              onUpdateSetting={updateSetting}
              onModelResolutionChange={onModelResolutionChange}
            />
          )}
          {step === 1 && <StepEnvironments />}
          {step === 2 && <StepWorkflows templates={templates} loading={loadingTemplates} />}
          {step === 3 && <StepCommandPanel />}
        </div>
        <OnboardingStepDots step={step} />
        <OnboardingFooter
          step={step}
          onSkip={handleSkip}
          onBack={handleBack}
          onNext={handleNext}
          onGetStarted={handleGetStarted}
          isBusy={isSaving}
          isModelConfigPending={isModelConfigPending}
        />
      </DialogContent>
    </Dialog>
  );
}

function StepEnvironments() {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      <div data-testid="onboarding-executor-grid" className="grid grid-cols-2 gap-2">
        {RUNTIMES.map((runtime) => {
          const Icon = getExecutorIcon(runtime.id);
          return (
            <div
              key={runtime.id}
              data-testid={`onboarding-executor-card-${runtime.id}`}
              data-executor-id={runtime.id}
              className="min-w-0 rounded-lg border bg-card p-3"
            >
              <div className="flex min-w-0 items-center gap-2">
                <div className="grid h-7 w-7 shrink-0 place-items-center rounded-md bg-muted">
                  <Icon className="h-4 w-4 text-muted-foreground" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
                    <p className="text-sm font-medium">{getExecutorLabel(runtime.id)}</p>
                    <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] leading-4 text-muted-foreground">
                      {t(runtime.setupKey)}
                    </span>
                  </div>
                  {runtime.recommendationKey && (
                    <p className="mt-0.5 break-words text-[11px] leading-tight text-primary">
                      {t(runtime.recommendationKey)}
                    </p>
                  )}
                </div>
              </div>
              <p className="mt-2 break-words text-xs text-muted-foreground">
                {t(runtime.descriptionKey)}
              </p>
            </div>
          );
        })}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-muted/30 p-3">
        <p className="min-w-0 flex-1 text-xs text-muted-foreground">
          {t("common:onboardingExecutorProfileNote", {
            settings: t("common:settings"),
            executors: t("common:executors"),
          })}
        </p>
        <a
          href="https://kandev.ai/docs/executors"
          target="_blank"
          rel="noopener noreferrer"
          className="shrink-0 text-sm font-medium text-primary underline-offset-4 hover:underline cursor-pointer"
        >
          {t("common:onboardingExecutorGuide")}
        </a>
      </div>
    </div>
  );
}

function StepWorkflows({
  templates,
  loading,
}: {
  templates: WorkflowTemplate[];
  loading: boolean;
}) {
  const { t } = useTranslation();
  if (loading) {
    return (
      <div className="flex flex-col items-center justify-center h-full gap-3 text-sm text-muted-foreground">
        <IconLoader2 className="h-6 w-6 animate-spin" />
        {t("common:loadingWorkflowTemplates")}
      </div>
    );
  }

  const defaultTemplate = templates.find((t) => t.id === "simple");
  const otherTemplates = templates.filter((t) => t.id !== "simple");

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-2 max-h-[320px] overflow-y-auto">
        {defaultTemplate && <TemplateCard template={defaultTemplate} isDefault />}
        {otherTemplates.length > 0 && (
          <>
            <p className="text-xs text-muted-foreground mt-1">{t("common:availableTemplates")}</p>
            {otherTemplates.map((template) => (
              <TemplateCard key={template.id} template={template} />
            ))}
          </>
        )}
      </div>
      <p className="text-xs text-muted-foreground">
        {t("common:workflowsControlTheStepsAutomationAnd")}
      </p>
    </div>
  );
}

// `id` keeps the React key locale-independent; `labelKey` resolves at render.
const COMMAND_PANEL_PREVIEW_ITEMS = [
  { id: "search", icon: IconSearch, labelKey: "common:commandPreviewSearchTasks", trailing: "→" },
  { id: "home", icon: IconHome, labelKey: "common:commandPreviewGoToHome" },
  { id: "commit", icon: IconGitCommit, labelKey: "common:commandPreviewCommitChanges" },
  { id: "pull", icon: IconArrowDown, labelKey: "common:commandPreviewPull" },
  { id: "terminal", icon: IconTerminal2, labelKey: "common:commandPreviewAddTerminalPanel" },
];

function StepCommandPanel() {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      {/* Mock command panel preview */}
      <div className="rounded-lg border bg-card overflow-hidden">
        {/* Search input */}
        <div className="flex items-center gap-2 px-3 py-2 border-b">
          <IconSearch className="h-3.5 w-3.5 text-muted-foreground/50" />
          <span className="text-xs text-muted-foreground/50">{t("common:typeACommand")}</span>
        </div>
        {/* Sample commands */}
        <div className="py-1">
          {COMMAND_PANEL_PREVIEW_ITEMS.map((item) => {
            const Icon = item.icon;
            return (
              <div
                key={item.id}
                className="flex items-center gap-3 px-3 py-1.5 text-sm first:bg-muted/50"
              >
                <Icon className="h-3.5 w-3.5 text-muted-foreground" />
                <span className="flex-1 text-xs">{t(item.labelKey)}</span>
                {item.trailing && (
                  <span className="text-xs text-muted-foreground">{item.trailing}</span>
                )}
              </div>
            );
          })}
        </div>
        {/* Footer */}
        <div className="flex items-center gap-3 px-3 py-1.5 border-t text-muted-foreground">
          <span className="inline-flex items-center gap-1">
            <Kbd>↑</Kbd>
            <Kbd>↓</Kbd>
            <span className="text-[0.6rem]">{t("common:navigate")}</span>
          </span>
          <span className="inline-flex items-center gap-1">
            <Kbd>↵</Kbd>
            <span className="text-[0.6rem]">{t("common:select")}</span>
          </span>
          <span className="inline-flex items-center gap-1">
            {/* A key name, not copy — it labels the physical key. */}
            <Kbd>esc</Kbd>
            <span className="text-[0.6rem]">{t("common:close")}</span>
          </span>
        </div>
      </div>

      {/* Shortcut hint */}
      {/* One message with indexed tags rather than a "Press" stem and a tail:
          the flex children keep their gap-2 spacing, and a translator can still
          move the key chord to wherever the sentence needs it. */}
      <div className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
        <Trans i18nKey="common:pressCmdKToOpenItAnytime">
          <span>Press</span>
          <span className="inline-flex items-center gap-0.5">
            <Kbd>
              <IconCommand className="size-3" />
            </Kbd>
            <Kbd>K</Kbd>
          </span>
          <span>to open it anytime</span>
        </Trans>
      </div>

      <p className="text-xs text-muted-foreground">
        {t("common:navigateBetweenPagesSearchTasksTrigger")}
      </p>
    </div>
  );
}

function TemplateCard({
  template,
  isDefault,
}: {
  template: WorkflowTemplate;
  isDefault?: boolean;
}) {
  const { t } = useTranslation();
  const steps = (template.default_steps ?? []).slice().sort((a, b) => a.position - b.position);

  return (
    <div
      className={`rounded-lg border p-3 ${isDefault ? "border-primary/50 bg-primary/5" : "opacity-60"}`}
    >
      <div className="flex items-center gap-2">
        <p className="text-sm font-medium">{template.name}</p>
        {isDefault && (
          <span className="flex items-center gap-1 text-xs text-green-600 dark:text-green-400">
            <IconCheck className="h-3.5 w-3.5" />
            {t("common:defaultBadge")}
          </span>
        )}
      </div>
      {template.description && (
        <p className="text-xs text-muted-foreground mt-0.5">{template.description}</p>
      )}
      {steps.length > 0 && (
        <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-xs text-muted-foreground mt-2">
          {steps.map((s, i) => (
            <span key={s.name} className="flex items-center gap-1.5">
              {i > 0 && <span className="text-muted-foreground/40">→</span>}
              <span className="flex items-center gap-1">
                <span
                  className="h-1.5 w-1.5 rounded-full shrink-0"
                  style={{ backgroundColor: s.color || "hsl(var(--muted-foreground))" }}
                />
                {s.name}
              </span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
