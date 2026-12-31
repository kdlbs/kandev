"use client";

import { useId, useRef, useState } from "react";
import {
  IconActivity,
  IconChevronDown,
  IconFolder,
  IconGitBranch,
  IconGitMerge,
  IconListCheck,
  IconMessage,
  IconTerminal2,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useAppStatusDrawer } from "@/components/app-status-bar/app-status-surface-provider";
import { useConnectionIssueCopy } from "@/components/app-status-bar/connection-status-item";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";
import { cn } from "@/lib/utils";
import type { ConnectionIssueSeverity } from "@/lib/types/connection";
import { useTaskPanelContext } from "../task-panel-context";
import { MobileTaskViewRow } from "./mobile-task-view-row";
import { PluginPanelPicker } from "./plugin-panel-picker";

type MobileTaskViewSwitcherProps = {
  activePanel?: MobileSessionPanel;
  activeCanvasId?: string;
  onPanelChange: (panel: MobileSessionPanel) => void;
  planBadge?: boolean;
  changesBadge?: number;
  hasReview?: boolean;
  taskCanvases?: Canvas[];
  onOpenCanvas?: (canvasId: string) => void;
  onPanelSelected?: () => void;
  taskId: string | null;
  sessionId?: string | null;
  sessionKind?: "managed" | "passthrough" | null;
  onOpenPorts?: () => void;
  environmentSetupAvailable?: boolean;
};

const CORE_VIEWS = [
  { panel: "chat", label: "task:chat", Icon: IconMessage },
  { panel: "plan", label: "task:plan", Icon: IconListCheck },
  { panel: "terminal", label: "task:terminal", Icon: IconTerminal2 },
] as const;
const OTHER_VIEWS = [
  { panel: "changes", label: "task:changes", Icon: IconGitBranch },
  { panel: "files", label: "task:files", Icon: IconFolder },
  { panel: "review", label: "task:review", Icon: IconGitMerge },
] as const;
type View = (typeof CORE_VIEWS | typeof OTHER_VIEWS)[number];

function PlanUpdateDot() {
  return <span className="size-2 rounded-full bg-amber-500" aria-hidden="true" />;
}

function renderChangesCount(panel: MobileSessionPanel, count: number) {
  if (panel !== "changes" || count <= 0) return undefined;
  return <span className="tabular-nums text-muted-foreground">{count > 99 ? "99+" : count}</span>;
}

function MobileCoreViewRows({
  items,
  activePanel,
  planUpdate,
  changesBadge,
  onSelect,
}: {
  items: readonly View[];
  activePanel?: MobileSessionPanel;
  planUpdate?: string;
  changesBadge: number;
  onSelect: (panel: MobileSessionPanel) => void;
}) {
  const { t } = useTranslation();
  return items.map(({ panel, label, Icon }) => (
    <MobileTaskViewRow
      key={panel}
      label={t(label)}
      icon={<Icon className="size-5" />}
      current={activePanel === panel}
      onSelect={() => onSelect(panel)}
      decoration={
        panel === "plan" && planUpdate ? <PlanUpdateDot /> : renderChangesCount(panel, changesBadge)
      }
      description={panel === "plan" ? planUpdate : undefined}
      testId={`mobile-task-view-${panel}`}
    />
  ));
}

function useViewsSheet() {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const afterClose = useRef<(() => void) | null>(null);
  const onCloseAutoFocus = (event: Event) => {
    event.preventDefault();
    const action = afterClose.current;
    afterClose.current = null;
    if (action) action();
    else trigger.current?.focus();
  };
  return {
    open,
    setOpen,
    trigger,
    onCloseAutoFocus,
    closeThen(action?: () => void) {
      afterClose.current = action ?? null;
      setOpen(false);
    },
  };
}

