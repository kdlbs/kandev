import { ApiError } from "@/lib/api/client";
import { t } from "@/lib/i18n";

export async function confirmSsoProviderLoss<T>(
  request: (confirmed?: true) => Promise<T>,
): Promise<T | undefined> {
  try {
    return await request();
  } catch (reason) {
    const code =
      reason instanceof ApiError ? (reason.body as { code?: string } | null)?.code : null;
    if (code === "sso_provider_loss_restore_all") {
      throw new Error(t("auth:restoreLocalLoginBeforeProviderLoss"));
    }
    if (code !== "sso_provider_loss_confirmation") throw reason;
    if (!window.confirm(t("auth:providerLossWarning"))) return undefined;
    return request(true);
  }
}
