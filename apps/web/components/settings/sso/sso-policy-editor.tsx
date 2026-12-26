"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { SsoBinding, SsoControlLink } from "@/lib/api/domains/auth-api";
import type { OrgUnit } from "@/lib/api/domains/org-units-api";
import { useSsoPolicyEditor } from "@/hooks/domains/auth/use-sso-policy-editor";
import { policyPayload } from "./sso-policy-utils";
import { SsoProviderSummary } from "./sso-binding-status";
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
type CoverageReapproval = Pick<SsoBinding, "id" | "revision" | "required_groups_sha256">;
type CoverageApprovalResult = { ok: boolean; binding?: SsoBinding; error?: unknown };
type CoverageApproval = (password: string) => Promise<CoverageApprovalResult>;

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

function useCoverageReapproval(binding: SsoBinding, approveCoverage: CoverageApproval) {
  const [approvedFor, setApprovedFor] = useState<CoverageReapproval | null>(null);
  const visible =
    approvedFor?.id === binding.id &&
    approvedFor.revision === binding.revision &&
    approvedFor.required_groups_sha256 === binding.required_groups_sha256 &&
    !binding.suspended &&
    binding.coverage_approved;

  useEffect(() => {
    if (approvedFor && !visible) setApprovedFor(null);
  }, [approvedFor, visible]);

  const onApprove = async (password: string) => {
    const result = await approveCoverage(password);
    if (result.ok && result.binding) {
      setApprovedFor({
        id: result.binding.id,
        revision: result.binding.revision,
        required_groups_sha256: result.binding.required_groups_sha256,
      });
    }
    return result;
  };
  return { visible, onApprove };
}

export function SsoPolicyEditor(props: Props) {
  const { isMobile } = useResponsiveBreakpoint();
  const { t } = useTranslation();
  const editor = useSsoPolicyEditor(props);
  const coverageReapproval = useCoverageReapproval(editor.serverBinding, editor.approveCoverage);
  const busy = props.busy;

  return (
    <div className="flex min-w-0 flex-col gap-4" data-testid="sso-policy-editor">
      <div className="flex min-w-0 flex-col gap-3">
        <SsoProviderSummary binding={editor.serverBinding} />
        {coverageReapproval.visible && (
          <p
            role="status"
            className="text-sm text-muted-foreground"
            data-testid="sso-coverage-reapproved-notice"
          >
            {t("settings:ssoCoverageReapprovedSignInRequired")}
          </p>
        )}
      </div>
      {editor.conflict && (
        <PolicyConflictPanel
          binding={editor.conflict}
          onKeep={editor.keepEdits}
          onDiscard={editor.discardEdits}
        />
      )}
      <div
        data-testid="sso-policy-form"
        className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(17rem,34%)]"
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
        <aside className="flex min-w-0 flex-col gap-3 rounded-md border border-border p-4">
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
      <SsoPolicyFooter
        editor={editor}
        busy={busy}
        props={props}
        onApproveCoverage={coverageReapproval.onApprove}
      />
    </div>
  );
}

function SsoPolicyFooter({
  editor,
  busy,
  props,
  onApproveCoverage,
}: {
  editor: ReturnType<typeof useSsoPolicyEditor>;
  busy: boolean;
  props: Props;
  onApproveCoverage: CoverageApproval;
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
          onApprove={onApproveCoverage}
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