function ViewsTrigger({
  sheet,
  severity,
  connection,
  planUpdate,
}: {
  sheet: ReturnType<typeof useViewsSheet>;
  severity: ConnectionIssueSeverity;
  connection: ReturnType<typeof useConnectionIssueCopy>;
  planUpdate: string | undefined;
}) {
  const { t } = useTranslation();
  const descriptionId = useId();
  const triggerDescription = [planUpdate, connection?.description].filter(Boolean).join(" ");
  return (
    <>
      <Button
        ref={sheet.trigger}
        type="button"
        variant="ghost"
        className="h-11 min-w-11 shrink-0 cursor-pointer gap-1 px-2 max-[359px]:gap-0.5 max-[359px]:px-1"
        aria-haspopup="dialog"
        aria-expanded={sheet.open}
        aria-describedby={triggerDescription ? descriptionId : undefined}
        data-testid="mobile-task-views-trigger"
        data-connection-severity={connection ? severity : undefined}
        onClick={() => sheet.setOpen(true)}
      >
        {t("task:views")}
        <IconChevronDown className="size-3.5 max-[359px]:hidden" aria-hidden="true" />
        {planUpdate && <PlanUpdateDot />}
        {connection && (
          <span className={cn("size-2 rounded-full", connection.dotClass)} aria-hidden="true" />
        )}
      </Button>
      {triggerDescription && (
        <span id={descriptionId} className="sr-only">
          {triggerDescription}
        </span>
      )}
    </>
  );
}

export function MobileTaskViewSwitcher(props: MobileTaskViewSwitcherProps) {
  const { t } = useTranslation();
  const status = useAppStatusDrawer();
  const connection = useConnectionIssueCopy(status.issueSeverity);
  const sheet = useViewsSheet();
  const pluginContext = useTaskPanelContext(
    props.taskId,
    props.sessionId ?? null,
    props.sessionKind ?? null,
    "mobile",
  );
  const planUpdate = props.planBadge ? t("task:planUpdated") : undefined;
  const selectPanel = (panel: MobileSessionPanel) => {
    props.onPanelChange(panel);
    sheet.closeThen(props.onPanelSelected);
  };
  const sessionViewsAvailable = Boolean(
    props.taskId && props.sessionId && props.sessionKind === "managed",
  );
  const rows = {
    activePanel: props.activePanel,
    changesBadge: props.changesBadge ?? 0,
    onSelect: selectPanel,
  };
  return (
    <>
      <ViewsTrigger
        sheet={sheet}
        severity={status.issueSeverity}
        connection={connection}
        planUpdate={planUpdate}
      />
      <PluginPanelPicker
        open={sheet.open}
        onOpenChange={sheet.setOpen}
        onSelect={selectPanel}
        onOpenCanvas={props.onOpenCanvas}
        activePanel={props.activePanel}
        activeCanvasId={props.activeCanvasId}
        taskCanvases={props.taskCanvases}
        taskId={props.taskId}
        pluginContext={pluginContext}
        backgroundWorkAvailable={sessionViewsAvailable}
        agentsAvailable={sessionViewsAvailable}
        subscriptionsAvailable={Boolean(props.taskId)}
        environmentAvailable={Boolean(props.taskId && props.sessionId)}
        environmentSetupAvailable={props.environmentSetupAvailable}
        onOpenPorts={props.onOpenPorts}
        onCloseAutoFocus={(event) => {
          if (status.drawerOpen) event.preventDefault();
          else sheet.onCloseAutoFocus(event);
        }}
        primaryViews={<MobileCoreViewRows {...rows} items={CORE_VIEWS} planUpdate={planUpdate} />}
        otherViews={
          <>
            <MobileCoreViewRows
              {...rows}
              items={props.hasReview ? OTHER_VIEWS : OTHER_VIEWS.slice(0, -1)}
            />
            {status.enabled && (
              <MobileTaskViewRow
                label={t("task:status")}
                icon={<IconActivity className="size-5" />}
                description={connection?.description}
                decoration={
                  connection && <span className={cn("size-2 rounded-full", connection.dotClass)} />
                }
                onSelect={() => {
                  sheet.setOpen(false);
                  status.openStatusDrawer();
                }}
              />
            )}
          </>
        }
      />
    </>
  );
}
