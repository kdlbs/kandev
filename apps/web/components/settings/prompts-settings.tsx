"use client";

import { useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { IconDownload, IconMessageCircle, IconRefresh, IconUpload } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { PromptImportDialog } from "@/components/settings/prompt-import-dialog";
import { PromptListItem } from "@/components/settings/prompt-list-item";
import {
  PromptSyncSection,
  usePromptSyncEntry,
  type PromptSyncEntry,
} from "@/components/settings/prompt-sync-section";
import { PromptConflictNotice } from "@/components/settings/prompt-conflict-review-dialog";
import { PromptOrphanedDraftsNotice } from "@/components/settings/prompt-orphaned-drafts-notice";
import {
  filterSavedPrompts,
  PromptCreateButton,
  PromptListSearch,
} from "@/components/settings/prompt-list-search";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsPromptEditor } from "@/components/settings/settings-prompt-editor";
import { usePromptTransfer } from "@/components/settings/use-prompt-transfer";
import { WorkflowExportDialog } from "@/components/settings/workflow-export-dialog";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  choiceFor,
  draftForm,
  isLinkedPrompt,
  isSwitched,
  orphanedDrafts,
  type PromptFormState,
} from "@/lib/settings/prompt-versions";
import type { PromptConflictChoice } from "@/lib/types/prompt-sync";
import type { CustomPrompt } from "@/lib/types/http";
import {
  activeRowIds,
  emptyPromptForm,
  getPromptDraftMeta,
  usePromptsActions,
  usePromptsState,
  type PromptsState,
} from "./use-prompts-page";

/** The sigil the chat input matches on. Typed verbatim, so never translated. */
const PROMPT_MENTION_TOKEN = "@name";

type PromptCreateFormProps = {
  formState: PromptFormState;
  onFormChange: (patch: Partial<PromptFormState>) => void;
  onCancel: () => void;
  isBusy: boolean;
};

function PromptCreateForm({ formState, onFormChange, onCancel, isBusy }: PromptCreateFormProps) {
  const { t } = useTranslation();
  const nameIsDirty = formState.name !== emptyPromptForm.name;
  const contentIsDirty = formState.content !== emptyPromptForm.content;
  return (
    <div
      className="rounded-lg border border-border/70 bg-background p-4 space-y-3"
      data-testid="prompt-create-form"
      data-settings-dirty="true"
      data-settings-dirty-level="container"
    >
      <div className="text-sm font-medium text-foreground">{t("settings:promptAdd")}</div>
      <Input
        id="prompt-create-name"
        value={formState.name}
        onChange={(event) => onFormChange({ name: event.target.value })}
        placeholder={t("settings:promptNamePlaceholder")}
        data-testid="prompt-name-input"
        disabled={isBusy}
        data-settings-dirty={nameIsDirty}
      />
      <SettingsPromptEditor
        value={formState.content}
        onChange={(value) => onFormChange({ content: value })}
        promptReferences
        readOnly={isBusy}
        testId="prompt-create-content"
        isDirty={contentIsDirty}
        dirtyLevel="field"
      />
      <div className="flex items-center gap-2">
        <Button variant="ghost" onClick={onCancel} disabled={isBusy}>
          {t("settings:cancel")}
        </Button>
      </div>
    </div>
  );
}

type PromptTransferToolbarProps = {
  disabled: boolean;
  entry: PromptSyncEntry;
  onExportAll: () => void;
  onImport: () => void;
  onCreate: () => void;
};

// PromptTransferToolbar keeps the Prompt Sync entry and the transfer actions
// in the same toolbar as Add prompt, mirroring the workflows toolbar. The
// transfer actions stay disabled together so a document never races an
// unsaved draft; the sync entry is independent of draft state.
function PromptTransferToolbar({
  disabled,
  entry,
  onExportAll,
  onImport,
  onCreate,
}: PromptTransferToolbarProps) {
  const { t } = useTranslation();
  const { sync, open } = entry;
  return (
    <div className="flex flex-wrap gap-2 sm:justify-end">
      <Button
        variant="outline"
        onClick={open}
        disabled={sync.loading}
        className={settingsActionClassName("cursor-pointer")}
        data-testid="prompt-sync-open"
      >
        <IconRefresh className="h-4 w-4 mr-2" />
        {t("settings:promptSyncTitle")}
      </Button>
      <Button
        variant="outline"
        onClick={onExportAll}
        disabled={disabled}
        className={settingsActionClassName("cursor-pointer")}
        data-testid="prompt-export-all-button"
      >
        <IconDownload className="h-4 w-4 mr-2" />
        {t("settings:promptExportAll")}
      </Button>
      <Button
        variant="outline"
        onClick={onImport}
        disabled={disabled}
        className={settingsActionClassName("cursor-pointer")}
        data-testid="prompt-import-button"
      >
        <IconUpload className="h-4 w-4 mr-2" />
        {t("settings:promptImport")}
      </Button>
      <PromptCreateButton onClick={onCreate} disabled={disabled} />
    </div>
  );
}

