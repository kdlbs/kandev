import { describe, expect, it } from "vitest";
import {
  canCreateTeamResource,
  canEditRepositorySecretBindings,
  canManageWorkspaceResource,
} from "./workspace-resource-management";

describe("workspace resource management", () => {
  it("lets maintainers create resources but requires server authority to edit existing resources", () => {
    const scopes = ["workspace.read", "team.config.manage"];
    expect(canCreateTeamResource(false, scopes)).toBe(true);
    expect(canManageWorkspaceResource(false, scopes, { can_manage: true })).toBe(true);
    expect(canManageWorkspaceResource(false, scopes, { can_manage: false })).toBe(false);
    expect(canManageWorkspaceResource(false, scopes, {})).toBe(false);
  });

  it("preserves owner and unauthenticated behavior without overriding explicit denials", () => {
    expect(canManageWorkspaceResource(false, ["secret.manage"], {})).toBe(true);
    expect(canManageWorkspaceResource(false, ["secret.manage"], { can_manage: false })).toBe(false);
    expect(canManageWorkspaceResource(true, undefined, { can_manage: false })).toBe(true);
    expect(canCreateTeamResource(false, ["workspace.read"])).toBe(false);
  });

  it("requires repository and secret management to edit repository secret bindings", () => {
    const [repositoryManage, secretManage] = ["repository.manage", "secret.manage"];
    expect(canEditRepositorySecretBindings(false, [repositoryManage, secretManage])).toBe(true);
    expect(canEditRepositorySecretBindings(false, ["team.config.manage", repositoryManage])).toBe(
      false,
    );
    expect(canEditRepositorySecretBindings(false, [secretManage])).toBe(false);
    expect(canEditRepositorySecretBindings(true, undefined)).toBe(true);
  });
});
