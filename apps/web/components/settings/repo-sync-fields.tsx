"use client";

import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import type { WorkflowSyncProvider } from "@/lib/types/workflow-sync";
import {
  gitCredentialIncomplete,
  type RepoSyncFormState,
  type RepoSyncTarget,
} from "@/lib/settings/repo-sync-form";
import { RemoteRepoProviderTabs } from "@/components/task-create-dialog-remote-repo-provider-tabs";
import type { RemoteRepositoryProvider } from "@/hooks/domains/integrations/use-remote-repositories";

const SYNC_PROVIDERS: RemoteRepositoryProvider[] = ["github", "gitlab", "git"];

type ProviderFieldProps = {
  provider: WorkflowSyncProvider;
  onChange: (provider: WorkflowSyncProvider) => void;
};

// ProviderField picks the repository host a sync source reads from; saving a
// different provider replaces the saved source.
export function ProviderField({ provider, onChange }: ProviderFieldProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1.5">
      <Label>{t("workflows:syncProviderLabel")}</Label>
      <div className="overflow-hidden rounded-md border">
        <RemoteRepoProviderTabs
          providers={SYNC_PROVIDERS}
          value={provider}
          onChange={(next) => onChange(next as WorkflowSyncProvider)}
        />
      </div>
    </div>
  );
}

type RepoUrlFieldProps = {
  idPrefix: string;
  provider: WorkflowSyncProvider;
  url: string;
  invalid: boolean;
  resolved: string;
  onChange: (value: string) => void;
};

// Per-provider copy for the repository URL field. GitLab's placeholder is a
// bare path, not a URL: a full link (any host — gitlab.com or a self-managed
// instance) is accepted, but nothing here needs a host at all, since syncing
// always uses this workspace's own connected GitLab host regardless of what's
// typed in this field. Showing a "gitlab.com" example would wrongly suggest a
// self-managed host has to match it. The git placeholder shows an Azure
// DevOps clone URL as a private-repository example; the git source reads
// from whatever clone URL is typed and accepts any credential-free HTTPS
// or SSH URL, so the example host is not required.
type RepoUrlFieldCopy = {
  label: string;
  hint: string;
  invalid: string;
  placeholder: string;
};

function repoUrlFieldCopy(
  provider: WorkflowSyncProvider,
  t: TFunction,
  providerLabel: string,
): RepoUrlFieldCopy {
  if (provider === "git") {
    return {
      label: t("workflows:gitCloneUrl"),
      hint: t("workflows:gitCloneUrlHint"),
      invalid: t("workflows:gitCloneUrlInvalid"),
      placeholder: "https://dev.azure.com/{organization}/{project}/_git/{repository}",
    };
  }
  if (provider === "gitlab") {
    return {
      label: t("workflows:projectPathOrLink"),
      hint: t("workflows:pasteGitLabPathHint"),
      invalid: t("workflows:notARecognizedRepositoryLink", { provider: providerLabel }),
      placeholder: "group/project",
    };
  }
  return {
    label: t("workflows:repositoryLink"),
    hint: t("workflows:pasteRepositoryLinkHint", { provider: providerLabel }),
    invalid: t("workflows:notARecognizedRepositoryLink", { provider: providerLabel }),
    placeholder: "https://github.com/kdlbs/kandev",
  };
}

// RepoUrlField captures the repository identity — owner/repo for GitHub,
// project_path for GitLab, or the clone URL for the generic git source.
// Pasting a full link (including a /tree/.../-/tree/ suffix) still
// convenience-fills Branch and Directory below, but those are their own
// directly-editable fields: a branch name can itself contain slashes (e.g.
// "features/my-ticket"), which makes splitting a combined
// "project/branch/path" string ambiguous by construction — no client-side
// parse can always place that boundary correctly. If a paste gets it wrong,
// fix it directly in Branch/Directory rather than needing a different link.
// GitLab sync has no host of its own (it always uses the workspace's
// configured GitLab connection, including self-managed instances), so a
// saved GitLab config redisplays as a bare "group/project" reference. The git
// source has no host of its own either: any HTTPS or SSH clone URL works.
export function RepoUrlField({
  idPrefix,
  provider,
  url,
  invalid,
  resolved,
  onChange,
}: RepoUrlFieldProps) {
  const { t } = useTranslation();
  const providerLabel = provider === "gitlab" ? "GitLab" : "GitHub";
  const copy = repoUrlFieldCopy(provider, t, providerLabel);
  return (
    <div className="space-y-1.5">
      <Label htmlFor={`${idPrefix}-url`}>{copy.label}</Label>
      <Input
        id={`${idPrefix}-url`}
        data-testid={`${idPrefix}-url-input`}
        placeholder={copy.placeholder}
        value={url}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={invalid}
      />
      {invalid ? (
        <p className="text-xs text-destructive" data-testid={`${idPrefix}-url-invalid`}>
          {copy.invalid}
        </p>
      ) : (
        <p className="text-xs text-muted-foreground" data-testid={`${idPrefix}-resolved`}>
          {resolved || copy.hint}
        </p>
      )}
    </div>
  );
}

type GitCredentialFieldsProps = FieldsProps & {
  /** True when the workspace has a stored git HTTPS credential. */
  credentialConfigured: boolean;
};