type PromptRowsProps = {
  state: PromptsState;
  actions: ReturnType<typeof usePromptsActions>;
  prompts: CustomPrompt[];
  isFinePointer: boolean;
  /** Exports one prompt's YAML document from its row. */
  onExport: (prompt: CustomPrompt) => void;
  /** Prompt transfer stays disabled while a create, edit, or save is in flight. */
  exportDisabled: boolean;
};

// PromptRows renders the listed prompts with their open state, unsaved edit
// and pending version switch.
function PromptRows({
  state,
  actions,
  prompts,
  isFinePointer,
  onExport,
  exportDisabled,
}: PromptRowsProps) {
  const { openRows, drafts, pending, deleteTarget, showCreate } = state;
  return (
    <>
      {prompts.map((prompt: CustomPrompt) => (
        <PromptListItem
          key={prompt.id}
          prompt={prompt}
          version={
            isLinkedPrompt(prompt)
              ? {
                  choice: choiceFor(prompt, pending),
                  pending: isSwitched(prompt, pending),
                  onChoose: (choice: PromptConflictChoice) => actions.choose(prompt, choice),
                }
              : undefined
          }
          open={Boolean(openRows[prompt.id])}
          onToggleOpen={actions.toggleOpen}
          form={draftForm(prompt, drafts)}
          edited={drafts[prompt.id] !== undefined}
          onFormChange={actions.editForm}
          onCancel={actions.cancelEdit}
          onExport={onExport}
          exportDisabled={exportDisabled}
          onOpenDelete={actions.openDeleteDialog}
          onDeleteCancel={actions.closeDeleteDialog}
          onDeleteConfirm={actions.confirmDelete}
          isBusy={actions.isBusy}
          showCreate={showCreate}
          isFinePointer={isFinePointer}
          isDeleteTarget={deleteTarget?.id === prompt.id}
        />
      ))}
    </>
  );
}

function PromptListMessage({ children }: { children: React.ReactNode }) {
  return (
    <div className="rounded-lg border border-dashed border-border/70 p-6 text-sm text-muted-foreground">
      {children}
    </div>
  );
}

function PromptListContent(
  props: PromptRowsProps & { promptsLoaded: boolean; hasPrompts: boolean },
) {
  const { t } = useTranslation();
  if (!props.promptsLoaded)
    return <PromptListMessage>{t("settings:promptsLoading")}</PromptListMessage>;
  if (!props.hasPrompts) return <PromptListMessage>{t("settings:promptsEmpty")}</PromptListMessage>;
  if (props.prompts.length === 0)
    return <PromptListMessage>{t("common:noResults")}</PromptListMessage>;
  return <PromptRows {...props} />;
}

// The page header mirrors the Workflows tab heading: title with icon, the
// description below it, and the action toolbar to the right.
function PromptsPageHeader({ toolbar }: { toolbar: ReactNode }) {
  const { t } = useTranslation();
  return (
    <SettingsPageHeader
      title={
        <span className="flex items-center gap-2">
          <IconMessageCircle className="h-5 w-5" />
          {t("common:prompts")}
        </span>
      }
      description={t("settings:promptsPageDescription")}
      actions={toolbar}
    />
  );
}

function PromptMentionHelp() {
  return (
    <div className="rounded-lg border border-border/70 bg-muted/30 p-4 text-xs text-muted-foreground">
      <Trans i18nKey="settings:promptMentionHelp" values={{ token: PROMPT_MENTION_TOKEN }}>
        Use <span className="font-medium text-foreground">{PROMPT_MENTION_TOKEN}</span> in the chat
        input to insert a prompt’s content. Prompts are matched by name and expanded in place.
      </Trans>
    </div>
  );
}

