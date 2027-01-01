"use client";

import { useState, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { createExecutorProfile } from "@/lib/api/domains/settings-api";
import type { ExecutorProfile } from "@/lib/types/http";
import { SettingsDialog } from "./settings-dialog";
import { SettingsField } from "./settings-field";
import { SettingsOperationError } from "./settings-error";
import { settingsActionClassName, settingsControlClassName } from "./settings-control";

type ExecutorProfileDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  executorId: string;
  onSaved?: (profile: ExecutorProfile) => void;
};

export function ExecutorProfileDialog({
  open,
  onOpenChange,
  executorId,
  onSaved,
}: ExecutorProfileDialogProps) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [nameTouched, setNameTouched] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setName("");
    setNameTouched(false);
    setError(null);
  }, [open]);

  const nameMissing = nameTouched && !name.trim();
  const handleSave = async () => {
    setNameTouched(true);
    if (!name.trim()) return;
    setSaving(true);
    setError(null);
    try {
      const created = await createExecutorProfile(executorId, { name: name.trim() });
      onOpenChange(false);
      onSaved?.(created);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("executors:failedToCreateProfile"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("executors:newProfile")}
      description={t("executors:createANewProfileForThis")}
      error={
        error && (
          <SettingsOperationError title={t("executors:failedToCreateProfile")} cause={error} />
        )
      }
      onSubmit={(event) => {
        event.preventDefault();
        void handleSave();
      }}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="submit"
            disabled={saving}
            className={settingsActionClassName("cursor-pointer")}
          >
            {saving ? t("executors:creating") : t("executors:createProfile")}
          </Button>
        </>
      }
    >
      <SettingsField
        label={t("executors:name")}
        labelProps={{ htmlFor: "profile-name" }}
        error={nameMissing ? t("executors:enterAProfileName") : undefined}
      >
        <Input
          id="profile-name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          onBlur={() => setNameTouched(true)}
          placeholder={t("executors:eGProductionDevelopment", {
            example: t("executors:profileNameExample"),
          })}
          className={settingsControlClassName("w-full")}
        />
      </SettingsField>
    </SettingsDialog>
  );
}
