import type { TFunction } from "i18next";

const openCodeCredentialReasonKeys: Record<string, string> = {
  opencode_credential_inspection_failed: "task:sessionOpenCodeCredentialInspectionFailed",
  opencode_credential_store_unresolved: "task:sessionOpenCodeCredentialStoreUnresolved",
};

const openCodeCredentialDetailKeys: Record<string, string> = {
  "OpenCode credential provisioning requires a managed V2 runtime version 2.1.2 or newer":
    "task:sessionOpenCodeCredentialRuntimeUnsupported",
  "The OpenCode credential store path could not be resolved on the remote sandbox. Check the destination HOME and XDG environment, then retry setup.":
    "task:sessionOpenCodeCredentialStoreUnresolved",
  "The OpenCode credential store is busy. Retry setup after the current OpenCode operation finishes.":
    "task:sessionOpenCodeCredentialStoreLocked",
  "OpenCode credential provisioning requires an idle agent. Wait for the current OpenCode process to finish, then retry setup.":
    "task:sessionOpenCodeCredentialAgentNotIdle",
  "The remote agent controller does not support OpenCode credential provisioning. Update agentctl, then retry setup.":
    "task:sessionOpenCodeCredentialCapabilityMissing",
  "The remote agent controller capability check could not be completed. Check connectivity to the sandbox, then retry setup.":
    "task:sessionOpenCodeCredentialCapabilityProbeFailed",
  "OpenCode credentials could not be inspected on the remote sandbox. Verify the destination OpenCode installation, then retry setup.":
    "task:sessionOpenCodeCredentialInspectionFailed",
  "OpenCode credentials could not be exported from the Kandev host. Sign in on the host with a supported V2 CLI, then retry setup.":
    "task:sessionOpenCodeCredentialExportFailed",
  "OpenCode credentials could not be imported on the remote sandbox. Verify the destination OpenCode installation, then retry setup.":
    "task:sessionOpenCodeCredentialImportFailed",
};

export function openCodeCredentialReasonKey(reason?: string): string | undefined {
  return reason ? openCodeCredentialReasonKeys[reason] : undefined;
}

export function openCodeCredentialDetailMessage(
  reason: string | undefined,
  detail: string | undefined,
  translate: TFunction,
): string | undefined {
  const detailKey = detail ? openCodeCredentialDetailKeys[detail.trim()] : undefined;
  if (detailKey) return translate(detailKey);
  const key = openCodeCredentialReasonKey(reason);
  return key ? translate(key) : undefined;
}
