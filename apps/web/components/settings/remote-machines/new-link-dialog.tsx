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
  CODE_IN_USE_ERROR_KEY,
  DEFAULT_LINK_EXPIRY_SECONDS,
  defaultLinkAddress,
  isLinkEndingValid,
  LINK_EXPIRY_OPTIONS,
  linkAddressProblem,
  linkEndingPreview,
  normalizeLinkEnding,
  remoteMachinesErrorKey,
} from "@/lib/remote-machines/presentation";
import type { CreatedRemoteMachineLink } from "@/lib/types/http-remote-machines";
import { generateUUID } from "@/lib/uuid";
import { settingsActionClassName, settingsControlClassName } from "../settings-control";
import { SettingsErrorText, SettingsField } from "../settings-typography";
import { CopyValue } from "@/components/copy-value";
import { LinkSetupCommand, LinkSetupDownloads } from "./link-setup";

type NewLinkDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
};

/**
 * Creates a link in two steps. The secret lives only in the dialog body's
 * state, which unmounts when the dialog closes, so a creation that finishes
 * after closing is never shown. It is never written to the store.
 */
export function NewLinkDialog({ open, onOpenChange, onCreated }: NewLinkDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-y-auto pb-[max(1rem,env(safe-area-inset-bottom))] sm:max-w-xl"
        data-testid="remote-machine-link-dialog"
      >
        <NewLinkDialogBody onClose={() => onOpenChange(false)} onCreated={onCreated} />
      </DialogContent>
    </Dialog>
  );
}

function NewLinkDialogBody({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useTranslation();
  const [created, setCreated] = useState<CreatedRemoteMachineLink | null>(null);
  return (
    <>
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
        <LinkResult created={created} onDone={onClose} />
      ) : (
        <LinkForm
          onCancel={onClose}
          onCreated={(link) => {
            setCreated(link);
            onCreated();
          }}
        />
      )}
    </>
  );
}

function useLinkForm(onCreated: (link: CreatedRemoteMachineLink) => void) {
  const workspaces = useAppStore((state) => state.workspaces.items);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const [workspaceId, setWorkspaceId] = useState(activeWorkspaceId ?? workspaces[0]?.id ?? "");
  const [label, setLabel] = useState("");
  const [expiry, setExpiry] = useState(DEFAULT_LINK_EXPIRY_SECONDS);
  const [address, setAddress] = useState(defaultLinkAddress);
  const [ending, setEnding] = useState("");
  const [requestId] = useState(generateUUID);
  const [submitting, setSubmitting] = useState(false);
  const [errorKey, setErrorKey] = useState<string | null>(null);
  const addressProblem = linkAddressProblem(address);
  const valid = Boolean(
    workspaceId && label.trim() && !addressProblem && isLinkEndingValid(ending),
  );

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
          code: normalizeLinkEnding(ending),
        }),
      );
    } catch (error) {
      setErrorKey(remoteMachinesErrorKey(error));
    } finally {
      setSubmitting(false);
    }
  };
  const changeEnding = (value: string) => {
    setEnding(value);
    if (errorKey === CODE_IN_USE_ERROR_KEY) setErrorKey(null);
  };
  return {
    workspaces,
    fields: { workspaceId, label, expiry, address, ending },
    set: { setWorkspaceId, setLabel, setExpiry, setAddress, setEnding: changeEnding },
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
      <LinkEndingField form={form} />
      {form.errorKey && form.errorKey !== CODE_IN_USE_ERROR_KEY && (
        <SettingsErrorText>{t(form.errorKey)}</SettingsErrorText>
      )}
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

function LinkEndingField({ form }: { form: ReturnType<typeof useLinkForm> }) {
  const { t } = useTranslation();
  const { address, ending } = form.fields;
  const preview = linkEndingPreview(address, ending);
  let errorKey: string | null = null;
  if (!isLinkEndingValid(ending)) errorKey = "executors:remoteMachinesEndingInvalid";
  else if (form.errorKey === CODE_IN_USE_ERROR_KEY) errorKey = form.errorKey;
  return (
    <SettingsField
      label={t("executors:remoteMachinesEnding")}
      labelProps={{ htmlFor: "remote-link-ending" }}
      helper={
        (preview || !errorKey) && (
          <>
            {preview && (
              <span className="block break-all font-mono text-foreground">{preview}</span>
            )}
            {!errorKey && t("executors:remoteMachinesEndingHelp")}
          </>
        )
      }
      error={errorKey ? t(errorKey) : undefined}
    >
      <Input
        id="remote-link-ending"
        value={ending}
        autoCapitalize="none"
        autoComplete="off"
        spellCheck={false}
        aria-invalid={Boolean(errorKey)}
        onChange={(event) => form.set.setEnding(event.target.value)}
        className={settingsControlClassName("font-mono")}
      />
    </SettingsField>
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
      {created.link.setup && <LinkSetupCommand setup={created.link.setup} />}
      {created.secret && (
        <div className="space-y-2">
          <p className="font-medium">{t("executors:remoteMachinesSecretTitle")}</p>
          <CopyValue
            value={created.secret}
            label={t("executors:remoteMachinesCopySecret")}
            testId="remote-machine-link-secret"
          />
          <p className="text-muted-foreground">{t("executors:remoteMachinesSecretAgain")}</p>
        </div>
      )}
      <div className="flex gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3">
        <IconAlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-amber-600" />
        <p>{t("executors:remoteMachinesTrustWarning")}</p>
      </div>
      {created.link.setup && <LinkSetupDownloads setup={created.link.setup} />}
      <DialogFooter>
        <Button className={settingsActionClassName("cursor-pointer")} onClick={onDone}>
          {t("executors:remoteMachinesDone")}
        </Button>
      </DialogFooter>
    </div>
  );
}
