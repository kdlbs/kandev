"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsFieldError, SettingsOperationError } from "@/components/settings/settings-error";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { renameCanvas, type Canvas } from "@/lib/api/domains/canvas-api";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

export function CanvasRenameDialog({
  canvas,
  open,
  onOpenChange,
  onRenamed,
}: {
  canvas: Canvas | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onRenamed: () => void;
}) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (!open) return;
    setDraft(canvas?.title ?? "");
    setFieldError("");
    setError("");
  }, [canvas?.id, open]);
  const save = async () => {
    if (!canvas || saving) return;
    const title = draft.trim();
    if (!title || Array.from(title).length > 200) {
      setFieldError(t("canvases:renameCanvasInvalid"));
      return;
    }
    setSaving(true);
    setError("");
    try {
      await renameCanvas(canvas.id, title);
      onOpenChange(false);
      onRenamed();
    } catch {
      setError(t("canvases:renameCanvasFailed"));
    } finally {
      setSaving(false);
    }
  };
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("canvases:renameCanvas")}
      contentTestId="canvas-rename-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onOpenChange(false)}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="submit"
            disabled={saving}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:save")}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="canvas-rename-input">{t("canvases:canvasName")}</Label>
          <Input
            id="canvas-rename-input"
            value={draft}
            autoFocus
            onChange={(event) => {
              setFieldError("");
              setDraft(Array.from(event.target.value).slice(0, 200).join(""));
            }}
            aria-invalid={Boolean(fieldError)}
            className={settingsControlClassName()}
          />
          {fieldError && <SettingsFieldError>{fieldError}</SettingsFieldError>}
        </div>
        <span role="status" className="sr-only">
          {saving ? t("settings:saving") : ""}
        </span>
      </div>
    </SettingsDialog>
  );
}
