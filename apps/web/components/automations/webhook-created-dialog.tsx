"use client";

import { Trans, useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { CopyValue } from "@/components/copy-value";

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
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-xl" data-testid="webhook-created-dialog">
        <DialogHeader>
          <DialogTitle>{t("automations:automationCreated")}</DialogTitle>
          <DialogDescription>
            <Trans
              i18nKey="automations:webhookCreatedDescription"
              values={{ header: WEBHOOK_SECRET_HEADER }}
            >
              <code className="bg-muted px-1 rounded" />
            </Trans>
          </DialogDescription>
        </DialogHeader>
        <CopyableField
          label={t("automations:webhookUrlLabel")}
          value={webhookUrl}
          testId="webhook-created-url"
        />
        <CopyableField
          label={t("automations:webhookSecretLabel")}
          value={webhookSecret}
          testId="webhook-created-secret"
        />
        <DialogFooter>
          <Button
            onClick={onClose}
            className="cursor-pointer"
            data-testid="webhook-created-dialog-close"
          >
            {t("automations:done")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function CopyableField({ label, value, testId }: { label: string; value: string; testId: string }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1.5">
      <p className="text-xs font-medium">{label}</p>
      <CopyValue value={value} label={t("common:copyNamed", { label })} testId={testId} />
    </div>
  );
}
