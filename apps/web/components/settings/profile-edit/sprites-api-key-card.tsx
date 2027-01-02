"use client";

import { useState, useCallback } from "react";
import {
  IconTestPipe,
  IconLoader2,
  IconCheck,
  IconX,
  IconSparkles,
  IconCircleDashed,
} from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { testSpritesConnection } from "@/lib/api/domains/sprites-api";
import { useSprites } from "@/hooks/domains/settings/use-sprites";
import { InlineSecretSelect } from "@/components/settings/profile-edit/inline-secret-select";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { SpritesTestResult, SpritesTestStep } from "@/lib/types/http-sprites";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { useTranslation } from "react-i18next";

type SpritesApiKeyCardProps = {
  secretId: string | null;
  baselineSecretId?: string | null;
  onSecretIdChange: (id: string | null) => void;
  secrets: SecretListItem[];
};

export function useSpritesConnectionTest(secretId: string | null) {
  const { t } = useTranslation();
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<SpritesTestResult | null>(null);

  const handleTest = useCallback(async () => {
    if (!secretId) return;
    setTesting(true);
    setTestResult(null);
    try {
      const result = await testSpritesConnection(secretId);
      setTestResult(result);
    } catch {
      setTestResult({
        success: false,
        steps: [],
        total_duration_ms: 0,
        sprite_name: "",
        error: t("executors:failedToConnectToBackend"),
      });
    } finally {
      setTesting(false);
    }
  }, [secretId, t]);

  return { testing, testResult, handleTest };
}

export function SpritesApiKeyCard({
  secretId,
  baselineSecretId,
  onSecretIdChange,
  secrets,
}: SpritesApiKeyCardProps) {
  const { t } = useTranslation();
  const { status, loadFailed } = useSprites(secretId ?? undefined);
  const { testing, testResult, handleTest } = useSpritesConnectionTest(secretId);
  const isDirty = baselineSecretId !== undefined && secretId !== baselineSecretId;
  return (
    <SettingsCard isDirty={isDirty}>
      <SettingsCardHeader
        title={
          <span className="flex items-center gap-2">
            <IconSparkles className="h-5 w-5" />
            {t("executors:apiKey")}
          </span>
        }
        description={t("executors:selectTheSecretContainingYourSprites")}
        actions={<ConnectionBadge secretId={secretId} status={status} loadFailed={loadFailed} />}
      />
      <CardContent className="space-y-4">
        <InlineSecretSelect
          secretId={secretId}
          onSecretIdChange={onSecretIdChange}
          secrets={secrets}
          label={t("executors:secret")}
          triggerId="profile-sprites-api-key"
          isDirty={isDirty}
        />
        {secretId && (
          <ConnectionDetails
            status={status}
            loadFailed={loadFailed}
            testing={testing}
            testResult={testResult}
            onTest={handleTest}
          />
        )}
      </CardContent>
    </SettingsCard>
  );
}

function ConnectionBadge({
  secretId,
  status,
  loadFailed,
}: {
  secretId: string | null;
  loadFailed: boolean;
  status: ReturnType<typeof useSprites>["status"];
}) {
  const { t } = useTranslation();
  if (!secretId) {
    return <Badge variant="secondary">{t("executors:notConfigured")}</Badge>;
  }
  if (status?.connected) {
    return (
      <Badge variant="default" className="bg-green-600">
        {t("executors:connected")}
      </Badge>
    );
  }
  if (status?.token_configured || loadFailed) {
    return <Badge variant="destructive">{t("executors:disconnected")}</Badge>;
  }
  return <Badge variant="secondary">{t("executors:checking")}</Badge>;
}

function ConnectionDetails({
  status,
  loadFailed,
  testing,
  testResult,
  onTest,
}: {
  status: ReturnType<typeof useSprites>["status"];
  loadFailed: boolean;
  testing: boolean;
  testResult: SpritesTestResult | null;
  onTest: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <ConnectionStatusText status={status} loadFailed={loadFailed} />
      <Button
        variant="outline"
        size="sm"
        onClick={onTest}
        disabled={testing}
        className="cursor-pointer"
      >
        {testing ? (
          <IconLoader2 className="mr-1.5 h-4 w-4 animate-spin" />
        ) : (
          <IconTestPipe className="mr-1.5 h-4 w-4" />
        )}
        {t("executors:testConnection")}
      </Button>
      {testResult && <TestResultDisplay result={testResult} />}
    </>
  );
}

function ConnectionStatusText({
  status,
  loadFailed,
}: {
  status: ReturnType<typeof useSprites>["status"];
  loadFailed: boolean;
}) {
  const { t } = useTranslation();
  if (status?.connected) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("executors:connectedActiveSprites", { count: status.instance_count })}
      </p>
    );
  }
  if (status?.token_configured || loadFailed) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("executors:tokenConfiguredButUnableToConnect")}
      </p>
    );
  }
  return <p className="text-sm text-muted-foreground">{t("executors:verifyingConnection")}</p>;
}

export function TestResultDisplay({
  result,
  namespace = "executors",
}: {
  result: SpritesTestResult;
  namespace?: "executors" | "settings";
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2 rounded-md border p-3" data-testid="sprites-test-result">
      <div className="flex items-center gap-2 text-sm font-medium">
        {result.success ? (
          <IconCheck className="h-4 w-4 text-green-600" />
        ) : (
          <IconX className="h-4 w-4 text-red-600" />
        )}
        {result.success
          ? t(`${namespace}:connectionTestPassed`)
          : t(`${namespace}:connectionTestFailed`)}
        <span className="text-muted-foreground font-normal">({result.total_duration_ms}ms)</span>
      </div>
      {result.steps.map((step: SpritesTestStep) => (
        <StepRow key={step.id} step={step} />
      ))}
      {result.error && !result.steps.some((s) => s.error) && (
        <p className="text-sm text-red-600">{result.error}</p>
      )}
    </div>
  );
}

function StepRow({ step }: { step: SpritesTestStep }) {
  const { t } = useTranslation();
  const stepKey: Record<string, string> = {
    token: "spritesTestStepToken",
    list: "spritesTestStepList",
    create: "spritesTestStepCreate",
    command: "spritesTestStepCommand",
    delete: "spritesTestStepDelete",
  };
  return (
    <div className="flex min-w-0 items-start gap-2 pl-2 text-sm">
      <TestStepIcon step={step} />
      <span className="min-w-0 flex-1">
        <span>{t(`executors:${stepKey[step.id] ?? "spritesTestStepUnknown"}`)}</span>
        <span className="ml-1 text-muted-foreground">({step.duration_ms}ms)</span>
        {step.error && (
          <span className="mt-0.5 block [overflow-wrap:anywhere] text-red-600">{step.error}</span>
        )}
      </span>
    </div>
  );
}

function TestStepIcon({ step }: { step: SpritesTestStep }) {
  if (step.state === "running") {
    return <IconLoader2 className="mt-1 h-3 w-3 shrink-0 animate-spin text-muted-foreground" />;
  }
  if (step.state === "skipped") {
    return <IconCircleDashed className="mt-1 h-3 w-3 shrink-0 text-muted-foreground" />;
  }
  if (step.success) return <IconCheck className="h-3 w-3 shrink-0 text-green-600" />;
  return <IconX className="h-3 w-3 shrink-0 text-red-600" />;
}
