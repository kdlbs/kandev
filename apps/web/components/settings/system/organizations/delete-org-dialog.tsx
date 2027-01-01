"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsField } from "@/components/settings/settings-field";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import type { Org } from "@/lib/types/org";

type DeleteOrgDialogProps = {
  org: Org | null;
  busy: boolean;
  onClose: () => void;
  onConfirm: (org: Org) => void;
};

/**
 * Type-to-confirm deletion.
 *
 * Deleting an organization removes every workspace, task, session and account
 * inside it, so the operator types the slug verbatim. The comparison is
 * against the raw slug and is never translated: a localized token would be
 * impossible to type.
 */
export function DeleteOrgDialog({ org, busy, onClose, onConfirm }: DeleteOrgDialogProps) {
  const { t } = useTranslation();
  const [typed, setTyped] = useState("");

  useEffect(() => setTyped(""), [org?.id]);

  if (!org) return null;
  // i18n-exempt: compared with === against the server's slug; translating it
  // would make the confirmation impossible to satisfy.
  const matches = typed === org.slug;

  return (
    <SettingsDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t("orgs:deleteTitle", { name: org.name })}
      description={t("orgs:deleteWarning")}
      size="confirm"
      footer={
        <>
          <Button
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={onClose}
          >
            {t("common:cancel")}
          </Button>
          <Button
            variant="destructive"
            className={settingsActionClassName("cursor-pointer")}
            disabled={!matches || busy}
            onClick={() => onConfirm(org)}
          >
            {t("orgs:deleteConfirm")}
          </Button>
        </>
      }
    >
      <SettingsField
        label={t("orgs:deleteConfirmLabel", { slug: org.slug })}
        labelProps={{ htmlFor: "delete-org-confirm" }}
      >
        <Input
          id="delete-org-confirm"
          value={typed}
          autoComplete="off"
          onChange={(event) => setTyped(event.target.value)}
          className={settingsControlClassName("w-full")}
        />
      </SettingsField>
    </SettingsDialog>
  );
}
