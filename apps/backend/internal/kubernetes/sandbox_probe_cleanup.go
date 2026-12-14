package kubernetes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

const sandboxProbeCleanupTimeout = 45 * time.Second

type sandboxProbeCleanupRecord struct {
	Config  agentkubernetes.ExecutorConfig
	Cluster string
	Name    string
	Claim   bool
	Nonce   string
	UID     types.UID
	RetryAt time.Time
}

type sandboxProbeCleanupJournal struct {
	dir     string
	clients ClientFactory
	log     *logger.Logger
}

func newSandboxProbeCleanupJournal(dir string, clients ClientFactory, log *logger.Logger) *sandboxProbeCleanupJournal {
	return &sandboxProbeCleanupJournal{dir: dir, clients: clients, log: log}
}

func (h *Handler) recordSandboxProbeCleanup(
	client *agentkubernetes.Client, config agentkubernetes.ExecutorConfig, probe *unstructured.Unstructured,
) (*sandboxProbeCleanupRecord, error) {
	if h.probeCleanups == nil {
		return nil, nil
	}
	cluster := sandboxProbeCluster(client.RESTConfig)
	if cluster == "" {
		return nil, errors.New("could not identify the Sandbox probe cluster for cleanup")
	}
	// Give the live request and its detached cleanup time to finish first.
	retryDelay := time.Duration(config.RequestTimeoutSeconds)*time.Second + 2*sandboxProbeCleanupTimeout
	entry := sandboxProbeCleanupRecord{
		Config: config, Cluster: cluster, Name: probe.GetName(),
		Claim:   probe.GetKind() == agentkubernetes.SandboxClaimKind,
		Nonce:   probe.GetAnnotations()[agentkubernetes.CreateNonceAnnotation],
		RetryAt: time.Now().Add(retryDelay),
	}
	if err := h.probeCleanups.save(entry); err != nil {
		return nil, errors.New("could not record Sandbox probe for cleanup")
	}
	return &entry, nil
}

func (j *sandboxProbeCleanupJournal) start(parent context.Context) func() error {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		j.sweep(ctx, time.Now())
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				j.sweep(ctx, now)
			}
		}
	}()
	return func() error {
		cancel()
		<-done
		return nil
	}
}

func (j *sandboxProbeCleanupJournal) sweep(ctx context.Context, now time.Time) {
	entries, err := os.ReadDir(j.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			j.report("could not read Sandbox probe cleanup journal", "")
		}
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			j.retry(ctx, entry.Name(), now)
		}
	}
}

func (j *sandboxProbeCleanupJournal) retry(ctx context.Context, filename string, now time.Time) {
	path := filepath.Join(j.dir, filename)
	contents, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var entry sandboxProbeCleanupRecord
	if err != nil || json.Unmarshal(contents, &entry) != nil || filename != entry.Name+".json" {
		j.report("could not read Sandbox probe cleanup record", filename)
		return
	}
	if now.Before(entry.RetryAt) {
		return
	}
	if err := j.reconcile(ctx, entry); err != nil {
		j.report("Sandbox probe cleanup remains pending", entry.Name)
		return
	}
	j.forget(entry.Name)
}

func (j *sandboxProbeCleanupJournal) reconcile(ctx context.Context, entry sandboxProbeCleanupRecord) error {
	client, err := j.clients(entry.Config)
	if err != nil || client == nil || sandboxProbeCluster(client.RESTConfig) != entry.Cluster {
		return errors.New("recorded Sandbox probe cluster is unavailable")
	}
	dynamicClient, err := client.SandboxClient()
	if err != nil {
		return err
	}
	resource := agentkubernetes.SandboxResource
	kind := agentkubernetes.SandboxKind
	if entry.Claim {
		resource = agentkubernetes.SandboxClaimResource
		kind = agentkubernetes.SandboxClaimKind
	}
	endpoint := dynamicClient.Resource(resource).Namespace(entry.Config.Namespace)
	ctx, cancel := context.WithTimeout(ctx, sandboxProbeCleanupTimeout)
	defer cancel()
	current, err := endpoint.Get(ctx, entry.Name, metav1.GetOptions{})
	err = agentkubernetes.SandboxRootLookupError(err, entry.Name)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	apiVersion := resource.GroupVersion().String()
	if !entry.hasCoordinates(current, apiVersion, kind) {
		return errors.New("could not verify the Sandbox probe lookup")
	}
	if entry.isForeign(current) {
		return nil
	}
	if !entry.matches(current, apiVersion, kind) {
		return errors.New("could not verify Sandbox probe ownership")
	}
	return deleteSandboxProbe(ctx, endpoint, current)
}

func (e sandboxProbeCleanupRecord) hasCoordinates(current *unstructured.Unstructured, apiVersion, kind string) bool {
	return current != nil && current.GetUID() != "" && current.GetNamespace() == e.Config.Namespace &&
		current.GetName() == e.Name && current.GetKind() == kind && current.GetAPIVersion() == apiVersion
}

func (e sandboxProbeCleanupRecord) isForeign(current *unstructured.Unstructured) bool {
	if e.UID != "" {
		return current.GetUID() != e.UID
	}
	return current.GetAnnotations()[agentkubernetes.CreateNonceAnnotation] != e.Nonce
}

func (e sandboxProbeCleanupRecord) matches(current *unstructured.Unstructured, apiVersion, kind string) bool {
	labels, err := agentkubernetes.OwnershipLabels(sandboxProbeIdentity(e.Name))
	if err != nil {
		return false
	}
	expected := &unstructured.Unstructured{Object: map[string]any{}}
	expected.SetName(e.Name)
	expected.SetNamespace(e.Config.Namespace)
	expected.SetUID(e.UID)
	expected.SetAPIVersion(apiVersion)
	expected.SetKind(kind)
	expected.SetLabels(labels)
	expected.SetAnnotations(map[string]string{agentkubernetes.CreateNonceAnnotation: e.Nonce})
	return sameSandboxProbe(current, expected)
}

func (j *sandboxProbeCleanupJournal) save(entry sandboxProbeCleanupRecord) error {
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(j.dir, "probe-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	writeErr := json.NewEncoder(file).Encode(entry)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(j.dir, entry.Name+".json"))
}

func (j *sandboxProbeCleanupJournal) forget(name string) {
	if err := os.Remove(filepath.Join(j.dir, name+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		j.report("could not remove Sandbox probe cleanup record", name)
	}
}

func (j *sandboxProbeCleanupJournal) report(message, name string) {
	if j.log != nil {
		j.log.Debug(message, zap.String("probe", name))
	}
}

func sandboxProbeCluster(config *rest.Config) string {
	if config == nil {
		return ""
	}
	ca := config.CAData
	if len(ca) == 0 && config.CAFile != "" {
		var err error
		ca, err = os.ReadFile(config.CAFile)
		if err != nil {
			return ""
		}
	}
	hash := sha256.Sum256([]byte(config.Host + "\x00" + config.ServerName + "\x00" + string(ca)))
	return hex.EncodeToString(hash[:])
}
