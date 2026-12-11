"use client";
import { ConfigurationManagementNotice } from "./configuration-management-notice";

import { useRef, useState, type RefObject } from "react";
import { Trans, useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import {
  IconCopy,
  IconDots,
  IconEdit,
  IconEye,
  IconEyeOff,
  IconHistory,
  IconKey,
  IconTrash,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Badge } from "@kandev/ui/badge";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { InlineConfirmActions } from "@/components/confirmation/inline-confirm-actions";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { revealSecret } from "@/lib/api/domains/secrets-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { orgPolicyKeys } from "./secrets-org-fields";
import { cn } from "@/lib/utils";
import { SecretDeleteConfirmation } from "./secrets-delete-dialog";
import { useConfirmationBoundary } from "@/components/confirmation/mobile-action-confirmation";

type SecretListItemRowProps = {
  secret: SecretListItem;
  workspaceId?: string;
  onEdit: (secret: SecretListItem) => void;
  onDelete: (secret: SecretListItem) => void;
  onDeleteCancel: () => void;
  onDeleteConfirm: () => void | Promise<void>;
  onCopyMove: (secret: SecretListItem) => void;
  onViewUsage: (secret: SecretListItem, trigger: HTMLButtonElement | null) => void;
  isBusy: boolean;
  showCreate: boolean;
  isDeleteConfirming: boolean;
  isDeleteLoading?: boolean;
  isDeleteBlocked?: boolean;
};

type SecretListItemRowActionsProps = {
  secret: SecretListItem;
  onEdit: (secret: SecretListItem) => void;
  onDelete: (secret: SecretListItem) => void;
  onDeleteCancel: () => void;
  onDeleteConfirm: () => void | Promise<void>;
  onCopyMove: (secret: SecretListItem) => void;
  onViewUsage: SecretListItemRowProps["onViewUsage"];
  onReveal: () => void | Promise<void>;
  isBusy: boolean;
  showCreate: boolean;
  isDeleteConfirming: boolean;
  isDeleteLoading: boolean;
  isDeleteBlocked: boolean;
  isFinePointer: boolean;
  revealed: boolean;
  revealing: boolean;
  deleteAnchorRef: RefObject<HTMLButtonElement | null>;
};

type SecretListItemRowDeleteActionProps = {
  secret: SecretListItem;
  onDelete: (secret: SecretListItem) => void;
  onDeleteCancel: () => void;
  onDeleteConfirm: () => void | Promise<void>;
  isBusy: boolean;
  isDeleteConfirming: boolean;
  isDeleteLoading: boolean;
  isDeleteBlocked: boolean;
  isFinePointer: boolean;
  deleteAnchorRef: RefObject<HTMLButtonElement | null>;
};

const SHARED_MENU_ITEM_CLASS =
  "cursor-pointer max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]";

/** Returns the row badge label for the secret's ownership and scope. */
function secretBadgeLabel(t: TFunction, secret: SecretListItem) {
  if (secret.owner_kind === "org") return t("settings:orgSecretOwner");
  if (secret.owner_kind === "workspace") return t("settings:sharedSecretBadge");
  if (secret.scope === "workspace") return t("settings:workspaceScope");
  return t("settings:globalScope");
}

function secretPolicyLabel(t: TFunction, secret: SecretListItem) {
  if (secret.owner_kind === "org") return t(orgPolicyKeys[secret.access_policy ?? "admins_only"]);
  return secret.use_policy === "collaborators"
    ? t("settings:sharedSecretOwnerAndCollaborators")
    : t("settings:sharedSecretOwnerOnly");
}

function SecretRowIdentity({ secret }: { secret: SecretListItem }) {
  const { t } = useTranslation();
  const shared = secret.owner_kind === "workspace" || secret.owner_kind === "org";
  const badge = (
    <Badge variant="outline" className="shrink-0 text-[10px]">
      {secretBadgeLabel(t, secret)}
    </Badge>
  );
  return (
    <div className={cn("flex min-w-0 items-center gap-2", shared && "flex-1 max-md:items-start")}>
      <IconKey className="size-4 shrink-0 text-muted-foreground max-md:mt-0.5" />
      <div
        className={cn(
          "flex min-w-0 items-center gap-2",
          shared && "flex-1 max-md:flex-col max-md:items-start max-md:gap-1",
        )}
      >
        <div
          className={cn("text-sm font-medium", shared ? "min-w-0 wrap-anywhere" : "truncate")}
          data-testid="secret-name"
        >
          {secret.name}
        </div>
        {shared ? (
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 md:max-w-1/2">
            {badge}
            <span className="min-w-0 wrap-anywhere text-xs text-muted-foreground">
              {secretPolicyLabel(t, secret)}
            </span>
          </div>
        ) : (
          badge
        )}
      </div>
    </div>
  );
}

/** Renders a single secret row with local delete confirmation on every pointer type. */
export function SecretListItemRow({
  secret,
  workspaceId,
  onEdit,
  onDelete,
  onDeleteCancel,
  onDeleteConfirm,
  onCopyMove,
  onViewUsage,
  isBusy,
  showCreate,
  isDeleteConfirming,
  isDeleteLoading = false,
  isDeleteBlocked = false,
}: SecretListItemRowProps) {
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  useConfirmationBoundary(isDeleteConfirming, `${workspaceId}:${secret.id}`, () =>
    onDeleteCancel(),
  );
  const [revealed, setRevealed] = useState(false);
  const [revealedValue, setRevealedValue] = useState<string | null>(null);
  const [revealing, setRevealing] = useState(false);
  const deleteAnchorRef = useRef<HTMLButtonElement>(null);

  /** Fetches and shows the secret value, or hides it when already revealed. */
  const handleReveal = async () => {
    if (revealed) {
      setRevealed(false);
      setRevealedValue(null);
      return;
    }
    setRevealing(true);
    try {
      const resp = await revealSecret(secret.id, {
        cache: "no-store",
        ...(workspaceId ? { workspaceId } : {}),
      });
      setRevealedValue(resp.value);
      setRevealed(true);
    } catch {
      // ignore
    } finally {
      setRevealing(false);
    }
  };

  return (
    <div
      className="rounded-lg border border-border/70 bg-background p-4 space-y-2"
      data-testid={`secret-row-${secret.id}`}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <SecretRowIdentity secret={secret} />
        <SecretListItemRowActions
          secret={secret}
          onEdit={onEdit}
          onDelete={onDelete}
          onDeleteCancel={onDeleteCancel}
          onDeleteConfirm={onDeleteConfirm}
          onCopyMove={onCopyMove}
          onViewUsage={onViewUsage}
          onReveal={handleReveal}
          isBusy={isBusy}
          showCreate={showCreate}
          isDeleteConfirming={isDeleteConfirming}
          isDeleteLoading={isDeleteLoading}
          isDeleteBlocked={isDeleteBlocked}
          isFinePointer={isMobile || isFinePointer}
          revealed={revealed}
          revealing={revealing}
          deleteAnchorRef={deleteAnchorRef}
        />
      </div>
      {secret.owner_kind === "workspace" && (
        <ConfigurationManagementNotice teamManaged={secret.team_managed} />
      )}
      {revealed && revealedValue !== null && (
        <div className="text-xs font-mono bg-muted/50 rounded px-2 py-1 break-all">
          {revealedValue}
        </div>
      )}
    </div>
  );
}

function SecretListItemRowActions(props: SecretListItemRowActionsProps) {
  if (
    props.secret.can_manage === false ||
    (props.secret.owner_kind === "org" && props.secret.can_manage !== true)
  )
    return <ReadOnlySecret />;
  if (props.secret.owner_kind === "workspace" || props.secret.owner_kind === "org")
    return <SharedSecretRowActions {...props} />;
  return <PersonalSecretRowActions {...props} />;
}

function ReadOnlySecret() {
  const { t } = useTranslation();
  return <span className="text-xs text-muted-foreground">{t("settings:orgSecretReadOnly")}</span>;
}

function SharedSecretRowActions(props: SecretListItemRowActionsProps) {
  const {
    secret,
    isDeleteBlocked,
    isDeleteConfirming,
    isDeleteLoading,
    deleteAnchorRef,
    onDeleteCancel,
    onDeleteConfirm,
  } = props;
  return (
    <>
      <SharedSecretActionsMenu {...props} />
      {!isDeleteBlocked && (
        <SecretDeleteConfirmation
          secret={secret}
          open={isDeleteConfirming}
          anchorRef={deleteAnchorRef}
          onOpenChange={(open) => !open && onDeleteCancel()}
          onCancel={onDeleteCancel}
          onConfirm={onDeleteConfirm}
          loading={isDeleteLoading}
        />
      )}
    </>
  );
}

function SharedSecretActionsMenu({
  secret,
  onEdit,
  onDelete,
  onViewUsage,
  onReveal,
  isBusy,
  showCreate,
  revealed,
  revealing,
  deleteAnchorRef,
}: SecretListItemRowActionsProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const nextAction = useRef<(() => void) | null>(null);
  const actionsLabel = t("settings:actionsFor", { target: secret.name });
  const afterMenuClose = (action: () => void) => {
    nextAction.current = action;
  };
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <Button
          ref={deleteAnchorRef}
          type="button"
          variant="ghost"
          size="icon"
          disabled={isBusy}
          aria-label={actionsLabel}
          // A touch opens the menu after release, so it cannot also select an item.
          onPointerDown={(event) => event.preventDefault()}
          onClick={() => setOpen((previous) => !previous)}
        >
          <IconDots className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-max min-w-40"
        aria-label={actionsLabel}
        onCloseAutoFocus={(event) => {
          const action = nextAction.current;
          nextAction.current = null;
          const trigger = deleteAnchorRef.current;
          if (!action || !trigger?.isConnected) return;
          event.preventDefault();
          trigger.focus({ preventScroll: true });
          action();
        }}
      >
        <DropdownMenuItem
          disabled={isBusy || showCreate}
          className={SHARED_MENU_ITEM_CLASS}
          onSelect={() => afterMenuClose(() => onEdit(secret))}
        >
          <IconEdit />
          {t("settings:editSecret")}
        </DropdownMenuItem>
        <DropdownMenuItem
          disabled={isBusy || revealing}
          className={SHARED_MENU_ITEM_CLASS}
          onSelect={onReveal}
        >
          {revealed ? <IconEyeOff /> : <IconEye />}
          {t(revealed ? "settings:hideSecret" : "settings:revealSecret")}
        </DropdownMenuItem>
        <DropdownMenuItem
          disabled={isBusy}
          className={SHARED_MENU_ITEM_CLASS}
          onSelect={() => afterMenuClose(() => onViewUsage(secret, deleteAnchorRef.current))}
        >
          <IconHistory />
          {t("settings:viewSecretUsage")}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          disabled={isBusy}
          variant="destructive"
          className={SHARED_MENU_ITEM_CLASS}
          onSelect={() => afterMenuClose(() => onDelete(secret))}
        >
          <IconTrash />
          {t("settings:deleteSecret")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function PersonalSecretRowActions({
  secret,
  onEdit,
  onDelete,
  onDeleteCancel,
  onDeleteConfirm,
  onCopyMove,
  onReveal,
  isBusy,
  showCreate,
  isDeleteConfirming,
  isDeleteLoading,
  isDeleteBlocked,
  isFinePointer,
  revealed,
  revealing,
  deleteAnchorRef,
}: SecretListItemRowActionsProps) {
  const { t } = useTranslation();
  return (
    <>
      <div
        className={`flex flex-wrap items-center justify-end gap-1 ${
          !isFinePointer && isDeleteConfirming ? "w-full min-w-0" : "shrink-0"
        }`}
      >
        {(!isDeleteConfirming || isFinePointer) && (
          <>
            <Button
              variant="ghost"
              onClick={() => onCopyMove(secret)}
              // A Move removes the source; it must never run while a create
              // draft is open (the draft would outlive its row).
              disabled={isBusy || showCreate}
              className="cursor-pointer"
              aria-label={t("settings:copyMoveSecretNamed", { name: secret.name })}
            >
              <IconCopy className="h-4 w-4" />
              {t("settings:copyMove")}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              onClick={onReveal}
              disabled={revealing || isBusy}
              className="cursor-pointer"
              aria-label={
                revealed
                  ? t("settings:hideSecretNamed", { name: secret.name })
                  : t("settings:revealSecretNamed", { name: secret.name })
              }
            >
              {revealed ? <IconEyeOff className="h-4 w-4" /> : <IconEye className="h-4 w-4" />}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              onClick={() => onEdit(secret)}
              disabled={isBusy || showCreate}
              className="cursor-pointer"
              aria-label={t("settings:editSecretNamed", { name: secret.name })}
            >
              <IconEdit className="h-4 w-4" />
            </Button>
          </>
        )}
        <SecretListItemRowDeleteAction
          secret={secret}
          onDelete={onDelete}
          onDeleteCancel={onDeleteCancel}
          onDeleteConfirm={onDeleteConfirm}
          isBusy={isBusy}
          isDeleteConfirming={isDeleteConfirming}
          isDeleteLoading={isDeleteLoading}
          isDeleteBlocked={isDeleteBlocked}
          isFinePointer={isFinePointer}
          deleteAnchorRef={deleteAnchorRef}
        />
      </div>
    </>
  );
}

function SecretListItemRowDeleteAction({
  secret,
  onDelete,
  onDeleteCancel,
  onDeleteConfirm,
  isBusy,
  isDeleteConfirming,
  isDeleteLoading,
  isDeleteBlocked,
  isFinePointer,
  deleteAnchorRef,
}: SecretListItemRowDeleteActionProps) {
  const { t } = useTranslation();

  return (
    <>
      {!isFinePointer && isDeleteConfirming ? (
        <InlineConfirmActions
          density="touch"
          testId="secret-delete-inline-confirmation"
          ariaLabel={t("settings:deleteSecretNamed", { name: secret.name })}
          description={
            isDeleteLoading ? (
              t("settings:checkingSecretReferences")
            ) : (
              <Trans
                i18nKey="settings:thisWillPermanentlyRemoveSecret"
                values={{ name: secret.name }}
              >
                This will permanently remove{" "}
                <span className="font-medium text-foreground">{secret.name}</span>. This action
                cannot be undone.
              </Trans>
            )
          }
          cancelLabel={t("settings:cancel")}
          confirmLabel={t("settings:deleteSecret")}
          confirmAriaLabel={t("settings:deleteSecretNamed", { name: secret.name })}
          confirmTestId="secret-delete-confirm"
          confirmDisabled={isDeleteLoading}
          onCancel={onDeleteCancel}
          onClose={onDeleteCancel}
          onConfirm={onDeleteConfirm}
        />
      ) : (
        <Button
          ref={deleteAnchorRef}
          variant="ghost"
          size="icon"
          onClick={() => onDelete(secret)}
          disabled={isBusy}
          className="cursor-pointer"
          aria-label={t("settings:deleteSecretNamed", { name: secret.name })}
        >
          <IconTrash className="h-4 w-4" />
        </Button>
      )}
      {isFinePointer && !isDeleteBlocked ? (
        <SecretDeleteConfirmation
          secret={secret}
          open={isDeleteConfirming}
          anchorRef={deleteAnchorRef}
          onOpenChange={(open) => {
            if (!open) onDeleteCancel();
          }}
          onCancel={onDeleteCancel}
          onConfirm={onDeleteConfirm}
          loading={isDeleteLoading}
        />
      ) : null}
    </>
  );
}
