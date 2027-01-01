"use client";

import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import Link from "@/components/routing/app-link";
import {
  environmentScriptLink,
  type EnvironmentScriptTarget,
} from "@/lib/settings/environment-script-link";
import { isPrepareScriptStep } from "@/lib/prepare/environment-script-step";
import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";

type FailedScript = { step: PrepareStepInfo; target: EnvironmentScriptTarget };
const FAILURE_BUTTON_CLASS = controlSizingClassName("standard", "cursor-pointer");

export function failedEnvironmentScripts(steps: PrepareStepInfo[]): FailedScript[] {
  return steps.flatMap<FailedScript>((step) => {
    if (step.status !== "failed" && !step.warning && !step.warningDetail) return [];
    if (isPrepareScriptStep(step)) {
      return [{ step, target: { kind: "prepare" } }];
    }
    if (step.kind !== "environment_setup") return [];
    if (["shared", "environment_setup_shared"].includes(step.environmentSetupKind ?? "")) {
      return [{ step, target: { kind: "shared" } }];
    }
    if (
      ["repository", "environment_setup_repository"].includes(step.environmentSetupKind ?? "") &&
      step.environmentSetupRepositoryId
    ) {
      return [
        {
          step,
          target: { kind: "repository", repositoryId: step.environmentSetupRepositoryId },
        },
      ];
    }
    return [];
  });
}

/** True when every failed step already appears in the failure notice. */
export function failureNoticeExplainsPreparation(steps: PrepareStepInfo[]): boolean {
  const failed = steps.filter((step) => step.status === "failed");
  return failed.length > 0 && failedEnvironmentScripts(failed).length === failed.length;
}

export function PrepareFailureNotice({
  scripts,
  profileId,
  stopped,
  canAskAgent,
  onSubmit,
  onRetry,
  onStartFresh,
  retryBusy = false,
}: {
  scripts: FailedScript[];
  profileId?: string;
  stopped: boolean;
  canAskAgent: boolean;
  onSubmit?: (payload: { message: string }) => unknown;
  onRetry?: () => unknown;
  onStartFresh?: () => unknown;
  retryBusy?: boolean;
}) {
  const { t } = useTranslation();
  const sendingRef = useRef(false);
  const [sending, setSending] = useState(false);
  if (scripts.length === 0) return null;

  const askAgent = async () => {
    if (sendingRef.current || !onSubmit) return;
    sendingRef.current = true;
    setSending(true);
    try {
      await onSubmit({ message: t("task:prepareFailureAskPrompt") });
    } finally {
      sendingRef.current = false;
      setSending(false);
    }
  };

  const single = scripts.length === 1;
  return (
    <div
      role={stopped ? "alert" : "status"}
      className="mx-1 mb-2 space-y-3 rounded-lg border border-warning/40 bg-warning/10 p-3 text-xs"
      data-testid="prepare-script-failure-notice"
      data-stopped={stopped}
    >
      <div>
        <p className="text-sm font-medium">{failureTitle(scripts, t)}</p>
        <p className="text-muted-foreground">
          {t(stopped ? "task:prepareFailureStopped" : "task:prepareFailureWarning")}
        </p>
      </div>
      {scripts.map(({ step, target }, index) => (
        <FailedScriptOutput
          key={`${step.name}-${index}`}
          step={step}
          stopped={stopped}
          heading={
            single ? null : (
              <div className="flex flex-wrap items-center justify-between gap-x-2">
                <span className="font-medium">{scriptLabel(step, target, t)}</span>
                {profileId && (
                  <Link
                    href={environmentScriptLink(profileId, target)}
                    className={controlSizingClassName(
                      "standard",
                      "inline-flex cursor-pointer items-center underline underline-offset-2",
                    )}
                    aria-label={t("task:prepareFailureEditNamed", {
                      name: scriptLabel(step, target, t),
                    })}
                    data-testid={`prepare-failure-script-link-${index}`}
                  >
                    {t("common:edit")}
                  </Link>
                )}
              </div>
            )
          }
        />
      ))}
      <PrepareFailureActions
        scripts={scripts}
        profileId={profileId}
        stopped={stopped}
        canAskAgent={canAskAgent}
        sending={sending}
        retryBusy={retryBusy}
        hasSubmit={Boolean(onSubmit)}
        onAskAgent={() => void askAgent()}
        onRetry={onRetry}
        onStartFresh={onStartFresh}
        t={t}
      />
    </div>
  );
}

