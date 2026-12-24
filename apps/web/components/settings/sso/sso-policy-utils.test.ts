import { describe, expect, it } from "vitest";
import type { SsoBinding } from "@/lib/api/domains/auth-api";
import {
  changedGroups,
  draftFromBinding,
  draftRequiredGroups,
  policyPayload,
  validatePolicyDraft,
  type SsoPolicyDraft,
} from "./sso-policy-utils";

const IDP_ORIGIN = "https://idp.example";
const UNIT_ID = "unit-1";
const TEAM = "team";
const ADMIN = "platform-admin";
const binding: SsoBinding = {
  id: "binding-1",
  plugin_id: "plugin-1",
  provider_id: "provider-1",
  issuer: IDP_ORIGIN,
  authorization_endpoint: `${IDP_ORIGIN}/auth`,
  canonical_origin: "https://team.example",
  callback_url: "https://team.example/api/v1/sso/binding-1/callback",
  client_id: "client-1",
  group_claim: "groups",
  default_role: "member",
  admission_domains: ["example.com"],
  admission_groups: [TEAM],
  role_rules: [
    { group: ADMIN, role: "admin" },
    { id: "rule-team", group: TEAM, role: "maintainer", unit_id: UNIT_ID },
  ],
  required_groups: [ADMIN, TEAM],
  required_groups_sha256: "digest",
  trust_unverified_email: false,
  sync_role: false,
  org_id: "",
  scope_kind: "instance",
  package_digest: "package",
  revision: 3,
  enabled: true,
  suspended: false,
  config_sha256: "config",
  approved_digest: "approved",
  coverage_sha256: "digest",
  coverage_approved: true,
  status: "active",
  recovery_ready: true,
  pending_write: false,
};

function draft(overrides: Partial<SsoPolicyDraft> = {}): SsoPolicyDraft {
  return { ...draftFromBinding(binding), ...overrides };
}

describe("sso policy utils", () => {
  it("derives exact sorted deduplicated required groups from all sections", () => {
    const change = draft({
      admissionGroupsText: "team, release",
      adminGroupsText: "platform-admin, release",
      unitRules: [{ id: "r1", group: TEAM, role: "viewer", unit_id: UNIT_ID }],
    });
    expect(draftRequiredGroups(change)).toEqual([ADMIN, "release", TEAM]);
  });

  it("computes added and removed exact group IDs independent of order", () => {
    expect(changedGroups([TEAM, ADMIN], [TEAM, "release-admin"])).toEqual({
      added: ["release-admin"],
      removed: [ADMIN],
    });
  });

  it("requires admission and validates admin overlap only for group-only admission", () => {
    expect(
      validatePolicyDraft(draft({ admissionDomainsText: "", admissionGroupsText: "" }))
        .firstInvalidId,
    ).toBe("sso-admission-groups");
    expect(
      validatePolicyDraft(
        draft({
          admissionDomainsText: "",
          admissionGroupsText: TEAM,
          adminGroupsText: TEAM,
        }),
      ).firstInvalidId,
    ).toBe("sso-admin-groups");
    expect(
      validatePolicyDraft(
        draft({
          admissionDomainsText: "example.com",
          admissionGroupsText: "",
          adminGroupsText: ADMIN,
        }),
      ).firstInvalidId,
    ).toBeNull();
  });

  it("serializes policy fields with the current revision and separate enabled state", () => {
    const payload = policyPayload(draft(), 7, "password", true);
    expect(payload).toMatchObject({
      revision: 7,
      password: "password",
      enabled: true,
      admission_domains: ["example.com"],
      role_rules: [
        { group: ADMIN, role: "admin" },
        { id: "rule-team", group: TEAM, role: "maintainer", unit_id: UNIT_ID },
      ],
    });
  });
});
