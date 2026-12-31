"use client";

import { useTranslation } from "react-i18next";
import { startHostShell } from "@/lib/api";
import { PtyTerminalDialog } from "@/components/settings/pty-terminal-dialog";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  presentation?: "standard" | "quick";
  /** Optional callback when the user clicks Done (e.g. trigger a rescan). */
  onClose?: () => void;
  /**
   * If set, this text is sent into the shell on connect - useful for
   * pre-filling a recovery command from an auth banner.
   */
  initialInput?: string;
  /** Overrides the default host terminal description. */
  description?: string;
  onCloseAutoFocus?: (event: Event) => void;
};

/**
 * Opens a PTY-backed terminal running the user's shell on the kandev host.
 * Used for ad-hoc setup commands that don't fit the install/login flows.
 */
export function HostShellDialog({
  open,
  onOpenChange,
  onClose,
  initialInput,
  presentation = "standard",
  description,
  onCloseAutoFocus,
}: Props) {
  const { t } = useTranslation();
  return (
    <PtyTerminalDialog
      open={open}
      onOpenChange={onOpenChange}
      title={presentation === "quick" ? t("sidebar:quickTerminal") : t("agents:hostTerminal")}
      description={description ?? t("agents:hostTerminalDescription")}
      testIdPrefix="host-shell"
      startSession={startHostShell}
      onDone={onClose}
      initialInput={initialInput}
      presentation={presentation}
      onCloseAutoFocus={onCloseAutoFocus}
    />
  );
}
