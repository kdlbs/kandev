"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconShieldCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { Input } from "@kandev/ui/input";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { SettingsErrorText, SettingsFieldLabel } from "@/components/settings/settings-typography";
import { useSsoAccountStatus } from "@/hooks/domains/auth/use-sso-account";
import type { SsoAccountStatus } from "@/lib/api/domains/auth-api";

const OUTCOME_KEYS: Record<string, string> = {
  connected: "account:ssoOutcomeConnected",
  cancelled: "account:ssoOutcomeCancelled",
  denied: "account:ssoOutcomeDenied",
  unavailable: "account:ssoOutcomeUnavailable",
  invalid: "account:ssoOutcomeInvalid",
  retry: "account:ssoOutcomeUnavailable",
};

function useOutcomeFromQuery() {
  const [outcome, setOutcome] = useState<string | null>(null);
  useEffect(() => {
    const url = new URL(window.location.href);
    const value = url.searchParams.get("sso");
    if (!value) return;
    setOutcome(value);
    url.searchParams.delete("sso");
    window.history.replaceState({}, "", `${url.pathname}${url.search}${url.hash}`);
  }, []);
  return [outcome, setOutcome] as const;
}

export function SsoAccountCard() {
  const { t } = useTranslation();
  const { status, loading, busy, cancel } = useSsoAccountStatus();
  const [outcome, setOutcome] = useOutcomeFromQuery();
  const [cancelError, setCancelError] = useState(false);
  if (loading) return null;
  if (!status.available && !outcome) return null;
  const cancelHandoff = async () => {
    setCancelError(false);
    if (await cancel()) setOutcome("cancelled");
    else setCancelError(true);
  };
  const outcomeKey = outcome ? OUTCOME_KEYS[outcome] : undefined;
  return (
    <SettingsCard data-testid="account-sso-card">
      <SettingsCardHeader
        title={
          <span className="flex items-center gap-2">
            <IconShieldCheck className="h-4 w-4" aria-hidden />
            {t("account:ssoTitle")}
          </span>
        }
      />
      <CardContent className="flex flex-col gap-3">
        <div
          data-testid="account-sso-status"
          role="status"
          aria-live="polite"
          className="space-y-2"
        >
          {status.connected ? <ConnectedView status={status} /> : null}
          {status.eligible && !status.connected ? (
            <p className="text-sm font-medium">{t("account:ssoEligible")}</p>
          ) : null}
          {outcomeKey && (
            <SettingsErrorText role="status" data-testid="account-sso-outcome">
              {t(outcomeKey)}
            </SettingsErrorText>
          )}
        </div>
        {status.eligible && !status.connected ? <ConnectControl status={status} /> : null}
        {status.cancellable && (
          <Button
            variant="outline"
            className="min-h-11 w-fit cursor-pointer"
            disabled={busy}
            onClick={() => void cancelHandoff()}
            data-testid="sso-connect-cancel-handoff"
          >
            {t("account:ssoCancelHandoff")}
          </Button>
        )}
        {cancelError && (
          <SettingsErrorText role="alert">{t("account:ssoCancelHandoffFailed")}</SettingsErrorText>
        )}
        {status.eligible && !status.connected ? (
          <p className="text-xs text-muted-foreground">{t("account:ssoConnectHelp")}</p>
        ) : null}
      </CardContent>
    </SettingsCard>
  );
}

function ConnectedView({ status }: { status: SsoAccountStatus }) {
  const { t } = useTranslation();
  const startPath = status.connect_path
    ? status.connect_path.replace("/connect", "/start")
    : "/login";
  return (
    <>
      <p className="text-sm font-medium">{t("account:ssoConnected")}</p>
      <p className="text-sm text-muted-foreground">{t("account:ssoConnectedHelp")}</p>
      <Button variant="outline" asChild className="min-h-11 cursor-pointer">
        <a href={startPath}>{t("account:ssoRefreshAccess")}</a>
      </Button>
    </>
  );
}

function ConnectControl({ status }: { status: SsoAccountStatus }) {
  const { t } = useTranslation();
  const [formOpen, setFormOpen] = useState(false);
  const [password, setPassword] = useState("");
  const connectRef = useRef<HTMLButtonElement>(null);
  const passwordRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (formOpen) passwordRef.current?.focus();
  }, [formOpen]);
  const cancelForm = () => {
    setPassword("");
    setFormOpen(false);
    requestAnimationFrame(() => connectRef.current?.focus());
  };
  if (!formOpen) {
    return (
      <Button
        ref={connectRef}
        className="min-h-11 cursor-pointer"
        onClick={() => setFormOpen(true)}
        data-testid="account-sso-connect"
      >
        {t("account:ssoConnect")}
      </Button>
    );
  }
  return (
    <form
      method="post"
      action={status.connect_path}
      className="flex max-w-sm flex-col gap-2"
      data-testid="account-sso-connect-form"
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.preventDefault();
          cancelForm();
        }
      }}
    >
      <SettingsFieldLabel htmlFor="account-sso-password">
        {t("account:ssoConfirmPassword")}
      </SettingsFieldLabel>
      <Input
        ref={passwordRef}
        id="account-sso-password"
        name="password"
        type="password"
        autoComplete="current-password"
        required
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        data-testid="account-sso-password"
      />
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          className="min-h-11 cursor-pointer"
          data-testid="account-sso-continue"
        >
          {t("account:ssoContinue")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          className="min-h-11 cursor-pointer"
          onClick={cancelForm}
          data-testid="sso-connect-cancel"
        >
          {t("common:cancel")}
        </Button>
      </div>
    </form>
  );
}
