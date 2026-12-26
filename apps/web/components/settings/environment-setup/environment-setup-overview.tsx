"use client";

import { useTranslation } from "react-i18next";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { IconSparkles } from "@tabler/icons-react";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRun,
} from "@/lib/api/domains/environment-setup-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  ActiveRunNotice,
  ActiveSetupSummary,
  OnboardingSteps,
  SetupRunIssueNotice,
  SectionStageRow,
  UntouchedHistory,
} from "./environment-setup-section-parts";
import {
  OpenCheckProgress,
  OpenReviewContainer,
  VerifyFailedCheck,
} from "./environment-setup-section-review";
import type { SetupStatusBadge } from "./environment-setup-section-model";
import type { useSectionActions } from "./environment-setup-section-actions";
import type { deriveSectionSetup } from "./environment-setup-section-model";

type SectionActions = ReturnType<typeof useSectionActions>;
type DerivedSetup = ReturnType<typeof deriveSectionSetup>;

export function SetupLoadingCard() {
  const { t } = useTranslation();
  return (
    <div className="space-y-4" data-testid="environment-setup-section">
      <SettingsCard>
        <SettingsCardHeader title={t("executors:environmentSetupTitle")} />
        <div className="px-4 pb-4 text-xs text-muted-foreground">
          {t("executors:environmentSetupLoading")}
        </div>
      </SettingsCard>
    </div>
  );
}

function WriteManuallyButton({ onManual }: { onManual: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      className="cursor-pointer max-md:min-h-11"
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
    <div className="space-y-4" data-testid="environment-setup-not-set-up">
      <OnboardingSteps />
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          className="cursor-pointer max-md:min-h-11"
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
        size="sm"
        variant="outline"
        className="cursor-pointer max-md:min-h-11"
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
        size="sm"
        className="cursor-pointer max-md:min-h-11"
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
  if (!activeRun || (activeRun.status !== "starting" && activeRun.status !== "active") || open)
    return null;
  return <ActiveRunNotice run={activeRun} onCancel={onCancel} cancelling={busy} />;
}

function SetupOverviewHeader({
  badge,
  setup,
  onStart,
}: {
  badge: SetupStatusBadge;
  setup: DerivedSetup;
  onStart: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsCardHeader
      title={
        <span className="flex flex-wrap items-center gap-2">
          {t("executors:environmentSetupTitle")}
          <Badge variant={badge.variant} data-testid="environment-setup-status">
            {badge.label}
          </Badge>
        </span>
      }
      description={t("executors:environmentSetupDescription")}
      actions={
        <SectionHeaderActions
          untouched={setup.untouched}
          open={setup.open}
          activeRun={setup.activeRun}
          failedRun={setup.failedRun}
          active={setup.active}
          onStart={onStart}
        />
      }
    />
  );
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
        <SetupRunIssueNotice
          run={setup.failedRun}
          mode="launch"
          busy={busy !== null}
          onRetry={onStart}
        />
      )}
      {setup.cleanupErrorRun && (
        <SetupRunIssueNotice
          run={setup.cleanupErrorRun}
          mode="cleanup"
          busy={busy === "retry-run-cleanup"}
          onRetry={onRetryCleanup}
        />
      )}
      {!setup.untouched && !setup.active && !setup.open && !setup.activeRun && (
        <WriteManuallyButton onManual={onManual} />
      )}
    </>
  );
}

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
}: {
  setup: DerivedSetup;
  busy: string | null;
  confirmRemove: boolean;
  sectionActions: SectionActions;
  secrets: SecretListItem[];
  isSSH: boolean;
  proposalOpen: boolean;
  onToggleProposal: () => void;
  onVerifyAgain: () => void;
  onRemoveConfirm: () => void;
  onRequestRemove: () => void;
  onCancelRemove: () => void;
  onCancelRun: (runId: string) => void;
  onStart: () => void;
  onManual: () => void;
}) {
  return (
    <>
      <SectionStageRow
        stage={setup.stage}
        checkFailed={setup.failedOpenCheck?.status === "failed"}
        showStop={Boolean(
          (setup.activeRun?.status === "starting" || setup.activeRun?.status === "active") &&
          setup.open &&
          !setup.openRunningCheck,
        )}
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
        <ActiveSetupSummary
          active={setup.active}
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

export function SetupOverviewCard({
  badge,
  error,
  setup,
  historyCount,
  historyOpen,
  historyContent,
  secrets,
  isSSH,
  proposalOpen,
  confirmRemove,
  busy,
  sectionActions,
  onStart,
  onManual,
  onToggleHistory,
  onToggleProposal,
  onRequestRemove,
  onCancelRemove,
  onRemoveConfirm,
  onVerifyAgain,
  onCancelRun,
}: {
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
  onToggleHistory: () => void;
  onToggleProposal: () => void;
  onRequestRemove: () => void;
  onCancelRemove: () => void;
  onRemoveConfirm: () => void;
  onVerifyAgain: () => void;
  onCancelRun: (runId: string) => void;
}) {
  return (
    <SettingsCard>
      <SetupOverviewHeader badge={badge} setup={setup} onStart={onStart} />
      <div className="space-y-4 px-4 pb-4">
        {error && (
          <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
            {error}
          </div>
        )}
        {setup.untouched && <NotSetUpPanel onStart={onStart} onManual={onManual} />}
        <OverviewStatusBody
          setup={setup}
          busy={busy}
          confirmRemove={confirmRemove}
          sectionActions={sectionActions}
          secrets={secrets}
          isSSH={isSSH}
          proposalOpen={proposalOpen}
          onToggleProposal={onToggleProposal}
          onVerifyAgain={onVerifyAgain}
          onRemoveConfirm={onRemoveConfirm}
          onRequestRemove={onRequestRemove}
          onCancelRemove={onCancelRemove}
          onCancelRun={onCancelRun}
          onStart={onStart}
          onManual={onManual}
        />
        <UntouchedHistory
          untouched={setup.untouched}
          historyCount={historyCount}
          historyOpen={historyOpen}
          onToggle={onToggleHistory}
          historyContent={historyContent}
        />
      </div>
    </SettingsCard>
  );
}
