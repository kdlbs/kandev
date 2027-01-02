"use client";

import { IconCheck, IconCopy } from "@tabler/icons-react";
import { Trans, useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";

// The HTTP header name the backend checks — protocol, not copy, so it travels
// as an interpolation value rather than sitting in the catalog where the
// pseudo-locale would accent it.
const WEBHOOK_SECRET_HEADER = "X-Webhook-Secret";

type WebhookCreatedDialogProps = {
  open: boolean;
  webhookUrl: string;
  webhookSecret: string;
  onClose: () => void;
};

export function WebhookCreatedDialog({
  open,
  webhookUrl,
  webhookSecret,
  onClose,
}: WebhookCreatedDialogProps) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open={open}
      onOpenChange={(next) => !next && onClose()}
      size="form"
      title={t("automations:automationCreated")}
      description={
        <Trans
          i18nKey="automations:webhookCreatedDescription"
          values={{ header: WEBHOOK_SECRET_HEADER }}
        >
          <code className="bg-muted px-1 rounded" />
        </Trans>
      }
      contentTestId="webhook-created-dialog"
      footer={
        <Button
          type="button"
          onClick={onClose}
          className="cursor-pointer"
          data-testid="webhook-created-dialog-close"
        >
          {t("automations:done")}
        </Button>
      }
    >
      <div className="space-y-4">
        <CopyableField label={t("automations:webhookUrlLabel")} value={webhookUrl} />
        <CopyableField label={t("automations:webhookSecretLabel")} value={webhookSecret} mono />
      </div>
    </SettingsDialog>
  );
}

function CopyableField({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  const { copied, copy } = useCopyToClipboard();
  return (
    <div className="space-y-1.5">
      <Label className="text-xs">{label}</Label>
      <div className="flex gap-2">
        <Input
          readOnly
          value={value}
          className={mono ? "font-mono text-xs" : "text-xs"}
          onFocus={(e) => e.currentTarget.select()}
        />
        <Button
          variant="outline"
          size="sm"
          className="cursor-pointer shrink-0"
          onClick={() => copy(value)}
        >
          {copied ? <IconCheck className="h-3.5 w-3.5" /> : <IconCopy className="h-3.5 w-3.5" />}
        </Button>
      </div>
    </div>
  );
}
