"use client";

import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";
import type { SecretListItem } from "@/lib/types/http-secrets";

export function SecretChoice({
  secrets,
  loading,
  error,
  value,
  onChange,
}: {
  secrets: SecretListItem[];
  loading: boolean;
  error: boolean;
  value: string;
  onChange: (secretId: string) => void;
}) {
  const { t } = useTranslation();
  if (loading) {
    return (
      <p className="flex items-center gap-2 text-sm text-muted-foreground">
        <IconLoader2 className="size-4 animate-spin" />
        {t("executors:llmProxyLoadingSecrets")}
      </p>
    );
  }
  if (error) {
    return <p className="text-sm text-destructive">{t("executors:llmProxySecretsUnavailable")}</p>;
  }
  if (secrets.length === 0) {
    return <p className="text-sm text-muted-foreground">{t("executors:llmProxyNoSecrets")}</p>;
  }
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger
        aria-label={t("executors:llmProxySecret")}
        className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      >
        <SelectValue placeholder={t("executors:llmProxySelectSecret")} />
      </SelectTrigger>
      <SelectContent>
        {value && !secrets.some((secret) => secret.id === value) && (
          <SelectItem
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            value={value}
            disabled
          >
            {t("executors:llmProxySecretUnavailable")}
          </SelectItem>
        )}
        {secrets.map((secret) => (
          <SelectItem
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            key={secret.id}
            value={secret.id}
          >
            {secret.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function HandleChoice({
  authEnabled,
  loading,
  loaded,
  error,
  handles,
  value,
  onChange,
  onRetry,
}: {
  authEnabled: boolean;
  loading: boolean;
  loaded: boolean;
  error: string | null;
  handles: LLMProxySecretHandle[];
  value: string;
  onChange: (handleId: string) => void;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (!authEnabled) {
    return <p className="text-sm text-muted-foreground">{t("executors:llmProxyAuthRequired")}</p>;
  }
  if (loading) {
    return (
      <p className="flex items-center gap-2 text-sm text-muted-foreground">
        <IconLoader2 className="size-4 animate-spin" />
        {t("executors:llmProxyLoadingHandles")}
      </p>
    );
  }
  if (error) {
    return (
      <div className="space-y-1">
        <p className="text-sm text-destructive">{t("executors:llmProxyHandlesUnavailable")}</p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={onRetry}
        >
          {t("executors:llmProxyRetry")}
        </Button>
      </div>
    );
  }
  if (loaded && handles.length === 0) {
    return <p className="text-sm text-muted-foreground">{t("executors:llmProxyNoHandles")}</p>;
  }
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger
        aria-label={t("executors:llmProxyHandle")}
        className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      >
        <SelectValue placeholder={t("executors:llmProxySelectHandle")} />
      </SelectTrigger>
      <SelectContent>
        {value && !handles.some((handle) => handle.id === value) && (
          <SelectItem
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            value={value}
            disabled
          >
            {t("executors:llmProxyHandleUnavailable")}
          </SelectItem>
        )}
        {handles.map((handle) => (
          <SelectItem
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            key={handle.id}
            value={handle.id}
          >
            {handle.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
