"use client";

import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { HideDisabledAgentProfilesSetting } from "@/app/settings/agents/hide-disabled-agent-profiles-setting";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { settingsActionClassName } from "@/components/settings/settings-control";

/** Agent options, opened from the page menu. The caller owns `open`. */
export function AgentOptionsDialog({
  open,
  onOpenChange,
  onCloseAutoFocus,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus?: (event: Event) => void;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const isTouchTarget = isMobile || !isFinePointer;
  const previousIsMobile = useRef(isMobile);
  useEffect(() => {
    const breakpointChanged = previousIsMobile.current !== isMobile;
    previousIsMobile.current = isMobile;
    if (!breakpointChanged || !open) return;
    const frame = requestAnimationFrame(() => {
      document.getElementById("hide-disabled-agent-profiles-in-nav")?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [isMobile, open]);
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("agents:agentOptions")}
      description={t("agents:changesApplyImmediately")}
      contentTestId={isMobile ? "agent-options-drawer" : "agent-options-dialog"}
      bodyTestId="agent-options-body"
      onCloseAutoFocus={onCloseAutoFocus}
      footer={
        <Button
          type="button"
          className={settingsActionClassName("cursor-pointer")}
          onClick={() => onOpenChange(false)}
        >
          {t("agents:done")}
        </Button>
      }
    >
      <div id="agent-options-description" data-testid="agent-options-content">
        <HideDisabledAgentProfilesSetting isTouchTarget={isTouchTarget} />
      </div>
    </SettingsDialog>
  );
}
