"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionInput,
} from "@/lib/api/domains/environment-setup-api";
import { ScriptEditorBody } from "./setup-script-editor-fields";
import { useScriptEditorContent, useScriptEditorWorkspace } from "./use-setup-script-editor";

type SetupScriptEditorProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initial?: EnvironmentSetupRevision | null;
  onSave: (input: EnvironmentSetupRevisionInput) => Promise<void>;
};

export function SetupScriptEditor({ open, onOpenChange, initial, onSave }: SetupScriptEditorProps) {
  const { t } = useTranslation();
  const workspace = useScriptEditorWorkspace(open, initial?.id);
  const content = useScriptEditorContent({ open, initial, onSave, onOpenChange, t });
  const addable = useMemo(
    () =>
      workspace.availableRepositories.filter(
        (repository) => !content.repositories.some((row) => row.repository_id === repository.id),
      ),
    [workspace.availableRepositories, content.repositories],
  );
  const addRepository = () => {
    const repository = addable.find((item) => item.id === workspace.repositoryToAdd);
    if (!repository) return;
    content.addRepository(repository);
    workspace.setRepositoryToAdd("");
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="bottom-0 top-auto left-0 right-0 flex h-[100dvh] max-h-[100dvh] w-full max-w-full translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none p-0 sm:bottom-auto sm:left-1/2 sm:top-1/2 sm:h-auto sm:max-h-[calc(100dvh-2rem)] sm:max-w-2xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-lg"
        data-testid="environment-setup-script-editor"
      >
        <DialogHeader className="border-b px-4 py-3 text-left">
          <DialogTitle>{t("executors:environmentSetupEditorTitle")}</DialogTitle>
          <DialogDescription>{t("executors:environmentSetupEditorDescription")}</DialogDescription>
        </DialogHeader>
        <ScriptEditorBody
          workspaces={workspace.workspaces}
          workspaceId={workspace.workspaceId}
          onWorkspaceChange={workspace.changeWorkspace}
          sharedScript={content.sharedScript}
          onSharedScriptChange={content.setSharedScript}
          repositoryToAdd={workspace.repositoryToAdd}
          onRepositoryChange={workspace.setRepositoryToAdd}
          addable={addable}
          onAddRepository={addRepository}
          repositories={content.repositories}
          onUpdateRepository={content.updateRepository}
          onRemoveRepository={content.removeRepository}
          requiredSecrets={content.requiredSecrets}
          onSecretsChange={content.setRequiredSecrets}
          error={content.error}
        />
        <DialogFooter className="border-t px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
          <Button
            type="button"
            variant="outline"
            className="cursor-pointer max-md:min-h-11"
            onClick={() => onOpenChange(false)}
            disabled={content.busy}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            className="cursor-pointer max-md:min-h-11"
            onClick={() => void content.submit()}
            disabled={content.busy || !content.canSave}
            data-testid="environment-setup-script-save"
          >
            {t("executors:environmentSetupSaveProposal")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
