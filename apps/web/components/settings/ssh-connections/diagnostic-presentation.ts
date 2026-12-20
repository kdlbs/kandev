export type SSHRemedy = "edit" | "access" | "identity" | "trust";
export type SSHHop = "bastion" | "destination";
const remedies: Record<string, SSHRemedy> = {
  ssh_target_required: "edit",
  ssh_identity_required: "edit",
  ssh_trust_required: "trust",
  ssh_host_key_changed: "trust",
  ssh_bastion_not_ready: "access",
  ssh_authentication_rejected: "access",
  ssh_agent_unavailable: "identity",
  ssh_agent_empty: "identity",
  ssh_key_file_unavailable: "identity",
  ssh_managed_key_unavailable: "identity",
};
function diagnosticHop(hop?: string): SSHHop | undefined {
  return hop === "bastion" || hop === "destination" ? hop : undefined;
}
export function diagnosticIssue(code: string, hop?: string) {
  const known = Object.hasOwn(remedies, code);
  return {
    code: known ? code : "ssh_operation_failed",
    remedy: known ? remedies[code] : undefined,
    hop: diagnosticHop(hop),
    technicalCode: /^ssh_[a-z0-9_]{1,80}$/.test(code) ? code : undefined,
  };
}
