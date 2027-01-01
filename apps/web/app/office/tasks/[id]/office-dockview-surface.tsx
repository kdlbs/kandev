import type { ComponentProps } from "react";
import { DockviewReact, type DockviewReadyEvent } from "dockview-react";
import { themeKandev } from "@/lib/layout/dockview-theme";
import { LeftHeaderActions, RightHeaderActions } from "@/components/task/dockview-header-actions";
import { DockviewWatermark } from "@/components/task/dockview-watermark";
import { PanelPortalHost } from "@/lib/layout/panel-portal-host";
import { OfficeAdvancedSendProvider } from "@/components/task/office-advanced-send-context";
import {
  dockviewComponents,
  dockviewTabComponents,
  ContextMenuTab,
  renderPanel,
} from "@/components/task/dockview-shared";

type SubmitAdvanced = ComponentProps<typeof OfficeAdvancedSendProvider>["value"];

export function OfficeDockviewSurface({
  isMobile,
  onReady,
  submitAdvanced,
}: {
  isMobile: boolean;
  onReady: (event: DockviewReadyEvent) => void;
  submitAdvanced: SubmitAdvanced;
}) {
  return (
    <OfficeAdvancedSendProvider value={submitAdvanced}>
      <div
        className={
          isMobile ? "flex-1 min-h-0 [&_.dv-tabs-and-actions-container]:hidden" : "flex-1 min-h-0"
        }
      >
        <DockviewReact
          theme={themeKandev}
          components={dockviewComponents}
          tabComponents={dockviewTabComponents}
          defaultTabComponent={ContextMenuTab}
          leftHeaderActionsComponent={LeftHeaderActions}
          rightHeaderActionsComponent={RightHeaderActions}
          watermarkComponent={DockviewWatermark}
          onReady={onReady}
          defaultRenderer="always"
          className="h-full"
        />
        <PanelPortalHost renderPanel={renderPanel} />
      </div>
    </OfficeAdvancedSendProvider>
  );
}
