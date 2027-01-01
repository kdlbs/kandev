"use client";

import { useTranslation } from "react-i18next";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsGroup } from "@/components/settings/settings-group";
import { SettingsStatusDot } from "@/components/settings/settings-status-dot";
import { Button } from "@kandev/ui/button";
import { IconSparkles } from "@tabler/icons-react";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRun,
} from "@/lib/api/domains/environment-setup-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  ActiveRunNotice,
  OnboardingSteps,
  SetupRunCleanupIssue,
  SetupRunLaunchIssue,
  SectionStageRow,
  UntouchedHistory,
} from "./environment-setup-section-parts";
import {
  OpenCheckProgress,
  OpenReviewContainer,
  VerifyFailedCheck,
} from "./environment-setup-section-review";
import { SavedSetupSummary } from "./saved-setup-summary";
import type { SetupStatusBadge } from "./environment-setup-section-model";
import type { useSectionActions } from "./environment-setup-section-actions";
import type { deriveSectionSetup } from "./environment-setup-section-model";

type SectionActions = ReturnType<typeof useSectionActions>;
type DerivedSetup = ReturnType<typeof deriveSectionSetup>;
const SETUP_STACK_CLASS = "space-y-4";
const SETUP_BUTTON_CLASS = settingsActionClassName("cursor-pointer");

export function SetupLoadingCard() {
  const { t } = useTranslation();
  return (
    <SettingsGroup
      title={t("executors:environmentSetupTitle")}
      data-testid="environment-setup-section"
    >
      <p className="py-3 text-xs text-muted-foreground">{t("executors:environmentSetupLoading")}</p>
    </SettingsGroup>
  );
}

function WriteManuallyButton({ onManual }: { onManual: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className={SETUP_BUTTON_CLASS}
      onClick={onManual}
      data-testid="environment-setup-write-manually"
    >
      {t("executors:environmentSetupWriteManually")}
    </Button>
  );
}

function NotSetUpPanel({ onStart, onManual }: { onStart: () => void; onManual: () => void }) {
  const { t } = useTranslation();
  return (
    <div className={SETUP_STACK_CLASS} data-testid="environment-setup-not-set-up">
      <OnboardingSteps />
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          className={SETUP_BUTTON_CLASS}
          onClick={onStart}
          data-testid="environment-setup-start-with-agent"
        >
          <IconSparkles className="mr-1.5 size-3.5" />
          {t("executors:environmentSetupSetUpWithAgent")}
        </Button>
        <WriteManuallyButton onManual={onManual} />
      </div>
    </div>
  );
}

function SectionHeaderActions({
  untouched,
  open,
  activeRun,
  failedRun,
  active,
  onStart,
}: {
  untouched: boolean;
  open?: EnvironmentSetupRevision;
  activeRun?: EnvironmentSetupRun;
  failedRun?: EnvironmentSetupRun;
  active?: EnvironmentSetupRevision;
  onStart: () => void;
}) {
  const { t } = useTranslation();
  if (untouched || (open && !activeRun)) return null;
  if (failedRun || activeRun?.status === "starting") return null;
  if (activeRun?.status === "active") {
    if (open) return null;
    return (
      <Button
        type="button"
        variant="outline"
        className={SETUP_BUTTON_CLASS}
        onClick={onStart}
        data-testid="environment-setup-start-with-agent"
      >
        <IconSparkles className="mr-1.5 size-3.5" />
        {t("executors:environmentSetupReplaceActiveRun")}
      </Button>
    );
  }
  return (
    <div className="flex flex-wrap gap-2">
      <Button
        type="button"
        className={SETUP_BUTTON_CLASS}
        onClick={onStart}
        data-testid="environment-setup-start-with-agent"
      >
        <IconSparkles className="mr-1.5 size-3.5" />
        {active
          ? t("executors:environmentSetupUpdateWithAgent")
          : t("executors:environmentSetupSetUpWithAgent")}
      </Button>
    </div>
  );
}

function ActiveRunSection({
  activeRun,
  open,
  busy,
  onCancel,
}: {
  activeRun?: EnvironmentSetupRun;
  open?: EnvironmentSetupRevision;
  busy: boolean;
  onCancel: (runId: string) => void;
}) {
  if (!activeRun || open) return null;
  return <ActiveRunNotice run={activeRun} onCancel={onCancel} cancelling={busy} />;
}

function SetupRunIssues({
  setup,
  busy,
  onStart,
  onManual,
  onRetryCleanup,
}: {
  setup: DerivedSetup;
  busy: string | null;
  onStart: () => void;
  onManual: () => void;
  onRetryCleanup: (runId: string) => void;
}) {
  return (
    <>
      {setup.failedRun && (
        <SetupRunLaunchIssue
          run={setup.failedRun}
          busy={busy !== null}
          onRetry={onStart}
          onManual={onManual}
        />
      )}
      {setup.cleanupErrorRun && (
        <SetupRunCleanupIssue
          run={setup.cleanupErrorRun}
          busy={busy === "retry-run-cleanup"}
          onRetry={onRetryCleanup}
        />
      )}
      {!setup.untouched && !setup.failedRun && !setup.active && !setup.open && !setup.activeRun && (
        <WriteManuallyButton onManual={onManual} />
      )}
    </>
  );
}

