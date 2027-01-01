"use client";

import { useId, useRef, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type {
  CreateLLMProxySecretHandleRequest,
  LLMProxyRoute,
} from "@/lib/api/domains/llm-proxy-api";
import {
  defaultLLMProxyAuthKind,
  llmProxyAuthKindLabel,
  utf8ByteLength,
} from "./llm-proxy-handle-labels";
import { SettingsDialog } from "./settings-dialog";
import { SettingsField } from "./settings-field";
import { SettingsOperationError } from "./settings-error";
import { settingsActionClassName, settingsControlClassName } from "./settings-control";

const NAME_MAX_BYTES = 100;
const VALUE_MAX_BYTES = 10000;

type LLMProxyHandleFormProps = {
  routes: LLMProxyRoute[];
  creating: boolean;
  onCancel: () => void;
  onSubmit: (payload: CreateLLMProxySecretHandleRequest) => Promise<unknown>;
};

type FieldsProps = {
  idPrefix: string;
  name: string;
  routeId: string;
  authKind: string;
  value: string;
  routes: LLMProxyRoute[];
  allowedAuthKinds: string[];
  submitting: boolean;
  nameTooLong: boolean;
  valueTooLong: boolean;
  onNameChange: (name: string) => void;
  onRouteChange: (routeId: string) => void;
  onAuthKindChange: (authKind: string) => void;
  onValueChange: (value: string) => void;
};

function RouteAndAuthFields({
  idPrefix,
  routeId,
  authKind,
  routes,
  allowedAuthKinds,
  submitting,
  onRouteChange,
  onAuthKindChange,
}: Omit<
  FieldsProps,
  "name" | "value" | "nameTooLong" | "valueTooLong" | "onNameChange" | "onValueChange"
>) {
  const { t } = useTranslation();
  return (
    <>
      <SettingsField
        label={t("settings:llmProxyHandlesFormRoute")}
        labelProps={{ htmlFor: `${idPrefix}-route` }}
      >
        <Select
          value={routeId}
          onValueChange={onRouteChange}
          disabled={submitting || routes.length === 0}
        >
          <SelectTrigger id={`${idPrefix}-route`} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {routes.map((route) => (
              <SelectItem key={route.route_id} value={route.route_id}>
                {route.route_id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </SettingsField>
      <SettingsField
        label={t("settings:llmProxyHandlesFormAuthKind")}
        labelProps={{ htmlFor: `${idPrefix}-auth-kind` }}
      >
        <Select
          value={authKind}
          onValueChange={onAuthKindChange}
          disabled={submitting || allowedAuthKinds.length === 0}
        >
          <SelectTrigger id={`${idPrefix}-auth-kind`} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {allowedAuthKinds.map((kind) => (
              <SelectItem key={kind} value={kind}>
                {llmProxyAuthKindLabel(t, kind)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </SettingsField>
    </>
  );
}

function LLMProxyHandleFields({
  idPrefix,
  name,
  routeId,
  authKind,
  value,
  routes,
  allowedAuthKinds,
  submitting,
  nameTooLong,
  valueTooLong,
  onNameChange,
  onRouteChange,
  onAuthKindChange,
  onValueChange,
}: FieldsProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <SettingsField
        label={t("settings:llmProxyHandlesFormName")}
        labelProps={{ htmlFor: `${idPrefix}-name` }}
        helper={t("settings:llmProxyHandlesNameHint")}
        error={nameTooLong ? t("settings:llmProxyHandlesNameTooLong") : undefined}
      >
        <Input
          id={`${idPrefix}-name`}
          value={name}
          onChange={(event) => onNameChange(event.target.value)}
          disabled={submitting}
          className={settingsControlClassName("w-full")}
          aria-invalid={nameTooLong || undefined}
          autoComplete="off"
        />
      </SettingsField>
      <RouteAndAuthFields
        idPrefix={idPrefix}
        routeId={routeId}
        authKind={authKind}
        routes={routes}
        allowedAuthKinds={allowedAuthKinds}
        submitting={submitting}
        onRouteChange={onRouteChange}
        onAuthKindChange={onAuthKindChange}
      />
      <SettingsField
        label={t("settings:llmProxyHandlesFormValue")}
        labelProps={{ htmlFor: `${idPrefix}-value` }}
        helper={t("settings:llmProxyHandlesValueHint")}
        error={valueTooLong ? t("settings:llmProxyHandlesValueTooLong") : undefined}
      >
        <Input
          id={`${idPrefix}-value`}
          type="password"
          value={value}
          onChange={(event) => onValueChange(event.target.value)}
          disabled={submitting}
          className={settingsControlClassName("w-full")}
          aria-invalid={valueTooLong || undefined}
          autoComplete="new-password"
          spellCheck={false}
        />
      </SettingsField>
    </div>
  );
}

/**
 * Creates one write-only handle. The value lives only in this mounted form and
 * is cleared before the request leaves the client.
 */
function useLLMProxyHandleDraft(
  routes: LLMProxyRoute[],
  creating: boolean,
  onCancel: () => void,
  onSubmit: (payload: CreateLLMProxySecretHandleRequest) => Promise<unknown>,
  t: (key: string) => string,
) {
  const idPrefix = useId().replaceAll(":", "");
  const submittingRef = useRef(false);
  const [name, setName] = useState("");
  const [routeId, setRouteId] = useState(() => routes[0]?.route_id ?? "");
  const [authKind, setAuthKind] = useState(() => defaultLLMProxyAuthKind(routes[0]));
  const [value, setValue] = useState("");
  const [error, setError] = useState<string | null>(null);
  const selectedRoute = routes.find((route) => route.route_id === routeId);
  const allowedAuthKinds = selectedRoute?.allowed_auth_kinds ?? [];
  const nameTooLong = utf8ByteLength(name.trim()) > NAME_MAX_BYTES;
  const valueTooLong = utf8ByteLength(value) > VALUE_MAX_BYTES;
  const isValid =
    name.trim().length > 0 &&
    !nameTooLong &&
    value.trim().length > 0 &&
    !valueTooLong &&
    Boolean(selectedRoute) &&
    allowedAuthKinds.includes(authKind);
  const close = () => {
    if (creating || submittingRef.current) return;
    setValue("");
    onCancel();
  };
  const changeRoute = (nextRouteId: string) => {
    const route = routes.find((item) => item.route_id === nextRouteId);
    setRouteId(nextRouteId);
    setAuthKind(defaultLLMProxyAuthKind(route));
    setError(null);
  };
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!isValid || creating || submittingRef.current) return;
    submittingRef.current = true;
    const typedValue = value;
    setValue("");
    setError(null);
    try {
      await onSubmit({
        name: name.trim(),
        route_id: routeId,
        auth_kind: authKind,
        value: typedValue,
      });
    } catch {
      setError(t("settings:llmProxyHandlesCreateFailed"));
    } finally {
      submittingRef.current = false;
    }
  };
  return {
    idPrefix,
    name,
    setName,
    routeId,
    authKind,
    setAuthKind,
    value,
    setValue,
    error,
    setError,
    allowedAuthKinds,
    nameTooLong,
    valueTooLong,
    isValid,
    close,
    changeRoute,
    submit,
  };
}

export function LLMProxyHandleForm({
  routes,
  creating,
  onCancel,
  onSubmit,
}: LLMProxyHandleFormProps) {
  const { t } = useTranslation();
  const draft = useLLMProxyHandleDraft(routes, creating, onCancel, onSubmit, t);
  const {
    idPrefix,
    name,
    routeId,
    authKind,
    value,
    error,
    allowedAuthKinds,
    nameTooLong,
    valueTooLong,
    isValid,
    close,
    changeRoute,
  } = draft;

  return (
    <SettingsDialog
      open
      onOpenChange={(next) => {
        if (!next) close();
      }}
      title={t("settings:llmProxyHandlesCreateTitle")}
      description={t("settings:llmProxyHandlesCreateDescription")}
      contentTestId="llm-proxy-handle-form"
      error={
        error && (
          <SettingsOperationError title={t("settings:llmProxyHandlesCreateFailed")} cause={error} />
        )
      }
      onSubmit={(event) => void draft.submit(event)}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={close}
            disabled={creating}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("settings:cancel")}
          </Button>
          <Button
            type="submit"
            data-testid="llm-proxy-handle-create"
            disabled={!isValid || creating}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("settings:llmProxyHandlesCreate")}
          </Button>
        </>
      }
    >
      <LLMProxyHandleFields
        idPrefix={idPrefix}
        name={name}
        routeId={routeId}
        authKind={authKind}
        value={value}
        routes={routes}
        allowedAuthKinds={allowedAuthKinds}
        submitting={creating}
        nameTooLong={nameTooLong}
        valueTooLong={valueTooLong}
        onNameChange={(next) => {
          draft.setName(next);
          draft.setError(null);
        }}
        onRouteChange={changeRoute}
        onAuthKindChange={(next) => {
          draft.setAuthKind(next);
          draft.setError(null);
        }}
        onValueChange={(next) => {
          draft.setValue(next);
          draft.setError(null);
        }}
      />
    </SettingsDialog>
  );
}
