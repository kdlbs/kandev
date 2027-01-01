package profiles

import (
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	officeagents "github.com/kandev/kandev/internal/office/agents"
	officemodels "github.com/kandev/kandev/internal/office/models"
)

func TestCreateOfficeProfileNormalizesNativeErrors(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	for _, test := range []struct {
		name   string
		native error
		want   error
	}{
		{
			name:   "validation",
			native: fmt.Errorf("%w: %q", officeagents.ErrAgentNameRequired, "private-office-value"),
			want:   ErrOfficeProfileValidation,
		},
		{
			name:   "conflict",
			native: fmt.Errorf("%w: %q", officeagents.ErrAgentNameAlreadyExists, "private-office-value"),
			want:   ErrOfficeProfileConflict,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			office := &officeFixture{createErr: test.native}
			authorization := &authorizationFixture{officeWorkspace: true}
			service := NewService(&settingsFixture{}, office, authorization, authorization, nil)
			caller := profileCaller(identity, []string{"office-ws"}, "agent_profiles")

			_, err := service.CreateOfficeProfile(profileContext(identity), caller, "office-ws", CreateOfficeProfileRequest{
				Name: "Support agent", Role: string(officemodels.AgentRoleWorker),
				SuppliedFields: NewFieldSet("name", "role"),
			})
			if err != test.want {
				t.Fatalf("CreateOfficeProfile error = %v, want normalized error %v", err, test.want)
			}
		})
	}
}
