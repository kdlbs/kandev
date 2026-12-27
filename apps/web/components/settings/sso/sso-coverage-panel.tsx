"use client";

import { useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Badge } from "@kandev/ui/badge";
import type { SsoBinding } from "@/lib/api/domains/auth-api";
import {
  SettingsErrorText,
  SettingsField,
  SettingsFieldDescription,
} from "@/components/settings/settings-typography";

type Props = {
  binding: SsoBinding;
  busy: boolean;
  onApprove: (password: string) => Promise<{ ok: boolean; error?: unknown }>;
};

export function SsoCoveragePanel({ binding, busy, onApprove }: Props) {
  const { t } = useTranslation();
  const [confirmed, setConfirmed] = useState(false);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const checkboxRef = useRef<HTMLInputElement>(null);
  const passwordRef = useRef<HTMLInputElement>(null);
  const needsApproval = !binding.coverage_approved || binding.suspended;
  const groups = binding.required_groups ?? [];

  const approve = async () => {
    setError(null);
    setStatus(null);
    if (!confirmed) {
      setError(t("settings:ssoErrorCoverageConfirm"));
      checkboxRef.current?.focus();
      return;
    }
    if (!password) {
      setError(t("settings:ssoErrorPasswordRequired"));
      passwordRef.current?.focus();
      return;
    }
    const result = await onApprove(password);
    setPassword("");
    if (result.ok) {
      setStatus(t("settings:ssoCoverageApproved"));
      setConfirmed(false);
      return;
    }
    setError(t("settings:ssoErrorCoverageFailed"));
  };

  return (
    <section
      data-testid="sso-coverage-review"
      aria-label={t("settings:ssoCoverageTitle")}
      className="flex flex-col gap-3 rounded-md border border-border p-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-medium">{t("settings:ssoCoverageTitle")}</h3>
        <Badge
          variant={binding.coverage_approved ? "secondary" : "destructive"}
          className={!binding.coverage_approved ? "text-foreground" : undefined}
        >
          {binding.coverage_approved
            ? t("settings:ssoCoverageApprovedLabel")
            : t("settings:ssoCoverageNeeded")}
        </Badge>
      </div>
      <SettingsFieldDescription>
        {needsApproval
          ? t("settings:ssoCoverageNeededHelp")
          : t("settings:ssoCoverageApprovedHelp")}
      </SettingsFieldDescription>
      <CoverageGroupDisplay
        groups={groups}
        digest={binding.required_groups_sha256 || binding.coverage_sha256}
      />
      <CoverageApprovalControls
        confirmed={confirmed}
        onConfirmed={setConfirmed}
        password={password}
        onPassword={setPassword}
        error={error}
        status={status}
        busy={busy}
        pendingWrite={binding.pending_write}
        checkboxRef={checkboxRef}
        passwordRef={passwordRef}
        onApprove={() => void approve()}
      />
    </section>
  );
}

function CoverageApprovalControls({
  confirmed,
  onConfirmed,
  password,
  onPassword,
  error,
  status,
  busy,
  pendingWrite,
  checkboxRef,
  passwordRef,
  onApprove,
}: {
  confirmed: boolean;
  onConfirmed: (value: boolean) => void;
  password: string;
  onPassword: (value: string) => void;
  error: string | null;
  status: string | null;
  busy: boolean;
  pendingWrite: boolean;
  checkboxRef: RefObject<HTMLInputElement | null>;
  passwordRef: RefObject<HTMLInputElement | null>;
  onApprove: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <div className="flex items-start gap-2">
        <input
          ref={checkboxRef}
          id="sso-coverage-confirmed"
          type="checkbox"
          className="mt-1 size-5 shrink-0 cursor-pointer"
          checked={confirmed}
          onChange={(event) => onConfirmed(event.target.checked)}
          disabled={busy}
          data-testid="sso-coverage-confirm"
        />
        <label htmlFor="sso-coverage-confirmed" className="text-sm">
          {t("settings:ssoCoverageCheckbox")}
        </label>
      </div>
      <SettingsField
        label={t("settings:ssoCoveragePassword")}
        labelProps={{ htmlFor: "sso-coverage-password" }}
      >
        <Input
          ref={passwordRef}
          id="sso-coverage-password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(event) => onPassword(event.target.value)}
          className="max-w-sm"
          data-testid="sso-coverage-password"
        />
      </SettingsField>
      {error && (
        <SettingsErrorText role="alert" data-testid="sso-policy-error">
          {error}
        </SettingsErrorText>
      )}
      {status && (
        <p
          role="status"
          className="text-sm text-muted-foreground"
          data-testid="sso-coverage-status"
        >
          {status}
        </p>
      )}
      <div>
        <Button
          disabled={busy || pendingWrite}
          onClick={onApprove}
          data-testid="sso-coverage-approve"
        >
          {t("settings:ssoCoverageApprove")}
        </Button>
      </div>
    </>
  );
}

function CoverageGroupDisplay({ groups, digest }: { groups: string[]; digest: string }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="flex flex-wrap gap-1.5" aria-label={t("settings:ssoRequiredGroups")}>
        {groups.length === 0 ? (
          <span className="text-sm text-muted-foreground">{t("settings:ssoNoRequiredGroups")}</span>
        ) : (
          groups.map((group) => (
            <code
              key={group}
              className="max-w-full break-all rounded bg-muted px-2 py-1 font-mono text-xs"
            >
              {group}
            </code>
          ))
        )}
      </div>
      <details className="text-xs text-muted-foreground">
        <summary className="cursor-pointer">{t("settings:ssoCoverageDigest")}</summary>
        <code className="mt-1 block break-all font-mono" data-testid="sso-coverage-digest">
          {digest}
        </code>
      </details>
    </>
  );
}
