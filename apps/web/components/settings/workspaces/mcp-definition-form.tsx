"use client";

import { useEffect, useMemo, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Textarea } from "@kandev/ui/textarea";
import { IconArrowLeft, IconDeviceFloppy } from "@tabler/icons-react";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { SettingsFieldError } from "@/components/settings/settings-error";
import { MCPArgumentsField } from "./mcp-arguments-field";
import { MCPSecretFields, MCPValueFields } from "./mcp-config-fields";
import {
  mcpValueRows,
  mcpValueRecord,
  validMCPInputNames,
  type MCPValueRow,
} from "@/components/mcp/mcp-config-inputs";
import type {
  MCPDefinitionInput,
  MCPExecutionMode,
  MCPSecretBinding,
  MCPServerConfiguration,
  MCPServerDefinition,
  MCPTransport,
} from "@/lib/types/http-mcp";

type FormDraft = {
  runtimeName: string;
  displayName: string;
  description: string;
  mode: MCPExecutionMode;
  transport: MCPTransport;
  command: string;
  args: string[];
  url: string;
  packageName: string;
  packageVersion: string;
  configuration: MCPServerConfiguration;
  environment: MCPValueRow[];
  headers: MCPValueRow[];
  secretBindings: MCPSecretBinding[];
};

type MCPDefinitionFormProps = {
  workspaceId: string;
  readOnly?: boolean;
  server?: MCPServerDefinition | null;
  onSave: (payload: MCPDefinitionInput, server?: MCPServerDefinition) => Promise<void>;
  onClose: () => void;
};

// i18n-exempt: npm package-shaped example used as a form placeholder.
const MCP_RUNTIME_NAME_PLACEHOLDER = "@vendor/mcp-server";

function emptyDraft(): FormDraft {
  return {
    runtimeName: "",
    displayName: "",
    description: "",
    mode: "existing_executable",
    transport: "stdio",
    command: "",
    args: [],
    url: "",
    packageName: "",
    packageVersion: "",
    configuration: {},
    environment: [],
    headers: [],
    secretBindings: [],
  };
}

function cloneConfiguration(config: MCPServerConfiguration): MCPServerConfiguration {
  return {
    ...config,
    args: config.args ? [...config.args] : undefined,
    env: config.env ? { ...config.env } : undefined,
    headers: config.headers ? { ...config.headers } : undefined,
    options: config.options ? { ...config.options } : undefined,
    package_runtime_arguments: config.package_runtime_arguments
      ? [...config.package_runtime_arguments]
      : undefined,
    package_arguments: config.package_arguments ? [...config.package_arguments] : undefined,
  };
}

function draftFromServer(server?: MCPServerDefinition | null): FormDraft {
  if (!server) return emptyDraft();
  const config = server.configuration;
  return {
    runtimeName: server.runtime_name,
    displayName: server.display_name,
    description: server.description ?? "",
    mode: server.execution_mode,
    transport: server.transport,
    command: config?.command ?? "",
    args: [...(config?.args ?? [])],
    url: config?.url ?? "",
    packageName: config?.package_name ?? "",
    packageVersion: config?.package_version ?? "",
    configuration: cloneConfiguration(config),
    environment: mcpValueRows(config.env),
    headers: mcpValueRows(config.headers),
    secretBindings: [...(server.secret_bindings ?? [])],
  };
}

function toConfiguration(draft: FormDraft): MCPServerConfiguration {
  const configuration = {
    ...draft.configuration,
    env: mcpValueRecord(draft.environment, draft.mode === "remote" ? [] : draft.secretBindings),
    headers: mcpValueRecord(draft.headers, draft.mode === "remote" ? draft.secretBindings : []),
  };
  if (draft.mode === "remote") return { ...configuration, url: draft.url.trim() };
  if (draft.mode === "managed_package") {
    return {
      ...configuration,
      package_type: "npm",
      package_name: draft.packageName.trim(),
      package_version: draft.packageVersion.trim(),
    };
  }
  return {
    ...configuration,
    command: draft.command.trim(),
    args: [...draft.args],
  };
}

