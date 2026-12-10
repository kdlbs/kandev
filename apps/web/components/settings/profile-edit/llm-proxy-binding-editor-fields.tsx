"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconPlus, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { LLMProxyRoute, LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { LLMProxyCredentialSource, LLMProxyMode } from "./llm-proxy-binding-draft";
import { LLM_PROXY_MODE_A1_STATIC, LLM_PROXY_MODE_A2 } from "./llm-proxy-binding-draft";
import { HandleChoice, SecretChoice } from "./llm-proxy-binding-editor-choices";
import {
  WORKSPACE_GLOBAL,
  nextGroupIndex,
  routesForGroup,
  type EditorRow,
} from "./llm-proxy-binding-editor-helpers";

export type EditorFieldsProps = {
  agentName: string;
  adapterQualified: boolean;
  groups: string[][];
  routes: Map<string, LLMProxyRoute>;
  rows: EditorRow[];
  mode: LLMProxyMode;
  source: LLMProxyCredentialSource;
  workspaceId: string;
  workspaces: Array<{ id: string; name: string }>;
  authEnabled: boolean;
  secrets: SecretListItem[];
  secretsLoading: boolean;
  secretsError: boolean;
  handles: LLMProxySecretHandle[];
  handlesLoading: boolean;
  handlesLoaded: boolean;
  handlesError: string | null;
  onRetryHandles: () => void;
  onModeChange: (mode: LLMProxyMode) => void;
  onSourceChange: (source: LLMProxyCredentialSource) => void;
  onWorkspaceChange: (workspaceId: string) => void;
  onRouteChange: (index: number, routeId: string) => void;
  onAuthKindChange: (index: number, authKind: string) => void;
  onSecretChange: (index: number, secretId: string) => void;
  onHandleChange: (index: number, handleId: string) => void;
  onAddRoute: () => void;
  onRemoveRoute: (index: number) => void;
  error: string | null;
};

export function LLMProxyEditorFields({
  agentName,
  adapterQualified,
  groups,
  routes,
  rows,
  mode,
  source,
  workspaceId,
  workspaces,
  authEnabled,
  secrets,
  secretsLoading,
  secretsError,
  handles,
  handlesLoading,
  handlesLoaded,
  handlesError,
  onRetryHandles,
  onModeChange,
  onSourceChange,
  onWorkspaceChange,
  onRouteChange,
  onAuthKindChange,
  onSecretChange,
  onHandleChange,
  onAddRoute,
  onRemoveRoute,
  error,
}: EditorFieldsProps) {
  const { t } = useTranslation();
  const canAddRoute = nextGroupIndex(groups, rows) >= 0;
  return (
    <div className="min-w-0 space-y-4">
      {!adapterQualified && (
        <p className="rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
          {t("executors:llmProxyUnavailableUnqualified")}
        </p>
      )}
      <SourceFields
        source={source}
        workspaceId={workspaceId}
        workspaces={workspaces}
        onSourceChange={onSourceChange}
        onWorkspaceChange={onWorkspaceChange}
      />
      <DeliveryField mode={mode} source={source} onModeChange={onModeChange} />
      <RouteList
        rows={rows}
        groups={groups}
        routes={routes}
        source={source}
        authEnabled={authEnabled}
        secrets={secrets}
        secretsLoading={secretsLoading}
        secretsError={secretsError}
        handles={handles}
        handlesLoading={handlesLoading}
        handlesLoaded={handlesLoaded}
        handlesError={handlesError}
        onRetryHandles={onRetryHandles}
        onRouteChange={onRouteChange}
        onAuthKindChange={onAuthKindChange}
        onSecretChange={onSecretChange}
        onHandleChange={onHandleChange}
        onRemove={onRemoveRoute}
        onAddRoute={onAddRoute}
        canAddRoute={canAddRoute}
      />
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {t(error, { agent: agentName })}
        </p>
      )}
    </div>
  );
}

function SourceFields({
  source,
  workspaceId,
  workspaces,
  onSourceChange,
  onWorkspaceChange,
}: {
  source: LLMProxyCredentialSource;
  workspaceId: string;
  workspaces: Array<{ id: string; name: string }>;
  onSourceChange: (source: LLMProxyCredentialSource) => void;
  onWorkspaceChange: (workspaceId: string) => void;
}) {
  const { t } = useTranslation();
  const missingWorkspace =
    workspaceId !== WORKSPACE_GLOBAL &&
    !workspaces.some((workspace) => workspace.id === workspaceId);
  return (
    <div className="grid gap-3 md:grid-cols-2">
      <Field label={t("executors:llmProxySource")}>
        <Select
          value={source}
          onValueChange={(value) => onSourceChange(value as LLMProxyCredentialSource)}
        >
          <SelectTrigger
            aria-label={t("executors:llmProxySource")}
            className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value="secret"
            >
              {t("executors:llmProxySourceSecret")}
            </SelectItem>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value="handle"
            >
              {t("executors:llmProxySourceHandle")}
            </SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("executors:llmProxyWorkspace")}>
        <Select value={workspaceId || WORKSPACE_GLOBAL} onValueChange={onWorkspaceChange}>
          <SelectTrigger
            aria-label={t("executors:llmProxyWorkspace")}
            className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {source === "secret" && (
              <SelectItem
                className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                value={WORKSPACE_GLOBAL}
              >
                {t("executors:llmProxyGlobal")}
              </SelectItem>
            )}
            {workspaces.map((workspace) => (
              <SelectItem
                className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                key={workspace.id}
                value={workspace.id}
              >
                {workspace.name}
              </SelectItem>
            ))}
            {workspaceId && missingWorkspace && (
              <SelectItem
                className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                value={workspaceId}
                disabled
              >
                {t("executors:llmProxyWorkspaceUnavailable")}
              </SelectItem>
            )}
          </SelectContent>
        </Select>
      </Field>
    </div>
  );
}

