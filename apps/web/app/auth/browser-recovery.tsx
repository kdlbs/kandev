import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { useTranslation } from "react-i18next";

export function BrowserRecovery({
  isolationRequired,
  credentialMissing,
}: {
  isolationRequired: boolean;
  credentialMissing: boolean;
}) {
  const { t } = useTranslation();
  const defaultMessage = isolationRequired ? "auth:ssoIsolatedRecovery" : "auth:ssoUnavailable";
  const message = credentialMissing ? "auth:ssoMissingCredential" : defaultMessage;
  return (
    <main className="flex min-h-screen items-center justify-center p-4">
      <Card className="w-full max-w-sm">
        <CardContent className="space-y-4">
          <p role="alert">{t(message)}</p>
          {!isolationRequired && (
            <Button className="w-full" onClick={() => window.location.reload()}>
              {t("common:reload")}
            </Button>
          )}
        </CardContent>
      </Card>
    </main>
  );
}
