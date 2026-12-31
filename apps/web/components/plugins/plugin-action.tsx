"use client";

import * as React from "react";
import type { PluginActionGroupProps, PluginActionProps } from "@kdlbs/plugin-sdk";
import { IconInfoCircle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { SurfaceAction } from "@/components/actions/surface-action";
import { surfaceActionGroupClassName } from "@/components/actions/surface-action-styles";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTranslation } from "react-i18next";
import {
  usePluginActionRows,
  usePluginActionSurface,
  type PluginActionSurfaceValue,
} from "./plugin-action-surface";

function visibleActionText(
  label: string,
  text: unknown,
  icon: React.ReactNode,
): string | undefined {
  if (typeof text === "string" && text.length > 0) return text;
  return React.Children.toArray(icon).length === 0 ? label : undefined;
}

function actionTooltip(tooltip: string | undefined, label: string, iconOnly: boolean) {
  if (tooltip !== undefined) return tooltip || undefined;
  return iconOnly ? label : undefined;
}

function tooltipTrigger(action: React.ReactElement, disabled?: boolean): React.ReactElement {
  if (!disabled) return action;
  return (
    <span
      aria-disabled="true"
      className="inline-flex rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      tabIndex={0}
    >
      {action}
    </span>
  );
}

type PluginActionDisplay = {
  label: string;
  icon: React.ReactNode;
  text: string | undefined;
  /** Visible value alone, without the label a passive status folds into `text`. */
  value: string | undefined;
  badge: string | undefined;
  tooltip: string | undefined;
  showTooltip: boolean;
  showMobileDetails: boolean;
  passiveMobileStatus: boolean;
  passiveMobileDisclosure: boolean;
};

function resolvePluginActionDisplay(
  props: PluginActionProps,
  presentation: PluginActionSurfaceValue["presentation"],
  isFinePointer: boolean,
): PluginActionDisplay {
  const label = typeof props.label === "string" ? props.label : "";
  const icon = props.icon as React.ReactNode;
  const visibleText = visibleActionText(label, props.text, icon);
  const badge = typeof props.badge === "string" ? props.badge : undefined;
  const tooltip = actionTooltip(props.tooltip, label, !visibleText);
  const isMobile = presentation === "mobile";
  const showMobileDetails = isMobile && Boolean(props.tooltip?.trim());
  const passiveMobileStatus = isMobile && typeof props.onClick !== "function";
  let text = visibleText;
  if (passiveMobileStatus) {
    text =
      typeof props.text === "string" && props.text.length > 0 ? `${label}: ${props.text}` : label;
  }
  return {
    label,
    icon,
    text,
    value: visibleText,
    badge,
    tooltip,
    showTooltip: isFinePointer && !isMobile,
    showMobileDetails,
    passiveMobileStatus,
    passiveMobileDisclosure: passiveMobileStatus && showMobileDetails,
  };
}

/** A row shows the name, then the value; plugins often repeat it in the label. */
function rowContent(rows: boolean, { label, text, value }: PluginActionDisplay) {
  if (!rows || !label) return { text };
  if (!value || value === label) return { text: label };
  return { text: label.replace(` · ${value}`, ""), value };
}

export function PluginAction(props: PluginActionProps) {
  const surface = usePluginActionSurface();
  const { isFinePointer } = useResponsiveBreakpoint();
  const rows = usePluginActionRows();
  const detailsId = React.useId();
  const [detailsOpen, setDetailsOpen] = React.useState(false);
  if (!surface) {
    // i18n-exempt: developer misuse error, not user-facing copy.
    throw new Error("host.ui.Action must be rendered inside a supported plugin slot.");
  }

  const display = resolvePluginActionDisplay(props, surface.presentation, isFinePointer);
  const content = rowContent(rows, display);
  const action = (
    <SurfaceAction
      surface={surface.surface}
      presentation={surface.presentation}
      label={display.label}
      icon={display.icon}
      row={rows}
      text={content.text}
      value={content.value}
      badge={display.badge}
      tone={props.tone}
      pressed={props.pressed}
      disabled={props.disabled}
      busy={props.busy}
      ref={props.ref as React.Ref<HTMLButtonElement>}
      id={props.id}
      aria-expanded={display.passiveMobileDisclosure ? detailsOpen : props["aria-expanded"]}
      aria-controls={display.passiveMobileDisclosure ? detailsId : props["aria-controls"]}
      aria-haspopup={props["aria-haspopup"]}
      aria-describedby={props["aria-describedby"]}
      data-testid={props["data-testid"]}
      data-state={props["data-state"]}
      data-side={props["data-side"]}
      data-align={props["data-align"]}
      data-disabled={props["data-disabled"]}
      onClick={
        display.passiveMobileDisclosure
          ? (event) => {
              event.stopPropagation();
              setDetailsOpen((previous) => !previous);
            }
          : (props.onClick as React.MouseEventHandler<HTMLButtonElement> | undefined)
      }
      onFocus={props.onFocus as React.FocusEventHandler<HTMLButtonElement> | undefined}
      onBlur={props.onBlur as React.FocusEventHandler<HTMLButtonElement> | undefined}
      onKeyDown={props.onKeyDown as React.KeyboardEventHandler<HTMLButtonElement> | undefined}
      onPointerDown={
        props.onPointerDown as React.PointerEventHandler<HTMLButtonElement> | undefined
      }
      onPointerUp={props.onPointerUp as React.PointerEventHandler<HTMLButtonElement> | undefined}
      onPointerCancel={
        props.onPointerCancel as React.PointerEventHandler<HTMLButtonElement> | undefined
      }
      onPointerEnter={
        props.onPointerEnter as React.PointerEventHandler<HTMLButtonElement> | undefined
      }
      onPointerMove={
        props.onPointerMove as React.PointerEventHandler<HTMLButtonElement> | undefined
      }
      onPointerLeave={
        props.onPointerLeave as React.PointerEventHandler<HTMLButtonElement> | undefined
      }
      onLostPointerCapture={
        props.onLostPointerCapture as React.PointerEventHandler<HTMLButtonElement> | undefined
      }
      onMouseEnter={props.onMouseEnter as React.MouseEventHandler<HTMLButtonElement> | undefined}
      onMouseLeave={props.onMouseLeave as React.MouseEventHandler<HTMLButtonElement> | undefined}
      className={
        display.passiveMobileStatus ? "w-full max-w-none justify-between text-left" : undefined
      }
    />
  );
  return (
    <PluginActionResult
      action={action}
      props={props}
      display={display}
      detailsId={detailsId}
      detailsOpen={detailsOpen}
      onDetailsOpenChange={setDetailsOpen}
      rows={rows}
    />
  );
}