// GitCredentialFields captures the git source's optional HTTPS credential.
// It renders only for the git provider. The fields are draft-only: a saved
// config never round-trips the credential, so they always start empty and
// the configured state is reported separately. Saving with both fields empty
// removes a stored credential (backend semantics), which the note states.
export function GitCredentialFields({
  idPrefix,
  form,
  update,
  credentialConfigured,
}: GitCredentialFieldsProps) {
  const { t } = useTranslation();
  if (form.provider !== "git") return null;
  const incomplete = gitCredentialIncomplete(form);
  return (
    <div className="space-y-1.5">
      <div className="grid grid-cols-2 gap-3">
        <div className="space-y-1.5">
          <Label htmlFor={`${idPrefix}-git-username`}>{t("workflows:gitUsernameLabel")}</Label>
          <Input
            id={`${idPrefix}-git-username`}
            data-testid={`${idPrefix}-git-username-input`}
            value={form.git_username}
            onChange={(e) => update("git_username", e.target.value)}
            autoComplete="off"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={`${idPrefix}-git-token`}>{t("workflows:gitTokenLabel")}</Label>
          <Input
            id={`${idPrefix}-git-token`}
            data-testid={`${idPrefix}-git-token-input`}
            type="password"
            value={form.git_token}
            onChange={(e) => update("git_token", e.target.value)}
            autoComplete="off"
          />
        </div>
      </div>
      {incomplete ? (
        <p
          className="text-xs text-destructive"
          data-testid={`${idPrefix}-git-credential-incomplete`}
        >
          {t("workflows:gitCredentialIncomplete")}
        </p>
      ) : (
        <p className="text-xs text-muted-foreground">{t("workflows:gitCredentialHint")}</p>
      )}
      {credentialConfigured && (
        <p
          className="text-xs text-muted-foreground"
          data-testid={`${idPrefix}-git-credential-configured`}
        >
          {t("workflows:gitCredentialConfigured")}
        </p>
      )}
    </div>
  );
}

type FieldsProps = {
  idPrefix: string;
  form: RepoSyncFormState;
  update: <K extends keyof RepoSyncFormState>(key: K, value: RepoSyncFormState[K]) => void;
};

// BranchDirectoryFields exposes branch and directory as their own inputs
// rather than only ever deriving them from a parsed link. A pasted link
// still convenience-fills both, but a branch name with a slash in it (a
// common convention — "features/TICKET-123") can't always be told apart
// from the directory that follows it, so these fields are the way to
// directly correct a wrong guess instead of needing a differently-shaped
// link.
export function BranchDirectoryFields({
  idPrefix,
  form,
  update,
  directoryPlaceholder,
}: FieldsProps & { directoryPlaceholder: string }) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-2 gap-3">
      <div className="space-y-1.5">
        <Label htmlFor={`${idPrefix}-branch`}>{t("workflows:branchLabel")}</Label>
        <Input
          id={`${idPrefix}-branch`}
          data-testid={`${idPrefix}-branch-input`}
          placeholder="main"
          value={form.branch}
          onChange={(e) => update("branch", e.target.value)}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${idPrefix}-directory`}>{t("workflows:directoryLabel")}</Label>
        <Input
          id={`${idPrefix}-directory`}
          data-testid={`${idPrefix}-directory-input`}
          placeholder={directoryPlaceholder}
          value={form.path}
          onChange={(e) => update("path", e.target.value)}
        />
      </div>
    </div>
  );
}

// PollFields is a single compact row: the auto-sync switch and, when on, the
// interval right beside it.
export function PollFields({ idPrefix, form, update }: FieldsProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center gap-3">
        <Switch
          id={`${idPrefix}-poll-toggle`}
          data-testid={`${idPrefix}-poll-toggle`}
          checked={form.poll_enabled}
          onCheckedChange={(checked) => update("poll_enabled", checked)}
          className="cursor-pointer"
        />
        <Label htmlFor={`${idPrefix}-poll-toggle`} className="cursor-pointer">
          {t("workflows:autoSync")}
        </Label>
        {form.poll_enabled && (
          <div className="ml-auto flex items-center gap-2">
            <Label htmlFor={`${idPrefix}-interval`} className="sr-only">
              {t("workflows:pollIntervalSeconds")}
            </Label>
            <Input
              id={`${idPrefix}-interval`}
              data-testid={`${idPrefix}-interval-input`}
              type="number"
              min={60}
              className="w-24"
              value={form.interval_seconds}
              onChange={(e) => update("interval_seconds", Number(e.target.value) || 0)}
            />
            <span className="text-xs text-muted-foreground">{t("workflows:seconds")}</span>
          </div>
        )}
      </div>
      <p className="text-xs text-muted-foreground">
        {form.poll_enabled ? t("workflows:pollEnabledHint") : t("workflows:pollDisabledHint")}
      </p>
    </div>
  );
}

export function resolvedTarget(t: TFunction, form: RepoSyncTarget): string {
  const directory = form.path || t("workflows:repositoryRoot");
  // `main` is git's default branch name, not copy.
  const branch = form.branch || "main";
  if (form.provider === "git") {
    return form.repo_url
      ? t("workflows:syncResolvedTargetGit", {
          repoUrl: form.repo_url,
          branch,
          directory,
        })
      : "";
  }
  if (form.provider === "gitlab") {
    return form.project_path
      ? t("workflows:syncResolvedTargetGitLab", {
          projectPath: form.project_path,
          branch,
          directory,
        })
      : "";
  }
  return form.repo_owner
    ? t("workflows:syncResolvedTarget", {
        owner: form.repo_owner,
        repo: form.repo_name,
        branch,
        directory,
      })
    : "";
}
