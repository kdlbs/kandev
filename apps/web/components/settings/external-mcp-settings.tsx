"use client";

import { useMemo, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { IconCheck, IconClipboard, IconPlugConnected } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/standalone";
import { getBackendConfig } from "@/lib/config";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import {
  buildAuggieCliCommand,
  buildAuggieConfig,
  buildClaudeCodeCliCommand,
  buildClaudeCodeConfig,
  buildCodexCliCommand,
  buildCodexConfig,
  buildCopilotCliConfig,
  buildCursorConfig,
  buildOpenCodeConfig,
} from "@/lib/settings/external-mcp-snippets";
import { EXTERNAL_MCP_TOOL_GROUPS, countExternalMcpTools } from "@/lib/settings/external-mcp-tools";

/**
 * One row per external agent. `title` is a product name and every `path` is a
 * config filename the user must find on disk, so both stay English in every
 * locale; the surrounding sentence interpolates them.
 */
// i18n-exempt: third-party product names.
const SNIPPET_AGENTS: Array<{
  id: string;
  title: string;
  build: (streamableUrl: string) => string;
  path?: string;
  subtitleKey?: string;
  subtitleValues?: Record<string, string>;
  buildCli?: (streamableUrl: string) => string;
  cliTarget?: string;
}> = [
  {
    id: "claude-code",
    title: "Claude Code",
    path: "~/.claude.json",
    build: buildClaudeCodeConfig,
    buildCli: buildClaudeCodeCliCommand,
    cliTarget: "~/.claude.json",
  },
  { id: "cursor", title: "Cursor", path: "~/.cursor/mcp.json", build: buildCursorConfig },
  {
    id: "codex",
    title: "Codex",
    path: "~/.codex/config.toml",
    build: buildCodexConfig,
    buildCli: buildCodexCliCommand,
    cliTarget: "~/.codex/config.toml",
  },
  {
    id: "auggie",
    title: "Auggie CLI",
    path: "~/.augment/settings.json",
    build: buildAuggieConfig,
    buildCli: buildAuggieCliCommand,
    cliTarget: "settings.json",
  },
  {
    id: "opencode",
    title: "OpenCode",
    subtitleKey: "settings:externalMcpOpenCodePaths",
    subtitleValues: {
      projectPath: "opencode.json",
      globalPath: "~/.config/opencode/opencode.json",
    },
    build: buildOpenCodeConfig,
  },
  {
    id: "copilot-cli",
    title: "GitHub Copilot CLI",
    path: "~/.copilot/mcp-config.json",
    build: buildCopilotCliConfig,
  },
];

function useCopyFeedback() {
  const [copied, setCopied] = useState<string | null>(null);
  const copy = (text: string) => {
    void copyToClipboard(text).then((success) => {
      if (!success) return;
      setCopied(text);
      setTimeout(() => setCopied(null), 2000);
    });
  };
  return { copied, copy };
}

export function ExternalMcpSettings() {
  const { t } = useTranslation();
  const baseUrl = useMemo(() => getBackendConfig().apiBaseUrl.replace(/\/$/, ""), []);
  const { copied, copy } = useCopyFeedback();
  const streamableUrl = `${baseUrl}/mcp`;
  return (
    <div className="space-y-6">
      <SettingsPageHeader
        title={t("common:externalMcp")}
        description={
          <>
            <Trans i18nKey="settings:externalMcpIntro">
              Use this if you want to manage Kandev from coding agents that run{" "}
              <strong>outside</strong> Kandev (e.g. Claude Code, Cursor, or Codex on your host), or
              from <strong>passthrough agents</strong> running inside Kandev.
            </Trans>{" "}
            {t("settings:externalMcpIntroPassthrough")}
          </>
        }
      />
      <EndpointsGroup
        streamableUrl={streamableUrl}
        sseUrl={`${baseUrl}/mcp/sse`}
        copied={copied}
        onCopy={copy}
      />
      <AgentSnippetGroup streamableUrl={streamableUrl} copied={copied} onCopy={copy} />
      <ToolsGroup />
    </div>
  );
}

function EndpointsGroup({
  streamableUrl,
  sseUrl,
  copied,
  onCopy,
}: {
  streamableUrl: string;
  sseUrl: string;
  copied: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsGroup
      discoveryTargetId={SETTINGS_TARGETS.externalMcpEndpoints}
      title={
        <span className="flex items-center gap-2">
          <IconPlugConnected className="size-4 text-muted-foreground" aria-hidden="true" />
          {t("settings:externalMcpEndpoints")}
        </span>
      }
      description={t("settings:externalMcpEndpointsDescription", { localhostHost: "localhost" })}
    >
      <EndpointRow
        title={t("settings:externalMcpStreamableHttp")}
        hint={t("settings:externalMcpStreamableHttpHint")}
        url={streamableUrl}
        copied={copied}
        onCopy={onCopy}
      />
      <EndpointRow
        title={t("settings:externalMcpSse")}
        hint={t("settings:externalMcpSseHint")}
        url={sseUrl}
        copied={copied}
        onCopy={onCopy}
      />
    </SettingsGroup>
  );
}

function EndpointRow({
  title,
  hint,
  url,
  copied,
  onCopy,
}: {
  title: string;
  hint: string;
  url: string;
  copied: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  const isCopied = copied === url;
  return (
    <div className="space-y-2 py-3" data-settings-row="true">
      <div className="space-y-1">
        <p className="text-sm font-medium text-foreground">{title}</p>
        <p className="text-xs text-muted-foreground">{hint}</p>
      </div>
      <div className="flex min-w-0 items-center gap-1 rounded-md bg-muted px-2 py-1.5 font-mono text-xs">
        <code className="min-w-0 flex-1 truncate">{url}</code>
        <Button
          variant="ghost"
          size="icon"
          className="shrink-0 cursor-pointer"
          aria-label={isCopied ? t("settings:externalMcpCopied") : t("settings:externalMcpCopyUrl")}
          onClick={() => onCopy(url)}
        >
          {isCopied ? (
            <IconCheck className="size-3.5 text-green-500" />
          ) : (
            <IconClipboard className="size-3.5 text-muted-foreground" />
          )}
        </Button>
      </div>
    </div>
  );
}

function AgentSnippetGroup({
  streamableUrl,
  copied,
  onCopy,
}: {
  streamableUrl: string;
  copied: string | null;
  onCopy: (text: string) => void;
}) {
  const { t } = useTranslation();
  const [agentId, setAgentId] = useState(SNIPPET_AGENTS[0].id);
  const agent = SNIPPET_AGENTS.find((item) => item.id === agentId) ?? SNIPPET_AGENTS[0];
  const subtitle = agentSubtitle(agent, t);
  return (
    <SettingsGroup
      discoveryTargetId={SETTINGS_TARGETS.externalMcpSnippets}
      title={t("settings:externalMcpSnippets")}
      description={t("settings:externalMcpSnippetsDescription")}
    >
      <SettingsRow
        label={t("settings:externalMcpAgent")}
        controlId="external-mcp-agent"
        controlWidth="field"
        description={subtitle}
        control={
          <Select value={agentId} onValueChange={setAgentId}>
            <SelectTrigger
              id="external-mcp-agent"
              className="w-full"
              data-testid="external-mcp-agent"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {SNIPPET_AGENTS.map((item) => (
                <SelectItem key={item.id} value={item.id}>
                  {item.title}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        }
      />
      <div className="space-y-3 py-3" data-testid="external-mcp-snippet">
        <SnippetBlock
          snippet={agent.build(streamableUrl)}
          copied={copied}
          onCopy={onCopy}
          label={agent.title}
        />
        {agent.buildCli && (
          <div className="space-y-1.5">
            {agent.cliTarget && (
              <p className="text-xs text-muted-foreground">
                {t("settings:externalMcpOneLiner", { path: agent.cliTarget })}
              </p>
            )}
            <SnippetBlock
              snippet={agent.buildCli(streamableUrl)}
              copied={copied}
              onCopy={onCopy}
              label={agent.title}
            />
          </div>
        )}
      </div>
    </SettingsGroup>
  );
}

function agentSubtitle(
  agent: (typeof SNIPPET_AGENTS)[number],
  t: ReturnType<typeof useTranslation>["t"],
): string {
  if (agent.subtitleKey) return t(agent.subtitleKey, agent.subtitleValues);
  if (agent.buildCli && agent.path) {
    return t("settings:externalMcpConfigPathOrCli", { path: agent.path });
  }
  return agent.path ?? "";
}

function SnippetBlock({
  snippet,
  copied,
  onCopy,
  label,
}: {
  snippet: string;
  copied: string | null;
  onCopy: (text: string) => void;
  label: string;
}) {
  const { t } = useTranslation();
  const isCopied = copied === snippet;
  return (
    <div className="relative">
      <pre className="overflow-x-auto rounded-md bg-muted p-3 pr-11 font-mono text-xs">
        <code className="whitespace-pre-wrap break-all">{snippet}</code>
      </pre>
      <Button
        variant="ghost"
        size="icon"
        className="absolute right-1.5 top-1.5 cursor-pointer"
        aria-label={t("settings:externalMcpCopyToClipboard")}
        onClick={() => onCopy(snippet)}
        data-testid={`external-mcp-copy-${label}`}
      >
        {isCopied ? (
          <IconCheck className="size-4 text-green-500" />
        ) : (
          <IconClipboard className="size-4" />
        )}
      </Button>
    </div>
  );
}

function ToolsGroup() {
  const { t } = useTranslation();
  const total = countExternalMcpTools();
  return (
    <SettingsGroup
      title={t("settings:externalMcpAvailableTools")}
      description={t("settings:externalMcpToolsSummary", {
        tools: t("settings:externalMcpToolCount", { count: total }),
        categories: t("settings:externalMcpCategoryCount", {
          count: EXTERNAL_MCP_TOOL_GROUPS.length,
        }),
      })}
      collapsible
      defaultOpen={false}
    >
      <div className="space-y-4 py-2">
        {EXTERNAL_MCP_TOOL_GROUPS.map((group) => (
          <div key={group.titleKey} className="space-y-1.5">
            <div>
              <p className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                {t(group.titleKey)}
              </p>
              <p className="text-xs text-muted-foreground">{t(group.descriptionKey)}</p>
            </div>
            <ul className="space-y-1">
              {group.tools.map((tool) => (
                <li key={tool.name} className="flex gap-2 text-xs">
                  <code className="shrink-0 font-mono text-foreground">{tool.name}</code>
                  <span className="text-muted-foreground">
                    : {t(tool.descriptionKey, tool.descriptionValues)}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
    </SettingsGroup>
  );
}
