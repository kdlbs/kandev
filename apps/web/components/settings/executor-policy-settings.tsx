import { useState } from "react";
import { Alert, AlertDescription } from "@kandev/ui/alert";
import { Button } from "@kandev/ui/button";
import { Switch } from "@kandev/ui/switch";
import { useTranslation } from "react-i18next";
import {
  settingsActionClassName,
  SETTINGS_SWITCH_CLASS_NAME,
} from "@/components/settings/settings-control";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { useExecutorPolicy } from "@/hooks/domains/system/use-executor-policy";
import { getExecutorIcon, getExecutorLabel } from "@/lib/executor-icons";
import { ApiError } from "@/lib/api/client";
import type { ExecutorPolicy } from "@/lib/api/domains/executor-policy-api";

export function ExecutorPolicySettings() {
  const { t } = useTranslation();
  return (
    <section className="min-w-0 space-y-4" data-testid="executor-policy-page">
      <SettingsPageHeader
        title={t("system:executorPolicyTitle")}
        description={t("system:executorPolicyDescription")}
      />
      <ExecutorPolicyContent />
    </section>
  );
}

function ExecutorPolicyContent() {
  const { t } = useTranslation();
  const { policy, save } = useExecutorPolicy();
  if (policy.isPending) return <p role="status">{t("system:executorPolicyLoading")}</p>;
  const view = policy.data;
  if (!view) {
    const restricted = policy.error instanceof ApiError && policy.error.status === 404;
    return (
      <Alert>
        <AlertDescription>
          {restricted ? t("system:executorPolicyAdminOnly") : t("system:executorPolicyLoadFailed")}
        </AlertDescription>
      </Alert>
    );
  }
  return (
    <ExecutorPolicyForm
      key={view.revision}
      policy={view}
      save={(disabled) => save.mutate({ revision: view.revision, disabled })}
      saving={save.isPending}
      error={save.error}
    />
  );
}

function PolicyTypeRow({
  type,
  selected,
  reason,
  label,
  provider,
  identity,
  busy,
  toggle,
}: {
  type: string;
  selected: boolean;
  reason?: string;
  label: string;
  provider: boolean;
  identity?: string;
  busy: boolean;
  toggle: (type: string) => void;
}) {
  const { t } = useTranslation();
  const Icon = getExecutorIcon(provider ? "plugin_remote" : type);
  return (
    <li className="flex min-h-12 items-center gap-3 px-3 py-2 md:px-4">
      <Icon aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <div className="min-w-0 flex-1">
        <label htmlFor={`executor-policy-${type}`} className="break-words text-sm font-medium">
          {t("system:executorPolicyDisableType", { type: label })}
        </label>
        {identity && <p className="break-all text-xs text-muted-foreground">{identity}</p>}
        {reason && <p className="text-xs text-muted-foreground">{reason}</p>}
      </div>
      <Switch
        className={SETTINGS_SWITCH_CLASS_NAME}
        id={`executor-policy-${type}`}
        data-testid={`executor-policy-${type}`}
        checked={selected || Boolean(reason)}
        disabled={busy || Boolean(reason)}
        onCheckedChange={() => toggle(type)}
      />
    </li>
  );
}

function PolicyImpact({ added, label }: { added: string[]; label: (id: string) => string }) {
  const { t } = useTranslation();
  if (added.length === 0) return null;
  return (
    <p className="text-sm" role="status">
      {added.includes("local")
        ? t("system:executorPolicyStopLocal")
        : t("system:executorPolicyStopTypes", {
            types: added.map(label).join(", "),
          })}
    </p>
  );
}

function PolicyRows({
  policy,
  selected,
  busy,
  toggle,
}: {
  policy: ExecutorPolicy;
  selected: string[];
  busy: boolean;
  toggle: (type: string) => void;
}) {
  const { t } = useTranslation();
  const label = (id: string) => policy.providers?.[id]?.name ?? getExecutorLabel(id);
  const providers = new Set([
    ...Object.keys(policy.providers ?? {}),
    ...Object.keys(policy.effective).filter((id) => id.startsWith("exec-plugin-")),
  ]);
  const ordered = [
    ...policy.types,
    ...Array.from(providers).sort((a, b) => label(a).localeCompare(label(b)) || a.localeCompare(b)),
  ];
  const disabled = (id: string) => selected.includes(id) || policy.locked.includes(id);
  function reason(id: string) {
    if (policy.locked.includes(id)) return t("system:executorPolicyDeployment");
    if (id === "worktree" && disabled("local")) return t("system:executorPolicyDependency");
    if (providers.has(id) && disabled("plugin_remote"))
      return t("system:executorPolicyProviderDependency");
    return undefined;
  }
  return (
    <ul className="divide-y rounded-md border">
      {ordered.map((type) => (
        <PolicyTypeRow
          key={type}
          type={type}
          selected={selected.includes(type)}
          reason={reason(type)}
          provider={providers.has(type)}
          label={label(type)}
          identity={policy.providers?.[type]?.identity}
          busy={busy}
          toggle={toggle}
        />
      ))}
    </ul>
  );
}

function ExecutorPolicyForm({
  policy,
  save,
  saving,
  error,
}: {
  policy: ExecutorPolicy;
  save: (disabled: string[]) => void;
  saving: boolean;
  error: Error | null;
}) {
  const { t } = useTranslation();
  const [selected, setSelected] = useState(policy.disabled);
  const busy = saving || policy.status === "applying" || policy.status === "unavailable";
  const added = selected.filter((type) => !policy.effective[type]);
  const changed =
    selected.length !== policy.disabled.length ||
    selected.some((type) => !policy.disabled.includes(type));
  function toggle(type: string) {
    setSelected((current) =>
      current.includes(type) ? current.filter((value) => value !== type) : [...current, type],
    );
  }
  return (
    <div className="w-full min-w-0 space-y-4">
      <PolicyRows policy={policy} selected={selected} busy={busy} toggle={toggle} />
      <PolicyImpact
        added={added}
        label={(id) => policy.providers?.[id]?.name ?? getExecutorLabel(id)}
      />
      {busy && (
        <p role="status">
          {t(
            policy.status === "unavailable"
              ? "system:executorPolicyLoadFailed"
              : "system:executorPolicyApplying",
          )}
        </p>
      )}
      {policy.status === "cleanup_failed" && (
        <Alert>
          <AlertDescription>{t("system:executorPolicyCleanupFailed")}</AlertDescription>
        </Alert>
      )}
      {error && (
        <Alert>
          <AlertDescription>
            {t(
              error instanceof ApiError && error.status === 409
                ? "system:executorPolicyConflict"
                : "system:executorPolicySaveFailed",
            )}
          </AlertDescription>
        </Alert>
      )}
      <Button
        data-testid="executor-policy-save"
        className={settingsActionClassName("w-full md:w-auto")}
        disabled={busy || (!changed && policy.status !== "cleanup_failed")}
        onClick={() => save(selected)}
      >
        {t(
          !changed && policy.status === "cleanup_failed"
            ? "system:executorPolicyRetry"
            : "system:executorPolicySave",
        )}
      </Button>
    </div>
  );
}