function PluginActionResult({
  action,
  props,
  display,
  detailsId,
  detailsOpen,
  onDetailsOpenChange,
  rows,
}: {
  action: React.ReactElement;
  props: PluginActionProps;
  display: PluginActionDisplay;
  detailsId: string;
  detailsOpen: boolean;
  onDetailsOpenChange: React.Dispatch<React.SetStateAction<boolean>>;
  rows: boolean;
}) {
  if (display.showMobileDetails) {
    return (
      <MobilePluginActionDetails
        action={action}
        label={display.label}
        tooltip={props.tooltip}
        testId={props["data-testid"]}
        detailsId={detailsId}
        open={detailsOpen}
        onOpenChange={onDetailsOpenChange}
        passive={display.passiveMobileStatus}
        rows={rows}
      />
    );
  }
  if (display.tooltip && display.showTooltip) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>{tooltipTrigger(action, props.disabled)}</TooltipTrigger>
        <TooltipContent>{display.tooltip}</TooltipContent>
      </Tooltip>
    );
  }
  return action;
}

function disclosureClassName(passive: boolean, rows: boolean): string {
  if (passive) return "flex w-full max-w-full flex-wrap items-center";
  // The details button keeps its place at the end of the row.
  if (rows) return "flex w-full flex-wrap items-center gap-1 [&>[data-slot=surface-action]]:flex-1";
  return "inline-flex max-w-full flex-wrap items-center gap-1";
}

function MobilePluginActionDetails({
  action,
  label,
  tooltip,
  testId,
  detailsId,
  open,
  onOpenChange,
  passive,
  rows,
}: {
  action: React.ReactElement;
  label: string;
  tooltip: string | undefined;
  testId: string | undefined;
  detailsId: string;
  open: boolean;
  onOpenChange: React.Dispatch<React.SetStateAction<boolean>>;
  passive: boolean;
  rows: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className={disclosureClassName(passive, rows)} data-slot="plugin-action-disclosure">
      {action}
      {!passive && (
        <Button
          type="button"
          variant="ghost"
          className="size-11 shrink-0 border border-border/70"
          aria-label={`${t("plugins:details")}: ${label}`}
          aria-expanded={open}
          aria-controls={detailsId}
          data-testid={testId ? `${testId}-details-trigger` : undefined}
          onClick={(event) => {
            event.stopPropagation();
            onOpenChange((previous) => !previous);
          }}
        >
          <IconInfoCircle className="size-4" aria-hidden />
          <span className="sr-only">{t("plugins:details")}</span>
        </Button>
      )}
      {open && (
        <div
          id={detailsId}
          role="region"
          aria-label={label || t("plugins:details")}
          className="basis-full rounded-md border border-border/70 bg-muted/40 px-3 py-2 text-xs text-muted-foreground"
          data-testid={testId ? `${testId}-details` : undefined}
        >
          {tooltip}
        </div>
      )}
    </div>
  );
}

export function PluginActionGroup(props: PluginActionGroupProps) {
  const surface = usePluginActionSurface();
  const rows = usePluginActionRows();
  const children = React.Children.toArray(props.children as React.ReactNode);
  if (children.length === 0) return null;

  if (!surface) {
    // i18n-exempt: developer misuse error, not user-facing copy.
    throw new Error("host.ui.ActionGroup must be rendered inside a supported plugin slot.");
  }

  return (
    <div
      className={
        rows
          ? "flex w-full flex-col gap-1"
          : surfaceActionGroupClassName(surface.surface, surface.presentation)
      }
      role={props.label ? "group" : undefined}
      aria-label={props.label}
      data-slot="surface-action-group"
      data-surface={surface.surface}
    >
      {children}
    </div>
  );
}