function PromptTransferDialogs({ transfer }: { transfer: ReturnType<typeof usePromptTransfer> }) {
  return (
    <>
      <WorkflowExportDialog
        open={transfer.exportOpen}
        onOpenChange={(open) => {
          if (!open) transfer.closeExport();
        }}
        title={transfer.exportTitle}
        content={transfer.exportContent}
        fileName="prompts.yaml"
      />
      <PromptImportDialog
        open={transfer.importOpen}
        onOpenChange={(open) => {
          if (!open) transfer.closeImport();
        }}
        importYaml={transfer.importYaml}
        fileReadPending={transfer.fileReadPending}
        fileReadFailed={transfer.fileReadFailed}
        onImportYamlChange={transfer.setImportYaml}
        onFileUpload={transfer.handleFileUpload}
        onImport={transfer.submitImport}
        importLoading={transfer.importLoading}
      />
    </>
  );
}

function promptInvalidFields(state: PromptsState, t: (key: string) => string) {
  const fields: Array<{ elementId: string; message: string }> = [];
  if (!state.showCreate) return fields;
  if (!state.createForm.name.trim()) {
    fields.push({
      elementId: "prompt-create-name",
      message: t("settings:promptsInvalidReason"),
    });
  } else if (!state.createForm.content.trim()) {
    fields.push({
      elementId: "prompt-create-content",
      message: t("settings:promptsInvalidReason"),
    });
  }
  return fields;
}

export function PromptsSettings() {
  const { t } = useTranslation();
  const [query, setQuery] = useState("");
  const { isFinePointer } = useResponsiveBreakpoint();
  const state = usePromptsState();
  const actions = usePromptsActions(state);
  const transfer = usePromptTransfer();
  const syncEntry = usePromptSyncEntry();
  const { showCreate, createForm, setCreateForm, prompts, promptsLoaded } = state;
  const { isValid, isBusy } = actions;
  const draft = getPromptDraftMeta(state);
  const keepIds = activeRowIds(state);
  // Transfer mirrors the Add button: it waits for in-flight create, edit, or
  // save work so a document never races an unsaved draft.
  const transferDisabled = isBusy || showCreate || draft.isDirty;

  return (
    <SettingsPageTemplate
      title={t("common:prompts")}
      showPageChrome={false}
      contentFrame="none"
      isDirty={draft.isDirty}
      saveStatus="idle"
      saveId="prompts-item-draft"
      saveRevision={draft.revision}
      canSave={!draft.isDirty || isValid}
      invalidReason={draft.isDirty && !isValid ? t("settings:promptsInvalidReason") : undefined}
      invalidFields={promptInvalidFields(state, t)}
      onSave={showCreate ? actions.handleCreate : actions.handleUpdate}
      onDiscard={actions.discard}
    >
      {/* Mirrors the Workflows tab: the same 12px heading rhythm, a divider
          with 16px of content padding, and no card frame. The mention help
          sits under the description, above the divider. */}
      <section className="min-w-0 space-y-3">
        <PromptsPageHeader
          toolbar={
            <PromptTransferToolbar
              disabled={transferDisabled}
              entry={syncEntry}
              onExportAll={transfer.exportAll}
              onImport={transfer.openImport}
              onCreate={actions.startCreate}
            />
          }
        />
        <PromptMentionHelp />
        <div className="space-y-6" data-testid="prompts-custom-section">
          <PromptConflictNotice />
          <PromptOrphanedDraftsNotice drafts={orphanedDrafts(prompts, state.drafts)} />
          <PromptSyncSection entry={syncEntry} />
          {showCreate && (
            <PromptCreateForm
              formState={createForm}
              onFormChange={(patch) => setCreateForm((prev) => ({ ...prev, ...patch }))}
              onCancel={actions.closeCreate}
              isBusy={isBusy}
            />
          )}

          <div className="space-y-3">
            <PromptListSearch
              query={query}
              onQueryChange={setQuery}
              disabled={showCreate || isBusy || keepIds.size > 0}
            />
            <PromptListContent
              promptsLoaded={promptsLoaded || prompts.length > 0}
              hasPrompts={prompts.length > 0}
              prompts={filterSavedPrompts(prompts, query, keepIds)}
              state={state}
              actions={actions}
              isFinePointer={isFinePointer}
              onExport={transfer.exportPrompt}
              exportDisabled={transferDisabled}
            />
          </div>
        </div>
      </section>
      <PromptTransferDialogs transfer={transfer} />
    </SettingsPageTemplate>
  );
}
