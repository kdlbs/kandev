"use client";

import { useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Checkbox } from "@kandev/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore } from "@/components/state-provider";
import type { OrgSecretAccessPolicy } from "@/lib/types/http-secrets";
import type { SecretFormState } from "./secret-form";
import { SettingsRow } from "./settings-group";
import { SecretsShareConfirmation } from "./secrets-share-confirmation";

export const orgPolicyKeys = {
  admins_only: "settings:orgSecretAdminsOnly",
  org: "settings:orgSecretMembers",
  selected_workspaces: "settings:orgSecretSelectedWorkspaces",
} as const;

export function OrgSecretFields({
  formState,
  onFormChange,
  canCreate,
  disabled,
}: {
  formState: SecretFormState;
  onFormChange: (patch: Partial<SecretFormState>) => void;
  canCreate: boolean;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const id = useId();
  const [pending, setPending] = useState<Partial<SecretFormState> | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const org = formState.ownerKind === "org";
  const policy = formState.accessPolicy ?? "admins_only";
  const selected = formState.allowedWorkspaceIds ?? [];
  const confirmExpansion = (patch: Partial<SecretFormState>, expands: boolean) => {
    if (expands) {
      if (document.activeElement instanceof HTMLButtonElement)
        trigger.current = document.activeElement;
      setPending(patch);
    } else onFormChange(patch);
  };
  if (!canCreate && !org) return null;
  return (
    <div className="min-w-0 space-y-3">
      {org && (
        <>
          <SettingsRow
            controlWrapperClassName="w-full md:w-1/2"
            label={t("settings:orgSecretAccess")}
            control={
              <Select
                value={policy}
                onValueChange={(value) =>
                  confirmExpansion(
                    {
                      accessPolicy: value as OrgSecretAccessPolicy,
                      allowedWorkspaceIds: value === "selected_workspaces" ? selected : [],
                    },
                    value !== "admins_only",
                  )
                }
              >
                <SelectTrigger
                  className="w-full"
                  ref={trigger}
                  aria-label={t("settings:orgSecretAccess")}
                  data-testid="secret-org-policy"
                  disabled={disabled}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(orgPolicyKeys).map(([value, key]) => (
                    <SelectItem key={value} value={value}>
                      {t(key)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            }
          />
          {policy === "selected_workspaces" && (
            <OrgWorkspaceChoices
              id={id}
              selected={selected}
              disabled={disabled}
              onChange={confirmExpansion}
            />
          )}
          <p className="text-xs text-muted-foreground">{t("settings:orgSecretExposure")}</p>
        </>
      )}
      <SecretsShareConfirmation
        open={pending !== null}
        org
        targetKey={id}
        triggerRef={trigger}
        onCancel={() => setPending(null)}
        onConfirm={() => {
          if (pending) onFormChange(pending);
          setPending(null);
        }}
      />
    </div>
  );
}

function OrgWorkspaceChoices({
  id,
  selected,
  disabled,
  onChange,
}: {
  id: string;
  selected: string[];
  disabled: boolean;
  onChange: (patch: Partial<SecretFormState>, expands: boolean) => void;
}) {
  const { t } = useTranslation();
  const workspaces = useAppStore((state) => state.workspaces.items);
  const [search, setSearch] = useState("");
  return (
    <fieldset className="min-w-0 space-y-2" disabled={disabled}>
      <legend className="text-sm font-medium">{t("settings:orgSecretAllowedWorkspaces")}</legend>
      <Input
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        aria-label={t("settings:orgSecretSearchWorkspaces")}
        placeholder={t("settings:orgSecretSearchWorkspaces")}
      />
      <div
        className="-m-0.5 p-0.5 max-h-48 overflow-y-auto overscroll-contain"
        data-testid="secret-org-workspaces"
      >
        {workspaces
          .filter((workspace) =>
            workspace.name.toLocaleLowerCase().includes(search.toLocaleLowerCase()),
          )
          .map((workspace) => (
            <Label
              key={workspace.id}
              className="flex min-w-0 min-h-7 items-center gap-2 max-md:min-h-11 [@media(any-pointer:coarse)]:min-h-11"
              htmlFor={`${id}-${workspace.id}`}
            >
              <Checkbox
                id={`${id}-${workspace.id}`}
                checked={selected.includes(workspace.id)}
                onCheckedChange={(checked) =>
                  onChange(
                    {
                      allowedWorkspaceIds: checked
                        ? [...selected, workspace.id]
                        : selected.filter((value) => value !== workspace.id),
                    },
                    Boolean(checked),
                  )
                }
              />
              <span className="min-w-0 truncate" title={workspace.name}>
                {workspace.name}
              </span>
            </Label>
          ))}
      </div>
      <p className="text-xs text-muted-foreground">{t("settings:orgSecretHiddenSelections")}</p>
    </fieldset>
  );
}

export function OrgOwnershipChoice({
  ownerKind,
  onChange,
  disabled,
}: {
  ownerKind: SecretFormState["ownerKind"];
  onChange: (patch: Partial<SecretFormState>) => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      controlWrapperClassName="w-full md:w-1/2"
      label={t("settings:secretOwnership")}
      control={
        <Select
          value={ownerKind}
          onValueChange={(value) =>
            onChange({
              ownerKind: value as "user" | "org",
              accessPolicy: "admins_only",
              allowedWorkspaceIds: [],
            })
          }
        >
          <SelectTrigger
            className="w-full"
            aria-label={t("settings:secretOwnership")}
            data-testid="secret-org-ownership"
            disabled={disabled}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="user">{t("settings:secretOwnerPersonal")}</SelectItem>
            <SelectItem value="org">{t("settings:orgSecretOwner")}</SelectItem>
          </SelectContent>
        </Select>
      }
    />
  );
}
