import type { SsoBinding, SsoRoleRule } from "@/lib/api/domains/auth-api";

export const SSO_UNIT_ROLES = ["viewer", "collaborator", "maintainer"] as const;

export type SsoPolicyDraft = {
  admissionDomainsText: string;
  admissionGroupsText: string;
  adminGroupsText: string;
  unitRules: SsoRoleRule[];
};

export type SsoPolicyDraftErrors = Partial<
  Record<
    "admissionDomains" | "admissionGroups" | "adminGroups" | "unitRules" | "policy" | "password",
    string
  >
>;

export function splitGroupList(value: string): string[] {
  return value
    .split(/[\n,]+/)
    .map((part) => part.trim())
    .filter(Boolean);
}

export function normalizeGroupList(values: string[]): string[] {
  return Array.from(new Set(values)).sort();
}

export function draftFromBinding(binding: SsoBinding): SsoPolicyDraft {
  const adminRules = binding.role_rules.filter((rule) => rule.role === "admin");
  const unitRules = binding.role_rules
    .filter((rule) => SSO_UNIT_ROLES.includes(rule.role as (typeof SSO_UNIT_ROLES)[number]))
    .map((rule) => ({ ...rule }));
  return {
    admissionDomainsText: [...binding.admission_domains].join(", "),
    admissionGroupsText: [...binding.admission_groups].join(", "),
    adminGroupsText: adminRules.map((rule) => rule.group).join(", "),
    unitRules,
  };
}

export function draftRoleRules(draft: SsoPolicyDraft): SsoRoleRule[] {
  const adminRules: SsoRoleRule[] = splitGroupList(draft.adminGroupsText).map((group) => ({
    group,
    role: "admin",
  }));
  const unitRules = draft.unitRules.map((rule) => ({
    id: rule.id ?? "",
    group: rule.group,
    role: rule.role,
    unit_id: rule.unit_id ?? "",
  }));
  return [...adminRules, ...unitRules];
}

export function draftRequiredGroups(draft: SsoPolicyDraft): string[] {
  const groups = [
    ...splitGroupList(draft.admissionGroupsText),
    ...splitGroupList(draft.adminGroupsText),
    ...draft.unitRules.map((rule) => rule.group),
  ];
  return normalizeGroupList(groups);
}

export function changedGroups(
  previous: string[],
  next: string[],
): { added: string[]; removed: string[] } {
  const previousSet = new Set(previous);
  const nextSet = new Set(next);
  return {
    added: next.filter((group) => !previousSet.has(group)),
    removed: previous.filter((group) => !nextSet.has(group)),
  };
}

export function validatePolicyDraft(draft: SsoPolicyDraft): {
  errors: SsoPolicyDraftErrors;
  firstInvalidId: string | null;
} {
  const errors: SsoPolicyDraftErrors = {};
  const domains = splitGroupList(draft.admissionDomainsText);
  const admissionGroups = splitGroupList(draft.admissionGroupsText);
  const adminGroups = splitGroupList(draft.adminGroupsText);
  if (domains.length + admissionGroups.length === 0) {
    errors.admissionGroups = "settings:ssoErrorAdmissionRequired";
  }
  if (draft.unitRules.length > 0) {
    for (const rule of draft.unitRules) {
      if (!rule.group.trim() || !rule.unit_id || !SSO_UNIT_ROLES.includes(rule.role as never)) {
        errors.unitRules = "settings:ssoErrorRuleIncomplete";
        break;
      }
    }
  }
  if (domains.length === 0 && adminGroups.some((group) => admissionGroups.includes(group))) {
    errors.adminGroups = "settings:ssoErrorAdminOverlap";
  }
  let firstInvalidId: string | null = null;
  if (errors.admissionGroups !== undefined) {
    firstInvalidId = "sso-admission-groups";
  } else if (errors.unitRules !== undefined) {
    firstInvalidId = "sso-rule-list";
  } else if (errors.adminGroups !== undefined) {
    firstInvalidId = "sso-admin-groups";
  }
  return { errors, firstInvalidId };
}

export function policyPayload(
  draft: SsoPolicyDraft,
  revision: number,
  password: string,
  enabled: boolean,
) {
  return {
    revision,
    password,
    enabled,
    admission_domains: splitGroupList(draft.admissionDomainsText),
    admission_groups: splitGroupList(draft.admissionGroupsText),
    role_rules: draftRoleRules(draft),
  };
}
