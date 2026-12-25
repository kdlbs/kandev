import { useTranslation } from "react-i18next";

/** Discovery succeeded, but publishing the saved catalog to sessions failed. */
export function ProfileCatalogPublicationAlert() {
  const { t } = useTranslation();
  return (
    <p
      role="alert"
      data-testid="profile-catalog-publication-error"
      className="text-xs text-amber-600 dark:text-amber-400"
    >
      {t("agents:profileCatalogPublicationFailed")}
    </p>
  );
}
