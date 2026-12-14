import { useTranslation } from "react-i18next";
import { orgSecretLabel } from "@/lib/secrets-metadata";
import type { SecretListItem } from "@/lib/types/http-secrets";

export function SecretOptionsStatus({ loading, failed }: { loading: boolean; failed: boolean }) {
  const { t } = useTranslation();
  if (failed)
    return (
      <p role="alert" className="text-xs text-destructive">
        {t("settings:orgSecretLoadFailed")}
      </p>
    );
  if (loading)
    return (
      <p role="status" className="text-xs text-muted-foreground">
        {t("settings:loadingSecrets")}
      </p>
    );
  return null;
}

export function OrgSecretMetadata({ secret, id }: { secret?: SecretListItem; id?: string }) {
  const { t } = useTranslation();
  if (secret?.owner_kind !== "org") return null;
  return (
    <p
      id={id}
      className="text-xs text-muted-foreground wrap-anywhere"
      data-testid="org-secret-metadata"
    >
      {orgSecretLabel(t, secret)}
    </p>
  );
}
