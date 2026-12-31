"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

export function HomeQuickChatCreationStatus({
  checking,
  onRetry,
}: {
  checking: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  const isMobile = useResponsiveBreakpoint().isMobile;
  const isTouch = usesTouchDrawer || isMobile;
  return (
    <div
      className="space-y-2 rounded-md border border-muted bg-muted/30 p-3 text-sm"
      data-testid="quick-chat-creation-status"
      role="status"
      aria-live="polite"
    >
      <p>{t("chat:quickChatHomeUnconfirmed")}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={checking}
          className={isTouch ? "min-h-11" : undefined}
          data-testid="quick-chat-creation-retry"
          onClick={onRetry}
        >
          {t("task:tryAgain")}
        </Button>
      </div>
    </div>
  );
}
