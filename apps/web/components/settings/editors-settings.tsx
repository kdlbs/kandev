"use client";

import { useEffect, useMemo } from "react";
import { IconEdit, IconTrash } from "@tabler/icons-react";
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from "@kandev/ui/select";
import { settingsControlClassName } from "./settings-control";
import { Switch } from "@kandev/ui/switch";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Separator } from "@kandev/ui/separator";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { EditableCard } from "@/components/settings/editable-card";
import { LspStatusLocationSetting } from "@/components/settings/lsp-status-location-setting";
import {
  EditorForm,
  type EditorFormState,
  defaultFormState,
  formStateFromEditor,
  getCustomEditorSummary,
} from "@/components/settings/editor-form";
import type { EditorOption } from "@/lib/types/http";
import type { RequestStatus } from "@/lib/http/use-request";
import {
  useEditorsSettingsState,
  useLspConfigActions,
  useLspLanguageToggles,
  useApplyEditors,
  useEditorRequests,
  useSaveRequest,
  buildDefaultEditorOptions,
  sortCustomEditors,
  resolveAvailableEditors,
  isCustomEditor,
  type EditorsSettingsState,
} from "@/components/settings/editors-settings-state";
import { isEditorsSettingsDirty } from "./settings-dirty";
import { LspLanguageCards } from "./lsp-language-cards";
import { useTranslation } from "react-i18next";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SETTINGS_TYPOGRAPHY } from "@/components/settings/settings-typography";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";

/**
 * Code identifiers rendered inside `<Trans>` copy. They are passed as
 * interpolation VALUES rather than left in the tag body: text inside a `<n>` tag
 * is part of the message a translator edits, and translating a command name or
 * an LSP method breaks the thing it names.
 */
const EDITORS_TITLE_KEY = "settings:editors";

type EditorRequestProps = { isLoading: boolean; status: RequestStatus };
type CreateReq = EditorRequestProps & { run: (state: EditorFormState) => Promise<void> };
type UpdateReq = EditorRequestProps & {
  run: (id: string, state: EditorFormState) => Promise<void>;
};
type DeleteReq = EditorRequestProps & { run: (id: string) => Promise<void> };

type CustomEditorsListProps = {
  customEditors: EditorOption[];
  editingId: string | null;
  setEditingId: (id: string | null) => void;
  isAdding: boolean;
  setIsAdding: (adding: boolean) => void;
  createRequest: CreateReq;
  updateRequest: UpdateReq;
  deleteRequest: DeleteReq;
};

type CustomEditorRowProps = {
  editor: EditorOption;
  editingId: string | null;
  setEditingId: (id: string | null) => void;
  updateRequest: UpdateReq;
  deleteRequest: DeleteReq;
};

function CustomEditorRow({
  editor,
  editingId,
  setEditingId,
  updateRequest,
  deleteRequest,
}: CustomEditorRowProps) {
  const { t } = useTranslation();
  const canManage = useIsAdmin();
  return (
    <EditableCard
      key={editor.id}
      isEditing={canManage && editingId === editor.id}
      historyId={`editor-${editor.id}`}
      onOpen={() => {
        if (canManage) setEditingId(editor.id);
      }}
      onClose={() => setEditingId(null)}
      renderEdit={({ close }) => (
        <EditorForm
          title={t("settings:editEditor", { name: editor.name })}
          initialState={formStateFromEditor(editor)}
          onCancel={close}
          onSave={(state) => updateRequest.run(editor.id, state)}
          onSaved={close}
          submitLabel={t("settings:saveChanges")}
          isSaving={updateRequest.isLoading}
          coordinatedSaveId={`custom-editor:${editor.id}`}
        />
      )}
      renderPreview={({ open }) => (
        <div
          className={`rounded-lg border border-border/70 bg-background p-4 flex flex-col gap-3 ${canManage ? "cursor-pointer" : ""} md:flex-row md:items-center md:justify-between`}
          onClick={canManage ? open : undefined}
        >
          <div className="min-w-0">
            <div className="break-words font-medium text-sm text-foreground">{editor.name}</div>
            <div className="text-xs text-muted-foreground truncate">
              {getCustomEditorSummary(t, editor)}
            </div>
          </div>
          <div className="flex w-full flex-col gap-2 md:w-auto md:flex-row">
            {canManage && (
              <>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className={settingsActionClassName("cursor-pointer")}
                  onClick={(event) => {
                    event.stopPropagation();
                    open();
                  }}
                >
                  <IconEdit className="h-4 w-4" />
                  {t("settings:edit")}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className={settingsActionClassName("cursor-pointer")}
                  onClick={(event) => {
                    event.stopPropagation();
                    void deleteRequest.run(editor.id);
                  }}
                >
                  <IconTrash className="h-4 w-4" />
                  {t("settings:remove")}
                </Button>
              </>
            )}
          </div>
        </div>
      )}
    />
  );
}

