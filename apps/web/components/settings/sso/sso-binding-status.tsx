"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconCopy, IconCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Badge } from "@kandev/ui/badge";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import type { SsoBinding } from "@/lib/api/domains/auth-api";
import { SettingsFieldDescription } from "@/components/settings/settings-typography";

const STATUS_KEYS: Record<string, string> = {
  draft: "settings:ssoStatusDraft",
  inactive: "settings:ssoStatusInactive",
  ready_for_cutover: "settings:ssoStatusReady",
  active: "settings:ssoStatusActive",
  suspended: "settings:ssoStatusSuspended",
  disabled: "settings:ssoStatusDisabled",
};

const STATUS_DESCRIPTIONS: Record<string, string> = {
  draft: "settings:ssoStatusDraftDescription",
  inactive: "settings:ssoStatusInactiveDescription",
  ready_for_cutover: "settings:ssoStatusReadyDescription",
  active: "settings:ssoStatusActiveDescription",
  suspended: "settings:ssoStatusSuspendedDescription",
  disabled: "settings:ssoStatusDisabledDescription",
};

function SsoBindingStatus({ binding }: { binding: SsoBinding }) {
  const { t } = useTranslation();
  const statusKey = STATUS_KEYS[binding.status] ?? "settings:ssoStatusDraft";
  const descriptionKey = STATUS_DESCRIPTIONS[binding.status] ?? STATUS_DESCRIPTIONS.draft;

  return (
    <section
      data-testid="sso-policy-status"
      aria-live="polite"
      className="flex min-w-0 flex-col gap-1"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="break-all text-sm font-medium">{binding.provider_id}</h3>
        <Badge
          variant={binding.status === "suspended" ? "destructive" : "secondary"}
          className={binding.status === "suspended" ? "text-foreground" : undefined}
        >
          {t(statusKey)}
        </Badge>
      </div>
      <p className="text-sm text-muted-foreground">{t(descriptionKey)}</p>
      {binding.status !== "draft" && (
        <SettingsFieldDescription>{t("settings:ssoRefreshLimitHelp")}</SettingsFieldDescription>
      )}
    </section>
  );
}

export function SsoProviderSummary({ binding }: { binding: SsoBinding }) {
  const { t } = useTranslation();
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle");
  const callbackUrl = binding.callback_url;

  const copy = async () => {
    const ok = await copyToClipboard(callbackUrl);
    setCopyState(ok ? "copied" : "failed");
  };

  return (
    <section
      aria-label={t("settings:ssoProviderSummary")}
      className="flex flex-col gap-3 rounded-md border border-border p-4"
    >
      <div className="flex flex-col items-start gap-2 md:flex-row md:justify-between">
        <SsoBindingStatus binding={binding} />
        <Button variant="outline" asChild>
          <a href={`/settings/plugins/${encodeURIComponent(binding.plugin_id)}`}>
            {t("settings:ssoOpenProviderSettings")}
          </a>
        </Button>
      </div>
      <p className="break-all text-xs text-muted-foreground">{binding.issuer}</p>
      <div className="flex flex-col gap-1">
        <label htmlFor="sso-callback-url" className="text-xs font-medium">
          {t("settings:ssoCallbackUrl")}
        </label>
        <div className="flex flex-wrap gap-2">
          <Input
            id="sso-callback-url"
            data-testid="sso-callback-url"
            readOnly
            value={callbackUrl}
            className="min-w-0 flex-1 font-mono text-xs"
            onFocus={(event) => event.currentTarget.select()}
          />
          <Button variant="outline" onClick={() => void copy()} data-testid="sso-callback-copy">
            {copyState === "copied" ? (
              <IconCheck className="size-4" aria-hidden />
            ) : (
              <IconCopy className="size-4" aria-hidden />
            )}
            {t("settings:ssoCopyCallback")}
          </Button>
        </div>
        {copyState === "copied" && (
          <p role="status" className="text-xs text-muted-foreground">
            {t("settings:ssoCallbackCopied")}
          </p>
        )}
        {copyState === "failed" && (
          <p
            role="alert"
            className="text-xs text-destructive"
            data-testid="sso-callback-copy-failed"
          >
            {t("settings:ssoCallbackCopyFailed")}
          </p>
        )}
      </div>
    </section>
  );
}