function DeliveryField({
  mode,
  source,
  onModeChange,
}: {
  mode: LLMProxyMode;
  source: LLMProxyCredentialSource;
  onModeChange: (mode: LLMProxyMode) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <Label>{t("executors:llmProxyDelivery")}</Label>
      {source === "handle" ? (
        <p className="rounded-md border border-border/70 p-3 text-sm">
          {t("executors:llmProxyHandleRequiresA2")}
        </p>
      ) : (
        <Select value={mode} onValueChange={(value) => onModeChange(value as LLMProxyMode)}>
          <SelectTrigger
            aria-label={t("executors:llmProxyDelivery")}
            className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value={LLM_PROXY_MODE_A1_STATIC}
            >
              {t("executors:llmProxyModeA1")}
            </SelectItem>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value={LLM_PROXY_MODE_A2}
            >
              {t("executors:llmProxyModeA2")}
            </SelectItem>
          </SelectContent>
        </Select>
      )}
      <p className="text-xs text-muted-foreground">
        {source === "handle" || mode === LLM_PROXY_MODE_A2
          ? t("executors:llmProxyModeA2Hint")
          : t("executors:llmProxyModeA1Hint")}
      </p>
    </div>
  );
}

function RouteList({
  rows,
  groups,
  routes,
  source,
  authEnabled,
  secrets,
  secretsLoading,
  secretsError,
  handles,
  handlesLoading,
  handlesLoaded,
  handlesError,
  onRetryHandles,
  onRouteChange,
  onAuthKindChange,
  onSecretChange,
  onHandleChange,
  onRemove,
  onAddRoute,
  canAddRoute,
}: {
  rows: EditorRow[];
  groups: string[][];
  routes: Map<string, LLMProxyRoute>;
  source: LLMProxyCredentialSource;
  authEnabled: boolean;
  secrets: SecretListItem[];
  secretsLoading: boolean;
  secretsError: boolean;
  handles: LLMProxySecretHandle[];
  handlesLoading: boolean;
  handlesLoaded: boolean;
  handlesError: string | null;
  onRetryHandles: () => void;
  onRouteChange: (index: number, routeId: string) => void;
  onAuthKindChange: (index: number, authKind: string) => void;
  onSecretChange: (index: number, secretId: string) => void;
  onHandleChange: (index: number, handleId: string) => void;
  onRemove: (index: number) => void;
  onAddRoute: () => void;
  canAddRoute: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      {rows.map((row, index) => (
        <RouteRow
          key={index}
          index={index}
          row={row}
          groups={groups}
          routes={routes}
          source={source}
          authEnabled={authEnabled}
          secrets={secrets}
          secretsLoading={secretsLoading}
          secretsError={secretsError}
          handles={handles}
          handlesLoading={handlesLoading}
          handlesLoaded={handlesLoaded}
          handlesError={handlesError}
          onRetryHandles={onRetryHandles}
          onRouteChange={onRouteChange}
          onAuthKindChange={onAuthKindChange}
          onSecretChange={onSecretChange}
          onHandleChange={onHandleChange}
          onRemove={() => onRemove(index)}
          canRemove={rows.length > 1}
        />
      ))}
      {rows.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("executors:llmProxyNoRoutes")}</p>
      )}
      {(groups.length > 1 || canAddRoute) && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={!canAddRoute}
          onClick={onAddRoute}
        >
          <IconPlus className="mr-1 size-4" />
          {t("executors:llmProxyAddRoute")}
        </Button>
      )}
    </div>
  );
}

