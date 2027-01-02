"use client";

import type { RefObject } from "react";
import type { TFunction } from "i18next";
import { Trans, useTranslation } from "react-i18next";
import { IconAlertTriangle, IconGitBranch, IconRobot, IconServer } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";

import { ActionConfirmPopover } from "@/components/confirmation/action-confirm-popover";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import type { SecretListItem, SecretReference } from "@/lib/types/http-secrets";
import { settingsActionClassName } from "./settings-control";
import Link from "@/components/routing/app-link";
import { secretReferenceHref, secretReferenceLabel } from "./secret-delete-error";

type SecretDeleteConfirmationProps = {
  secret: SecretListItem;
  open: boolean;
  anchorRef: RefObject<HTMLElement | null>;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  onConfirm: () => void | Promise<void>;
  loading?: boolean;
};

/** Anchors secret deletion confirmation to its row action on fine pointers. */
export function SecretDeleteConfirmation({
  secret,
  open,
  anchorRef,
  onOpenChange,
  onCancel,
  onConfirm,
  loading = false,
}: SecretDeleteConfirmationProps) {
  const { t } = useTranslation();

  const description = loading ? (
    t("settings:checkingSecretReferences")
  ) : (
    <Trans i18nKey="settings:thisWillPermanentlyRemoveSecret" values={{ name: secret.name }}>
      This will permanently remove{" "}
      <span className="font-medium text-foreground">{secret.name}</span>. This action cannot be
      undone.
    </Trans>
  );
  const actions = {
    open,
    description,
    cancelLabel: t("settings:cancel"),
    confirmLabel: t("settings:deleteSecret"),
    confirmAriaLabel: t("settings:deleteSecretNamed", { name: secret.name }),
    confirmTestId: "secret-delete-confirm",
    confirmDisabled: loading,
    onOpenChange,
    onConfirm,
  };
  return (
    <MobileActionConfirmation
      {...actions}
      targetKey={secret.id}
      title={t("settings:deleteSecretNamed", { name: secret.name })}
      focusReturnRef={anchorRef}
      fallback={
        <ActionConfirmPopover
          {...actions}
          anchorRef={anchorRef}
          title={t("settings:deleteSecret")}
          testId="secret-delete-confirm-popover"
          onCancel={onCancel}
        />
      }
    />
  );
}

type SecretDeleteConflictDialogProps = {
  secret: SecretListItem | null;
  references: SecretReference[];
  onClose: () => void;
};

/** Lists every visible blocker before an in-use secret can be deleted. */
export function SecretDeleteConflictDialog({
  secret,
  references,
  onClose,
}: SecretDeleteConflictDialogProps) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open={secret !== null}
      onOpenChange={(open) => !open && onClose()}
      size="confirm"
      title={
        <span className="flex items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-destructive/10 text-destructive">
            <IconAlertTriangle className="size-5" aria-hidden="true" />
          </span>
          {t("settings:cannotDeleteSecret")}
        </span>
      }
      description={t("settings:secretInUseUnknown")}
      contentProps={{ "data-layout": "contained" }}
      contentTestId="secret-delete-conflict-dialog"
      hideCloseButton
      footer={
        <Button
          type="button"
          variant="outline"
          onClick={onClose}
          className={settingsActionClassName("w-full cursor-pointer sm:w-auto")}
        >
          {t("common:close")}
        </Button>
      }
    >
      <ul
        data-testid="secret-delete-reference-list"
        className="max-h-64 space-y-2 overflow-x-hidden overflow-y-auto overscroll-contain pr-1 [scrollbar-gutter:stable]"
      >
        {references.map((reference, index) => (
          <SecretReferenceCard
            key={`${reference.kind}:${reference.id ?? "hidden"}:${reference.key ?? index}`}
            reference={reference}
            workspaceId={secret?.workspace_id}
          />
        ))}
      </ul>
    </SettingsDialog>
  );
}

function SecretReferenceCard({
  reference,
  workspaceId,
}: {
  reference: SecretReference;
  workspaceId?: string;
}) {
  const { t } = useTranslation();
  const href = secretReferenceHref(reference, workspaceId);
  const detailsVisible = Boolean(reference.name && reference.key);
  const name = detailsVisible ? reference.name : secretReferenceLabel(reference, t);

  return (
    <li
      data-testid="secret-delete-reference"
      className="flex min-w-0 items-start gap-3 rounded-lg border bg-muted/30 p-3 text-foreground shadow-sm"
    >
      <SecretReferenceIcon kind={reference.kind} />
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          {href ? (
            <Link
              href={href}
              className="flex min-h-7 min-w-0 cursor-pointer items-center text-sm font-medium leading-5 underline underline-offset-2 [overflow-wrap:anywhere] max-md:min-h-11 [@media(any-pointer:coarse)]:min-h-11"
            >
              {name}
            </Link>
          ) : (
            <span className="min-w-0 text-sm font-medium leading-5 [overflow-wrap:anywhere]">
              {name}
            </span>
          )}
          {detailsVisible ? (
            <Badge variant="secondary" className="shrink-0 text-[10px] font-medium">
              {secretReferenceTypeLabel(reference.kind, t)}
            </Badge>
          ) : null}
        </div>
        {detailsVisible ? (
          <code className="mt-1 block w-fit max-w-full rounded bg-background px-1.5 py-0.5 text-xs text-muted-foreground [overflow-wrap:anywhere]">
            {reference.key}
          </code>
        ) : null}
      </div>
    </li>
  );
}

function SecretReferenceIcon({ kind }: { kind: SecretReference["kind"] }) {
  let Icon = IconGitBranch;
  if (kind === "agent_profile") Icon = IconRobot;
  if (kind === "executor_profile" || kind === "mcp_server_definition") Icon = IconServer;
  return (
    <span className="flex size-8 shrink-0 items-center justify-center rounded-md border bg-background text-muted-foreground">
      <Icon className="size-4" aria-hidden="true" />
    </span>
  );
}

function secretReferenceTypeLabel(kind: SecretReference["kind"], t: TFunction) {
  switch (kind) {
    case "agent_profile":
      return t("settings:secretReferenceTypeAgent");
    case "executor_profile":
      return t("settings:secretReferenceTypeExecutor");
    case "repository":
      return t("settings:secretReferenceTypeRepository");
    case "mcp_server_definition":
      return t("settings:secretReferenceTypeMcp");
  }
}
