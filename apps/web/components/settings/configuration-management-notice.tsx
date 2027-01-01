import { useTranslation } from "react-i18next";

/** Explains management authority independently of runtime credential eligibility. */
export function ConfigurationManagementNotice({ teamManaged }: { teamManaged?: boolean }) {
  const { t } = useTranslation();
  return (
    <p className="text-xs text-muted-foreground">
      {t(teamManaged ? "settings:teamManagedConfiguration" : "settings:protectedConfiguration")}
    </p>
  );
}
