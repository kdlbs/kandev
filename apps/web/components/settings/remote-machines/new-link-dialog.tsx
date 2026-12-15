"use client";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore } from "@/components/state-provider";
import { createRemoteMachineLink } from "@/lib/api/domains/remote-machines-api";
import {
  DEFAULT_LINK_EXPIRY_SECONDS,
  LINK_EXPIRY_OPTIONS,
  linkAddressProblem,
  remoteMachinesErrorKey,
} from "@/lib/remote-machines/presentation";
import type { CreatedRemoteMachineLink } from "@/lib/types/http-remote-machines";
import { generateUUID } from "@/lib/uuid";
import { settingsActionClassName, settingsControlClassName } from "../settings-control";
import { SettingsErrorText, SettingsField } from "../settings-typography";
import { CopyValue } from "./copy-value";

type NewLinkDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
};

/**
 * Creates a link in two steps. The secret lives only in this dialog's state
 * and is dropped when the dialog closes; it is never written to the store.
 */
export function NewLinkDialog({ open, onOpenChange, onCreated }: NewLinkDialogProps) {
  const { t } = useTranslation();
  const [created, setCreated] = useState<CreatedRemoteMachineLink | null>(null);
  const close = (next: boolean) => {
    if (!next) setCreated(null);
    onOpenChange(next);
  };
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent
        className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-y-auto pb-[max(1rem,env(safe-area-inset-bottom))] sm:max-w-xl"
        data-testid="remote-machine-link-dialog"
      >
        <DialogHeader>
          <DialogTitle>
            {t(created ? "executors:remoteMachinesLinkCreated" : "executors:remoteMachinesNewLink")}
          </DialogTitle>
          <DialogDescription>
            {t(
              created
                ? "executors:remoteMachinesRunCommand"
                : "executors:remoteMachinesNewLinkDescription",
            )}
          </DialogDescription>
        </DialogHeader>
        {created ? (
          <LinkResult created={created} onDone={() => close(false)} />
        ) : (
          <LinkForm
            onCancel={() => close(false)}
            onCreated={(link) => {
              setCreated(link);
              onCreated();
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function useLinkForm(onCreated: (link: CreatedRemoteMachineLink) => void) {
  const workspaces = useAppStore((state) => state.workspaces.items);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const [workspaceId, setWorkspaceId] = useState(activeWorkspaceId ?? workspaces[0]?.id ?? "");
  const [label, setLabel] = useState("");
  const [expiry, setExpiry] = useState(DEFAULT_LINK_EXPIRY_SECONDS);
  const [address, setAddress] = useState(() => window.location.origin);
  const [requestId] = useState(generateUUID);
  const [submitting, setSubmitting] = useState(false);
  const [errorKey, setErrorKey] = useState<string | null>(null);
  const addressProblem = linkAddressProblem(address);
  const valid = Boolean(workspaceId && label.trim() && !addressProblem);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!valid || submitting) return;
    setSubmitting(true);
    setErrorKey(null);
    try {
      onCreated(
        await createRemoteMachineLink({
          request_id: requestId,
          workspace_id: workspaceId,
          label: label.trim(),
          expires_in_seconds: expiry,
          address: address.trim(),
        }),
      );
    } catch (error) {
      setErrorKey(remoteMachinesErrorKey(error));
    } finally {
      setSubmitting(false);
    }
  };
  return {
    workspaces,
    fields: { workspaceId, label, expiry, address },
    set: { setWorkspaceId, setLabel, setExpiry, setAddress },
    addressProblem,
    valid,
    submitting,
    errorKey,
    submit,
  };
}

function LinkForm({
  onCancel,
  onCreated,
}: {
  onCancel: () => void;
  onCreated: (link: CreatedRemoteMachineLink) => void;
}) {
  const { t } = useTranslation();
  const form = useLinkForm(onCreated);
  const addressError =
    form.addressProblem &&
    t(
      form.addressProblem === "insecure"
        ? "executors:remoteMachinesAddressInsecure"
        : "executors:remoteMachinesAddressInvalid",
    );
  return (
    <form className="space-y-4" onSubmit={(event) => void form.submit(event)}>
      <SettingsField
        label={t("executors:remoteMachinesLabel")}
        labelProps={{ htmlFor: "remote-link-label" }}
      >
        <Input
          id="remote-link-label"
          value={form.fields.label}
          maxLength={80}
          onChange={(event) => form.set.setLabel(event.target.value)}
          className={settingsControlClassName()}
        />
      </SettingsField>
      <LinkChoiceFields form={form} />
      <SettingsField
        label={t("executors:remoteMachinesAddress")}
        labelProps={{ htmlFor: "remote-link-address" }}
        helper={t("executors:remoteMachinesAddressHelp")}
        error={addressError || undefined}
      >
        <Input
          id="remote-link-address"
          value={form.fields.address}
          aria-invalid={Boolean(addressError)}
          onChange={(event) => form.set.setAddress(event.target.value)}
          className={settingsControlClassName("font-mono")}
        />
      </SettingsField>
      {form.errorKey && <SettingsErrorText>{t(form.errorKey)}</SettingsErrorText>}
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          className={settingsActionClassName("cursor-pointer")}
          onClick={onCancel}
        >
          {t("common:cancel")}
        </Button>
        <Button
          type="submit"
          disabled={!form.valid || form.submitting}
          className={settingsActionClassName("cursor-pointer")}
        >
          {t("executors:remoteMachinesCreateLink")}
        </Button>
      </DialogFooter>
    </form>
  );
}

function LinkChoiceFields({ form }: { form: ReturnType<typeof useLinkForm> }) {
  const { t } = useTranslation();
  return (
    <>
      <SettingsField
        label={t("executors:remoteMachinesWorkspace")}
        labelProps={{ htmlFor: "remote-link-workspace" }}
      >
        <Select value={form.fields.workspaceId} onValueChange={form.set.setWorkspaceId}>
          <SelectTrigger
            id="remote-link-workspace"
            className={settingsControlClassName("w-full cursor-pointer")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {form.workspaces.map((workspace) => (
              <SelectItem key={workspace.id} value={workspace.id}>
                {workspace.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </SettingsField>
      <SettingsField
        label={t("executors:remoteMachinesExpiry")}
        labelProps={{ htmlFor: "remote-link-expiry" }}
      >
        <Select
          value={String(form.fields.expiry)}
          onValueChange={(value) => form.set.setExpiry(Number(value))}
        >
          <SelectTrigger
            id="remote-link-expiry"
            className={settingsControlClassName("w-full cursor-pointer")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {LINK_EXPIRY_OPTIONS.map((option) => (
              <SelectItem key={option.seconds} value={String(option.seconds)}>
                {t(option.labelKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </SettingsField>
    </>
  );
}

function LinkResult({
  created,
  onDone,
}: {
  created: CreatedRemoteMachineLink;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4 text-sm">
      <CopyValue
        value={created.command}
        label={t("executors:remoteMachinesCopyCommand")}
        testId="remote-machine-link-command"
      />
      {created.secret && (
        <div className="space-y-2">
          <p className="font-medium">{t("executors:remoteMachinesSecretTitle")}</p>
          <CopyValue
            value={created.secret}
            label={t("executors:remoteMachinesCopySecret")}
            testId="remote-machine-link-secret"
          />
        </div>
      )}
      <div className="flex gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3">
        <IconAlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-amber-600" />
        <p>{t("executors:remoteMachinesTrustWarning")}</p>
      </div>
      <HelperDownloads created={created} />
      <DialogFooter>
        <Button className={settingsActionClassName("cursor-pointer")} onClick={onDone}>
          {t("executors:remoteMachinesDone")}
        </Button>
      </DialogFooter>
    </div>
  );
}

function HelperDownloads({ created }: { created: CreatedRemoteMachineLink }) {
  const { t } = useTranslation();
  if (created.helpers.length === 0) return null;
  return (
    <details className="rounded-md border border-border p-3">
      <summary className="cursor-pointer">
        {t("executors:remoteMachinesDownloads", { count: created.helpers.length })}
      </summary>
      <ul className="mt-3 space-y-3">
        {created.helpers.map((helper) => (
          <li key={helper.platform} className="space-y-1">
            <a className="font-medium underline" href={helper.url} download>
              {helper.platform}
            </a>
            <p className="break-all font-mono text-xs text-muted-foreground">
              {t("executors:remoteMachinesDigest", { digest: helper.sha256 })}
            </p>
          </li>
        ))}
      </ul>
    </details>
  );
}
