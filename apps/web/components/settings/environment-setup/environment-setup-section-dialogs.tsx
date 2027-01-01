"use client";

import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionInput,
  EnvironmentSetupRun,
  StartEnvironmentSetupRunRequest,
} from "@/lib/api/domains/environment-setup-api";
import type { EnvironmentScriptTarget } from "@/lib/settings/environment-script-link";
import { StartSetupDialog } from "./start-setup-dialog";
import { SetupScriptEditor } from "./setup-script-editor";

export function SetupSectionDialogs({
  startOpen,
  onStartOpenChange,
  editorOpen,
  onEditorOpenChange,
  editorInitial,
  editorTarget,
  missingRepositoryScript,
  profileId,
  profileName,
  isSSH,
  activeRun,
  onStart,
  onCancelRun,
  onSave,
}: {
  startOpen: boolean;
  onStartOpenChange: (open: boolean) => void;
  editorOpen: boolean;
  onEditorOpenChange: (open: boolean) => void;
  editorInitial: EnvironmentSetupRevision | null;
  editorTarget?: EnvironmentScriptTarget;
  missingRepositoryScript?: boolean;
  profileId: string;
  profileName: string;
  isSSH: boolean;
  activeRun?: EnvironmentSetupRun;
  onStart: (input: StartEnvironmentSetupRunRequest) => Promise<unknown>;
  onCancelRun: (runId: string) => Promise<unknown>;
  onSave: (input: EnvironmentSetupRevisionInput) => Promise<void>;
}) {
  return (
    <>
      <StartSetupDialog
        open={startOpen}
        onOpenChange={onStartOpenChange}
        profileId={profileId}
        profileName={profileName}
        isSSH={isSSH}
        activeRun={activeRun}
        onStart={onStart}
        onCancelRun={onCancelRun}
      />
      <SetupScriptEditor
        open={editorOpen}
        onOpenChange={onEditorOpenChange}
        initial={editorInitial}
        initialTarget={editorTarget}
        missingRepositoryScript={missingRepositoryScript}
        onSave={onSave}
      />
    </>
  );
}