function CustomEditorsList({
  customEditors,
  editingId,
  setEditingId,
  isAdding,
  setIsAdding,
  createRequest,
  updateRequest,
  deleteRequest,
}: CustomEditorsListProps) {
  const { t } = useTranslation();
  const canManage = useIsAdmin();
  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <div className="text-sm font-medium text-foreground">{t("settings:customEditors")}</div>
        {canManage && (
          <Button
            type="button"
            variant="outline"
            onClick={() => setIsAdding(true)}
            className={settingsActionClassName()}
          >
            {t("settings:addCustomEditor")}
          </Button>
        )}
      </div>
      {canManage && isAdding && (
        <EditorForm
          title={t("settings:newCustomEditor")}
          initialState={defaultFormState()}
          onCancel={() => setIsAdding(false)}
          onSave={(state) => createRequest.run(state)}
          onSaved={() => setIsAdding(false)}
          submitLabel={t("settings:addEditor")}
          isSaving={createRequest.isLoading}
          coordinatedSaveId="custom-editor:new"
          dirtyWhenMounted
        />
      )}
      <div className="space-y-3">
        {customEditors.length === 0 && (!canManage || !isAdding) && (
          <div className="rounded-lg border border-dashed border-border/70 bg-muted/30 p-4 text-sm text-muted-foreground">
            {t("settings:noCustomEditorsYet")}
          </div>
        )}
        {customEditors.map((editor) => (
          <CustomEditorRow
            key={editor.id}
            editor={editor}
            editingId={editingId}
            setEditingId={setEditingId}
            updateRequest={updateRequest}
            deleteRequest={deleteRequest}
          />
        ))}
      </div>
    </div>
  );
}

type EditorsSectionProps = {
  embedded: boolean;
  showHeading?: boolean;
  defaultOptions: ComboboxOption[];
  defaultEditorId: string;
  baselineDefaultId: string;
  availableEditors: EditorOption[];
  builtInEditors: EditorOption[];
  onDefaultEditorChange: (value: string) => void;
  customEditors: EditorOption[];
  editingId: string | null;
  setEditingId: (id: string | null) => void;
  isAdding: boolean;
  setIsAdding: (adding: boolean) => void;
  createRequest: CreateReq;
  updateRequest: UpdateReq;
  deleteRequest: DeleteReq;
};