function toPayload(draft: FormDraft): MCPDefinitionInput {
  return {
    runtime_name: draft.runtimeName.trim(),
    display_name: draft.displayName.trim(),
    description: draft.description.trim(),
    execution_mode: draft.mode,
    transport: draft.mode === "remote" ? draft.transport : "stdio",
    configuration: toConfiguration(draft),
    secret_bindings: draft.secretBindings,
    source: "custom",
  };
}

type ValidationField = { elementId: string; message: string };

function mcpInputInvalidFields(draft: FormDraft, message: string): ValidationField[] {
  const values = draft.mode === "remote" ? draft.headers : draft.environment;
  const fields: ValidationField[] = [];
  values.forEach((row, index) => {
    if (!validMCPInputNames([row.name])) {
      fields.push({ elementId: `mcp-input-name-${index}`, message });
    }
  });
  draft.secretBindings.forEach((binding, index) => {
    if (!validMCPInputNames([binding.input_name])) {
      fields.push({ elementId: `mcp-secret-name-${index}`, message });
    }
    if (!binding.secret_id) {
      fields.push({ elementId: `mcp-secret-reference-${index}`, message });
    }
  });
  return fields;
}

function validateDraft(draft: FormDraft, t: (key: string) => string): ValidationField[] {
  const fields: ValidationField[] = [];
  if (!draft.runtimeName.trim()) {
    fields.push({ elementId: "mcp-runtime-name", message: t("settings:mcpRuntimeNameRequired") });
  }
  if (!draft.displayName.trim()) {
    fields.push({ elementId: "mcp-display-name", message: t("settings:mcpDisplayNameRequired") });
  }
  if (draft.mode === "remote" && !/^https?:\/\/[^\s]+$/i.test(draft.url.trim())) {
    fields.push({ elementId: "mcp-url", message: t("settings:mcpRemoteUrlRequired") });
  }
  if (draft.mode === "managed_package") {
    const packageMessage = t("settings:mcpPackageVersionRequired");
    if (!draft.packageName.trim()) {
      fields.push({ elementId: "mcp-package-name", message: packageMessage });
    }
    if (!draft.packageVersion.trim()) {
      fields.push({ elementId: "mcp-package-version", message: packageMessage });
    }
  }
  if (draft.mode === "existing_executable" && !draft.command.trim()) {
    fields.push({ elementId: "mcp-command", message: t("settings:mcpCommandRequired") });
  }
  fields.push(...mcpInputInvalidFields(draft, t("settings:mcpInputsInvalid")));
  return fields;
}

function transportForMode(mode: MCPExecutionMode, current: MCPTransport): MCPTransport {
  if (mode !== "remote") return "stdio";
  if (current === "sse" || current === "streamable_http") return current;
  return "streamable_http";
}

function FormField({
  id,
  label,
  value,
  onChange,
  placeholder,
  description,
  error,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  description?: string;
  error?: string;
}) {
  const errorId = `${id}-error`;
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        value={value}
        placeholder={placeholder}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? errorId : undefined}
        onChange={(event) => onChange(event.target.value)}
      />
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
      {description && <p className="text-xs text-muted-foreground">{description}</p>}
    </div>
  );
}

type FieldErrors = Record<string, string | undefined>;

