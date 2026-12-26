"use client";

import { useEffect, useState } from "react";
import { DockviewDefaultTab, type IDockviewPanelHeaderProps } from "dockview-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useTabMaximizeOnDoubleClick } from "@/components/task/use-tab-maximize";
import { useTaskEnvironmentSetup } from "./use-environment-setup-task";

/**
 * Tab for the Environment setup panel. Shows a dot while a proposal waits for
 * the user's review and the panel is hidden behind another tab.
 */
export function EnvironmentSetupTab(props: IDockviewPanelHeaderProps) {
  const { api } = props;
  const { t } = useTranslation();
  const onDoubleClick = useTabMaximizeOnDoubleClick(api);
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const { available, snapshot } = useTaskEnvironmentSetup(activeTaskId);
  const [visible, setVisible] = useState(api.isVisible);

  useEffect(() => {
    setVisible(api.isVisible);
    const disposable = api.onDidVisibilityChange((event) => setVisible(event.isVisible));
    return () => disposable.dispose();
  }, [api]);

  const checkRunning = snapshot?.latest_check?.status === "running";
  const needsReview = available && Boolean(snapshot?.open_revision) && !checkRunning;

  return (
    <div
      data-testid="environment-setup-tab"
      className="relative cursor-pointer select-none"
      onDoubleClick={onDoubleClick}
    >
      <DockviewDefaultTab {...props} />
      {needsReview && !visible && (
        <span
          data-testid="environment-setup-tab-indicator"
          className="absolute top-0.5 left-0 size-2 rounded-full bg-primary pointer-events-none"
        >
          <span className="sr-only">{t("task:environmentSetupAwaitingReview")}</span>
        </span>
      )}
    </div>
  );
}
