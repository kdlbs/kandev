import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader } from "@kandev/ui/card";
import {
  getLocalLoginSettings,
  saveLocalLoginSettings,
  type LocalLoginSettings,
} from "@/lib/api/domains/auth-api";
import type { LocalLoginMode } from "@/lib/state/slices/auth/types";
import { ApiError } from "@/lib/api/client";

const options = [
  { value: "all", label: "auth:localLoginEveryone" },
  { value: "admins", label: "auth:localLoginAdmins" },
  { value: "none", label: "auth:localLoginNobody" },
] as const;

export function LocalLoginSection() {
  const { t } = useTranslation();
  const [settings, setSettings] = useState<LocalLoginSettings | "error" | null>(null);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void getLocalLoginSettings(controller.signal).then(
      (current) => {
        if (!controller.signal.aborted) setSettings(current);
      },
      () => {
        if (!controller.signal.aborted) setSettings("error");
      },
    );
    return () => controller.abort();
  }, [retry]);

  return (
    <Card className="min-w-0">
      <CardHeader>
        <h2 className="font-heading text-sm font-medium">{t("auth:localLoginTitle")}</h2>
      </CardHeader>
      <CardContent>
        {settings === null && <p role="status">{t("common:loading")}</p>}
        {settings === "error" && (
          <div className="space-y-2">
            <p role="alert">{t("auth:ssoSettingsLoadFailed")}</p>
            <Button
              variant="outline"
              onClick={() => {
                setSettings(null);
                setRetry(retry + 1);
              }}
            >
              {t("plugins:retry")}
            </Button>
          </div>
        )}
        {settings && settings !== "error" && (
          <LocalLoginForm settings={settings} onSaved={setSettings} />
        )}
      </CardContent>
    </Card>
  );
}

function LocalLoginForm({
  settings,
  onSaved,
}: {
  settings: LocalLoginSettings;
  onSaved: (value: LocalLoginSettings) => void;
}) {
  const { t } = useTranslation();
  const [value, setValue] = useState<LocalLoginMode>(settings.value);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<"recovery" | "save" | null>(null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (pending || settings.envForced || value === settings.value) return;
    setError(null);
    setPending(true);
    try {
      onSaved(await saveLocalLoginSettings(value));
    } catch (reason) {
      setError(reason instanceof ApiError && reason.status === 409 ? "recovery" : "save");
    } finally {
      setPending(false);
    }
  }

  return (
    <form onSubmit={(event) => void submit(event)} className="space-y-2">
      <fieldset>
        <legend className="sr-only">{t("auth:localLoginTitle")}</legend>
        <div className="flex flex-col gap-1 md:flex-row md:flex-wrap md:gap-4">
          {options.map((option) => (
            <label key={option.value} className="flex min-h-11 items-center gap-2 text-sm">
              <input
                type="radio"
                name="local-login"
                value={option.value}
                disabled={settings.envForced || pending}
                checked={(settings.envForced ? settings.effective : value) === option.value}
                onChange={() => setValue(option.value)}
              />
              {t(option.label)}
            </label>
          ))}
        </div>
      </fieldset>
      {settings.envForced && <p>{t("auth:localLoginEnvironment")}</p>}
      {settings.value === "none" && settings.effective === "admins" && !settings.envForced && (
        <p>{t("auth:localLoginFallback")}</p>
      )}
      {!settings.envForced && (
        <Button type="submit" disabled={pending || value === settings.value}>
          {t("common:save")}
        </Button>
      )}
      {error && (
        <p role="alert">
          {t(error === "recovery" ? "auth:localLoginEvidence" : "auth:ssoSettingsSaveFailed")}
        </p>
      )}
    </form>
  );
}
