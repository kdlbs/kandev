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

type OrgAdminDialogProps = {
  org: Org | null;
  busy: boolean;
  onClose: () => void;
  onCreate: (org: Org, admin: { email: string; password: string; display_name: string }) => void;
};

/**
 * Provisions an organization's first administrator.
 *
 * An ordinary admin can only create accounts in their own tenant, so a new
 * organization has no way to get its first user. This operator-only path is
 * what breaks that circularity; afterwards the org administers itself.
 */
export function OrgAdminDialog({ org, busy, onClose, onCreate }: OrgAdminDialogProps) {
  const { t } = useTranslation();
  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");

  useEffect(() => {
    setEmail("");
    setDisplayName("");
    setPassword("");
  }, [org?.id]);

  if (!org) return null;
  const ready = email.trim() !== "" && password.length >= 8;

  return (
    <SettingsDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t("orgs:adminTitle", { name: org.name })}
      description={t("orgs:adminDescription")}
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
            className={settingsActionClassName("cursor-pointer")}
            disabled={!ready || busy}
            onClick={() =>
              onCreate(org, { email: email.trim(), password, display_name: displayName.trim() })
            }
          >
            {t("orgs:adminCreate")}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <SettingsField label={t("orgs:adminName")} labelProps={{ htmlFor: "org-admin-name" }}>
          <Input
            id="org-admin-name"
            value={displayName}
            onChange={(event) => setDisplayName(event.target.value)}
            className={settingsControlClassName("w-full")}
          />
        </SettingsField>
        <SettingsField label={t("orgs:adminEmail")} labelProps={{ htmlFor: "org-admin-email" }}>
          <Input
            id="org-admin-email"
            type="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            className={settingsControlClassName("w-full")}
          />
        </SettingsField>
        <SettingsField
          label={t("orgs:adminPassword")}
          labelProps={{ htmlFor: "org-admin-password" }}
          helper={t("orgs:adminPasswordHint")}
        >
          <Input
            id="org-admin-password"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            className={settingsControlClassName("w-full")}
          />
        </SettingsField>
      </div>
    </SettingsDialog>
  );
}