type SetupOverviewCardProps = {
  badge: SetupStatusBadge;
  error: string | null;
  setup: DerivedSetup;
  historyCount: number;
  historyOpen: boolean;
  historyContent: React.ReactNode;
  secrets: SecretListItem[];
  isSSH: boolean;
  proposalOpen: boolean;
  confirmRemove: boolean;
  busy: string | null;
  sectionActions: SectionActions;
  onStart: () => void;
  onManual: () => void;
  onEdit: () => void;
  onToggleHistory: () => void;
  onToggleProposal: () => void;
  onRequestRemove: () => void;
  onCancelRemove: () => void;
  onRemoveConfirm: () => void;
  onVerifyAgain: () => void;
  onCancelRun: (runId: string) => void;
};

function OverviewStatusBody({
  setup,
  busy,
  confirmRemove,
  sectionActions,
  secrets,
  isSSH,
  proposalOpen,
  onToggleProposal,
  onVerifyAgain,
  onRemoveConfirm,
  onRequestRemove,
  onCancelRemove,
  onCancelRun,
  onStart,
  onManual,
  onEdit,
  historyCount,
  historyOpen,
  historyContent,
  onToggleHistory,
}: Omit<SetupOverviewCardProps, "badge" | "error">) {
  return (
    <>
      <SectionStageRow
        stage={setup.stage}
        checkFailed={setup.failedOpenCheck?.status === "failed"}
        taskId={setup.open && setup.activeRun?.task_id}
        showStop={Boolean(setup.activeRun && setup.open && !setup.openRunningCheck)}
        stopDisabled={busy === "cancel-run"}
        onStop={() => setup.activeRun && onCancelRun(setup.activeRun.id)}
      />
      <ActiveRunSection
        activeRun={setup.activeRun}
        open={setup.open}
        busy={busy === "cancel-run"}
        onCancel={onCancelRun}
      />
      <SetupRunIssues
        setup={setup}
        busy={busy}
        onStart={onStart}
        onManual={onManual}
        onRetryCleanup={sectionActions.retryRunCleanup}
      />
      {setup.active && !setup.open && (
        <SavedSetupSummary
          active={setup.active}
          editingBlocked={setup.activeRun?.status === "active"}
          historyCount={historyCount}
          historyOpen={historyOpen}
          historyContent={historyContent}
          onEdit={onEdit}
          onToggleHistory={onToggleHistory}
          busy={busy !== null}
          runningCheck={Boolean(setup.runningCheck)}
          confirmRemove={confirmRemove}
          onCancelRemove={onCancelRemove}
          onVerifyAgain={onVerifyAgain}
          onRemoveConfirm={onRemoveConfirm}
          onRemove={onRequestRemove}
        />
      )}
      <VerifyFailedCheck
        check={setup.verifyFailedCheck}
        onRetryCleanup={sectionActions.retryCleanup}
        onCheckAgain={sectionActions.startCheckAgain}
      />
      <OpenCheckProgress
        openRunningCheck={setup.openRunningCheck}
        onCancel={sectionActions.cancelCheck}
        onRetryCleanup={sectionActions.retryCleanup}
      />
      <OpenReviewContainer
        open={setup.open}
        openRunningCheck={setup.openRunningCheck}
        active={setup.active}
        failedOpenCheck={setup.failedOpenCheck}
        secrets={secrets}
        isSSH={isSSH}
        activeRunMatchesOpen={setup.activeRunMatchesOpen}
        proposalOpen={proposalOpen}
        onToggleProposal={onToggleProposal}
        onRetryCleanup={sectionActions.retryCleanup}
        onRequestChanges={sectionActions.requestChanges}
        onCheckAgain={sectionActions.checkAgain}
        onApproveProposal={sectionActions.approveProposal}
      />
    </>
  );
}

export function SetupOverviewCard({ badge, error, ...body }: SetupOverviewCardProps) {
  const { t } = useTranslation();
  const { setup, historyCount, historyOpen, historyContent, onStart, onManual, onToggleHistory } =
    body;
  return (
    <SettingsGroup
      title={t("executors:environmentSetupTitle")}
      titleAccessory={
        <SettingsStatusDot tone={badge.tone} testId="environment-setup-status">
          {badge.label}
        </SettingsStatusDot>
      }
      description={t("executors:environmentSetupDescription")}
      action={
        <SectionHeaderActions
          untouched={setup.untouched}
          open={setup.open}
          activeRun={setup.activeRun}
          failedRun={setup.failedRun}
          active={setup.active}
          onStart={onStart}
        />
      }
      // A failed setup is its own amber card, so it must not sit inside another frame.
      frame={setup.failedRun && !setup.active && !setup.open ? "none" : "card"}
      contentClassName={
        setup.failedRun && !setup.active && !setup.open
          ? SETUP_STACK_CLASS
          : `${SETUP_STACK_CLASS} divide-y-0 py-4`
      }
    >
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {error}
        </div>
      )}
      {setup.untouched && <NotSetUpPanel onStart={onStart} onManual={onManual} />}
      <OverviewStatusBody {...body} />
      <UntouchedHistory
        untouched={setup.untouched}
        historyCount={historyCount}
        historyOpen={historyOpen}
        onToggle={onToggleHistory}
        historyContent={historyContent}
      />
    </SettingsGroup>
  );
}
