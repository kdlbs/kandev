"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { secretLabel } from "@/components/settings/repository-secret-bindings";
import { useWorkspaceSecretOptions } from "@/hooks/domains/settings/use-workspace-secret-options";
import { EditorSurface } from "./environment-editor-surface";
import { ConflictBadge } from "./environment-row";
import { BindingImpact } from "./environment-binding-group";
import { useBindingEditor, type BindingEditorTarget } from "./use-binding-editor";

type RepositoryBindingEditorProps = {
  sessionId: string;
  workspaceId: string | null;
  taskEnvironmentId: string | null;
  target: BindingEditorTarget;
  activeSessions: number | undefined;
  onClose: () => void;
  onSaved: () => void;
};

function SecretSelect({
  workspaceId,
  value,
  onChange,
}: {
  workspaceId: string | null;
  value: string;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation();
  const { items } = useWorkspaceSecretOptions(workspaceId ?? undefined);
  return (
    <Select value={value || undefined} onValueChange={onChange}>
      <SelectTrigger id="env-binding-secret" className="w-full" data-testid="env-binding-secret">
        <SelectValue placeholder={t("workspaces:selectEnvironmentSecret")} />
      </SelectTrigger>
      <SelectContent position="popper" className="max-w-[calc(100vw-2rem)]">
        {items.map((secret) => (
          <SelectItem key={secret.id} value={secret.id} className="pointer-coarse:min-h-11">
            {secretLabel(t, secret)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

/** Add, replace, or remove one environment binding of an attached repository. */
export function RepositoryBindingEditor({
  sessionId,
  workspaceId,
  taskEnvironmentId,
  target,
  activeSessions,
  onClose,
  onSaved,
}: RepositoryBindingEditorProps) {
  const { t } = useTranslation();
  const editor = useBindingEditor({ sessionId, workspaceId, taskEnvironmentId, target, onSaved });
  const canSave = editor.key.trim() !== "" && editor.secretId !== "" && !editor.busy;
  const footer = (
    <>
      {target.binding && (
        <Button
          type="button"
          variant="ghost"
          className="mr-auto text-destructive"
          disabled={editor.busy}
          onClick={() => void editor.remove()}
          data-testid="env-binding-remove"
        >
          {t("task:envPanelRemoveBinding")}
        </Button>
      )}
      <Button type="button" variant="ghost" onClick={onClose} disabled={editor.busy}>
        {t("common:cancel")}
      </Button>
      <Button
        type="button"
        onClick={() => void editor.save()}
        disabled={!canSave}
        data-testid="env-binding-save"
      >
        {t(editor.conflict ? "task:envPanelSaveAnyway" : "common:save")}
      </Button>
    </>
  );
  return (
    <EditorSurface
      open
      onOpenChange={(open) => !open && onClose()}
      title={t(target.binding ? "task:envPanelEditBinding" : "task:envPanelAddBinding")}
      description={
        <BindingImpact repositoryName={target.repositoryName} activeSessions={activeSessions} />
      }
      footer={footer}
      testId="env-binding-editor"
    >
      <div className="space-y-1">
        <Label htmlFor="env-binding-key">{t("workspaces:environmentSecretKey")}</Label>
        <Input
          id="env-binding-key"
          value={editor.key}
          onChange={(event) => editor.edit({ key: event.target.value })}
          className="font-mono"
          autoComplete="off"
          data-testid="env-binding-key"
        />
      </div>
      <div className="space-y-1">
        <Label htmlFor="env-binding-secret">{t("task:envPanelBindingSecret")}</Label>
        <SecretSelect
          workspaceId={workspaceId}
          value={editor.secretId}
          onChange={(secretId) => editor.edit({ secretId })}
        />
      </div>
      {editor.conflict && (
        <div className="space-y-1 text-xs" role="alert" data-testid="env-binding-conflict">
          <ConflictBadge origins={editor.conflict} />
          <p className="text-destructive">{t("task:envPanelConflictNotice")}</p>
        </div>
      )}
      {editor.error && (
        <p className="text-xs text-destructive" role="alert">
          {editor.error}
        </p>
      )}
    </EditorSurface>
  );
}
