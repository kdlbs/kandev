"use client";

import { useRef, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { IconCopy, IconDots, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { Switch } from "@kandev/ui/switch";

import { AgentLogo } from "@/components/agent-logo";
import { useConfirmationBoundary } from "@/components/confirmation/mobile-action-confirmation";
import { AgentProfileDeleteConfirmation } from "@/components/settings/agent-profile-delete-dialog";
import { ProfileEnabledHelp } from "@/components/settings/profile-enabled-help";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsRow } from "@/components/settings/settings-group";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { AgentProfile } from "@/lib/types/http";

const menuItemClassName = "cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

type EnabledProps = {
  enabled: boolean;
  onEnabledChange: (enabled: boolean) => void;
  disabled?: boolean;
};

function EnabledSwitch({ enabled, onEnabledChange, disabled }: EnabledProps) {
  const { t } = useTranslation();
  return (
    <Switch
      checked={enabled}
      onCheckedChange={onEnabledChange}
      data-testid="profile-enabled-toggle"
      aria-label={enabled ? t("agents:disableProfile") : t("agents:enableProfile")}
      disabled={disabled}
    />
  );
}

/** On phones the Enabled switch is a row below the name. */
export function ProfileEnabledRow(props: EnabledProps) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      label={t("agents:enabled")}
      info={<ProfileEnabledHelp />}
      touchTarget="switch"
      control={<EnabledSwitch {...props} />}
    />
  );
}

type ProfilePageHeaderProps = EnabledProps & {
  agentName: string;
  profile: AgentProfile;
  duplicating: boolean;
  onDuplicate: () => void;
  deleteOpen: boolean;
  onDelete: () => void;
  onDeleteOpenChange: (open: boolean) => void;
  onDeleteConfirm: () => void | Promise<void>;
};

function ProfileActionsMenu({
  triggerRef,
  showDuplicate,
  duplicateDisabled,
  onDuplicate,
  onDelete,
}: {
  triggerRef: RefObject<HTMLButtonElement | null>;
  /** Phones keep Duplicate in the menu. */
  showDuplicate: boolean;
  duplicateDisabled: boolean;
  onDuplicate: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  // The confirmation opens after the menu closes; a closing menu would dismiss it.
  const deleteChosen = useRef(false);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={triggerRef}
          variant="outline"
          size="icon"
          className="cursor-pointer max-md:size-11"
          aria-label={t("agents:profileActions")}
          data-testid="profile-actions-menu"
        >
          <IconDots className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        onCloseAutoFocus={(event) => {
          if (!deleteChosen.current) return;
          deleteChosen.current = false;
          event.preventDefault();
          onDelete();
        }}
      >
        {showDuplicate && (
          <DropdownMenuItem
            className={menuItemClassName}
            data-testid="duplicate-profile-header"
            disabled={duplicateDisabled}
            onSelect={onDuplicate}
          >
            <IconCopy className="mr-2 h-4 w-4" />
            {t("agents:duplicate")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem
          variant="destructive"
          className={menuItemClassName}
          data-testid="profile-delete-trigger"
          onSelect={() => {
            deleteChosen.current = true;
          }}
        >
          <IconTrash className="mr-2 h-4 w-4" />
          {t("agents:deleteProfile")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function ProfilePageHeader(props: ProfilePageHeaderProps) {
  const { agentName, profile, duplicating, onDuplicate, deleteOpen, onDeleteOpenChange } = props;
  const { t } = useTranslation();
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  useConfirmationBoundary(deleteOpen, profile.id, onDeleteOpenChange);
  const menuRef = useRef<HTMLButtonElement>(null);
  const cancelDelete = () => {
    onDeleteOpenChange(false);
    queueMicrotask(() => menuRef.current?.focus());
  };
  const inlineConfirm = !isMobile && !isFinePointer;
  const duplicateTitle = t("agents:duplicateProfileNamed", { name: profile.name });
  const confirmation = (
    <AgentProfileDeleteConfirmation
      profileId={profile.id}
      profileName={profile.name}
      open={deleteOpen}
      isFinePointer={!inlineConfirm}
      anchorRef={menuRef}
      onOpenChange={onDeleteOpenChange}
      onCancel={cancelDelete}
      onConfirm={props.onDeleteConfirm}
    />
  );

  return (
    <div className="space-y-2">
      <SettingsPageHeader
        title={
          <span className="flex min-w-0 items-center gap-2 wrap-break-word">
            <AgentLogo agentName={agentName} size={24} className="shrink-0" />
            {profile.name}
          </span>
        }
        actions={
          <div className="flex items-center justify-end gap-3">
            {!isMobile && (
              <>
                <div className="flex items-center gap-2">
                  <span className="text-sm font-medium">{t("agents:enabled")}</span>
                  <ProfileEnabledHelp />
                  <EnabledSwitch {...props} />
                </div>
                <Button
                  variant="outline"
                  onClick={onDuplicate}
                  data-testid="duplicate-profile-header"
                  className={settingsActionClassName("shrink-0 cursor-pointer")}
                  disabled={duplicating || props.disabled}
                  aria-busy={duplicating}
                  title={duplicateTitle}
                >
                  <IconCopy className="mr-2 h-4 w-4" />
                  {t("agents:duplicate")}
                </Button>
              </>
            )}
            <ProfileActionsMenu
              triggerRef={menuRef}
              showDuplicate={isMobile}
              duplicateDisabled={duplicating || Boolean(props.disabled)}
              onDuplicate={onDuplicate}
              onDelete={props.onDelete}
            />
          </div>
        }
      />
      {confirmation}
    </div>
  );
}
