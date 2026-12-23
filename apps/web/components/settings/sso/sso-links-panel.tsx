"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Badge } from "@kandev/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import type { SsoBinding, SsoControlLink } from "@/lib/api/domains/auth-api";
import {
  SettingsErrorText,
  SettingsField,
  SettingsFieldDescription,
} from "@/components/settings/settings-typography";

type ConfirmTarget = { kind: "revoke" | "retire" | "clear"; link?: SsoControlLink } | null;
type ActionResult = { ok: boolean; error?: unknown };

type Props = {
  binding: SsoBinding;
  busy: boolean;
  loadLinks: (bindingId: string) => Promise<SsoControlLink[]>;
  onRevokeLink: (bindingId: string, linkId: string, password: string) => Promise<ActionResult>;
  onClearGrants: (bindingId: string, linkId: string, password: string) => Promise<ActionResult>;
  onRetire: (bindingId: string, revision: number, password: string) => Promise<ActionResult>;
};

function useLinksPanel(bindingId: string, loadLinks: Props["loadLinks"]) {
  const { t } = useTranslation();
  const [links, setLinks] = useState<SsoControlLink[]>([]);
  const [linksError, setLinksError] = useState<string | null>(null);
  const reload = useCallback(async () => {
    setLinksError(null);
    try {
      setLinks(await loadLinks(bindingId));
    } catch {
      setLinksError(t("settings:ssoLinksLoadFailed"));
    }
  }, [bindingId, loadLinks, t]);
  useEffect(() => {
    void reload();
    const onFocus = () => void reload();
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [reload]);
  return { t, links, linksError, reload };
}

export function SsoLinksPanel({ binding, busy, loadLinks, ...actions }: Props) {
  const { t, links, linksError, reload } = useLinksPanel(binding.id, loadLinks);
  const [confirm, setConfirm] = useState<ConfirmTarget>(null);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const openConfirm = (target: ConfirmTarget, trigger: HTMLButtonElement) => {
    triggerRef.current = trigger;
    setError(null);
    setStatus(null);
    setPassword("");
    setConfirm(target);
  };
  const closeConfirm = () => {
    setPassword("");
    setError(null);
    setConfirm(null);
    requestAnimationFrame(() => triggerRef.current?.focus());
  };
  const submit = async () => {
    if (!confirm) return;
    setError(null);
    if (!password) {
      setError(t("settings:ssoErrorPasswordRequired"));
      document.getElementById("sso-confirm-password")?.focus();
      return;
    }
    let result: ActionResult;
    if (confirm.kind === "revoke" && confirm.link) {
      result = await actions.onRevokeLink(binding.id, confirm.link.id, password);
    } else if (confirm.kind === "clear" && confirm.link) {
      result = await actions.onClearGrants(binding.id, confirm.link.id, password);
    } else {
      result = await actions.onRetire(binding.id, binding.revision, password);
    }
    setPassword("");
    if (!result.ok) {
      setError(t("settings:ssoActionFailed"));
      return;
    }
    setConfirm(null);
    setStatus(t("settings:ssoActionSaved"));
    await reload();
    requestAnimationFrame(() => triggerRef.current?.focus());
  };
  return (
    <section
      data-testid="sso-linked-accounts"
      aria-label={t("settings:ssoLinkedAccounts")}
      className="flex flex-col gap-3 rounded-md border border-border p-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-medium">{t("settings:ssoLinkedAccounts")}</h3>
          <SettingsFieldDescription>
            {t("settings:ssoLinkedAccountsDescription")}
          </SettingsFieldDescription>
        </div>
        <DisableBindingButton
          busy={busy}
          pendingWrite={binding.pending_write}
          label={t("settings:ssoDisableBinding")}
          onClick={(trigger) => openConfirm({ kind: "retire" }, trigger)}
        />
      </div>
      {linksError && <SettingsErrorText role="alert">{linksError}</SettingsErrorText>}
      {status && (
        <p role="status" className="text-sm text-muted-foreground" data-testid="sso-links-status">
          {status}
        </p>
      )}
      {links.length === 0 && !linksError && (
        <p className="text-sm text-muted-foreground">{t("settings:ssoNoLinkedAccounts")}</p>
      )}
      <ul className="flex flex-col gap-2">
        {links.map((link) => (
          <SsoLinkRow
            key={link.id}
            link={link}
            busy={busy}
            onAction={(kind, trigger) => openConfirm({ kind, link }, trigger)}
          />
        ))}
      </ul>
      <LinkConfirmDialog
        target={confirm}
        busy={busy}
        password={password}
        error={error}
        onPassword={setPassword}
        onCancel={closeConfirm}
        onConfirm={() => void submit()}
      />
    </section>
  );
}

function DisableBindingButton({
  busy,
  pendingWrite,
  label,
  onClick,
}: {
  busy: boolean;
  pendingWrite: boolean;
  label: string;
  onClick: (trigger: HTMLButtonElement) => void;
}) {
  return (
    <Button
      variant="outline"
      size="sm"
      className="min-h-11 cursor-pointer"
      disabled={busy || pendingWrite}
      onClick={(event) => onClick(event.currentTarget)}
      data-testid="sso-binding-disable"
    >
      {label}
    </Button>
  );
}

function SsoLinkRow({
  link,
  busy,
  onAction,
}: {
  link: SsoControlLink;
  busy: boolean;
  onAction: (kind: "revoke" | "clear", trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  return (
    <li
      data-testid="sso-link-row"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border px-3 py-2"
    >
      <div className="min-w-0">
        <p className="break-all text-sm font-medium">{link.user_id}</p>
        <p className="break-all text-xs text-muted-foreground">
          {t("settings:ssoManagedGrantsCount", { count: link.managed_grants })} ·{" "}
          {link.mapped_org_admin
            ? t("settings:ssoLinkedMappedAdmin")
            : t("settings:ssoLinkedNoMappedAdmin")}
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={link.link_generation > 0 ? "outline" : "secondary"}>
          {link.link_generation > 0 ? t("settings:ssoLinkRevoked") : t("settings:ssoLinkActive")}
        </Badge>
        <Button
          variant="outline"
          size="sm"
          className="min-h-11 cursor-pointer"
          disabled={busy}
          onClick={(event) => onAction("revoke", event.currentTarget)}
          data-testid="sso-link-revoke"
        >
          {t("settings:ssoRevokeManagedAccess")}
        </Button>
        {link.managed_grants > 0 && (
          <Button
            variant="ghost"
            size="sm"
            className="min-h-11 cursor-pointer"
            disabled={busy}
            onClick={(event) => onAction("clear", event.currentTarget)}
            data-testid="sso-link-clear-grants"
          >
            {t("settings:ssoClearGrants")}
          </Button>
        )}
      </div>
    </li>
  );
}

function confirmCopy(
  target: ConfirmTarget,
  t: (key: string, vars?: Record<string, string>) => string,
) {
  if (!target) return { title: "", description: "", action: "" };
  if (target.kind === "retire") {
    return {
      title: t("settings:ssoRetireConfirmTitle"),
      description: t("settings:ssoRetireConfirmDescription"),
      action: t("settings:ssoDisableBinding"),
    };
  }
  const account = target.link?.user_id ?? "";
  if (target.kind === "clear") {
    return {
      title: t("settings:ssoClearGrantsConfirmTitle"),
      description: t("settings:ssoClearGrantsConfirmDescription", { account }),
      action: t("settings:ssoClearGrants"),
    };
  }
  return {
    title: t("settings:ssoRevokeConfirmTitle", { account }),
    description: t("settings:ssoRevokeConfirmDescription", { account }),
    action: t("settings:ssoRevokeManagedAccess"),
  };
}

function LinkConfirmDialog({
  target,
  busy,
  password,
  error,
  onPassword,
  onCancel,
  onConfirm,
}: {
  target: ConfirmTarget;
  busy: boolean;
  password: string;
  error: string | null;
  onPassword: (value: string) => void;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const copy = confirmCopy(target, t);
  return (
    <Dialog open={target !== null} onOpenChange={(open) => !open && onCancel()}>
      <DialogContent data-testid="sso-confirm-dialog">
        <DialogHeader>
          <DialogTitle>{copy.title}</DialogTitle>
          <DialogDescription>{copy.description}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">
          <SettingsField
            label={t("settings:ssoConfirmPassword")}
            labelProps={{ htmlFor: "sso-confirm-password" }}
          >
            <Input
              id="sso-confirm-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(event) => onPassword(event.target.value)}
              className="min-h-11"
              data-testid="sso-confirm-password"
            />
          </SettingsField>
          {error && (
            <SettingsErrorText role="alert" data-testid="sso-confirm-error">
              {error}
            </SettingsErrorText>
          )}
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" className="min-h-11 cursor-pointer" onClick={onCancel}>
              {t("common:cancel")}
            </Button>
            <Button
              className="min-h-11 cursor-pointer"
              disabled={busy}
              onClick={onConfirm}
              data-testid="sso-confirm-submit"
            >
              {copy.action}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