function ModeFields({
  draft,
  setDraft,
  errors,
}: {
  draft: FormDraft;
  setDraft: (next: Partial<FormDraft>) => void;
  errors: FieldErrors;
}) {
  const { t } = useTranslation();
  if (draft.mode === "remote") {
    return (
      <>
        <div className="space-y-2">
          <Label htmlFor="mcp-transport">{t("settings:mcpTransport")}</Label>
          <Select
            value={draft.transport}
            onValueChange={(transport) => setDraft({ transport: transport as MCPTransport })}
          >
            <SelectTrigger id="mcp-transport" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="streamable_http">
                {t("settings:mcpTransportStreamable")}
              </SelectItem>
              <SelectItem value="sse">{t("settings:mcpTransportSse")}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <FormField
          id="mcp-url"
          label={t("settings:mcpRemoteUrl")}
          value={draft.url}
          onChange={(url) => setDraft({ url })}
          description={t("settings:mcpRemoteUrlHelp")}
          error={errors["mcp-url"]}
        />
      </>
    );
  }
  if (draft.mode === "managed_package") {
    return (
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField
          id="mcp-package-name"
          label={t("settings:mcpPackageName")}
          value={draft.packageName}
          onChange={(packageName) => setDraft({ packageName })}
          placeholder={MCP_RUNTIME_NAME_PLACEHOLDER}
          error={errors["mcp-package-name"]}
        />
        <FormField
          id="mcp-package-version"
          label={t("settings:mcpPackageVersion")}
          value={draft.packageVersion}
          onChange={(packageVersion) => setDraft({ packageVersion })}
          placeholder="1.2.3"
          description={t("settings:mcpPackageVersionHelp")}
          error={errors["mcp-package-version"]}
        />
      </div>
    );
  }
  return (
    <>
      <FormField
        id="mcp-command"
        label={t("settings:mcpExecutable")}
        value={draft.command}
        onChange={(command) => setDraft({ command })}
        placeholder="node"
        description={t("settings:mcpExecutableHelp")}
        error={errors["mcp-command"]}
      />
      <MCPArgumentsField values={draft.args} onChange={(args) => setDraft({ args })} />
    </>
  );
}

function MCPDefinitionFormHeader({
  server,
  saving,
  readOnly,
  onClose,
}: Pick<MCPDefinitionFormProps, "server" | "onClose" | "readOnly"> & { saving: boolean }) {
  const { t } = useTranslation();
  const title = server ? t("settings:editMcpServer") : t("settings:addMcpServer");
  return (
    <div className="flex items-center gap-2 border-b p-4">
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className={controlSizingClassName("icon", "cursor-pointer")}
        onClick={onClose}
        aria-label={t("settings:mcpBackToList")}
      >
        <IconArrowLeft className="size-4" />
      </Button>
      <div className="min-w-0">
        <h3 className="text-base font-semibold">{readOnly ? server?.display_name : title}</h3>
        <p className="text-xs text-muted-foreground">
          {readOnly ? t("settings:mcpReadOnlyDescription") : t("settings:mcpSaveWithSharedControl")}
        </p>
      </div>
      {saving && (
        <IconDeviceFloppy
          className="ml-auto size-4 animate-pulse"
          aria-label={t("settings:saving")}
        />
      )}
    </div>
  );
}

