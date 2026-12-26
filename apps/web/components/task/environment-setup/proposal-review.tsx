"use client";

import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { diffLines } from "diff";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Textarea } from "@kandev/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconKey, IconShieldCheck } from "@tabler/icons-react";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionRepository,
  EnvironmentSetupSecretBinding,
} from "@/lib/api/domains/environment-setup-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { environmentSetupErrorMessage } from "@/lib/settings/environment-setup-errors";

function diffLineClassName(part: { added?: boolean; removed?: boolean }): string | undefined {
  if (part.added) return "bg-emerald-500/15 text-emerald-800 dark:text-emerald-300";
  if (part.removed) return "bg-destructive/15 text-destructive line-through";
  return undefined;
}

function diffLinePrefix(part: { added?: boolean; removed?: boolean }): string {
  if (part.added) return "+ ";
  if (part.removed) return "- ";
  return "  ";
}

function ScriptDiff({ previous, next }: { previous?: string; next: string }) {
  const { t } = useTranslation();
  const parts = useMemo(
    () => (previous !== undefined && previous !== next ? diffLines(previous, next) : null),
    [next, previous],
  );
  if (next.trim() === "") {
    return (
      <div className="flex items-center gap-2">
        <Badge variant="outline">{t("executors:environmentSetupNoScript")}</Badge>
      </div>
    );
  }
  return (
    <pre
      className="max-h-72 min-w-0 overflow-auto rounded-md border border-border/70 bg-muted/30 p-2.5 font-mono text-[11px] leading-5 whitespace-pre-wrap break-words"
      data-testid="environment-setup-script-preview"
    >
      {parts
        ? parts.map((part, index) =>
            part.value
              .replace(/\n$/, "")
              .split("\n")
              .map((line, lineIndex) => (
                <div key={`${index}-${lineIndex}`} className={diffLineClassName(part)}>
                  {diffLinePrefix(part)}
                  {line}
                </div>
              )),
          )
        : next}
    </pre>
  );
}

