"use client";

import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { Input } from "@kandev/ui/input";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { SettingsFieldLabel } from "@/components/settings/settings-typography";
import { ApiError } from "@/lib/api/client";
import {
  connectSignInIdentity,
  disconnectSignInIdentity,
  listSignInMethods,
  setInitialPassword,
  type SignInMethods,
} from "@/lib/api/domains/auth-api";
import { ssoFeedbackKey } from "@/lib/auth/sso-feedback";
import { formatDateTime } from "@/lib/i18n/formats";
import { LOCATION_CHANGE_EVENT } from "@/lib/routing/navigation-event";

function useSignInMethods() {
  const [methods, setMethods] = useState<SignInMethods | null>(null);
  const [failed, setFailed] = useState(false);
  const reload = useCallback(async (signal?: AbortSignal) => {
    setFailed(false);
    try {
      const next = await listSignInMethods({ cache: "no-store", init: { signal } });
      if (!signal?.aborted) setMethods(next);
    } catch {
      if (!signal?.aborted) setFailed(true);
    }
  }, []);
  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);
  return { methods, failed, reload };
}

function signInErrorKey(error: unknown) {
  const body: unknown = error instanceof ApiError ? error.body : null;
  if (body && typeof body === "object" && "code" in body) {
    if (body.code === "last_sign_in_method") return "account:ssoLastSignInMethod";
    if (body.code === "session_lost") return "auth:ssoLinkSessionLost";
    if (body.code === "password_already_set") return "account:ssoPasswordAlreadySet";
  }
  return "account:ssoManageFailed";
}

function useLinkCallbackFeedback() {
  const [feedback] = useState(() =>
    new URLSearchParams(window.location.search).has("sso_error")
      ? ssoFeedbackKey(window.location.search)
      : null,
  );
  useEffect(() => {
    const url = new URL(window.location.href);
    if (!url.searchParams.has("sso_error")) return;
    url.searchParams.delete("sso_error");
    window.history.replaceState(window.history.state, "", url);
    window.dispatchEvent(new Event(LOCATION_CHANGE_EVENT));
  }, []);
  return feedback;
}

export function LinkedIdentitiesCard({ changePassword }: { changePassword: ReactNode }) {
  const { t } = useTranslation();
  const { methods, failed, reload } = useSignInMethods();
  const callbackFeedback = useLinkCallbackFeedback();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ReturnType<typeof signInErrorKey> | null>(null);
  const feedback = error ?? callbackFeedback;
  const run = async (action: () => Promise<unknown>, refresh = true) => {
    setBusy(true);
    setError(null);
    try {
      await action();
      if (refresh) await reload();
    } catch (reason) {
      setError(signInErrorKey(reason));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <SettingsCard>
        <SettingsCardHeader title={t("account:signInMethods")} />
        <CardContent className="space-y-4">
          {failed && (
            <div className="space-y-2" role="alert">
              <p>{t("account:ssoManageFailed")}</p>
              <Button variant="outline" onClick={() => void reload()}>
                {t("plugins:retry")}
              </Button>
            </div>
          )}
          {feedback && (
            <p role="alert" className="text-sm text-destructive">
              {t(feedback)}
            </p>
          )}
          {!methods && !failed && <p role="status">{t("common:loading")}</p>}
          {methods && (
            <>
              {!methods.password_set && (
                <InitialPasswordForm
                  busy={busy}
                  onSave={(password) => run(() => setInitialPassword(password))}
                />
              )}
              <ExternalSignInMethods methods={methods} busy={busy} run={run} />
            </>
          )}
        </CardContent>
      </SettingsCard>
      {methods?.password_set && changePassword}
    </>
  );
}

function ExternalSignInMethods({
  methods,
  busy,
  run,
}: {
  methods: SignInMethods;
  busy: boolean;
  run: (action: () => Promise<unknown>, refresh?: boolean) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [confirming, setConfirming] = useState<string | null>(null);
  const offers = methods.offers ?? [];
  const labels = new Map(offers.map(({ key, displayName }) => [key, displayName]));
  return (
    <div className="grid gap-3">
      {methods.identities.map((identity) => {
        const key = `${identity.plugin_id}/${identity.provider_id}`;
        return (
          <div className="rounded-md border p-3" key={identity.id}>
            <p className="break-words font-medium">{labels.get(key) ?? key}</p>
            <p className="text-sm text-muted-foreground">
              {t("account:ssoLinkedOn", { date: formatDateTime(identity.linked_at) })}
            </p>
            <div className="mt-2 flex flex-wrap gap-2">
              {confirming === identity.id ? (
                <>
                  <Button
                    variant="destructive"
                    className="max-md:min-h-11"
                    disabled={busy}
                    onClick={() => void run(() => disconnectSignInIdentity(identity.id))}
                  >
                    {t("account:ssoConfirmDisconnect")}
                  </Button>
                  <Button
                    variant="outline"
                    className="max-md:min-h-11"
                    disabled={busy}
                    onClick={() => setConfirming(null)}
                  >
                    {t("common:cancel")}
                  </Button>
                </>
              ) : (
                <Button
                  variant="outline"
                  className="max-md:min-h-11"
                  disabled={busy}
                  onClick={() => setConfirming(identity.id)}
                >
                  {t("account:ssoDisconnect")}
                </Button>
              )}
            </div>
          </div>
        );
      })}
      {offers
        .filter(
          ({ key }) =>
            !methods.identities.some(
              (identity) => `${identity.plugin_id}/${identity.provider_id}` === key,
            ),
        )
        .map(({ key, displayName }) => (
          <div
            className="flex flex-wrap items-center justify-between gap-2 rounded-md border p-3"
            key={key}
          >
            <span className="break-words font-medium">{displayName}</span>
            <Button
              variant="outline"
              className="max-md:min-h-11"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  const [plugin, provider] = key.split("/");
                  const { url } = await connectSignInIdentity(plugin, provider);
                  window.location.assign(url);
                }, false)
              }
            >
              {t("account:ssoConnect")}
            </Button>
          </div>
        ))}
    </div>
  );
}

function InitialPasswordForm({
  busy,
  onSave,
}: {
  busy: boolean;
  onSave: (password: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [password, setPassword] = useState("");
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void onSave(password);
  };
  return (
    <form className="grid max-w-sm gap-2" onSubmit={submit}>
      <SettingsFieldLabel htmlFor="initial-account-password">
        {t("account:newPassword")}
      </SettingsFieldLabel>
      <Input
        id="initial-account-password"
        type="password"
        autoComplete="new-password"
        required
        minLength={8}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
      />
      <Button type="submit" disabled={busy} className="justify-self-start max-md:min-h-11">
        {t("account:ssoSetPassword")}
      </Button>
    </form>
  );
}