function RouteRow({
  index,
  row,
  groups,
  routes,
  source,
  authEnabled,
  secrets,
  secretsLoading,
  secretsError,
  handles,
  handlesLoading,
  handlesLoaded,
  handlesError,
  onRetryHandles,
  onRouteChange,
  onAuthKindChange,
  onSecretChange,
  onHandleChange,
  onRemove,
  canRemove,
}: {
  index: number;
  row: EditorRow;
  groups: string[][];
  routes: Map<string, LLMProxyRoute>;
  source: LLMProxyCredentialSource;
  authEnabled: boolean;
  secrets: SecretListItem[];
  secretsLoading: boolean;
  secretsError: boolean;
  handles: LLMProxySecretHandle[];
  handlesLoading: boolean;
  handlesLoaded: boolean;
  handlesError: string | null;
  onRetryHandles: () => void;
  onRouteChange: (index: number, routeId: string) => void;
  onAuthKindChange: (index: number, authKind: string) => void;
  onSecretChange: (index: number, secretId: string) => void;
  onHandleChange: (index: number, handleId: string) => void;
  onRemove: () => void;
  canRemove: boolean;
}) {
  const { t } = useTranslation();
  const route = routes.get(row.routeId);
  const group = routesForGroup(groups, routes, row);
  const routeHandles = handles.filter((handle) => handle.route_id === row.routeId);
  const selectedHandle = routeHandles.find((handle) => handle.id === row.handleId);
  return (
    <div className="min-w-0 space-y-3 rounded-md border border-border/70 p-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-medium">{t("executors:llmProxyRoute")}</span>
        {canRemove && (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="size-9 max-md:size-11 [@media(pointer:coarse)]:size-11"
            aria-label={t("executors:llmProxyRemoveRoute", { route: row.routeId })}
            onClick={onRemove}
          >
            <IconTrash className="size-4" />
          </Button>
        )}
      </div>
      <RouteSelect row={row} group={group} onRouteChange={onRouteChange} index={index} />
      <RouteCredentialFields
        index={index}
        row={row}
        route={route}
        source={source}
        authEnabled={authEnabled}
        secrets={secrets}
        secretsLoading={secretsLoading}
        secretsError={secretsError}
        handles={routeHandles}
        selectedHandle={selectedHandle}
        handlesLoading={handlesLoading}
        handlesLoaded={handlesLoaded}
        handlesError={handlesError}
        onRetryHandles={onRetryHandles}
        onAuthKindChange={onAuthKindChange}
        onSecretChange={onSecretChange}
        onHandleChange={onHandleChange}
      />
    </div>
  );
}

function RouteCredentialFields({
  index,
  row,
  route,
  source,
  authEnabled,
  secrets,
  secretsLoading,
  secretsError,
  handles,
  selectedHandle,
  handlesLoading,
  handlesLoaded,
  handlesError,
  onRetryHandles,
  onAuthKindChange,
  onSecretChange,
  onHandleChange,
}: {
  index: number;
  row: EditorRow;
  route?: LLMProxyRoute;
  source: LLMProxyCredentialSource;
  authEnabled: boolean;
  secrets: SecretListItem[];
  secretsLoading: boolean;
  secretsError: boolean;
  handles: LLMProxySecretHandle[];
  selectedHandle?: LLMProxySecretHandle;
  handlesLoading: boolean;
  handlesLoaded: boolean;
  handlesError: string | null;
  onRetryHandles: () => void;
  onAuthKindChange: (index: number, authKind: string) => void;
  onSecretChange: (index: number, secretId: string) => void;
  onHandleChange: (index: number, handleId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid gap-3 md:grid-cols-2">
      <Field label={t("executors:llmProxyAuthKind")}>
        <Select
          value={row.authKind || route?.default_auth_kind || ""}
          onValueChange={(value) => onAuthKindChange(index, value)}
          disabled={source === "handle"}
        >
          <SelectTrigger
            aria-label={t("executors:llmProxyAuthKind")}
            className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {(route?.allowed_auth_kinds ?? []).map((kind) => (
              <SelectItem
                className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                key={kind}
                value={kind}
              >
                {t(`executors:llmProxyAuthKind_${kind}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field
        label={source === "handle" ? t("executors:llmProxyHandle") : t("executors:llmProxySecret")}
      >
        {source === "handle" ? (
          <HandleChoice
            authEnabled={authEnabled}
            loading={handlesLoading}
            loaded={handlesLoaded}
            error={handlesError}
            handles={handles}
            value={selectedHandle?.id ?? row.handleId}
            onChange={(handleId) => onHandleChange(index, handleId)}
            onRetry={onRetryHandles}
          />
        ) : (
          <SecretChoice
            secrets={secrets}
            loading={secretsLoading}
            error={secretsError}
            value={row.secretId}
            onChange={(secretId) => onSecretChange(index, secretId)}
          />
        )}
      </Field>
    </div>
  );
}

function RouteSelect({
  row,
  group,
  onRouteChange,
  index,
}: {
  row: EditorRow;
  group: string[];
  onRouteChange: (index: number, routeId: string) => void;
  index: number;
}) {
  const { t } = useTranslation();
  if (group.length <= 1) return <p className="text-sm">{row.routeId}</p>;
  return (
    <Select value={row.routeId} onValueChange={(value) => onRouteChange(index, value)}>
      <SelectTrigger
        aria-label={t("executors:llmProxyRoute")}
        className="w-full min-h-9 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {group.map((routeId) => (
          <SelectItem
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            key={routeId}
            value={routeId}
          >
            {routeId}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0 space-y-1">
      <Label>{label}</Label>
      {children}
    </div>
  );
}
