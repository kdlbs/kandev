"use client";

import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { SsoBinding, SsoControlLink } from "@/lib/api/domains/auth-api";
import type { OrgUnit } from "@/lib/api/domains/org-units-api";
import { useSsoPolicyEditor } from "@/hooks/domains/auth/use-sso-policy-editor";
import { policyPayload } from "./sso-policy-utils";
import { SsoBindingStatus, SsoProviderSummary } from "./sso-binding-status";
import { SsoCoveragePanel } from "./sso-coverage-panel";
import { SsoLinksPanel } from "./sso-links-panel";
import {
  PolicyActionsPanel,
  PolicyConfirmDialog,
  PolicyConflictPanel,
  PolicyFieldsPanel,
  PolicyPreviewPanel,
} from "./sso-policy-panels";
import { SsoRecoveryPanel } from "./sso-recovery-panel";

type SaveResult = { ok: true; binding: SsoBinding } | { ok: false; error?: unknown };
type ActionResult = { ok: boolean; error?: unknown };

type Props = {
  binding: SsoBinding;
  units: OrgUnit[];
  busy: boolean;
  onSave: (bindingId: string, payload: ReturnType<typeof policyPayload>) => Promise<SaveResult>;
  onReapprove: (
    bindingId: string,
    payload: {
      revision: number;
      password: string;
      coverage_sha256: string;
      coverage_confirmed: boolean;
    },
  ) => Promise<SaveResult>;
  onCheckRecovery: (
    bindingId: string,
    password: string,
  ) => Promise<{ ok: boolean; result?: unknown; error?: unknown }>;
  loadLinks: (bindingId: string) => Promise<SsoControlLink[]>;
  onRevokeLink: (bindingId: string, linkId: string, password: string) => Promise<ActionResult>;
  onClearGrants: (bindingId: string, linkId: string, password: string) => Promise<ActionResult>;
  onRetire: (bindingId: string, revision: number, password: string) => Promise<ActionResult>;
  onReloadBinding: (bindingId: string) => Promise<SsoBinding | null>;
};

export function SsoPolicyEditor(props: Props) {
  const { isMobile } = useResponsiveBreakpoint();
  const editor = useSsoPolicyEditor(props);
  const busy = props.busy;

  return (
    <div className="flex min-w-0 flex-col gap-5" data-testid="sso-policy-editor">
      <SsoBindingStatus binding={editor.serverBinding} />
      <SsoProviderSummary binding={editor.serverBinding} />
      {editor.conflict && (
        <PolicyConflictPanel
          binding={editor.conflict}
          onKeep={editor.keepEdits}
          onDiscard={editor.discardEdits}
        />
      )}
      <div
        data-testid="sso-policy-form"
        className="grid grid-cols-1 gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,22rem)]"
      >
        <PolicyFieldsPanel
          draft={editor.draft}
          errors={editor.errors}
          onChange={(key, value) => {
            editor.setDraft((current) => ({ ...current, [key]: value }));
            editor.setErrors({});
            editor.setError(null);
            editor.setStatus(null);
          }}
          enabled={editor.enabled}
          onEnabledChange={editor.setEnabled}
          busy={busy}
          rules={{
            units: props.units,
            editing: editor.editing,
            isMobile,
            onOpen: editor.onOpen,
            onDone: editor.onDone,
            onCancel: editor.onCancel,
            onRemove: editor.onRemove,
          }}
        />
        <aside className="flex min-w-0 flex-col gap-4">
          <PolicyPreviewPanel
            hasGroupChanges={editor.hasGroupChanges}
            changes={editor.changes}
            isLive={editor.isLive}
            requiredGroups={editor.requiredGroups}
          />
          <PolicyActionsPanel
            busy={busy}
            hasGroupChanges={editor.hasGroupChanges}
            isLive={editor.isLive}
            password={editor.password}
            passwordError={editor.errors.password}
            error={editor.error}
            status={editor.status}
            onPassword={(value) => {
              editor.setPassword(value);
              editor.setError(null);
              editor.setStatus(null);
            }}
            onSave={editor.requestSave}
          />
        </aside>
      </div>
      <SsoPolicyFooter editor={editor} busy={busy} props={props} />
    </div>
  );
}

function SsoPolicyFooter({
  editor,
  busy,
  props,
}: {
  editor: ReturnType<typeof useSsoPolicyEditor>;
  busy: boolean;
  props: Props;
}) {
  const { t } = useTranslation();
  return (
    <>
      {editor.needsCoverage && (
        <SsoCoveragePanel
          key={JSON.stringify([
            editor.viewBinding.id,
            editor.viewBinding.revision,
            editor.viewBinding.required_groups_sha256,
          ])}
          binding={editor.viewBinding}
          busy={busy}
          onApprove={editor.approveCoverage}
        />
      )}
      <SsoRecoveryPanel
        bindingId={editor.serverBinding.id}
        busy={busy}
        onCheck={props.onCheckRecovery}
      />
      <SsoLinksPanel
        binding={editor.serverBinding}
        busy={busy}
        loadLinks={props.loadLinks}
        onRevokeLink={props.onRevokeLink}
        onClearGrants={props.onClearGrants}
        onRetire={props.onRetire}
      />
      <PolicyConfirmDialog
        open={editor.confirmOpen}
        busy={busy}
        hasGroupChanges={editor.hasGroupChanges}
        changes={editor.changes}
        onCancel={() => {
          editor.setConfirmOpen(false);
          requestAnimationFrame(() => document.getElementById("sso-policy-password")?.focus());
        }}
        onConfirm={() => void editor.performSave()}
      />
      <span className="sr-only">{t("settings:ssoPageDescription")}</span>
    </>
  );
}
