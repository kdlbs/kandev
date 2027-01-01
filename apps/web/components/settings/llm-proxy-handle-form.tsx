"use client";

import { useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type {
  CreateLLMProxySecretHandleRequest,
  LLMProxyRoute,
} from "@/lib/api/domains/llm-proxy-api";
import {
  defaultLLMProxyAuthKind,
  llmProxyAuthKindLabel,
  utf8ByteLength,
} from "./llm-proxy-handle-labels";

const NAME_MAX_BYTES = 100;
const VALUE_MAX_BYTES = 10000;
const FIELD_ERROR_CLASS = "text-xs text-destructive";
const HINT_CLASS = "text-xs text-muted-foreground";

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
  error: string | null;
  onNameChange: (name: string) => void;
  onRouteChange: (routeId: string) => void;
  onAuthKindChange: (authKind: string) => void;
  onValueChange: (value: string) => void;
};

type FormShellProps = {
  title: string;
  description: string;
  fields: ReactNode;
  isValid: boolean;
  creating: boolean;
  onClose: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
};

/** Shared controls so the draft and its validation survive both shells. */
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
  error,
  onNameChange,
  onRouteChange,
  onAuthKindChange,
  onValueChange,
}: FieldsProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <Label htmlFor={`${idPrefix}-name`}>{t("settings:llmProxyHandlesFormName")}</Label>
        <Input
          id={`${idPrefix}-name`}
          value={name}
          onChange={(event) => onNameChange(event.target.value)}
          disabled={submitting}
          aria-invalid={nameTooLong || undefined}
          autoComplete="off"
        />
        <p className={HINT_CLASS}>{t("settings:llmProxyHandlesNameHint")}</p>
        {nameTooLong && (
          <p className={FIELD_ERROR_CLASS}>{t("settings:llmProxyHandlesNameTooLong")}</p>
        )}
      </div>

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

      <div className="space-y-1.5">
        <Label htmlFor={`${idPrefix}-value`}>{t("settings:llmProxyHandlesFormValue")}</Label>
        <Input
          id={`${idPrefix}-value`}
          type="password"
          value={value}
          onChange={(event) => onValueChange(event.target.value)}
          disabled={submitting}
          aria-invalid={valueTooLong || undefined}
          autoComplete="new-password"
          spellCheck={false}
        />
        <p className={HINT_CLASS}>{t("settings:llmProxyHandlesValueHint")}</p>
        {valueTooLong && (
          <p className={FIELD_ERROR_CLASS}>{t("settings:llmProxyHandlesValueTooLong")}</p>
        )}
      </div>

      {error && (
        <p role="alert" className={FIELD_ERROR_CLASS}>
          {error}
        </p>
      )}
    </div>
  );
}

type RouteAndAuthFieldsProps = {
  idPrefix: string;
  routeId: string;
  authKind: string;
  routes: LLMProxyRoute[];
  allowedAuthKinds: string[];
  submitting: boolean;
  onRouteChange: (routeId: string) => void;
  onAuthKindChange: (authKind: string) => void;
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
}: RouteAndAuthFieldsProps) {
  const { t } = useTranslation();
  return (
    <>
      <div className="space-y-1.5">
        <Label htmlFor={`${idPrefix}-route`}>{t("settings:llmProxyHandlesFormRoute")}</Label>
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
              <SelectItem
                className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                key={route.route_id}
                value={route.route_id}
              >
                {route.route_id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${idPrefix}-auth-kind`}>{t("settings:llmProxyHandlesFormAuthKind")}</Label>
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
              <SelectItem
                className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                key={kind}
                value={kind}
              >
                {llmProxyAuthKindLabel(t, kind)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </>
  );
}

function MobileHandleFormShell({
  title,
  description,
  fields,
  isValid,
  creating,
  onClose,
  onSubmit,
}: FormShellProps) {
  const { t } = useTranslation();
  return (
    <Drawer open onOpenChange={(next) => !next && onClose()}>
      <DrawerContent
        data-testid="llm-proxy-handle-form"
        className="flex h-[100dvh] max-h-[100dvh] flex-col overflow-hidden data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:h-[calc(100dvh-1rem)] data-[vaul-drawer-direction=bottom]:max-h-[calc(100dvh-1rem)]"
      >
        <DrawerHeader className="shrink-0 border-b px-4 pb-3 pt-[max(0.75rem,env(safe-area-inset-top))] text-left">
          <DrawerTitle>{title}</DrawerTitle>
          <DrawerDescription>{description}</DrawerDescription>
        </DrawerHeader>
        <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4">
            {fields}
          </div>
          <DrawerFooter className="shrink-0 gap-2 border-t px-4 pt-3 pb-[max(1rem,env(safe-area-inset-bottom))]">
            <Button
              type="submit"
              data-testid="llm-proxy-handle-create"
              disabled={!isValid || creating}
              className="min-h-12 w-full"
            >
              {t("settings:llmProxyHandlesCreate")}
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={onClose}
              disabled={creating}
              className="min-h-12 w-full"
            >
              {t("settings:cancel")}
            </Button>
          </DrawerFooter>
        </form>
      </DrawerContent>
    </Drawer>
  );
}

function DesktopHandleFormShell({
  title,
  description,
  fields,
  isValid,
  creating,
  onClose,
  onSubmit,
}: FormShellProps) {
  const { t } = useTranslation();
  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent data-testid="llm-proxy-handle-form" className="sm:max-w-md">
        <form onSubmit={onSubmit}>
          <DialogHeader className="pr-8">
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          <div className="py-3">{fields}</div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={creating}>
              {t("settings:cancel")}
            </Button>
            <Button
              type="submit"
              data-testid="llm-proxy-handle-create"
              disabled={!isValid || creating}
            >
              {t("settings:llmProxyHandlesCreate")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Creates one write-only handle. The value lives only in this mounted form and
 * is cleared before the request leaves the client.
 */
export function LLMProxyHandleForm({
  routes,
  creating,
  onCancel,
  onSubmit,
}: LLMProxyHandleFormProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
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

  const fields = (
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
      error={error}
      onNameChange={(next) => {
        setName(next);
        setError(null);
      }}
      onRouteChange={changeRoute}
      onAuthKindChange={(next) => {
        setAuthKind(next);
        setError(null);
      }}
      onValueChange={(next) => {
        setValue(next);
        setError(null);
      }}
    />
  );
  const shellProps: FormShellProps = {
    title: t("settings:llmProxyHandlesCreateTitle"),
    description: t("settings:llmProxyHandlesCreateDescription"),
    fields,
    isValid,
    creating,
    onClose: close,
    onSubmit: submit,
  };
  return isMobile ? (
    <MobileHandleFormShell {...shellProps} />
  ) : (
    <DesktopHandleFormShell {...shellProps} />
  );
}
