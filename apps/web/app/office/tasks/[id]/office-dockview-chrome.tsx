import type { RefObject } from "react";
import type { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { IconChevronDown } from "@tabler/icons-react";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import {
  OFFICE_MOBILE_PANELS,
  OFFICE_MOBILE_PANEL_LABEL_KEYS,
  type OfficeMobilePanel,
} from "./office-layouts";
import type { TaskComment } from "./types";

type T = ReturnType<typeof useTranslation>["t"];

export function OfficeTaskChrome({
  assigneeName,
  delivery,
  latestUserComment,
  t,
}: {
  assigneeName?: string;
  delivery: string | null;
  latestUserComment?: TaskComment;
  t: T;
}) {
  return (
    <>
      {assigneeName && (
        <div className="flex shrink-0 items-center gap-1 border-b border-border px-3 py-1.5 text-xs text-muted-foreground">
          <span>{t("office:toRecipient", { name: assigneeName })}</span>
        </div>
      )}
      {delivery && (
        <div
          className="shrink-0 border-b border-border px-3 py-1.5 text-xs text-muted-foreground"
          data-testid="advanced-delivery-status"
          data-delivery-state={latestUserComment?.runStatus}
        >
          {delivery}
          {latestUserComment?.runError ? `: ${latestUserComment.runError}` : ""}
        </div>
      )}
    </>
  );
}

export function OfficeMobilePanelHeader({
  activeMobilePanel,
  onOpen,
  triggerRef,
  t,
}: {
  activeMobilePanel: OfficeMobilePanel;
  onOpen: () => void;
  triggerRef: RefObject<HTMLButtonElement | null>;
  t: T;
}) {
  return (
    <div className="flex shrink-0 items-center gap-2 border-b border-border px-3 py-2">
      <Button
        ref={triggerRef}
        type="button"
        variant="outline"
        size="sm"
        className="min-h-11 cursor-pointer gap-1.5"
        aria-label={t("office:mobilePanelPicker")}
        aria-haspopup="dialog"
        onClick={onOpen}
      >
        {t(OFFICE_MOBILE_PANEL_LABEL_KEYS[activeMobilePanel])}
        <IconChevronDown className="h-4 w-4" aria-hidden="true" />
      </Button>
    </div>
  );
}

export function OfficeMobilePanelSheet({
  activeMobilePanel,
  onOpenChange,
  onSelect,
  open,
  triggerRef,
  t,
}: {
  activeMobilePanel: OfficeMobilePanel;
  onOpenChange: (open: boolean) => void;
  onSelect: (panel: OfficeMobilePanel) => void;
  open: boolean;
  triggerRef: RefObject<HTMLButtonElement | null>;
  t: T;
}) {
  return (
    <MobilePickerSheet
      open={open}
      onOpenChange={onOpenChange}
      title={t("office:mobilePanelPicker")}
      contentTestId="office-mobile-panel-picker"
      onCloseAutoFocus={(event) => {
        event.preventDefault();
        triggerRef.current?.focus({ preventScroll: true });
      }}
    >
      {OFFICE_MOBILE_PANELS.map((panelId) => (
        <button
          key={panelId}
          type="button"
          className="flex min-h-11 w-full items-center rounded-md px-3 text-left text-sm cursor-pointer hover:bg-accent"
          aria-pressed={activeMobilePanel === panelId}
          onClick={() => onSelect(panelId)}
        >
          {t(OFFICE_MOBILE_PANEL_LABEL_KEYS[panelId])}
        </button>
      ))}
    </MobilePickerSheet>
  );
}