function SecretsSection({
  revision,
  secrets,
  bindings,
  onBind,
}: {
  revision: EnvironmentSetupRevision;
  secrets: SecretListItem[];
  bindings: Record<string, string>;
  onBind: (key: string, secretId: string) => void;
}) {
  const { t } = useTranslation();
  if (revision.required_secrets.length === 0) return null;
  return (
    <div className="space-y-2" data-testid="environment-setup-required-secrets">
      <div className="flex items-center gap-1.5 text-xs font-medium">
        <IconKey className="size-3.5" />
        {t("executors:environmentSetupRequiredSecrets")}
      </div>
      <div className="divide-y rounded-md border border-border/70">
        {revision.required_secrets.map((secret) => (
          <div
            key={secret.key}
            className="flex min-w-0 flex-col gap-2 p-2.5 sm:flex-row sm:items-center sm:justify-between"
          >
            <div className="min-w-0">
              <div className="font-mono text-xs">{secret.key}</div>
              <div className="text-[11px] text-muted-foreground">{secret.purpose}</div>
            </div>
            {secret.configured ? (
              <Badge variant="secondary" className="w-fit">
                {t("executors:environmentSetupSecretConfigured")}
              </Badge>
            ) : (
              <Select
                value={bindings[secret.key] ?? ""}
                onValueChange={(value) => onBind(secret.key, value)}
              >
                <SelectTrigger
                  className="w-full cursor-pointer max-md:min-h-11 sm:w-56"
                  aria-label={t("executors:environmentSetupChooseSecretFor", { key: secret.key })}
                  data-testid={`environment-setup-secret-select-${secret.key}`}
                >
                  <SelectValue placeholder={t("executors:environmentSetupChooseSecret")} />
                </SelectTrigger>
                <SelectContent>
                  {secrets.map((item) => (
                    <SelectItem key={item.id} value={item.id}>
                      {item.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}

export function RequestChangesControl({
  onRequestChanges,
  disabled = false,
  className,
}: {
  onRequestChanges?: (message: string) => Promise<void>;
  disabled?: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  const [messageOpen, setMessageOpen] = useState(false);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!onRequestChanges) return null;

  const submitChanges = async () => {
    if (!onRequestChanges || !message.trim() || busy) return;
    setBusy(true);
    setError(null);
    try {
      await onRequestChanges(message.trim());
      setMessage("");
      setMessageOpen(false);
    } catch (err) {
      // Keep the user's text so a failed send can be retried.
      setError(environmentSetupErrorMessage(err, t));
    } finally {
      setBusy(false);
    }
  };

  if (!messageOpen) {
    return (
      <Button
        type="button"
        variant="outline"
        className={`cursor-pointer max-md:min-h-11 ${className ?? ""}`}
        onClick={() => setMessageOpen(true)}
        disabled={disabled || busy}
        data-testid="environment-setup-request-changes"
      >
        {t("executors:environmentSetupRequestChanges")}
      </Button>
    );
  }

  return (
    <div className={`min-w-0 flex-1 space-y-2 ${className ?? ""}`}>
      <Textarea
        value={message}
        onChange={(event) => setMessage(event.target.value)}
        placeholder={t("executors:environmentSetupRequestChangesPlaceholder")}
        aria-label={t("executors:environmentSetupRequestChangesLabel")}
        rows={3}
        className="min-h-20"
        data-testid="environment-setup-request-changes-input"
      />
      {error && (
        <div role="alert" className="text-xs text-destructive">
          {error}
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="ghost"
          className="cursor-pointer max-md:min-h-11"
          onClick={() => setMessageOpen(false)}
          disabled={busy}
        >
          {t("common:cancel")}
        </Button>
        <Button
          type="button"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          onClick={() => void submitChanges()}
          disabled={busy || !message.trim()}
          data-testid="environment-setup-send-request-changes"
        >
          {t("executors:environmentSetupSendRequestChanges")}
        </Button>
      </div>
    </div>
  );
}

type ProposalTab = { value: string; label: string };

function ProposalTabs({
  tabs,
  activeTab,
  onSelect,
}: {
  tabs: ProposalTab[];
  activeTab: string;
  onSelect: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="tablist"
      className="flex max-w-full gap-1 overflow-x-auto border-b border-border/70"
      aria-label={t("executors:environmentSetupReviewTabsLabel")}
    >
      {tabs.map((tab) => (
        <button
          key={tab.value}
          type="button"
          role="tab"
          aria-selected={activeTab === tab.value}
          className={`min-h-8 max-w-48 shrink-0 cursor-pointer truncate rounded-t-md px-3 text-xs max-md:min-h-11 ${
            activeTab === tab.value
              ? "bg-muted font-medium text-foreground"
              : "text-muted-foreground hover:bg-muted/50"
          }`}
          onClick={() => onSelect(tab.value)}
          data-testid={`environment-setup-proposal-tab-${tab.value}`}
        >
          {tab.label}
        </button>
      ))}
    </div>
  );
}

function RepositoryProposalPanel({
  repository,
  previous,
}: {
  repository: EnvironmentSetupRevisionRepository;
  previous?: EnvironmentSetupRevisionRepository;
}) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-3" data-testid="environment-setup-review-repository">
      <div className="flex flex-wrap items-center gap-2">
        <span className="min-w-0 truncate text-xs font-medium">
          {repository.repository_name || repository.repository_id}
        </span>
        {repository.base_branch && (
          <Badge variant="outline" className="font-mono text-[10px]">
            {repository.base_branch}
          </Badge>
        )}
        {repository.removed && (
          <Badge variant="destructive">{t("executors:environmentSetupRepositoryRemoved")}</Badge>
        )}
      </div>
      <ScriptDiff previous={previous?.script} next={repository.script ?? ""} />
      <div className="space-y-1">
        <div className="text-[11px] font-medium text-muted-foreground">
          {t("executors:environmentSetupRepositoryCheck")}
        </div>
        <code className="block break-words rounded bg-muted/40 px-2 py-1.5 font-mono text-[11px]">
          {repository.check_command || t("executors:environmentSetupNoCheck")}
        </code>
      </div>
    </div>
  );
}

function ActiveProposalTab({
  activeTab,
  revision,
  activeRevision,
}: {
  activeTab: string;
  revision: EnvironmentSetupRevision;
  activeRevision?: EnvironmentSetupRevision;
}) {
  if (activeTab === "shared") {
    return <ScriptDiff previous={activeRevision?.shared_script} next={revision.shared_script} />;
  }
  const index = Number(activeTab.replace("repo-", ""));
  const repository = revision.repositories[index];
  if (!repository) return null;
  const previous = activeRevision?.repositories.find(
    (item) => item.repository_id === repository.repository_id,
  );
  return <RepositoryProposalPanel repository={repository} previous={previous} />;
}

function ProposalFooter({
  missing,
  busy,
  onApprove,
  onRequestChanges,
}: {
  missing: number;
  busy: boolean;
  onApprove?: () => void;
  onRequestChanges?: (message: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <div className="sticky bottom-0 z-10 -mx-1 space-y-2 border-t border-border/70 bg-background/95 px-1 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] backdrop-blur">
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-end sm:justify-end">
        <RequestChangesControl onRequestChanges={onRequestChanges} disabled={busy} />
        {onApprove && (
          <Button
            type="button"
            className="cursor-pointer max-md:min-h-11"
            onClick={onApprove}
            disabled={busy || missing > 0}
            data-testid="environment-setup-approve"
          >
            {t("executors:environmentSetupApproveAndCheck")}
          </Button>
        )}
      </div>
      {missing > 0 && (
        <p className="text-right text-[11px] text-muted-foreground">
          {t("executors:environmentSetupMissingSecrets", { count: missing })}
        </p>
      )}
    </div>
  );
}

function ProposalHeader({ summary }: { summary?: string }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1">
      <h3 className="text-sm font-medium">{t("executors:environmentSetupReviewTitle")}</h3>
      <p className="text-xs text-muted-foreground">
        {t("executors:environmentSetupReviewDescription")}
      </p>
      {summary && <p className="text-xs text-muted-foreground">{summary}</p>}
    </div>
  );
}

type ProposalReviewProps = {
  revision: EnvironmentSetupRevision;
  activeRevision?: EnvironmentSetupRevision;
  secrets: SecretListItem[];
  isSSH?: boolean;
  readOnly?: boolean;
  showApprove?: boolean;
  onRequestChanges?: (message: string) => Promise<void>;
  onApprove?: (digest: string, bindings: EnvironmentSetupSecretBinding[]) => Promise<void>;
};

export function ProposalReview({
  revision,
  activeRevision,
  secrets,
  isSSH = false,
  readOnly = false,
  showApprove = true,
  onRequestChanges,
  onApprove,
}: ProposalReviewProps) {
  const { t } = useTranslation();
  const [activeTab, setActiveTab] = useState("shared");
  const [bindings, setBindings] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setBindings(
      Object.fromEntries(
        (revision.secret_bindings ?? []).map((binding) => [binding.key, binding.secret_id]),
      ),
    );
    setActiveTab("shared");
    setBusy(false);
    setError(null);
  }, [revision.id, revision.secret_bindings]);

  const missing = revision.required_secrets.filter(
    (secret) => !secret.configured && !bindings[secret.key],
  ).length;
  const tabs = useMemo(
    () => [
      { value: "shared", label: t("executors:environmentSetupSharedScript") },
      ...revision.repositories.map((repository, index) => ({
        value: `repo-${index}`,
        label: repository.repository_name || repository.repository_id,
      })),
    ],
    [revision.repositories, t],
  );

  const approve = async () => {
    if (!onApprove || missing > 0 || busy) return;
    setBusy(true);
    setError(null);
    try {
      const payload: EnvironmentSetupSecretBinding[] = Object.entries(bindings)
        .filter(([, secretId]) => Boolean(secretId))
        .map(([key, secret_id]) => ({ key, secret_id }));
      await onApprove(revision.digest, payload);
    } catch (err) {
      setError(environmentSetupErrorMessage(err, t));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="min-w-0 space-y-4" data-testid="environment-setup-proposal-review">
      <ProposalHeader summary={revision.summary} />
      <div className="min-w-0">
        <ProposalTabs tabs={tabs} activeTab={activeTab} onSelect={setActiveTab} />
        <div className="min-w-0 space-y-3 pt-3">
          <ActiveProposalTab
            activeTab={activeTab}
            revision={revision}
            activeRevision={activeRevision}
          />
        </div>
      </div>
      <SecretsSection
        revision={revision}
        secrets={secrets}
        bindings={bindings}
        onBind={(key, secretId) => setBindings((prev) => ({ ...prev, [key]: secretId }))}
      />
      {isSSH && (
        <div
          className="flex items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-2.5 text-xs"
          data-testid="environment-setup-ssh-notice"
        >
          <IconShieldCheck className="mt-0.5 size-4 shrink-0" />
          <span>{t("executors:environmentSetupSshNotice")}</span>
        </div>
      )}
      <p className="text-xs text-muted-foreground">{t("executors:environmentSetupReviewNext")}</p>
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {error}
        </div>
      )}
      {!readOnly && (
        <ProposalFooter
          missing={missing}
          busy={busy}
          onApprove={showApprove && onApprove ? () => void approve() : undefined}
          onRequestChanges={onRequestChanges}
        />
      )}
    </section>
  );
}
