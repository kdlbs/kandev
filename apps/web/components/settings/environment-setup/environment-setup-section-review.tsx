"use client";

import { useTranslation } from "react-i18next";
import { SettingsCard } from "@/components/settings/settings-card";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { IconChevronDown } from "@tabler/icons-react";
import type {
  EnvironmentSetupAgentResult,
  EnvironmentSetupCheck,
  EnvironmentSetupRevision,
  EnvironmentSetupSecretBinding,
} from "@/lib/api/domains/environment-setup-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { ProposalReview } from "@/components/task/environment-setup/proposal-review";
import { CleanCheckProgress } from "@/components/task/environment-setup/clean-check-progress";
import { AgentResultsTable } from "./agent-results-table";

export function OpenProposalArea({
  open,
  active,
  failedOpenCheck,
  secrets,
  isSSH,
  activeRunMatchesOpen,
  proposalOpen,
  onToggleProposal,
  onRetryCleanup,
  onRequestChanges,
  onCheckAgain,
  onApprove,
}: {
  open: EnvironmentSetupRevision;
  active?: EnvironmentSetupRevision;
  failedOpenCheck?: EnvironmentSetupCheck;
  secrets: SecretListItem[];
  isSSH: boolean;
  activeRunMatchesOpen: boolean;
  proposalOpen: boolean;
  onToggleProposal: () => void;
  onRetryCleanup: (checkId: string) => void | Promise<unknown>;
  onRequestChanges?: (message: string) => Promise<void>;
  onCheckAgain: () => void | Promise<unknown>;
  onApprove: (digest: string, bindings: EnvironmentSetupSecretBinding[]) => Promise<void>;
}) {
  const { t } = useTranslation();
  if (!failedOpenCheck) {
    return (
      <ProposalReview
        revision={open}
        activeRevision={active}
        secrets={secrets}
        isSSH={isSSH}
        onApprove={onApprove}
        onRequestChanges={onRequestChanges}
      />
    );
  }
  return (
    <>
      <CleanCheckProgress
        check={failedOpenCheck}
        agentNotified={activeRunMatchesOpen}
        onRetryCleanup={onRetryCleanup}
        onRequestChanges={onRequestChanges}
        onCheckAgain={onCheckAgain}
      />
      <div>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={settingsActionClassName("cursor-pointer text-muted-foreground")}
          aria-expanded={proposalOpen}
          onClick={onToggleProposal}
          data-testid="environment-setup-proposal-toggle"
        >
          <IconChevronDown
            className={`mr-1 size-3.5 transition-transform ${proposalOpen ? "rotate-180" : ""}`}
          />
          {proposalOpen
            ? t("executors:environmentSetupHideProposal")
            : t("executors:environmentSetupShowProposal")}
        </Button>
        {proposalOpen && (
          <div className="pt-2">
            <ProposalReview
              revision={open}
              activeRevision={active}
              secrets={secrets}
              isSSH={isSSH}
              readOnly={failedOpenCheck.status === "failed"}
              onApprove={onApprove}
              onRequestChanges={onRequestChanges}
            />
          </div>
        )}
      </div>
    </>
  );
}

export function OpenCheckProgress({
  openRunningCheck,
  onCancel,
  onRetryCleanup,
}: {
  openRunningCheck?: EnvironmentSetupCheck;
  onCancel: (checkId: string) => void | Promise<unknown>;
  onRetryCleanup: (checkId: string) => void | Promise<unknown>;
}) {
  if (!openRunningCheck) return null;
  return (
    <CleanCheckProgress
      check={openRunningCheck}
      onCancel={onCancel}
      onRetryCleanup={onRetryCleanup}
    />
  );
}

export function VerifyFailedCheck({
  check,
  onRetryCleanup,
  onCheckAgain,
}: {
  check?: EnvironmentSetupCheck;
  onRetryCleanup: (checkId: string) => void | Promise<unknown>;
  onCheckAgain: () => void | Promise<unknown>;
}) {
  if (!check) return null;
  return (
    <CleanCheckProgress check={check} onRetryCleanup={onRetryCleanup} onCheckAgain={onCheckAgain} />
  );
}

export function AgentsSetupCard({
  hasContent,
  runningAgentCheck,
  agentResults,
  running,
  profileId,
  onCancelCheck,
  onRetryCleanup,
  onTestAgain,
  onTestAll,
}: {
  hasContent: boolean;
  runningAgentCheck?: EnvironmentSetupCheck;
  agentResults: EnvironmentSetupAgentResult[];
  running: boolean;
  profileId: string;
  onCancelCheck: (checkId: string) => void | Promise<unknown>;
  onRetryCleanup: (checkId: string) => void | Promise<unknown>;
  onTestAgain: (agentProfileId: string) => void | Promise<void>;
  onTestAll: () => void | Promise<void>;
}) {
  if (!hasContent) return null;
  return (
    <SettingsCard data-testid="environment-setup-agents-card">
      <div className="space-y-3 px-4 py-4">
        {runningAgentCheck && (
          <CleanCheckProgress
            check={runningAgentCheck}
            onCancel={onCancelCheck}
            onRetryCleanup={onRetryCleanup}
          />
        )}
        <AgentResultsTable
          results={agentResults}
          running={running}
          profileId={profileId}
          onTestAgain={onTestAgain}
          onTestAll={onTestAll}
        />
      </div>
    </SettingsCard>
  );
}

export function OpenReviewContainer({
  open,
  openRunningCheck,
  active,
  failedOpenCheck,
  secrets,
  isSSH,
  activeRunMatchesOpen,
  proposalOpen,
  onToggleProposal,
  onRetryCleanup,
  onRequestChanges,
  onCheckAgain,
  onApproveProposal,
}: {
  open?: EnvironmentSetupRevision;
  openRunningCheck?: EnvironmentSetupCheck;
  active?: EnvironmentSetupRevision;
  failedOpenCheck?: EnvironmentSetupCheck;
  secrets: SecretListItem[];
  isSSH: boolean;
  activeRunMatchesOpen: boolean;
  proposalOpen: boolean;
  onToggleProposal: () => void;
  onRetryCleanup: (checkId: string) => void | Promise<unknown>;
  onRequestChanges: (revisionId: string, message: string) => Promise<void>;
  onCheckAgain: (open: EnvironmentSetupRevision) => Promise<void>;
  onApproveProposal: (
    revisionId: string,
    digest: string,
    bindings: EnvironmentSetupSecretBinding[],
  ) => Promise<void>;
}) {
  if (!open || openRunningCheck) return null;
  const requestChanges = activeRunMatchesOpen
    ? (message: string) => onRequestChanges(open.id, message)
    : undefined;
  return (
    <div className="min-w-0 space-y-3" data-testid="environment-setup-review-container">
      <OpenProposalArea
        open={open}
        active={active}
        failedOpenCheck={failedOpenCheck}
        secrets={secrets}
        isSSH={isSSH}
        activeRunMatchesOpen={activeRunMatchesOpen}
        proposalOpen={proposalOpen}
        onToggleProposal={onToggleProposal}
        onRetryCleanup={onRetryCleanup}
        onRequestChanges={requestChanges}
        onCheckAgain={() => onCheckAgain(open)}
        onApprove={(digest, bindings) => onApproveProposal(open.id, digest, bindings)}
      />
    </div>
  );
}
