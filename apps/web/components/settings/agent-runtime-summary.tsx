"use client";

import { useTranslation } from "react-i18next";
import type { AgentUpdateStatus } from "@/lib/api";
import type { AgentDiscovery, AntigravityRuntimeVariant, RuntimeUpdate } from "@/lib/types/http";
import { presentAgentRuntimeIdentity } from "@/lib/agent-runtime-identity";
import { presentHostCLIVersion } from "@/lib/agent-host-cli";
import { AntigravityRuntimeLabel } from "./antigravity-runtime-label";

export function AgentRuntimeSummary({
  agent,
  displayName,
  runtime,
  status,
  runtimeVariant,
}: {
  agent: AgentDiscovery;
  displayName: string;
  runtime?: RuntimeUpdate;
  status?: AgentUpdateStatus;
  runtimeVariant?: AntigravityRuntimeVariant;
}) {
  const { t } = useTranslation();
  const identity = presentAgentRuntimeIdentity(agent.name, runtime, status);
  const labels = {
    managed: t("agents:sessionRuntimeManaged"),
    native: t("agents:sessionRuntimeNative"),
    harness: t("agents:sessionRuntimeHarness"),
    custom: t("agents:sessionRuntimeCustom"),
    unknown: t("agents:sessionRuntimeUnknown"),
  };
  const managedBridge = identity.kind === "managed" && agent.name === "codex-acp";
  return (
    <div className="min-w-0 space-y-1 text-xs text-muted-foreground">
      <div data-testid={`session-runtime-${agent.name}`}>
        {managedBridge ? (
          <ManagedBridgeIdentity version={identity.version} />
        ) : (
          <>
            <p>{labels[identity.kind]}</p>
            {identity.kind === "managed" && (
              <p className="break-all" data-testid={`session-runtime-package-${agent.name}`}>
                {t("agents:sessionRuntimePackage", {
                  package: identity.package,
                  version: identity.version || t("agents:sessionRuntimeVersionUnknown"),
                })}
              </p>
            )}
          </>
        )}
        {agent.name === "antigravity-acp" && <AntigravityRuntimeLabel variant={runtimeVariant} />}
        {agent.name === "antigravity-acp" && runtimeVariant !== "cli" && (
          <a
            href="https://antigravity.google/docs/cli"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-11 items-center text-primary underline underline-offset-4"
            data-testid="antigravity-cli-setup-guide"
          >
            {t("agents:antigravityCLISetupGuide")}
          </a>
        )}
        <p>{t("agents:sessionRuntimeNewSessions")}</p>
      </div>
      <AgentCLIDiagnostics
        agent={agent}
        displayName={displayName}
        packageName={managedBridge ? identity.package : undefined}
      />
    </div>
  );
}

function ManagedBridgeIdentity({ version }: { version?: string }) {
  const { t } = useTranslation();
  return (
    <p className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <span>
        {t("agents:sessionRuntimeAcpBridgeVersion", {
          version: version || t("agents:sessionRuntimeVersionUnknown"),
        })}
      </span>
      <span>{t("agents:runtimeManaged")}</span>
    </p>
  );
}

function AgentCLIDiagnostics({
  agent,
  displayName,
  packageName,
}: {
  agent: AgentDiscovery;
  displayName: string;
  packageName?: string;
}) {
  const { t } = useTranslation();
  const version = presentHostCLIVersion(agent);
  if (!agent.matched_path && !version && !packageName) return null;
  return (
    <details data-testid={`agent-diagnostics-${agent.name}`}>
      <summary className="min-h-11 cursor-pointer content-center md:min-h-7 [@media(pointer:coarse)]:min-h-11">
        {t("agents:runtimeDiagnostics")}
      </summary>
      <div className="space-y-1 break-all pb-1">
        {packageName && (
          <p data-testid={`session-runtime-package-${agent.name}`}>
            {t("agents:sessionRuntimePackageValue", { package: packageName })}
          </p>
        )}
        {agent.matched_path && (
          <p>{t("agents:runtimeDetectedLocalCLI", { path: agent.matched_path })}</p>
        )}
        {version && (
          <p data-testid={`cli-version-${agent.name}`}>
            {version.kind === "known"
              ? t("agents:runtimeLocalCLIVersion", { name: displayName, version: version.version })
              : t("agents:runtimeLocalCLIVersionUnknown", {
                  name: displayName,
                  reason: version.reason,
                })}
          </p>
        )}
      </div>
    </details>
  );
}
