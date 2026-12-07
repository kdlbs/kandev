"use client";

import { useCallback } from "react";
import { useRouter } from "@/lib/routing/client-router";
import { IconArrowsLeftRight, IconDownload } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { SettingsRow } from "@/components/settings/settings-group";
import { useTranslation } from "react-i18next";

export function ConfigSection() {
  const { t } = useTranslation();
  const router = useRouter();

  const handleSync = useCallback(() => {
    router.push("/office/workspace/settings/sync");
  }, [router]);

  return (
    <SettingsRow
      label={t("office:localFiles")}
      description={t("office:compareWorkspaceDatabaseWithOnDisk")}
      control={
        <Button variant="outline" onClick={handleSync} className="cursor-pointer">
          <IconArrowsLeftRight className="h-4 w-4" />
          {t("office:sync")}
        </Button>
      }
    />
  );
}

export function ExportSection() {
  const { t } = useTranslation();
  const router = useRouter();
  const handleExport = useCallback(() => {
    router.push("/office/workspace/settings/export");
  }, [router]);

  return (
    <SettingsRow
      label={t("office:export")}
      control={
        <Button variant="outline" onClick={handleExport} className="cursor-pointer">
          <IconDownload className="h-4 w-4" />
          {t("office:export")}
        </Button>
      }
    />
  );
}