function EditorsSection({
  embedded,
  showHeading = true,
  defaultOptions,
  defaultEditorId,
  baselineDefaultId,
  availableEditors,
  builtInEditors,
  onDefaultEditorChange,
  customEditors,
  editingId,
  setEditingId,
  isAdding,
  setIsAdding,
  createRequest,
  updateRequest,
  deleteRequest,
}: EditorsSectionProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      {showHeading &&
        (embedded ? (
          <h3 className={SETTINGS_TYPOGRAPHY.sectionTitle}>{t(EDITORS_TITLE_KEY)}</h3>
        ) : (
          <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
            {t(EDITORS_TITLE_KEY)}
          </div>
        ))}
      <div className="space-y-2">
        <div className="text-sm font-medium text-foreground">{t("settings:default")}</div>
        <div
          className="min-w-[280px] rounded-md border border-transparent"
          data-settings-dirty={defaultEditorId !== baselineDefaultId}
        >
          <Combobox
            options={defaultOptions}
            value={defaultEditorId}
            onValueChange={(value) => {
              if (!value) return;
              onDefaultEditorChange(value);
            }}
            placeholder={t("settings:selectADefaultEditor")}
            searchPlaceholder={t("settings:searchEditors")}
            emptyMessage={t("settings:noEditorFound")}
            disabled={availableEditors.length === 0}
          />
        </div>
      </div>
      <CustomEditorsList
        customEditors={customEditors}
        editingId={editingId}
        setEditingId={setEditingId}
        isAdding={isAdding}
        setIsAdding={setIsAdding}
        createRequest={createRequest}
        updateRequest={updateRequest}
        deleteRequest={deleteRequest}
      />
      {builtInEditors.length > 0 && (
        <div className="space-y-2">
          <div className="text-sm font-medium text-foreground">
            {t("settings:supportedEditors")}
          </div>
          <div className="grid gap-2 md:grid-cols-2">
            {builtInEditors.map((editor) => (
              <div
                key={editor.id}
                className="rounded-lg border border-border/60 bg-background px-3 py-2 flex items-center justify-between"
              >
                <span className="text-sm text-foreground truncate">{editor.name}</span>
                <Badge variant={editor.installed ? "secondary" : "outline"}>
                  {editor.installed ? t("settings:installed") : t("settings:notInstalled")}
                </Badge>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function MarkdownPreviewSetting({ state }: { state: EditorsSettingsState }) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      id="setting-markdown-preview"
      label={t("settings:markdownPreviewByDefault")}
      description={t("settings:markdownPreviewByDefaultDescription")}
      controlId="markdown-preview-default"
      touchTarget="switch"
      controlWrapperTestId="markdown-preview-control"
      discoveryTargetId="setting-markdown-preview"
      isDirty={state.markdownPreviewByDefault !== state.baselineMarkdownPreviewByDefault}
      control={
        <Switch
          id="markdown-preview-default"
          checked={state.markdownPreviewByDefault}
          onCheckedChange={state.setMarkdownPreviewByDefault}
        />
      }
    />
  );
}

function MarkdownPreviewWidthSetting({ state }: { state: EditorsSettingsState }) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      id="setting-markdown-preview-width"
      discoveryTargetId="setting-markdown-preview-width"
      label={t("settings:markdownPreviewWidth")}
      description={t("settings:markdownPreviewWidthDescription")}
      descriptionId="markdown-width-help"
      controlId="markdown-preview-width"
      isDirty={state.markdownPreviewWidth !== state.baselineMarkdownPreviewWidth}
      control={
        <Select
          value={state.markdownPreviewWidth}
          onValueChange={(value) => {
            if (value === "compact" || value === "wide" || value === "full") {
              state.setMarkdownPreviewWidth(value);
            }
          }}
        >
          <SelectTrigger
            id="markdown-preview-width"
            aria-describedby="markdown-width-help"
            className={settingsControlClassName("min-w-36 max-md:w-full")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent className="[&_[role=option]]:max-md:min-h-11 [@media(pointer:coarse)]:[&_[role=option]]:min-h-11">
            <SelectItem value="compact">{t("settings:markdownWidthCompact")}</SelectItem>
            <SelectItem value="wide">{t("settings:markdownWidthWide")}</SelectItem>
            <SelectItem value="full">{t("settings:markdownWidthFull")}</SelectItem>
          </SelectContent>
        </Select>
      }
    />
  );
}

function discardEditorsDraft(state: EditorsSettingsState) {
  state.setMarkdownPreviewWidth(state.baselineMarkdownPreviewWidth);
  state.setMarkdownPreviewByDefault(state.baselineMarkdownPreviewByDefault);
  state.setDefaultEditorId(state.baselineDefaultId);
  state.setLspAutoStartLanguages([...state.baselineLspAutoStart]);
  state.setLspAutoInstallLanguages([...state.baselineLspAutoInstall]);
  state.setLspStatusLocation(state.baselineLspStatusLocation);
  state.setLspConfigStrings({ ...state.baselineLspConfigStrings });
  state.setLspConfigErrors({});
}

function getEditorsSaveRevision(state: EditorsSettingsState): string {
  return JSON.stringify({
    markdownPreviewWidth: state.markdownPreviewWidth,
    markdownPreviewByDefault: state.markdownPreviewByDefault,
    defaultEditorId: state.defaultEditorId,
    lspAutoStartLanguages: state.lspAutoStartLanguages,
    lspAutoInstallLanguages: state.lspAutoInstallLanguages,
    lspStatusLocation: state.lspStatusLocation,
    lspConfigStrings: state.lspConfigStrings,
  });
}

function useSyncEditors(editors: EditorOption[], setEditors: (editors: EditorOption[]) => void) {
  useEffect(() => setEditors(editors), [editors, setEditors]);
}

export function EditorsSettings({ embedded = false }: { embedded?: boolean }) {
  const { t } = useTranslation();
  const state = useEditorsSettingsState();
  const { setLspConfigStrings, setLspConfigErrors, setEditors, editors } = state;
  const applyEditors = useApplyEditors(state);
  const saveDefaultRequest = useSaveRequest(state);
  const { createRequest, updateRequest, deleteRequest } = useEditorRequests(state, applyEditors);
  const { updateLspConfigString } = useLspConfigActions(setLspConfigStrings, setLspConfigErrors);
  const { toggleAutoStart, toggleAutoInstall } = useLspLanguageToggles(state);
  const isDirty = isEditorsSettingsDirty(state);
  const saveRevision = getEditorsSaveRevision(state);
  const hasInvalidConfig = Object.keys(state.lspConfigErrors).length > 0;

  const customEditors = useMemo(() => sortCustomEditors(editors.filter(isCustomEditor)), [editors]);
  const builtInEditors = useMemo(
    () => editors.filter((editor) => !isCustomEditor(editor)),
    [editors],
  );
  const availableEditors = useMemo(() => resolveAvailableEditors(editors), [editors]);
  const defaultOptions = useMemo<ComboboxOption[]>(
    () => buildDefaultEditorOptions(availableEditors, state.defaultEditorId, t),
    [availableEditors, state.defaultEditorId, t],
  );

  useSyncEditors(editors, setEditors);

  return (
    <SettingsPageTemplate
      title={t(EDITORS_TITLE_KEY)}
      description={t("settings:configureTheIncludedCodeEditorAnd")}
      // Explicit, because the template otherwise derives the save-contributor id
      // from `title` — which is now translated, and an identity must not be.
      saveId="settings-page:editors"
      isDirty={isDirty}
      saveStatus={saveDefaultRequest.status}
      saveRevision={saveRevision}
      canSave={!hasInvalidConfig}
      invalidReason={
        hasInvalidConfig ? t("settings:fixInvalidLspServerConfigurationBefore") : undefined
      }
      onDiscard={() => discardEditorsDraft(state)}
      onSave={() => saveDefaultRequest.run()}
      showPageChrome={!embedded}
      contentFrame="none"
    >
      <div className="space-y-6">
        <SettingsGroup
          title={t("settings:fileEditor")}
          discoveryTargetId={GENERAL_SETTINGS_TARGETS.fileEditor}
          contentClassName="space-y-4 divide-y-0"
        >
          <LspLanguageCards
            lspAutoStartLanguages={state.lspAutoStartLanguages}
            lspAutoInstallLanguages={state.lspAutoInstallLanguages}
            baselineLspAutoStart={state.baselineLspAutoStart}
            baselineLspAutoInstall={state.baselineLspAutoInstall}
            toggleAutoStart={toggleAutoStart}
            toggleAutoInstall={toggleAutoInstall}
            lspConfigStrings={state.lspConfigStrings}
            baselineLspConfigStrings={state.baselineLspConfigStrings}
            lspConfigErrors={state.lspConfigErrors}
            expandedConfigLang={state.expandedConfigLang}
            setExpandedConfigLang={state.setExpandedConfigLang}
            updateLspConfigString={updateLspConfigString}
          />
          <LspStatusLocationSetting
            value={state.lspStatusLocation}
            baseline={state.baselineLspStatusLocation}
            onChange={state.setLspStatusLocation}
          />
        </SettingsGroup>
        <Separator />
        <SettingsGroup title={t(EDITORS_TITLE_KEY)} contentClassName="space-y-4 divide-y-0">
          <MarkdownPreviewSetting state={state} />
          <MarkdownPreviewWidthSetting state={state} />
          <EditorsSection
            embedded={embedded}
            showHeading={false}
            defaultOptions={defaultOptions}
            defaultEditorId={state.defaultEditorId}
            baselineDefaultId={state.baselineDefaultId}
            availableEditors={availableEditors}
            builtInEditors={builtInEditors}
            onDefaultEditorChange={state.setDefaultEditorId}
            customEditors={customEditors}
            editingId={state.editingId}
            setEditingId={state.setEditingId}
            isAdding={state.isAdding}
            setIsAdding={state.setIsAdding}
            createRequest={createRequest}
            updateRequest={updateRequest}
            deleteRequest={deleteRequest}
          />
        </SettingsGroup>
      </div>
    </SettingsPageTemplate>
  );
}
