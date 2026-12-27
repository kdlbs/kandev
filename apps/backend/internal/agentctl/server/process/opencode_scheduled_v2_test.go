package process

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acpv2"
)

var (
	_ openCodePluginScheduledBindingSource  = (*acpv2.Adapter)(nil)
	_ openCodePluginScheduledAdmissionGuard = (*acpv2.Adapter)(nil)
	_ openCodePluginAdmissionGuard          = (*acpv2.Adapter)(nil)
	_ openCodePluginAdmissionValidator      = (*acpv2.Adapter)(nil)
)

func TestOpenCodeACPv2ScheduledPluginContracts(t *testing.T) {
	var adapter *acpv2.Adapter
	if _, ok := adapter.OpenCodePluginScheduledBinding(); ok {
		t.Fatal("nil ACP v2 adapter reported a scheduled binding")
	}
}
