"use client";

import { SettingsFieldError } from "@/components/settings/settings-error";
import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Textarea } from "@kandev/ui/textarea";
import { SettingsField } from "./settings-field";
import { settingsControlClassName, settingsCredentialClassName } from "./settings-control";
import {
  getKubernetesWorkloadValidationError,
  type KubernetesProfileConfigForm,
  type KubernetesSandboxSource,
  type KubernetesWorkloadType,
} from "./kubernetes-config";
import { PROFILE_ERROR_KEYS } from "./kubernetes-validation";

const OPTION_TOUCH_SIZE = "max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]";

type WorkloadFieldsProps = {
  form: KubernetesProfileConfigForm;
  onChange: (form: KubernetesProfileConfigForm) => void;
  readOnly: boolean;
};

export function KubernetesWorkloadTypeField({ form, onChange, readOnly }: WorkloadFieldsProps) {
  const { t } = useTranslation();
  return (
    <SettingsField
      label={t("executors:kubernetesWorkloadType")}
      labelProps={{ htmlFor: "kubernetes-workload-type" }}
    >
      <Select
        disabled={readOnly}
        value={form.workloadType}
        onValueChange={(value) =>
          onChange({ ...form, workloadType: value as KubernetesWorkloadType })
        }
      >
        <SelectTrigger id="kubernetes-workload-type" className={settingsControlClassName("w-full")}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent className="overscroll-contain">
          <SelectItem value="pod" className={OPTION_TOUCH_SIZE}>
            {t("executors:kubernetesPod")}
          </SelectItem>
          <SelectItem value="sandbox" className={OPTION_TOUCH_SIZE}>
            {t("executors:kubernetesSandbox")}
          </SelectItem>
        </SelectContent>
      </Select>
    </SettingsField>
  );
}

export function KubernetesSandboxSourceField({ form, onChange, readOnly }: WorkloadFieldsProps) {
  const { t } = useTranslation();
  return (
    <SettingsField
      label={t("executors:kubernetesSandboxSource")}
      labelProps={{ htmlFor: "kubernetes-sandbox-source" }}
    >
      <Select
        disabled={readOnly}
        value={form.sandboxSource}
        onValueChange={(value) =>
          onChange({ ...form, sandboxSource: value as KubernetesSandboxSource })
        }
      >
        <SelectTrigger
          id="kubernetes-sandbox-source"
          className={settingsControlClassName("w-full")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent className="overscroll-contain">
          <SelectItem value="inline" className={OPTION_TOUCH_SIZE}>
            {t("executors:kubernetesSandboxInline")}
          </SelectItem>
          <SelectItem value="template" className={OPTION_TOUCH_SIZE}>
            {t("executors:kubernetesSandboxTemplate")}
          </SelectItem>
          <SelectItem value="warm_pool" className={OPTION_TOUCH_SIZE}>
            {t("executors:kubernetesSandboxWarmPool")}
          </SelectItem>
        </SelectContent>
      </Select>
    </SettingsField>
  );
}

export function KubernetesSandboxSourceValue({ form, onChange, readOnly }: WorkloadFieldsProps) {
  const { t } = useTranslation();
  const error = readOnly ? null : getKubernetesWorkloadValidationError(form);
  const fieldProps = {
    id: "kubernetes-sandbox-source-value",
    disabled: readOnly,
    "aria-invalid": Boolean(error),
    "aria-describedby": error ? "kubernetes-sandbox-source-error" : undefined,
  };
  const isWarmPool = form.sandboxSource === "warm_pool";
  const field = isWarmPool ? "sandboxWarmPoolName" : "sandboxTemplateName";
  const isInline = form.sandboxSource === "inline";
  const referenceLabel = isWarmPool
    ? t("executors:kubernetesSandboxWarmPool")
    : t("executors:kubernetesSandboxTemplate");
  return (
    <SettingsField
      className="min-w-0 md:col-span-2"
      label={isInline ? t("executors:kubernetesSandboxManifest") : referenceLabel}
      labelProps={{ htmlFor: fieldProps.id }}
      helper={t(
        isInline
          ? "executors:kubernetesSandboxManifestHelp"
          : "executors:kubernetesSandboxReferenceHelp",
      )}
    >
      {isInline ? (
        <Textarea
          {...fieldProps}
          value={form.sandboxManifestYaml}
          onChange={(event) => onChange({ ...form, sandboxManifestYaml: event.target.value })}
          spellCheck={false}
          wrap="off"
          className="field-sizing-fixed min-h-36 w-full resize-y font-mono text-base md:text-xs"
        />
      ) : (
        <Input
          {...fieldProps}
          value={form[field]}
          onChange={(event) => onChange({ ...form, [field]: event.target.value })}
          className={settingsCredentialClassName()}
        />
      )}
      {error && (
        <SettingsFieldError id="kubernetes-sandbox-source-error">
          {t(PROFILE_ERROR_KEYS[error])}
        </SettingsFieldError>
      )}
    </SettingsField>
  );
}
