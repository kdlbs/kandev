"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { settingsActionClassName } from "@/components/settings/settings-control";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSelect: (region: string) => void;
};

export function MiniMaxLoginRegion({ open, onOpenChange, onSelect }: Props) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("agents:minimaxChooseRegionTitle")}
      description={t("agents:minimaxChooseRegionDescription")}
      contentTestId="minimax-login-region-drawer"
      footer={
        <>
          <Button
            type="button"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onSelect("cn")}
          >
            {t("agents:minimaxRegionCN")}
          </Button>
          <Button
            type="button"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onSelect("global")}
          >
            {t("agents:minimaxRegionGlobal")}
          </Button>
        </>
      }
    >
      <p className="text-sm text-muted-foreground">{t("agents:minimaxChooseRegionDescription")}</p>
    </SettingsDialog>
  );
}
