import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import type { SsoProvider } from "@/lib/state/slices/auth/types";

export function SsoProviderLinks({
  providers,
  intent,
}: {
  providers: SsoProvider[];
  intent: "login" | "setup";
}) {
  const { t } = useTranslation();
  return providers.map((provider) => (
    <Button
      key={provider.key}
      asChild
      variant="outline"
      className="min-h-11 cursor-pointer"
      data-testid={`${intent}-sso-${provider.key}`}
    >
      <a href={provider.initiateUrl}>
        {t("auth:continueWithProvider", { provider: provider.displayName })}
      </a>
    </Button>
  ));
}
