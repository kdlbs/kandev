package policy

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

var (
	ErrInvalidType  = errors.New("unknown executor type")
	ErrHostDisabled = errors.New("host execution is disabled on this instance")
	ErrTypeDisabled = errors.New("executor type is disabled on this instance")
)

const statusUnavailable = "unavailable"

var providerID = regexp.MustCompile("^" + models.ExecutorProviderIDPrefix + "[0-9a-f]{32}$")

// IsProviderID recognizes the stable executor ID assigned by the host plugin catalog.
func IsProviderID(id string) bool { return providerID.MatchString(id) }

var types = []models.ExecutorType{
	models.ExecutorTypeLocal, models.ExecutorTypeWorktree, models.ExecutorTypeLocalDocker,
	models.ExecutorTypeRemoteDocker, models.ExecutorTypeSSH, models.ExecutorTypeSprites,
	models.ExecutorTypeKubernetes, models.ExecutorTypePluginRemote,
}

type Settings struct {
	Revision uint64   `json:"revision"`
	Disabled []string `json:"disabled"`
}

type View struct {
	Settings
	Locked    []string          `json:"locked"`
	Types     []string          `json:"types"`
	Effective map[string]string `json:"effective"`
	Status    string            `json:"status"`
}

type Policy struct {
	gate      sync.Mutex
	update    sync.Mutex
	view      atomic.Pointer[View]
	store     settingsStore
	localJobs map[*context.CancelFunc]struct{}
	users     map[string]int
	released  chan struct{}
}

func ParseTypes(input string) ([]string, error) {
	if strings.TrimSpace(input) == "" {
		return []string{}, nil
	}
	return normalizeTypes(strings.Split(input, ","))
}

func normalizeTypes(input []string) ([]string, error) {
	out := make([]string, 0, len(input))
	for _, value := range input {
		value = strings.TrimSpace(value)
		if !slices.Contains(types, models.ExecutorType(value)) && !IsProviderID(value) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidType, value)
		}
		out = append(out, value)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func New(locked []string, settings Settings) *Policy {
	p := &Policy{localJobs: make(map[*context.CancelFunc]struct{}), users: make(map[string]int), released: make(chan struct{})}
	p.view.Store(newView(locked, settings, "applying"))
	return p
}

func newView(locked []string, settings Settings, status string) *View {
	view := &View{Settings: settings, Locked: locked, Status: status, Effective: make(map[string]string)}
	for _, kind := range types {
		view.Types = append(view.Types, string(kind))
	}
	for _, kind := range settings.Disabled {
		view.Effective[kind] = "administrator"
	}
	for _, kind := range locked {
		view.Effective[kind] = "deployment"
	}
	if view.Effective["local"] != "" && view.Effective["worktree"] == "" {
		view.Effective["worktree"] = "local_dependency"
	}
	return view
}

func (p *Policy) View() View {
	return *p.view.Load()
}

func (p *Policy) Check(kind string) error {
	if p == nil {
		return nil
	}
	return check(p.view.Load(), canonicalKind(kind))
}

func canonicalKind(kind string) string {
	switch kind = strings.TrimSpace(kind); kind {
	case "", "local_pc", "standalone", string(models.ExecutorTypeMockRemote):
		return string(models.ExecutorTypeLocal)
	default:
		return kind
	}
}

func check(view *View, kind string) error {
	if view.Status == statusUnavailable {
		return ErrCleanup
	}
	if view.Effective["local"] != "" && (kind == "local" || kind == "worktree") {
		return ErrHostDisabled
	}
	if strings.HasPrefix(kind, models.ExecutorProviderIDPrefix) {
		if view.Effective[string(models.ExecutorTypePluginRemote)] != "" {
			return fmt.Errorf("%w: %s", ErrTypeDisabled, models.ExecutorTypePluginRemote)
		}
		// A legacy record without provider identity cannot prove it is exempt.
		if kind == models.ExecutorProviderIDPrefix {
			for restricted := range view.Effective {
				if providerID.MatchString(restricted) {
					return fmt.Errorf("%w: unresolved plugin provider", ErrTypeDisabled)
				}
			}
		}
	}
	if view.Effective[kind] != "" {
		return fmt.Errorf("%w: %s", ErrTypeDisabled, kind)
	}
	return nil
}

// Admit protects process creation and ownership registration from policy saves.
func (p *Policy) Admit(kind string) (func(), error) {
	if p == nil {
		return func() {}, nil
	}
	p.gate.Lock()
	defer p.gate.Unlock()
	kind = canonicalKind(kind)
	if err := check(p.view.Load(), kind); err != nil {
		return nil, err
	}
	return p.trackLocked(kind, nil), nil
}

// AdmitLocalJob cancels active host work when Local is disabled and waits for its release.
func (p *Policy) AdmitLocalJob(ctx context.Context) (context.Context, func(), error) {
	if p == nil {
		return ctx, func() {}, nil
	}
	p.gate.Lock()
	defer p.gate.Unlock()
	if err := p.Check("local"); err != nil {
		return ctx, nil, err
	}
	jobCtx, cancel := context.WithCancel(ctx)
	p.localJobs[&cancel] = struct{}{}
	return jobCtx, p.trackLocked("local", &cancel), nil
}

func (p *Policy) trackLocked(kind string, cancel *context.CancelFunc) func() {
	p.users[kind]++
	return sync.OnceFunc(func() {
		p.gate.Lock()
		defer p.gate.Unlock()
		if cancel != nil {
			(*cancel)()
			delete(p.localJobs, cancel)
		}
		p.users[kind]--
		if p.users[kind] == 0 {
			delete(p.users, kind)
		}
		close(p.released)
		p.released = make(chan struct{})
	})
}

func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrHostDisabled):
		return "host_execution_disabled"
	case errors.Is(err, ErrTypeDisabled):
		return "executor_type_disabled"
	default:
		return ""
	}
}

// Denial describes a policy rejection in API responses.
type Denial struct {
	Message string `json:"error"`
	Code    string `json:"error_code"`
}

func DescribeDenial(err error) Denial {
	message := ErrTypeDisabled.Error()
	if errors.Is(err, ErrHostDisabled) {
		message = ErrHostDisabled.Error()
	}
	return Denial{Message: message, Code: ErrorCode(err)}
}
