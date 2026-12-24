"use client";

import { useFeature } from "@/hooks/domains/features/use-feature";
import { SetupLoadingCard, SetupOverviewCard } from "./environment-setup-overview";
import { SetupSectionDialogs } from "./environment-setup-section-dialogs";
import { HistoryPanel, SavedScriptCard } from "./environment-setup-section-parts";
import { AgentsSetupCard } from "./environment-setup-section-review";
import { useEnvironmentSetupSectionModel } from "./use-environment-setup-section-model";

type EnvironmentSetupSectionProps = {
  profileId: string;
  profileName: string;
  executorType: string;
};

export function EnvironmentSetupSection(props: EnvironmentSetupSectionProps) {
  const enabled = useFeature("environmentSetup");
  if (!enabled) return null;
  return <EnabledEnvironmentSetupSection {...props} />;
}

function EnabledEnvironmentSetupSection({
  profileId,
  profileName,
  executorType,
}: EnvironmentSetupSectionProps) {
  const model = useEnvironmentSetupSectionModel(profileId, executorType);
  const { snapshot, setup, sectionActions, busy } = model;
  if (!model.loaded && model.loading) return <SetupLoadingCard />;
  if (snapshot && !snapshot.eligible) return null;
  if (!snapshot?.enabled) return null;

  const historyContent = (
    <HistoryPanel
      revisions={model.revisions}
      onStartFrom={(revisionId) => void sectionActions.startFromRevision(revisionId)}
      busy={busy !== null}
      startBlocked={setup.activeRun?.status === "active"}
    />
  );
  return (
    <div className="min-w-0 space-y-4" data-testid="environment-setup-section">
      <SetupOverviewCard
        badge={model.badge}
        error={model.error}
        setup={setup}
        historyCount={snapshot.history_count ?? 0}
        historyOpen={model.historyOpen}
        historyContent={historyContent}
        secrets={model.secrets}
        isSSH={model.isSSH}
        proposalOpen={model.proposalOpen}
        confirmRemove={model.confirmRemove}
        busy={busy}
        sectionActions={sectionActions}
        onStart={() => model.setStartOpen(true)}
        onManual={() => model.openManualEditor(null)}
        onToggleHistory={() => void sectionActions.toggleHistory()}
        onToggleProposal={() => model.setProposalOpen((value) => !value)}
        onRequestRemove={() => model.setConfirmRemove(true)}
        onCancelRemove={() => model.setConfirmRemove(false)}
        onRemoveConfirm={() => void sectionActions.removeSetup()}
        onVerifyAgain={() => void sectionActions.startCheckAgain()}
        onCancelRun={(runId) => void sectionActions.cancelRun(runId)}
      />
      {setup.active && !setup.open && (
        <SavedScriptCard
          revision={setup.active}
          onEdit={() => model.openManualEditor(setup.active ?? null)}
          editingBlocked={setup.activeRun?.status === "active"}
          historyOpen={model.historyOpen}
          onToggleHistory={() => void sectionActions.toggleHistory()}
          historyCount={snapshot.history_count ?? 0}
          historyContent={historyContent}
        />
      )}
      <AgentsSetupCard
        hasContent={setup.hasAgentContent}
        runningAgentCheck={setup.runningAgentCheck}
        agentResults={setup.agentResults}
        running={Boolean(setup.runningCheck)}
        profileId={profileId}
        onCancelCheck={sectionActions.cancelCheck}
        onRetryCleanup={sectionActions.retryCleanup}
        onTestAgain={(agentProfileId) => {
          void sectionActions.testAgent(agentProfileId);
        }}
        onTestAll={() => {
          void sectionActions.testAllAgents(model.fallbackAgentIds);
        }}
      />
      <SetupSectionDialogs
        startOpen={model.startOpen}
        onStartOpenChange={model.setStartOpen}
        editorOpen={model.editorOpen}
        onEditorOpenChange={model.setEditorOpen}
        editorInitial={model.editorInitial}
        profileId={profileId}
        profileName={profileName}
        isSSH={model.isSSH}
        activeRun={setup.activeRun}
        onStart={(input) => model.actions.startRun(input)}
        onCancelRun={(runId) => model.actions.cancelRun(runId)}
        onSave={model.saveRevision}
      />
    </div>
  );
}
