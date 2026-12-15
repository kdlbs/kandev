"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconEye, IconEyeOff } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import type { EnvFile, EnvFileErrorCode } from "@/lib/types/task-environment";
import { EditorSurface } from "./environment-editor-surface";
import { useEnvFileImpact } from "./environment-env-file-group";
import { useEnvFileEditor, type EnvFileEditorTarget } from "./use-env-file-editor";

const ERROR_COPY: Record<EnvFileErrorCode, string> = {
  conflict: "task:envPanelFileChanged",
  not_editable: "task:envPanelFileNotEditable",
  invalid_key: "task:envPanelInvalidKey",
  key_exists: "task:envPanelFileKeyExists",
  invalid_request: "task:envPanelSaveFailed",
  unavailable: "task:envPanelSaveFailed",
};

type EnvFileEntryEditorProps = {
  sessionId: string;
  target: EnvFileEditorTarget;
  onClose: () => void;
  onSaved: (file: EnvFile) => void;
  onReload: () => void;
};

function ValueInput({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation();
  const [shown, setShown] = useState(false);
  const Icon = shown ? IconEyeOff : IconEye;
  return (
    <div className="flex items-center gap-1">
      <Input
        id="env-file-value"
        type={shown ? "text" : "password"}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        className="font-mono"
        autoComplete="off"
        data-testid="env-file-value"
      />
      <Button
        type="button"
        variant="ghost"
        size="icon"
        onClick={() => setShown((current) => !current)}
        aria-label={t(shown ? "task:envPanelHideValue" : "task:envPanelShowValue")}
      >
        <Icon aria-hidden />
      </Button>
    </div>
  );
}

function EditorError({ code, onReload }: { code: EnvFileErrorCode; onReload: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs text-destructive" role="alert">
      <span>{t(ERROR_COPY[code])}</span>
      {code === "conflict" && (
        <Button type="button" variant="outline" size="sm" onClick={onReload}>
          {t("task:envPanelReload")}
        </Button>
      )}
    </div>
  );
}

/** Add, change, or remove one key of a worktree or shared env file. */
export function EnvFileEntryEditor({
  sessionId,
  target,
  onClose,
  onSaved,
  onReload,
}: EnvFileEntryEditorProps) {
  const { t } = useTranslation();
  const editor = useEnvFileEditor(sessionId, target, onSaved);
  const impact = useEnvFileImpact(target.file);
  const footer = (
    <>
      {target.entry && (
        <Button
          type="button"
          variant="ghost"
          className="mr-auto text-destructive"
          disabled={editor.busy}
          onClick={() => void editor.remove()}
          data-testid="env-file-remove"
        >
          {t("task:envPanelRemoveKey")}
        </Button>
      )}
      <Button
        type="button"
        variant="ghost"
        onClick={editor.confirming ? editor.cancelConfirm : onClose}
        disabled={editor.busy}
      >
        {t("common:cancel")}
      </Button>
      <Button
        type="button"
        onClick={() => void (editor.confirming ? editor.confirm() : editor.save())}
        disabled={editor.busy || editor.key.trim() === ""}
        data-testid="env-file-save"
      >
        {t(editor.confirming ? "common:confirm" : "common:save")}
      </Button>
    </>
  );
  return (
    <EditorSurface
      open
      onOpenChange={(open) => !open && onClose()}
      title={t(target.entry ? "task:envPanelEditEntry" : "task:envPanelAddKey")}
      description={impact}
      footer={footer}
      testId="env-file-editor"
    >
      <code className="block break-all text-xs text-muted-foreground">{target.file.path}</code>
      <div className="space-y-1">
        <Label htmlFor="env-file-key">{t("task:envPanelKey")}</Label>
        <Input
          id="env-file-key"
          value={editor.key}
          onChange={(event) => editor.setKey(event.target.value)}
          className="font-mono"
          autoComplete="off"
          data-testid="env-file-key"
        />
      </div>
      <div className="space-y-1">
        <Label htmlFor="env-file-value">{t("task:envPanelValue")}</Label>
        <ValueInput value={editor.value} onChange={editor.setValue} />
      </div>
      {editor.confirming && (
        <p
          className="rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs"
          role="alert"
        >
          {t("task:envPanelConfirmSharedFile")}
        </p>
      )}
      {editor.errorCode && <EditorError code={editor.errorCode} onReload={onReload} />}
    </EditorSurface>
  );
}
