package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/coordinator"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/runtimeflags"
)

func TestCoordinatorLevelDerivesCumulativeRoutesAndTools(t *testing.T) {
	gin.SetMode(gin.TestMode)
	levels := []runtimeflags.CoordinatorLevel{
		runtimeflags.CoordinatorLevelDisabled,
		runtimeflags.CoordinatorLevelProposals,
		runtimeflags.CoordinatorLevelControl,
		runtimeflags.CoordinatorLevelAutonomy,
		runtimeflags.CoordinatorLevelMeasured,
	}
	for _, level := range levels {
		t.Run(string(level), func(t *testing.T) {
			caps := runtimeflags.CapabilitiesForLevel(level)
			cfg := &config.Config{}
			cfg.Features.Coordinator = caps.Coordinator
			cfg.Features.CoordinatorPhase2 = caps.Phase2
			cfg.Features.CoordinatorPhase3 = caps.Phase3
			cfg.Features.CoordinatorPhase31 = caps.Phase31
			normalized := runtimeflags.NormalizeCoordinatorFeatures(&cfg.Features)
			if normalized.Level != level || normalized.Phase2 != caps.Phase2 ||
				normalized.Phase3 != caps.Phase3 || normalized.Phase31 != caps.Phase31 {
				t.Fatalf("normalized = %+v, want %+v", normalized, caps)
			}

			svc, err := initCoordinatorWiring(context.Background(), newCoordinatorTestPool(t),
				newCoordinatorTestTracker(t), nil, nil, nil,
				cfg.Features.Coordinator, cfg.Features.CoordinatorPhase2,
				cfg.Features.CoordinatorPhase3, cfg.Features.CoordinatorPhase31, newTestLogger())
			if err != nil {
				t.Fatalf("initCoordinatorWiring: %v", err)
			}
			if level == runtimeflags.CoordinatorLevelDisabled {
				if svc != nil {
					t.Fatal("disabled level built a coordinator service")
				}
				return
			}
			if svc == nil || svc.Phase2Enabled() != caps.Phase2 ||
				svc.Phase3Enabled() != caps.Phase3 || svc.Phase31Enabled() != caps.Phase31 {
				t.Fatalf("service phases = %v/%v/%v, want %v/%v/%v",
					svc != nil && svc.Phase2Enabled(), svc != nil && svc.Phase3Enabled(),
					svc != nil && svc.Phase31Enabled(), caps.Phase2, caps.Phase3, caps.Phase31)
			}

			router := gin.New()
			coordinator.RegisterRoutes(router, svc, newTestLogger())
			routes := map[string]bool{}
			for _, route := range router.Routes() {
				routes[route.Method+" "+route.Path] = true
			}
			checks := []struct {
				route string
				want  bool
			}{
				{"GET /api/v1/workspaces/:id/coordinators", true},
				{"GET /api/v1/workspaces/:id/coordinators/:cid/settings", caps.Phase2},
				{"POST /api/v1/workspaces/:id/coordinators/setup", caps.Phase2},
				{"GET /api/v1/workspaces/:id/coordinators/:cid/activity", caps.Phase2},
				{"GET /api/v1/workspaces/:id/coordinators/:cid/autonomy", caps.Phase3},
				{"GET /api/v1/workspaces/:id/coordinators/:cid/pending-changes", caps.Phase3},
				{"PUT /api/v1/workspaces/:id/coordinators/:cid/pause", caps.Phase31},
				{"GET /api/v1/workspaces/:id/coordinators/:cid/measures", caps.Phase31},
			}
			for _, check := range checks {
				if routes[check.route] != check.want {
					t.Fatalf("route %s present = %v, want %v", check.route, routes[check.route], check.want)
				}
			}

			tools := map[string]bool{}
			for _, name := range coordinator.ToolNamesPhase31(
				coordinator.PhaseOnePolicy(), caps.Phase2, caps.Phase3, caps.Phase31,
			) {
				tools[name] = true
			}
			if tools["list_coordinator_activity_kandev"] != caps.Phase2 ||
				tools["propose_improvement_kandev"] != caps.Phase3 ||
				tools["list_coordinator_turns_kandev"] != caps.Phase31 {
				t.Fatalf("tool gating activity/improvement/turns = %v/%v/%v, want %v/%v/%v",
					tools["list_coordinator_activity_kandev"],
					tools["propose_improvement_kandev"],
					tools["list_coordinator_turns_kandev"],
					caps.Phase2, caps.Phase3, caps.Phase31)
			}

			workers := recordPhase3WorkerRegistrations(t, svc)
			for _, name := range phase3WorkerNames {
				want := 0
				if caps.Phase3 {
					want = 1
				}
				if workers[name] != want {
					t.Fatalf("worker hook %s registrations = %d, want %d", name, workers[name], want)
				}
			}
		})
	}
}

var phase3WorkerNames = []string{
	"containment", "spend", "wake", "delivery", "relay", "reply", "automatic", "improvements",
}

func recordPhase3WorkerRegistrations(t *testing.T, svc *coordinator.Service) map[string]int {
	t.Helper()
	called := map[string]int{}
	saved := []coordinatorRegistration{
		registerCoordinatorContainment, registerCoordinatorSpend,
		registerCoordinatorWake, registerCoordinatorDelivery,
		registerCoordinatorRelay, registerCoordinatorReply,
		registerCoordinatorAutomatic, registerCoordinatorImprovements,
	}
	origPass := runCoordinatorBackgroundPass
	defer func() {
		runCoordinatorBackgroundPass = origPass
		registerCoordinatorContainment, registerCoordinatorSpend = saved[0], saved[1]
		registerCoordinatorWake, registerCoordinatorDelivery = saved[2], saved[3]
		registerCoordinatorRelay, registerCoordinatorReply = saved[4], saved[5]
		registerCoordinatorAutomatic, registerCoordinatorImprovements = saved[6], saved[7]
	}()
	runCoordinatorBackgroundPass = func(context.Context, time.Time, []func(context.Context, time.Time)) func() {
		return func() {}
	}
	spy := func(name string) coordinatorRegistration {
		return func(*gin.Engine, bus.EventBus, *coordinator.Service, *logger.Logger) func(context.Context, time.Time) {
			called[name]++
			return func(context.Context, time.Time) {}
		}
	}
	registerCoordinatorContainment, registerCoordinatorSpend = spy(phase3WorkerNames[0]), spy(phase3WorkerNames[1])
	registerCoordinatorWake, registerCoordinatorDelivery = spy(phase3WorkerNames[2]), spy(phase3WorkerNames[3])
	registerCoordinatorRelay, registerCoordinatorReply = spy(phase3WorkerNames[4]), spy(phase3WorkerNames[5])
	registerCoordinatorAutomatic, registerCoordinatorImprovements = spy(phase3WorkerNames[6]), spy(phase3WorkerNames[7])

	registerCoordinatorRoutes(routeParams{
		ctx: context.Background(), router: gin.New(),
		services: &Services{Coordinator: svc}, log: newTestLogger(),
	})
	return called
}
