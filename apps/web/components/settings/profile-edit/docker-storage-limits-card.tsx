"use client";

import { CardContent } from "@kandev/ui/card";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { useTranslation } from "react-i18next";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { dockerStorageFieldErrors } from "./docker-storage-validation";

type DockerStorageLimitsCardProps = {
  dockerMemoryLimit: string;
  setDockerMemoryLimit: (value: string) => void;
  baselineDockerMemoryLimit: string;
  dockerTmpSize: string;
  setDockerTmpSize: (value: string) => void;
  baselineDockerTmpSize: string;
  dockerLogMaxSize: string;
  setDockerLogMaxSize: (value: string) => void;
  baselineDockerLogMaxSize: string;
  dockerLogMaxFiles: string;
  setDockerLogMaxFiles: (value: string) => void;
  baselineDockerLogMaxFiles: string;
};

export function DockerStorageLimitsCard({
  dockerMemoryLimit,
  setDockerMemoryLimit,
  baselineDockerMemoryLimit,
  dockerTmpSize,
  setDockerTmpSize,
  baselineDockerTmpSize,
  dockerLogMaxSize,
  setDockerLogMaxSize,
  baselineDockerLogMaxSize,
  dockerLogMaxFiles,
  setDockerLogMaxFiles,
  baselineDockerLogMaxFiles,
}: DockerStorageLimitsCardProps) {
  const { t } = useTranslation();
  const isDirty =
    dockerMemoryLimit !== baselineDockerMemoryLimit ||
    dockerTmpSize !== baselineDockerTmpSize ||
    dockerLogMaxSize !== baselineDockerLogMaxSize ||
    dockerLogMaxFiles !== baselineDockerLogMaxFiles;
  const errors = dockerStorageFieldErrors({
    dockerMemoryLimit,
    dockerTmpSize,
    dockerLogMaxSize,
    dockerLogMaxFiles,
  });
  const sizeError = (invalid: boolean, example: string) =>
    invalid ? t("executors:dockerSizeError", { example }) : undefined;

  return (
    <SettingsCard isDirty={isDirty}>
      <SettingsCardHeader
        title={t("executors:dockerStorageLimitsTitle")}
        description={t("executors:dockerStorageLimitsDescription")}
      />
      <CardContent className="space-y-4">
        <StorageLimitField
          id="docker-memory-limit"
          label={t("executors:dockerMemoryLimitLabel")}
          placeholder={t("executors:dockerMemoryLimitPlaceholder")}
          hint={t("executors:dockerMemoryLimitHint")}
          error={sizeError(errors.dockerMemoryLimit, "10g")}
          value={dockerMemoryLimit}
          onChange={setDockerMemoryLimit}
        />
        <StorageLimitField
          id="docker-tmp-size"
          label={t("executors:dockerTmpSizeLabel")}
          placeholder={t("executors:dockerTmpSizePlaceholder")}
          hint={t("executors:dockerTmpSizeHint")}
          error={sizeError(errors.dockerTmpSize, "2g")}
          value={dockerTmpSize}
          onChange={setDockerTmpSize}
        />
        <StorageLimitField
          id="docker-log-max-size"
          label={t("executors:dockerLogMaxSizeLabel")}
          placeholder={t("executors:dockerLogMaxSizePlaceholder")}
          hint={t("executors:dockerLogMaxSizeHint")}
          error={sizeError(errors.dockerLogMaxSize, "100m")}
          value={dockerLogMaxSize}
          onChange={setDockerLogMaxSize}
        />
        <StorageLimitField
          id="docker-log-max-files"
          label={t("executors:dockerLogMaxFilesLabel")}
          placeholder={t("executors:dockerLogMaxFilesPlaceholder")}
          hint={t("executors:dockerLogMaxFilesHint")}
          error={errors.dockerLogMaxFiles ? t("executors:dockerFileCountError") : undefined}
          value={dockerLogMaxFiles}
          onChange={setDockerLogMaxFiles}
        />
      </CardContent>
    </SettingsCard>
  );
}

function StorageLimitField({
  id,
  label,
  placeholder,
  hint,
  error,
  value,
  onChange,
}: {
  id: string;
  label: string;
  placeholder: string;
  hint: string;
  error?: string;
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <div className="grid gap-2 md:grid-cols-[minmax(12rem,1fr)_minmax(0,2fr)] md:items-start">
      <Label htmlFor={id} className="md:pt-2">
        {label}
      </Label>
      <div className="space-y-1">
        <Input
          id={id}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          placeholder={placeholder}
          aria-invalid={Boolean(error)}
          aria-describedby={`${id}-help`}
          className="font-mono"
        />
        <p
          id={`${id}-help`}
          className={error ? "text-xs text-destructive" : "text-xs text-muted-foreground"}
        >
          {error ?? hint}
        </p>
      </div>
    </div>
  );
}
