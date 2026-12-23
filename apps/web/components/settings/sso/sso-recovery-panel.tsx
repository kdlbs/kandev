"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import {
  SettingsErrorText,
  SettingsField,
  SettingsFieldDescription,
} from "@/components/settings/settings-typography";

type Props = {
  bindingId: string;
  busy: boolean;
  onCheck: (
    bindingId: string,
    password: string,
  ) => Promise<{ ok: boolean; result?: unknown; error?: unknown }>;
};

export function SsoRecoveryPanel({ bindingId, busy, onCheck }: Props) {
  const { t } = useTranslation();
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const passwordRef = useRef<HTMLInputElement>(null);

  const submit = async () => {
    setError(null);
    setReady(false);
    if (!password) {
      setError(t("settings:ssoErrorPasswordRequired"));
      passwordRef.current?.focus();
      return;
    }
    const outcome = await onCheck(bindingId, password);
    setPassword("");
    if (outcome.ok) {
      setReady(true);
      return;
    }
    setError(t("settings:ssoRecoveryFailed"));
  };

  return (
    <section
      data-testid="sso-recovery-panel"
      aria-label={t("settings:ssoRecoveryTitle")}
      className="flex flex-col gap-3 rounded-md border border-border p-4"
    >
      <div>
        <h3 className="text-sm font-medium">{t("settings:ssoRecoveryTitle")}</h3>
        <SettingsFieldDescription>{t("settings:ssoRecoveryDescription")}</SettingsFieldDescription>
      </div>
      <SettingsField
        label={t("settings:ssoConfirmPassword")}
        labelProps={{ htmlFor: "sso-recovery-password" }}
      >
        <div className="flex flex-wrap gap-2">
          <Input
            ref={passwordRef}
            id="sso-recovery-password"
            type="password"
            autoComplete="current-password"
            className="min-h-11 min-w-0 flex-1 sm:max-w-xs"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            data-testid="sso-recovery-password"
          />
          <Button
            variant="outline"
            className="min-h-11 cursor-pointer"
            disabled={busy}
            onClick={() => void submit()}
            data-testid="sso-recovery-check"
          >
            {t("settings:ssoRecoveryCheck")}
          </Button>
        </div>
      </SettingsField>
      {ready && (
        <p
          role="status"
          className="text-sm text-muted-foreground"
          data-testid="sso-recovery-status"
        >
          {t("settings:ssoRecoveryReady")}
        </p>
      )}
      {error && (
        <SettingsErrorText role="alert" data-testid="sso-recovery-error">
          {error}
        </SettingsErrorText>
      )}
    </section>
  );
}
