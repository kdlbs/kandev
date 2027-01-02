"use client";

import { OrgSecretMetadata } from "./secret-options-status";
import { orgSecretLabel } from "@/lib/secrets-metadata";
import { IconPlus, IconTrash } from "@tabler/icons-react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useWorkspaceSecretOptions } from "@/hooks/domains/settings/use-workspace-secret-options";
import {
  settingsActionClassName,
  settingsCredentialClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import type { Repository, RepositorySecretBinding } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";

const EMPTY_SECRET = "__empty_secret__";
const POSIX_KEY = /^[A-Za-z_][A-Za-z0-9_]*$/;

export type RepositorySecretBindingValidation =
  | { kind: "key"; key: string }
  | { kind: "duplicate"; key: string }
  | { kind: "reserved"; key: string }
  | { kind: "secret"; key: string }
  | null;

export function validateRepositorySecretBindings(
  bindings: RepositorySecretBinding[] = [],
): RepositorySecretBindingValidation {
  const seen = new Set<string>();
  for (const binding of bindings) {
    const key = binding.key.trim();
    if (!key || key !== binding.key || key.length > 256 || !POSIX_KEY.test(key)) {
      return { kind: "key", key };
    }
    if (key === "TASK_DESCRIPTION" || key.startsWith("KANDEV_")) {
      return { kind: "reserved", key };
    }
    if (seen.has(key)) return { kind: "duplicate", key };
    seen.add(key);
    if (!binding.secret_id.trim()) return { kind: "secret", key };
  }
  return null;
}

function secretScopeLabel(t: TFunction, secret: SecretListItem) {
  if (secret.owner_kind === "org") return orgSecretLabel(t, secret);
  if (secret.owner_kind === "workspace") {
    return t("workspaces:sharedSecretScope");
  }
  return secret.scope === "workspace"
    ? t("workspaces:workspaceSecretScope")
    : t("workspaces:globalSecretScope");
}

export function secretLabel(t: TFunction, secret: SecretListItem) {
  return `${secret.name} - ${secretScopeLabel(t, secret)}`;
}

type BindingRowProps = {
  binding: RepositorySecretBinding;
  index: number;
  options: SecretListItem[];
  unavailable: boolean;
  onUpdate: (index: number, patch: Partial<RepositorySecretBinding>) => void;
  onRemove: (index: number) => void;
};

function selectedSecretLabel(
  t: TFunction,
  selected: SecretListItem | undefined,
  hasBinding: boolean,
) {
  if (selected) return selected.owner_kind === "org" ? selected.name : secretLabel(t, selected);
  return hasBinding
    ? t("workspaces:missingSecretReference")
    : t("workspaces:selectEnvironmentSecret");
}

function RepositorySecretSelect({
  binding,
  index,
  options,
  unavailable,
  onChange,
}: {
  binding: RepositorySecretBinding;
  index: number;
  options: SecretListItem[];
  unavailable: boolean;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation();
  const selected = options.find((secret) => secret.id === binding.secret_id);
  const hasMissingSecret = Boolean(binding.secret_id) && !selected;
  const selectedLabel = selectedSecretLabel(t, selected, Boolean(binding.secret_id));
  return (
    <div className="min-w-0 space-y-1 sm:col-start-2 sm:row-start-2">
      <Select
        value={binding.secret_id || EMPTY_SECRET}
        onValueChange={(id) => onChange(id === EMPTY_SECRET ? "" : id)}
      >
        <SelectTrigger
          id={`repository-secret-value-${index}`}
          disabled={unavailable}
          aria-describedby={
            selected?.owner_kind === "org" ? `repository-secret-policy-${index}` : undefined
          }
          className={settingsControlClassName(
            "min-w-0 w-full text-xs *:data-[slot=select-value]:min-w-0",
          )}
          data-testid={`repository-secret-select-${index}`}
        >
          <SelectValue>
            <span className="min-w-0 truncate" title={selectedLabel}>
              {selectedLabel}
            </span>
          </SelectValue>
        </SelectTrigger>
        <SelectContent position="popper" className="max-w-[calc(100vw-2rem)]">
          <SelectItem value={EMPTY_SECRET}>{t("workspaces:selectEnvironmentSecret")}</SelectItem>
          {hasMissingSecret && (
            <SelectItem value={binding.secret_id}>
              {t("workspaces:missingSecretReference")}
            </SelectItem>
          )}
          {options.map((secret) => (
            <SelectItem
              key={secret.id}
              value={secret.id}
              className="max-md:min-h-11 [@media(any-pointer:coarse)]:min-h-11"
            >
              <span className="min-w-0 whitespace-normal wrap-anywhere">
                {secretLabel(t, secret)}
              </span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <OrgSecretMetadata id={`repository-secret-policy-${index}`} secret={selected} />
    </div>
  );
}

function BindingRow({ binding, index, options, unavailable, onUpdate, onRemove }: BindingRowProps) {
  const { t } = useTranslation();
  return (
    <div
      className="grid min-w-0 items-start gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_auto]"
      data-testid={`repository-secret-binding-${index}`}
    >
      <Label
        htmlFor={`repository-secret-key-${index}`}
        className="text-xs sm:col-start-1 sm:row-start-1"
      >
        {t("workspaces:environmentSecretKey")}
      </Label>
      <Input
        id={`repository-secret-key-${index}`}
        value={binding.key}
        onChange={(event) => onUpdate(index, { key: event.target.value })}
        placeholder={t("workspaces:environmentSecretKeyPlaceholder")}
        className={settingsCredentialClassName("min-w-0 text-xs sm:col-start-1 sm:row-start-2")}
        data-testid={`repository-secret-key-${index}`}
      />
      <Label
        htmlFor={`repository-secret-value-${index}`}
        className="text-xs sm:col-start-2 sm:row-start-1"
      >
        {t("workspaces:environmentSecretValue")}
      </Label>
      <RepositorySecretSelect
        binding={binding}
        index={index}
        options={options}
        unavailable={unavailable}
        onChange={(secret_id) => onUpdate(index, { secret_id })}
      />
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="cursor-pointer justify-self-end sm:col-start-3 sm:row-start-2"
        onClick={() => onRemove(index)}
        aria-label={t("workspaces:removeEnvironmentSecret", { key: binding.key || index + 1 })}
        data-testid={`repository-secret-remove-${index}`}
      >
        <IconTrash className="h-4 w-4" />
      </Button>
    </div>
  );
}

type RepositorySecretBindingsProps = {
  repository: Repository;
  onUpdate: (repositoryId: string, updates: Partial<Repository>) => void;
};

export function RepositorySecretBindings({ repository, onUpdate }: RepositorySecretBindingsProps) {
  const { t } = useTranslation();
  const { items, loaded, failed } = useWorkspaceSecretOptions(repository.workspace_id);
  const bindings = repository.secret_bindings ?? [];

  const updateBinding = (index: number, patch: Partial<RepositorySecretBinding>) => {
    onUpdate(repository.id, {
      secret_bindings: bindings.map((binding, currentIndex) =>
        currentIndex === index ? { ...binding, ...patch } : binding,
      ),
    });
  };

  const removeBinding = (index: number) => {
    onUpdate(repository.id, {
      secret_bindings: bindings.filter((_, currentIndex) => currentIndex !== index),
    });
  };

  const addBinding = () => {
    onUpdate(repository.id, {
      secret_bindings: [...bindings, { key: "", secret_id: "" }],
    });
  };

  return (
    <div
      id="repository-secret-bindings"
      tabIndex={-1}
      className="space-y-3"
      data-testid="repository-secret-bindings"
    >
      <div>
        <div className="text-sm font-medium text-foreground">
          {t("workspaces:environmentSecrets")}
        </div>
        <p className="text-xs text-muted-foreground">
          {t("workspaces:environmentSecretsDescription")}
        </p>
      </div>
      {bindings.length === 0 ? (
        <p className="rounded-md border border-dashed border-border/70 p-3 text-xs text-muted-foreground">
          {t("workspaces:noEnvironmentSecrets")}
        </p>
      ) : (
        <div className="space-y-3" data-testid="repository-secret-binding-list">
          {bindings.map((binding, index) => (
            <BindingRow
              key={index}
              binding={binding}
              index={index}
              options={items}
              unavailable={!loaded || failed}
              onUpdate={updateBinding}
              onRemove={removeBinding}
            />
          ))}
        </div>
      )}
      {failed && (
        <p role="alert" className="text-xs text-destructive">
          {t("settings:orgSecretLoadFailed")}
        </p>
      )}
      {!loaded && <p className="text-xs text-muted-foreground">{t("settings:loadingSecrets")}</p>}
      {loaded && !failed && items.length === 0 && bindings.length > 0 && (
        <p className="text-xs text-muted-foreground">
          {t("workspaces:noAvailableEnvironmentSecrets")}
        </p>
      )}
      <Button
        type="button"
        variant="outline"
        className={settingsActionClassName("cursor-pointer")}
        onClick={addBinding}
        data-testid="repository-secret-add"
      >
        <IconPlus className="mr-1 h-4 w-4" />
        {t("workspaces:addEnvironmentSecret")}
      </Button>
    </div>
  );
}
