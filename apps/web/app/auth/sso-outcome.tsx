import { useLayoutEffect, useState } from "react";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { LOCATION_CHANGE_EVENT } from "@/lib/routing/navigation-event";
import { LoginPage } from "./login-page";
import { SetupWizard } from "./setup-wizard";

export const SSO_OUTCOME_PATH = "/login/sso-outcome";

function feedbackKey(search: string) {
  const codes = new URLSearchParams(search).getAll("sso_error");
  switch (codes.length === 1 ? codes[0] : undefined) {
    case "expired":
      return "auth:ssoExpired";
    case "not_allowed":
      return "auth:ssoNotAllowed";
    case "email_unverified":
      return "auth:ssoEmailUnverified";
    case "unavailable":
      return "auth:ssoUnavailable";
    case "isolated_recovery":
      return "auth:ssoIsolatedRecovery";
    default:
      return "auth:ssoFailed";
  }
}

export function SsoOutcome() {
  const { t } = useTranslation();
  const mode = useAppStore((s) => s.auth.mode);
  const authenticated = useAppStore((s) => s.auth.authenticated);
  const [key] = useState(() => feedbackKey(window.location.search));

  useLayoutEffect(() => {
    if (!window.location.search && !window.location.hash) return;
    window.history.replaceState(window.history.state, "", SSO_OUTCOME_PATH);
    window.dispatchEvent(new Event(LOCATION_CHANGE_EVENT));
  }, []);

  const feedback = (
    <p
      role="alert"
      className="mb-4 rounded-md border border-destructive/30 p-3 text-sm text-destructive"
    >
      {t(key)}
    </p>
  );
  if (mode === "setup") return <SetupWizard feedback={feedback} />;
  if (mode === "enabled" && !authenticated) return <LoginPage feedback={feedback} />;
  return (
    <div className="flex min-h-screen items-center justify-center p-4">
      <Card className="w-full max-w-sm">
        <CardContent>
          {feedback}
          <Button asChild className="w-full">
            <a href="/">{t("auth:ssoReturnToApp")}</a>
          </Button>
        </CardContent>
      </Card>
    </div>
  );
}
