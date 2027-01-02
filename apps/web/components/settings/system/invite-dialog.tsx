"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconCheck, IconCopy } from "@tabler/icons-react";
import { ApiError } from "@/lib/api/client";
import { createInvite } from "@/lib/api/domains/auth-api";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsField } from "@/components/settings/settings-field";
import { SettingsOperationError } from "@/components/settings/settings-error";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
};

function InviteLinkResult({ url }: { url: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const onCopy = async () => {
    if (await copyToClipboard(url)) setCopied(true);
  };
  return (
    <div className="flex items-center gap-2">
      <Input
        readOnly
        value={url}
        aria-label={t("system:inviteUrlLabel")}
        data-testid="invite-dialog-url"
        className={settingsControlClassName("w-full font-mono")}
      />
      <Button
        type="button"
        size="icon"
        variant="outline"
        className={settingsActionClassName("cursor-pointer shrink-0")}
        onClick={() => void onCopy()}
        aria-label={copied ? t("system:inviteCopied") : t("system:inviteCopy")}
        data-testid="invite-dialog-copy"
      >
        {copied ? <IconCheck className="size-4" /> : <IconCopy className="size-4" />}
      </Button>
    </div>
  );
}

function InviteFormFields({
  email,
  setEmail,
  role,
  setRole,
}: {
  email: string;
  setEmail: (v: string) => void;
  role: string;
  setRole: (v: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <SettingsField
        label={t("system:inviteEmailOptional")}
        labelProps={{ htmlFor: "invite-dialog-email" }}
      >
        <Input
          id="invite-dialog-email"
          data-testid="invite-dialog-email"
          type="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          className={settingsControlClassName("w-full")}
        />
      </SettingsField>
      <SettingsField
        label={t("system:createUserRole")}
        labelProps={{ htmlFor: "invite-dialog-role" }}
      >
        <Select value={role} onValueChange={setRole}>
          <SelectTrigger
            id="invite-dialog-role"
            className={settingsControlClassName("w-full")}
            data-testid="invite-dialog-role"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="member">{t("system:usersRoleMember")}</SelectItem>
            <SelectItem value="admin">{t("system:usersRoleAdmin")}</SelectItem>
          </SelectContent>
        </Select>
      </SettingsField>
    </div>
  );
}

export function InviteDialog({ open, onOpenChange, onCreated }: Props) {
  const { t } = useTranslation();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("member");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [resultUrl, setResultUrl] = useState<string | null>(null);

  const reset = () => {
    setEmail("");
    setRole("member");
    setError(null);
    setResultUrl(null);
  };
  const onSubmit = async () => {
    setError(null);
    setSubmitting(true);
    try {
      const { url } = await createInvite({ email: email || undefined, role });
      setResultUrl(`${window.location.origin}${url}`);
      onCreated();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t("system:inviteFailed"));
    } finally {
      setSubmitting(false);
    }
  };

  if (resultUrl) {
    return (
      <SettingsDialog
        open={open}
        onOpenChange={(next) => {
          if (!next) reset();
          onOpenChange(next);
        }}
        title={t("system:inviteReadyTitle")}
        description={t("system:inviteReadyDescription")}
        contentTestId="invite-dialog"
        footer={
          <Button
            type="button"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onOpenChange(false)}
            data-dialog-default-action
          >
            {t("system:inviteDone")}
          </Button>
        }
      >
        <InviteLinkResult url={resultUrl} />
      </SettingsDialog>
    );
  }
  return (
    <SettingsDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) reset();
        onOpenChange(next);
      }}
      title={t("system:inviteTitle")}
      description={t("system:inviteDescription")}
      contentTestId="invite-dialog"
      error={
        error ? (
          <div data-testid="invite-dialog-error">
            <SettingsOperationError title={error} />
          </div>
        ) : undefined
      }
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
            type="button"
            className={settingsActionClassName("cursor-pointer")}
            disabled={submitting}
            onClick={() => void onSubmit()}
            data-testid="invite-dialog-submit"
          >
            {submitting ? t("system:inviteCreating") : t("system:inviteCreate")}
          </Button>
        </>
      }
    >
      <InviteFormFields email={email} setEmail={setEmail} role={role} setRole={setRole} />
    </SettingsDialog>
  );
}
