"use client";
import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { IconChevronRight, IconKey, IconLock, IconTerminal2 } from "@tabler/icons-react";
import type { SSHManager } from "@/hooks/domains/settings/use-ssh-connections";
import { SettingsField } from "../settings-typography";
import { settingsControlClassName } from "../settings-control";
import { Button } from "@kandev/ui/button";
import { PublicKeyDetails } from "./public-key-details";
export type EnrollmentMethod = "" | "password" | "identity" | "manual";
export function EnrollmentMethods({
  method,
  onMethod,
  password,
  onPassword,
  bootstrap,
  onBootstrap,
  manager,
  publicKey,
}: {
  method: EnrollmentMethod;
  onMethod: (value: EnrollmentMethod) => void;
  password: string;
  onPassword: (value: string) => void;
  bootstrap: string;
  onBootstrap: (value: string) => void;
  manager: SSHManager;
  publicKey: string;
}) {
  const { t } = useTranslation();
  if (!method) return <MethodChoices onMethod={onMethod} />;
  return (
    <div className="space-y-4">
      {method === "password" && (
        <SettingsField
          label={t("settings:sshManager.enrollment.password")}
          labelProps={{ htmlFor: "ssh-enrollment-password" }}
          helper={t("settings:sshManager.enrollment.passwordHelp")}
        >
          <Input
            id="ssh-enrollment-password"
            className={settingsControlClassName()}
            type="password"
            autoComplete="off"
            value={password}
            onChange={(event) => onPassword(event.target.value)}
          />
        </SettingsField>
      )}
      {method === "identity" && (
        <SettingsField
          label={t("settings:sshManager.enrollment.existingIdentity")}
          labelProps={{ htmlFor: "ssh-enrollment-identity" }}
        >
          <select
            id="ssh-enrollment-identity"
            value={bootstrap}
            onChange={(event) => onBootstrap(event.target.value)}
            disabled={manager.busy}
            className={settingsControlClassName(
              "w-full rounded-md border border-input bg-background px-2",
            )}
          >
            <option value="">{t("settings:sshManager.selectIdentity")}</option>
            {manager.identities.map((item) => (
              <option key={item.id} value={item.id}>
                {item.label}
              </option>
            ))}
          </select>
        </SettingsField>
      )}
      {method === "manual" && (
        <div className="space-y-3">
          <p className="text-sm leading-relaxed text-muted-foreground">
            {t("settings:sshManager.enrollment.manual")}
          </p>
          <PublicKeyDetails publicKey={publicKey} />
        </div>
      )}
    </div>
  );
}

function MethodChoices({ onMethod }: { onMethod: (value: EnrollmentMethod) => void }) {
  const { t } = useTranslation();
  const choices = [
    { value: "password", key: "usePassword", Icon: IconLock },
    { value: "identity", key: "useIdentity", Icon: IconKey },
    { value: "manual", key: "copyKey", Icon: IconTerminal2 },
  ] as const;
  return (
    <div className="space-y-1">
      {choices.map(({ value, key, Icon }) => (
        <Button
          key={value}
          variant="ghost"
          type="button"
          onClick={() => onMethod(value)}
          className="min-h-11 w-full justify-start gap-3 whitespace-normal px-3 text-start"
        >
          <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" />
          <span className="min-w-0 flex-1">{t(`settings:sshManager.experience.${key}`)}</span>
          <IconChevronRight
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground rtl:rotate-180"
          />
        </Button>
      ))}
    </div>
  );
}
