package authz

import "testing"

func TestMaintainerAuthorityAndRoleMaximum(t *testing.T) {
	subject := Subject{UserID: "maintainer", OrgRole: OrgRoleMember}
	for _, ref := range []WorkspaceRef{
		{OwnerID: "owner", MemberRole: WorkspaceRoleMaintainer, InheritedRole: WorkspaceRoleViewer},
		{OwnerID: "owner", MemberRole: WorkspaceRoleCollaborator, InheritedRole: WorkspaceRoleMaintainer},
	} {
		decision := ResolveWorkspace(subject, ref)
		if decision.Role != WorkspaceRoleMaintainer {
			t.Fatalf("role = %q", decision.Role)
		}
		for _, scope := range []Scope{ScopeWorkspaceRead, ScopeTaskWrite, ScopeSessionPrompt, ScopeSessionControl, ScopeSessionExec, ScopeRepositoryManage, ScopeWorkspaceConfigure, ScopeTeamConfigManage} {
			if !decision.Has(scope) {
				t.Errorf("maintainer missing %s", scope)
			}
		}
		for _, scope := range []Scope{ScopeWorkspaceManage, ScopeSecretManage, ScopeMemberManage} {
			if decision.Has(scope) {
				t.Errorf("maintainer has owner scope %s", scope)
			}
		}
	}
	if !IsAssignableWorkspaceRole(WorkspaceRoleMaintainer) {
		t.Fatal("maintainer must be assignable")
	}
	if NormalizeWorkspaceRole("maintainer") != WorkspaceRoleMaintainer {
		t.Fatal("maintainer must normalize")
	}
	owner := ResolveWorkspace(subject, WorkspaceRef{OwnerID: "owner", MemberRole: WorkspaceRoleMaintainer, InheritedRole: WorkspaceRoleOwner})
	if owner.Role != WorkspaceRoleOwner {
		t.Fatal("owner must outrank maintainer")
	}
}

func TestTeamResourceManagementRequiresReachAndAuthority(t *testing.T) {
	for _, role := range []WorkspaceRole{WorkspaceRoleNone, WorkspaceRoleViewer, WorkspaceRoleCollaborator, WorkspaceRoleMaintainer, WorkspaceRoleOwner} {
		for _, team := range []bool{false, true} {
			want := role == WorkspaceRoleOwner || (role == WorkspaceRoleMaintainer && team)
			if got := CanManageTeamResource(decide(role), team); got != want {
				t.Errorf("role %q team %v = %v, want %v", role, team, got, want)
			}
		}
	}
	if CanManageTeamResource(Decision{Scopes: NewSet(ScopeSecretManage, ScopeTeamConfigManage)}, true) {
		t.Fatal("unreadable resource must stay hidden")
	}
}
