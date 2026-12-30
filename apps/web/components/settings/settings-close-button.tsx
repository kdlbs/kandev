"use client";

import { IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useRouter } from "@/lib/routing/client-router";
import { workspaceHomeHref } from "@/lib/navigation/workspace-home";
import { useSettingsReturnHref } from "./settings-navigation-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

export function SettingsCloseButton() {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const router = useRouter();
  const returnHref = useSettingsReturnHref();
  const workspace = useAppStore((s) =>
    s.workspaces.items.find((item) => item.id === s.workspaces.activeId),
  );
  const officeEnabled = useAppStore((s) => s.features?.office ?? false);
  const startupPage = useAppStore((s) => s.userSettings.startupPage);

  return (
    <Button
      variant="ghost"
      size="icon"
      className={isMobile ? "size-11 shrink-0 cursor-pointer" : "hidden"}
      aria-label={t("sidebar:closeSettings")}
      data-testid="settings-close-button"
      onClick={() =>
        router.push(workspaceHomeHref(workspace, startupPage, returnHref, officeEnabled))
      }
    >
      <IconX className="size-4" />
    </Button>
  );
}
