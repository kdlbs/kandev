"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerTrigger,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerDescription,
} from "@kandev/ui/drawer";
import { Select, SelectTrigger, SelectItem, SelectContent, SelectValue } from "@kandev/ui/select";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useOptionalAppStore } from "@/components/state-provider";
import { fetchGitHubCLIAccounts } from "@/lib/api/domains/github-api";
import { spriteLoginPrefix, splitSpriteLogin } from "./executor-profile-baselines";

function useHostAccounts(enabled: boolean) {
  const [accounts, setAccounts] = useState<string[] | null>(null);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    if (!enabled) return;
    let current = true;
    void fetchGitHubCLIAccounts("", { cache: "no-store" })
      .then((rows) => {
        if (current)
          setAccounts(
            rows
              .filter((row) => row.host === "github.com" && row.state !== "error")
              .map((row) => row.login),
          );
      })
      .catch(() => {
        if (current) setAccounts([]);
      });
    return () => {
      current = false;
    };
  }, [enabled, attempt]);
  return {
    accounts,
    reload: () => {
      setAccounts(null);
      retry((n) => n + 1);
    },
  };
}

type PickerProps = { accounts: string[]; login?: string; select: (login: string) => void };
function AccountPicker({ accounts, login, select }: PickerProps) {
  const { t } = useTranslation();
  const touch = useTouchDrawer();
  const [open, setOpen] = useState(false);
  const title = t("executors:spriteLogin");
  const choices = ["", ...accounts];
  const label = (value: string) => value || t("executors:disabled");
  if (touch)
    return (
      <Drawer open={open} onOpenChange={setOpen}>
        <DrawerTrigger asChild>
          <Button type="button" className="w-full min-h-11" variant="outline" aria-label={title}>
            {label(login ?? "")}
          </Button>
        </DrawerTrigger>
        <DrawerContent>
          <DrawerHeader>
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription>{t("executors:spriteLoginWarning")}</DrawerDescription>
          </DrawerHeader>
          <div className="flex flex-col overflow-y-auto px-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
            {choices.map((name) => (
              <Button
                type="button"
                key={name}
                className="min-h-11"
                variant="ghost"
                aria-pressed={name === (login ?? "")}
                onClick={() => {
                  select(name);
                  setOpen(false);
                }}
              >
                {label(name)}
              </Button>
            ))}
          </div>
        </DrawerContent>
      </Drawer>
    );
  return (
    <Select value={login || "__off"} onValueChange={(name) => select(name === "__off" ? "" : name)}>
      <SelectTrigger aria-label={title} className="w-full sm:w-56">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {choices.map((name) => (
          <SelectItem key={name} value={name || "__off"}>
            {label(name)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function SpriteHostLogin({
  ids,
  onChange,
  hasSecret,
}: {
  ids: string[];
  onChange: (ids: string[]) => void;
  hasSecret: boolean;
}) {
  const { t } = useTranslation();
  const single = useOptionalAppStore((state) => state.auth.mode === "disabled", false);
  const { login, methods } = splitSpriteLogin(ids);
  const retired = methods.includes("gh_cli_token");
  const enabled = single && !hasSecret;
  const { accounts, reload } = useHostAccounts(enabled);
  const select = (name: string) =>
    onChange([
      ...methods.filter((id) => id !== "gh_cli_token"),
      ...(name ? [spriteLoginPrefix + name] : []),
    ]);
  if (!single && !login && !retired) return null;
  const missing = Boolean(login && (!enabled || !accounts?.includes(login)));
  return (
    <div data-testid="sprite-host-login" className="space-y-2 border-b pb-4 text-sm">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <span className="font-medium">{t("executors:spriteLogin")}</span>
        {enabled && accounts?.length && !missing ? (
          <AccountPicker login={login} accounts={accounts} select={select} />
        ) : null}
      </div>
      <AccountFeedback
        login={login}
        retired={retired}
        hasSecret={hasSecret}
        loading={enabled && !accounts}
        unavailable={accountUnavailable(enabled, accounts, missing)}
        canRemove={Boolean(retired || missing)}
        reload={reload}
        remove={() => select("")}
      />
    </div>
  );
}

function AccountFeedback({
  login,
  retired,
  hasSecret,
  loading,
  unavailable,
  canRemove,
  reload,
  remove,
}: {
  login?: string;
  retired: boolean;
  hasSecret: boolean;
  loading: boolean;
  unavailable: boolean;
  canRemove: boolean;
  reload: () => void;
  remove: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      {retired && <p role="status">{t("executors:spriteLoginRetired")}</p>}
      {login && (
        <p className="break-words">
          {login} · {t("executors:spriteLoginWarning")}
        </p>
      )}
      {hasSecret && <p>{t("executors:spriteLoginConflict")}</p>}
      {loading && <p role="status">{t("common:loading")}</p>}
      {unavailable && (
        <p role="status">
          {t("executors:spriteLoginMissing")}{" "}
          <Button type="button" variant="outline" onClick={reload}>
            {t("executors:spriteLoginRetry")}
          </Button>
        </p>
      )}
      {canRemove && (
        <Button type="button" variant="outline" onClick={remove}>
          {t("executors:remove")}
        </Button>
      )}
    </>
  );
}

function accountUnavailable(enabled: boolean, accounts: string[] | null, missing: boolean) {
  return Boolean(enabled && accounts && (missing || !accounts.length));
}