function MCPDefinitionFormBody({
  workspaceId,
  draft,
  setDraft,
  error,
  errors,
  readOnly,
}: {
  readOnly: boolean;
  workspaceId: string;
  draft: FormDraft;
  setDraft: (next: Partial<FormDraft>) => void;
  error: string | null;
  errors: FieldErrors;
}) {
  const { t } = useTranslation();
  const setMode = (mode: MCPExecutionMode) =>
    setDraft({
      mode,
      transport: transportForMode(mode, draft.transport),
    });
  return (
    <fieldset disabled={readOnly} className="min-h-0 min-w-0 flex-1 space-y-4 overflow-y-auto p-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField
          id="mcp-runtime-name"
          label={t("settings:mcpRuntimeName")}
          value={draft.runtimeName}
          onChange={(runtimeName) => setDraft({ runtimeName })}
          description={t("settings:mcpRuntimeNameHelp")}
          error={errors["mcp-runtime-name"]}
        />
        <FormField
          id="mcp-display-name"
          label={t("settings:mcpDisplayName")}
          value={draft.displayName}
          onChange={(displayName) => setDraft({ displayName })}
          error={errors["mcp-display-name"]}
        />
      </div>
      <div className="space-y-2">
        <Label htmlFor="mcp-description">{t("settings:mcpDescription")}</Label>
        <Textarea
          id="mcp-description"
          value={draft.description}
          onChange={(event) => setDraft({ description: event.target.value })}
          className="min-h-20"
        />
      </div>
      <div className="space-y-2">
        <Label htmlFor="mcp-execution-mode">{t("settings:mcpSetupMode")}</Label>
        <Select value={draft.mode} onValueChange={(mode) => setMode(mode as MCPExecutionMode)}>
          <SelectTrigger id="mcp-execution-mode" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="remote">{t("settings:mcpModeRemote")}</SelectItem>
            <SelectItem value="managed_package">{t("settings:mcpModeManagedPackage")}</SelectItem>
            <SelectItem value="existing_executable">
              {t("settings:mcpModeExistingExecutable")}
            </SelectItem>
          </SelectContent>
        </Select>
        <p className="text-xs text-muted-foreground">{t(`settings:mcpModeHelp_${draft.mode}`)}</p>
      </div>
      <ModeFields draft={draft} setDraft={setDraft} errors={errors} />
      <MCPValueFields
        title={t(draft.mode === "remote" ? "settings:mcpHeaders" : "settings:mcpEnvironment")}
        values={draft.mode === "remote" ? draft.headers : draft.environment}
        onChange={(values) =>
          setDraft(draft.mode === "remote" ? { headers: values } : { environment: values })
        }
      />
      <MCPSecretFields
        workspaceId={workspaceId}
        bindings={draft.secretBindings}
        onChange={(secretBindings) => setDraft({ secretBindings })}
      />
      {error && (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      )}
    </fieldset>
  );
}

export function MCPDefinitionForm({
  workspaceId,
  readOnly = false,
  server,
  onSave,
  onClose,
}: MCPDefinitionFormProps) {
  const { t } = useTranslation();
  const initial = useMemo(() => draftFromServer(server), [server]);
  const [draft, setDraftState] = useState<FormDraft>(initial);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const isDirty = JSON.stringify(draft) !== JSON.stringify(initial);
  const validationFields = validateDraft(draft, t);
  const validationError = validationFields[0]?.message ?? null;
  // An untouched form shows no errors yet.
  const fieldErrors = Object.fromEntries(
    (isDirty ? validationFields : []).map((field) => [field.elementId, field.message]),
  );
  const setDraft = (next: Partial<FormDraft>) =>
    setDraftState((current) => ({ ...current, ...next }));

  useEffect(() => setDraftState(initial), [initial]);

  const save = async () => {
    if (validationError) {
      setError(validationError);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await onSave(toPayload(draft), server ?? undefined);
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 403) {
        const denied = new Error(t("settings:mcpReadOnlyDescription"), { cause });
        setError(denied.message);
        throw denied;
      }
      setError(cause instanceof Error ? cause.message : t("settings:mcpSaveFailed"));
      throw cause;
    } finally {
      setSaving(false);
    }
  };

  useSettingsSaveContributor({
    ownsSaveError: true,
    id: `workspace-mcp-definition:${workspaceId}:${server?.id ?? "new"}`,
    revision: JSON.stringify(draft),
    isDirty,
    canSave: !readOnly && validationFields.length === 0 && !saving,
    invalidFields: readOnly ? undefined : validationFields,
    save,
    discard: () => {
      setDraftState(initial);
      setError(null);
      onClose();
    },
  });

  return (
    <section
      className="flex min-h-[calc(100dvh-15rem)] min-w-0 flex-col rounded-lg border bg-card"
      data-testid="mcp-definition-form"
    >
      <MCPDefinitionFormHeader
        server={server}
        saving={saving}
        readOnly={readOnly}
        onClose={onClose}
      />
      <MCPDefinitionFormBody
        readOnly={readOnly}
        workspaceId={workspaceId}
        draft={draft}
        setDraft={setDraft}
        error={error}
        errors={fieldErrors}
      />
    </section>
  );
}
