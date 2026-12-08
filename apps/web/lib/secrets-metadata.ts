import type { TFunction } from "i18next";
import type { SecretListItem } from "./types/http-secrets";

const ORG_POLICY_KEYS = {
  admins_only: "settings:orgSecretAdminsOnly",
  org: "settings:orgSecretMembers",
  selected_workspaces: "settings:orgSecretSelectedWorkspaces",
} as const;

/** Safe metadata supplied by the server; this does not evaluate access policy. */
export function orgSecretLabel(t: TFunction, secret: SecretListItem): string {
  return `${t("settings:orgSecretOwner")} / ${t(ORG_POLICY_KEYS[secret.access_policy ?? "admins_only"])}`;
}
