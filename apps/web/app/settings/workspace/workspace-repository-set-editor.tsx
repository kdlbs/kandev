"use client";

import { useState } from "react";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import { useTranslation } from "react-i18next";

import { TaskCreateDialogPopoverContainerProvider } from "@/hooks/use-task-create-dialog-popover-container";
import type { Repository } from "@/lib/types/http";
import { RepositorySetMembersField } from "./workspace-repository-set-editor-members";
import type { RepositorySetDraft } from "./use-workspace-repository-sets";

type RepositorySetEditorDialogProps = {
  workspaceId: string;
  draft: RepositorySetDraft | null;
  repositories: Repository[];
  error: string | null;
  saving: boolean;
  onClose: () => void;
  onChange: (patch: Partial<RepositorySetDraft>) => void;
  onSubmit: () => void;
};

/**
 * Creates or edits one set. The desktop dialog and phone drawer share the same
 * form body, so member order and saved-base behavior do not diverge by device.
 */
export function RepositorySetEditorDialog({
  workspaceId,
  draft,
  repositories,
  error,
  saving,
  onClose,
  onChange,
  onSubmit,
}: RepositorySetEditorDialogProps) {
  const { t } = useTranslation();
  const [popoverContainer, setPopoverContainer] = useState<HTMLDivElement | null>(null);
  if (!draft) return null;

  const formId = "repository-set-editor-form";
  const canSave = draft.name.trim().length > 0 && draft.members.length > 0 && !saving;
  return (
    <SettingsDialog
      open
      onOpenChange={(open) => !open && onClose()}
      size="wide"
      title={
        draft.setId
          ? t("workspaces:repositorySetsEditTitle")
          : t("workspaces:repositorySetsCreateTitle")
      }
      description={t("workspaces:repositorySetsEditorDescription")}
      contentTestId="repository-set-editor-surface"
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={onClose}
            className="cursor-pointer"
            data-testid="repository-set-editor-cancel"
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="submit"
            disabled={!canSave}
            className="cursor-pointer"
            data-testid="repository-set-editor-save"
          >
            {t("workspaces:repositorySetsSave")}
          </Button>
        </>
      }
    >
      <TaskCreateDialogPopoverContainerProvider container={popoverContainer}>
        <div ref={setPopoverContainer} data-testid="repository-set-editor-form-surface">
          <RepositorySetEditorBody
            workspaceId={workspaceId}
            draft={draft}
            repositories={repositories}
            error={error}
            formId={formId}
            onChange={onChange}
          />
        </div>
      </TaskCreateDialogPopoverContainerProvider>
    </SettingsDialog>
  );
}

type RepositorySetEditorBodyProps = {
  workspaceId: string;
  draft: RepositorySetDraft;
  repositories: Repository[];
  error: string | null;
  formId: string;
  onChange: (patch: Partial<RepositorySetDraft>) => void;
};

function RepositorySetEditorBody({
  workspaceId,
  draft,
  repositories,
  error,
  formId,
  onChange,
}: RepositorySetEditorBodyProps) {
  const { t } = useTranslation();

  return (
    <div
      id={formId}
      data-testid="repository-set-editor-form"
      className="min-h-0 overflow-y-auto overscroll-contain"
    >
      <div className="space-y-4">
        <label
          className="block space-y-1.5 text-xs font-medium"
          htmlFor="repository-set-editor-name"
        >
          <span>{t("workspaces:repositorySetsNameLabel")}</span>
          <Input
            id="repository-set-editor-name"
            value={draft.name}
            maxLength={100}
            autoFocus
            onChange={(event) => onChange({ name: event.target.value })}
            data-testid="repository-set-editor-name"
          />
        </label>
        <label
          className="block space-y-1.5 text-xs font-medium"
          htmlFor="repository-set-editor-description"
        >
          <span>{t("workspaces:repositorySetsDescriptionLabel")}</span>
          <Textarea
            id="repository-set-editor-description"
            value={draft.description}
            rows={2}
            onChange={(event) => onChange({ description: event.target.value })}
            data-testid="repository-set-editor-description"
          />
        </label>
        <RepositorySetMembersField
          workspaceId={workspaceId}
          draft={draft}
          repositories={repositories}
          onChange={onChange}
        />
        {error ? (
          <p className="text-xs text-destructive" data-testid="repository-set-editor-error">
            {error}
          </p>
        ) : null}
      </div>
    </div>
  );
}