type Translate = (key: string, values?: Record<string, unknown>) => string;

const FAILURE_TITLE_KEYS = {
  prepare: "task:prepareFailureTitle",
  shared: "task:prepareFailureTitleShared",
  repository: "task:prepareFailureTitleRepository",
} as const;

const EDIT_SCRIPT_KEYS = {
  prepare: "task:prepareFailureEditPrepare",
  shared: "task:prepareFailureEditShared",
  repository: "task:prepareFailureEditRepository",
} as const;

function failureTitle(scripts: FailedScript[], t: Translate): string {
  if (scripts.length > 1) return t("task:prepareFailureTitleSeveral", { count: scripts.length });
  return t(FAILURE_TITLE_KEYS[scripts[0].target.kind]);
}

function PrepareFailureActions({
  scripts,
  profileId,
  stopped,
  canAskAgent,
  sending,
  retryBusy,
  hasSubmit,
  onAskAgent,
  onRetry,
  onStartFresh,
  t,
}: {
  scripts: FailedScript[];
  profileId?: string;
  stopped: boolean;
  canAskAgent: boolean;
  sending: boolean;
  retryBusy: boolean;
  hasSubmit: boolean;
  onAskAgent: () => void;
  onRetry?: () => unknown;
  onStartFresh?: () => unknown;
  t: Translate;
}) {
  const single = scripts.length === 1;
  return (
    <div className="flex flex-wrap gap-2">
      {!stopped && canAskAgent && hasSubmit && (
        <Button
          type="button"
          className={FAILURE_BUTTON_CLASS}
          disabled={sending}
          onClick={onAskAgent}
          data-testid="prepare-failure-ask-agent"
        >
          {t("task:prepareFailureAskAgent")}
        </Button>
      )}
      {stopped && onRetry && (
        <Button
          type="button"
          className={FAILURE_BUTTON_CLASS}
          disabled={retryBusy}
          onClick={() => void onRetry()}
          data-testid="prepare-failure-retry"
        >
          {t("task:prepareFailureRetrySetup")}
        </Button>
      )}
      {single && profileId && (
        <Button asChild variant="outline" className={FAILURE_BUTTON_CLASS}>
          <Link
            href={environmentScriptLink(profileId, scripts[0].target)}
            data-testid="prepare-failure-script-link-0"
          >
            {t(EDIT_SCRIPT_KEYS[scripts[0].target.kind])}
          </Link>
        </Button>
      )}
      {stopped && onStartFresh && (
        <Button
          type="button"
          variant="ghost"
          className={FAILURE_BUTTON_CLASS}
          onClick={() => void onStartFresh()}
          data-testid="prepare-failure-start-fresh"
        >
          {t("task:startFreshSession")}
        </Button>
      )}
    </div>
  );
}

function scriptLabel(step: PrepareStepInfo, target: EnvironmentScriptTarget, t: Translate) {
  if (target.kind === "prepare") return t("executors:prepareScript");
  if (target.kind === "shared") return t("executors:environmentSetupSharedScript");
  return step.name;
}

function FailedScriptOutput({
  step,
  stopped,
  heading,
}: {
  step: PrepareStepInfo;
  stopped: boolean;
  heading: ReactNode;
}) {
  const output = step.warningDetail || step.output || step.error || step.warning;
  if (!heading && !output) return null;
  return (
    <div className="space-y-1">
      {heading}
      {output && (
        <pre className="max-h-40 overflow-auto rounded-md border bg-background p-2.5 font-mono text-[11px] leading-5 whitespace-pre-wrap break-words">
          {output}
        </pre>
      )}
      {stopped && step.error && step.error !== output && (
        <p className="text-muted-foreground">{step.error}</p>
      )}
    </div>
  );
}
