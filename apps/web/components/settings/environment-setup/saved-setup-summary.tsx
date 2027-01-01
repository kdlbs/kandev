"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "@/components/settings/settings-control";
import {
  IconChevronDown,
  IconFolder,
  IconHistory,
  IconPencil,
  IconRefresh,
  IconTrash,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { formatRelative } from "@/lib/i18n/formats";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionRepository,
} from "@/lib/api/domains/environment-setup-api";
import { SetupScriptTabs } from "@/components/task/environment-setup/setup-script-tabs";

const ACTION_CLASS = settingsActionClassName("cursor-pointer");

function SavedRepositories({
  repositories,
}: {
  repositories: EnvironmentSetupRevisionRepository[];
}) {
  const { t } = useTranslation();
  if (repositories.length === 0) {
    return <Badge variant="outline">{t("executors:environmentSetupNoRepositoriesSaved")}</Badge>;
  }
  return (
    <ul className="flex min-w-0 flex-wrap gap-x-4 gap-y-1.5 text-xs">
      {repositories.map((repository, index) => (
        <li
          key={`${repository.repository_id}-${index}`}
          className="flex min-w-0 items-center gap-1.5"
        >
          <IconFolder className="size-3.5 shrink-0 text-muted-foreground" />
          <span className="truncate font-medium">
            {repository.repository_name || repository.repository_id}
          </span>
          {repository.base_branch && (
            <span className="font-mono text-[11px] text-muted-foreground">
              {repository.base_branch}
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}

function SavedScripts({ revision }: { revision: EnvironmentSetupRevision }) {
  const { t } = useTranslation();
  const [tab, setTab] = useState("shared");
  const tabs = [
    { value: "shared", label: t("executors:environmentSetupSharedScript") },
    ...revision.repositories.map((repository, index) => ({
      value: `repo-${index}`,
      label: repository.repository_name || repository.repository_id,
    })),
  ];
  const repository = revision.repositories.find((_, index) => tab === `repo-${index}`);
  const script = repository ? (repository.script ?? "") : revision.shared_script;
  return (
    <div className="min-w-0 space-y-3" data-testid="environment-setup-saved-scripts">
      <SetupScriptTabs
        tabs={tabs}
        activeTab={tab}
        onSelect={setTab}
        label={t("executors:environmentSetupScriptTitle")}
        testIdPrefix="environment-setup-script-tab"
      />
      {script.trim() ? (
        <pre className="max-h-72 overflow-auto rounded-md border border-border/70 bg-muted/30 p-3 font-mono text-[11px] leading-5 whitespace-pre-wrap break-words">
          {script}
        </pre>
      ) : (
        <Badge variant="outline">{t("executors:environmentSetupNoScript")}</Badge>
      )}
      {repository?.check_command && (
        <div className="space-y-1">
          <div className="text-[11px] font-medium text-muted-foreground">
            {t("executors:environmentSetupRepositoryCheck")}
          </div>
          <code className="block break-words rounded-md bg-muted/40 px-2 py-1.5 font-mono text-[11px]">
            {repository.check_command}
          </code>
        </div>
      )}
    </div>
  );
}

function RemoveSetupActions({
  busy,
  confirmRemove,
  onCancel,
  onConfirm,
  onRemove,
}: {
  busy: boolean;
  confirmRemove: boolean;
  onCancel: () => void;
  onConfirm: () => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  if (!confirmRemove) {
    return (
      <Button
        type="button"
        size="sm"
        variant="outline"
        className={settingsActionClassName("cursor-pointer text-destructive")}
        onClick={onRemove}
        data-testid="environment-setup-remove"
      >
        <IconTrash className="mr-1 size-3.5" />
        {t("executors:environmentSetupRemove")}
      </Button>
    );
  }
  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        className={settingsActionClassName("cursor-pointer")}
        onClick={onCancel}
        disabled={busy}
      >
        {t("common:cancel")}
      </Button>
      <Button
        type="button"
        size="sm"
        variant="destructive"
        className={settingsActionClassName("cursor-pointer")}
        disabled={busy}
        onClick={onConfirm}
        data-testid="environment-setup-remove-confirm"
      >
        {t("executors:environmentSetupRemoveSetup")}
      </Button>
    </>
  );
}

function DisclosureButton({
  open,
  label,
  icon,
  onToggle,
  testId,
}: {
  open: boolean;
  label: string;
  icon?: React.ReactNode;
  onToggle: () => void;
  testId: string;
}) {
  return (
    <Button
      type="button"
      size="sm"
      variant="ghost"
      className={cn(ACTION_CLASS, "text-muted-foreground")}
      aria-expanded={open}
      onClick={onToggle}
      data-testid={testId}
    >
      {icon ?? (
        <IconChevronDown
          className={cn("mr-1 size-3.5 transition-transform", open && "rotate-180")}
        />
      )}
      {label}
    </Button>
  );
}

export type SavedSetupSummaryProps = {
  active: EnvironmentSetupRevision;
  busy: boolean;
  runningCheck: boolean;
  confirmRemove: boolean;
  editingBlocked: boolean;
  historyCount: number;
  historyOpen: boolean;
  historyContent: React.ReactNode;
  onEdit: () => void;
  onToggleHistory: () => void;
  onCancelRemove: () => void;
  onVerifyAgain: () => void;
  onRemoveConfirm: () => void;
  onRemove: () => void;
};

/** The saved setup in a few lines. Its scripts and history open on demand. */
export function SavedSetupSummary({
  active,
  busy,
  runningCheck,
  confirmRemove,
  editingBlocked,
  historyCount,
  historyOpen,
  historyContent,
  onEdit,
  onToggleHistory,
  onCancelRemove,
  onVerifyAgain,
  onRemoveConfirm,
  onRemove,
}: SavedSetupSummaryProps) {
  const { t } = useTranslation();
  const [scriptOpen, setScriptOpen] = useState(false);
  return (
    <div className="space-y-3" data-testid="environment-setup-active">
      <SavedRepositories repositories={active.repositories} />
      {active.summary && (
        <p className="max-w-prose text-xs text-muted-foreground">{active.summary}</p>
      )}
      <p className="text-[11px] text-muted-foreground">
        {t("executors:environmentSetupCheckedAt", {
          time: formatRelative(active.approved_at ?? active.updated_at),
        })}
      </p>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="-ml-2 flex flex-wrap gap-1">
          <DisclosureButton
            open={scriptOpen}
            label={t(
              scriptOpen
                ? "executors:environmentSetupHideScript"
                : "executors:environmentSetupShowScript",
            )}
            onToggle={() => setScriptOpen((value) => !value)}
            testId="environment-setup-script-toggle"
          />
          {historyCount > 0 && (
            <DisclosureButton
              open={historyOpen}
              label={t("executors:environmentSetupHistory")}
              icon={<IconHistory className="mr-1 size-3.5" />}
              onToggle={onToggleHistory}
              testId="environment-setup-history-toggle"
            />
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={ACTION_CLASS}
            disabled={editingBlocked}
            onClick={onEdit}
            data-testid="environment-setup-write-manually"
          >
            <IconPencil className="mr-1 size-3.5" />
            {t("executors:environmentSetupEditManually")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={ACTION_CLASS}
            disabled={busy || runningCheck}
            onClick={onVerifyAgain}
            data-testid="environment-setup-verify-again"
          >
            <IconRefresh className="mr-1 size-3.5" />
            {t("executors:environmentSetupVerifyAgain")}
          </Button>
          <RemoveSetupActions
            busy={busy}
            confirmRemove={confirmRemove}
            onCancel={onCancelRemove}
            onConfirm={onRemoveConfirm}
            onRemove={onRemove}
          />
        </div>
      </div>
      {editingBlocked && (
        <p
          className="text-[11px] text-muted-foreground"
          data-testid="environment-setup-edit-blocked"
        >
          {t("executors:environmentSetupStopSetupToEdit")}
        </p>
      )}
      {scriptOpen && <SavedScripts key={active.id} revision={active} />}
      {historyOpen && historyContent}
    </div>
  );
}
