package lifecycle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

type continuityDockerVolume struct {
	name   string
	labels map[string]string
}

type continuityDockerContainer struct {
	id     string
	state  string
	mounts []map[string]interface{}
}

type continuityDockerEngine struct {
	files         map[string]bool
	mu            sync.Mutex
	volumes       map[string]*continuityDockerVolume
	containers    map[string]*continuityDockerContainer
	requests      []string
	creates       int
	deletes       []string
	stops         []string
	inspectStatus map[string]int
	inspectDelays map[string]time.Duration
	client        *docker.Client
}

func newContinuityDockerEngine(t *testing.T) *continuityDockerEngine {
	t.Helper()
	engine := &continuityDockerEngine{
		volumes:    map[string]*continuityDockerVolume{},
		containers: map[string]*continuityDockerContainer{},
	}
	server := httptest.NewServer(http.HandlerFunc(engine.serveHTTP))
	t.Cleanup(server.Close)
	client, err := docker.NewRemoteClient(docker.RemoteTransport{
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		},
	}, newTestDockerLogger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	engine.client = client
	return engine
}

func (e *continuityDockerEngine) serveHTTP(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	e.requests = append(e.requests, r.Method+" "+r.URL.Path)
	e.mu.Unlock()
	w.Header().Set("Api-Version", "1.51")
	w.Header().Set("Ostype", "linux")
	path := r.URL.Path
	if r.Method == http.MethodHead && strings.HasSuffix(path, "/_ping") {
		w.WriteHeader(http.StatusOK)
		return
	}
	if strings.HasSuffix(path, "/version") {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ApiVersion":"1.51","Arch":"amd64"}`))
		return
	}
	if strings.HasSuffix(path, "/volumes/create") && r.Method == http.MethodPost {
		var body struct {
			Name   string            `json:"Name"`
			Labels map[string]string `json:"Labels"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
			http.Error(w, `{"message":"invalid volume"}`, http.StatusBadRequest)
			return
		}
		e.mu.Lock()
		volume := e.volumes[body.Name]
		if volume == nil {
			volume = &continuityDockerVolume{name: body.Name, labels: body.Labels}
			e.volumes[body.Name] = volume
			e.creates++
		}
		e.mu.Unlock()
		writeContinuityDockerVolume(w, http.StatusCreated, volume)
		return
	}
	if strings.Contains(path, "/volumes/") {
		rest := path[strings.Index(path, "/volumes/")+len("/volumes/"):]
		name := strings.Split(rest, "/")[0]
		switch r.Method {
		case http.MethodGet:
			e.mu.Lock()
			volume := e.volumes[name]
			e.mu.Unlock()
			if volume == nil {
				http.Error(w, `{"message":"no such volume"}`, http.StatusNotFound)
				return
			}
			writeContinuityDockerVolume(w, http.StatusOK, volume)
		case http.MethodDelete:
			e.mu.Lock()
			_, found := e.volumes[name]
			delete(e.volumes, name)
			if found {
				e.deletes = append(e.deletes, name)
			}
			e.mu.Unlock()
			if !found {
				http.Error(w, `{"message":"no such volume"}`, http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if strings.Contains(path, "/containers/") {
		e.serveContainers(w, r, path)
		return
	}
	http.NotFound(w, r)
}

func (e *continuityDockerEngine) serveContainers(w http.ResponseWriter, r *http.Request, path string) {
	rest := path[strings.Index(path, "/containers/")+len("/containers/"):]
	parts := strings.Split(rest, "/")
	id := parts[0]
	switch {
	case len(parts) == 2 && parts[1] == "json" && r.Method == http.MethodGet:
		e.inspectContainer(w, r, id)
	case len(parts) == 2 && parts[1] == "archive" && r.Method == http.MethodHead:
		e.mu.Lock()
		found := e.files[r.URL.Query().Get("path")]
		e.mu.Unlock()
		if !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString([]byte(`{"name":"delivery.bbolt"}`)))
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && (strings.HasSuffix(path, "/kill") || strings.HasSuffix(path, "/stop")):
		e.mu.Lock()
		e.stops = append(e.stops, id)
		e.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (e *continuityDockerEngine) inspectContainer(w http.ResponseWriter, r *http.Request, id string) {
	e.mu.Lock()
	container := e.containers[id]
	status := e.inspectStatus[id]
	delay := e.inspectDelays[id]
	e.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	if status != 0 && status != http.StatusNotFound {
		http.Error(w, `{"message":"daemon temporarily unavailable"}`, status)
		return
	}
	if status == http.StatusNotFound || container == nil {
		http.Error(w, `{"message":"no such container"}`, http.StatusNotFound)
		return
	}
	state := container.state
	if state == "" {
		state = "running"
	}
	mounts := make([]map[string]interface{}, 0, len(container.mounts))
	for _, mount := range container.mounts {
		copyMount := copyContinuityDockerMount(mount)
		mounts = append(mounts, copyMount)
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"Id": id, "Name": "/" + id,
		"Config": map[string]interface{}{"Image": "example.test/agent:latest"},
		"State":  map[string]interface{}{"Status": state, "Running": state == "running"},
		"Mounts": mounts,
	})
}

func copyContinuityDockerMount(mount map[string]interface{}) map[string]interface{} {
	copyMount := map[string]interface{}{}
	for key, value := range mount {
		copyMount[key] = value
	}
	if copyMount["Source"] == nil {
		copyMount["Source"] = "/var/lib/docker/volumes/" + dockerMountString(copyMount["Name"]) + "/_data"
	}
	if copyMount["Driver"] == nil {
		copyMount["Driver"] = "local"
	}
	if copyMount["RW"] == nil {
		copyMount["RW"] = true
	}
	return copyMount
}

func dockerMountString(value interface{}) string {
	text, _ := value.(string)
	return text
}

func writeContinuityDockerVolume(w http.ResponseWriter, status int, volume *continuityDockerVolume) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"Name": volume.name, "Driver": "local",
		"Mountpoint": "/var/lib/docker/volumes/" + volume.name + "/_data",
		"Labels":     volume.labels,
	})
}

func continuityDockerRequest(t *testing.T, owner string, reconnect bool) *ExecutorCreateRequest {
	t.Helper()
	metadata := map[string]interface{}{}
	if reconnect {
		metadata[MetadataKeyContainerID] = "container-old"
	}
	req := &ExecutorCreateRequest{
		InstanceID: "execution-" + owner, TaskID: "task-docker", TaskEnvironmentID: "environment-docker",
		SessionID: "session-docker", DurableJournalHostRoot: t.TempDir(),
		DurableJournalOwnerID: owner, Metadata: metadata,
	}
	if reconnect {
		req.PreviousExecutionID = "previous-docker"
	}
	return req
}

func continuityDockerContainerInfo(id, volume string) *docker.ContainerInfo {
	return &docker.ContainerInfo{
		ID: id, State: containerStateRunning,
		MountDetails: []docker.MountInfo{{
			Type: "volume", Name: volume, Destination: durableJournalContainerRoot, ReadWrite: true,
		}},
	}
}

func testRemoteContinuityDockerRecovery(t *testing.T) {
	ctx := context.Background()
	engine := newContinuityDockerEngine(t)
	client := engine.client
	req := continuityDockerRequest(t, "session-docker-owner", false)
	config, err := buildDockerContainerConfig(req, string(models.ExecutorTypeRemoteDocker))
	require.NoError(t, err)
	volumeName := dockerJournalVolumeName(req)
	require.Equal(t, volumeName, config.JournalVolume)
	require.False(t, config.JournalVolumeRequireExisting)
	require.Empty(t, config.DurableJournalHostPath)
	require.Equal(t, "/var/lib/kandev/agentctl-journals/session-docker-owner/delivery.bbolt",
		config.DurableJournalContainerPath)
	mount, ok := dockerJournalVolumeMount(config)
	require.True(t, ok)
	require.True(t, mount.Volume)
	require.True(t, mount.NoCopy)
	require.Equal(t, durableJournalContainerRoot, mount.Target)
	require.Equal(t, volumeName, mount.Source)

	created, err := prepareDockerJournalVolume(ctx, client, config, req)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, 1, engine.creates)
	stored := engine.volumes[volumeName]
	require.NotNil(t, stored)
	require.Equal(t, "true", stored.labels[dockerJournalVolumeLabelManaged])
	require.Equal(t, durableJournalContainerRoot, stored.labels[dockerJournalVolumeLabelJournalRoot])
	require.Equal(t, "environment-docker", stored.labels[dockerJournalVolumeLabelEnvironment])
	recordDockerJournalMetadata(req, config)
	require.Equal(t, volumeName, req.Metadata[MetadataKeyDockerJournalVolume])
	require.Equal(t, DeliveryRetentionJournaled, req.Metadata[MetadataKeyDeliveryRetention])
	require.Equal(t, config.DurableJournalContainerPath, req.Metadata[MetadataKeyDurableJournalPath])

	// A replacement container reuses the verified existing volume and never initializes a new one.
	replacement := continuityDockerRequest(t, "session-docker-owner", true)
	for key, value := range req.Metadata {
		replacement.Metadata[key] = value
	}
	replacementConfig, err := buildDockerContainerConfig(replacement, string(models.ExecutorTypeRemoteDocker))
	require.NoError(t, err)
	require.Equal(t, volumeName, replacementConfig.JournalVolume)
	require.True(t, replacementConfig.JournalVolumeRequireExisting)
	created, err = prepareDockerJournalVolume(ctx, client, replacementConfig, replacement)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, 1, engine.creates, "replacement must reuse the recorded volume rather than create another")
	engine.mu.Lock()
	engine.containers["container-replacement"] = &continuityDockerContainer{
		id: "container-replacement", state: containerStateRunning,
		mounts: []map[string]interface{}{{
			"Type": "volume", "Name": volumeName, "Destination": durableJournalContainerRoot, "RW": true,
		}},
	}
	engine.mu.Unlock()
	require.NoError(t, verifyRemoteDockerJournalStorage(ctx, client, replacement, "container-replacement"))
	sibling := continuityDockerRequest(t, "sibling", false)
	sibling.SessionID = "sibling"
	require.NotEqual(t, volumeName, dockerJournalVolumeName(sibling), "independent containers require separate volumes")
	info := continuityDockerContainerInfo("container-replacement", volumeName)
	require.NoError(t, prepareRemoteDockerReconnectJournal(ctx, client, sibling, info))
	require.Equal(t, volumeName, getMetadataString(sibling.Metadata, MetadataKeyDockerJournalVolume))
	require.Equal(t, "sibling", getMetadataString(sibling.Metadata, MetadataKeyDurableJournalOwnerID))
	create := buildReconnectCreateInstanceRequest(sibling, sibling.InstanceID)
	require.NotNil(t, create.DurableJournalInitialize)
	require.True(t, *create.DurableJournalInitialize)
	require.NotEqual(t, getMetadataString(req.Metadata, MetadataKeyDurableJournalPath), create.DurableJournalPath)

	// The next account of a session finds the journal its predecessor wrote.
	engine.mu.Lock()
	engine.files = map[string]bool{create.DurableJournalPath: true}
	engine.mu.Unlock()
	successor := continuityDockerRequest(t, "sibling", false)
	successor.SessionID = "sibling"
	require.NoError(t, prepareRemoteDockerReconnectJournal(ctx, client, successor, info))
	reopen := buildReconnectCreateInstanceRequest(successor, successor.InstanceID)
	require.Equal(t, create.DurableJournalPath, reopen.DurableJournalPath)
	require.False(t, *reopen.DurableJournalInitialize)

	// Stop preserves the retained volume; authorized archive retirement removes only its own volume once.
	exec := NewRemoteDockerExecutor(newTestDockerLogger())
	exec.sessions["execution-session-docker-owner"] = &remoteDockerSession{
		dockerClient: client, containerMgr: NewContainerManager(client, "", newTestDockerLogger()),
	}
	instance := &ExecutorInstance{
		InstanceID: "execution-session-docker-owner", TaskID: "task-docker", SessionID: "session-docker-owner",
		ContainerID: "container-replacement", StopReason: StopReasonRecoverableAgentFailure,
		Metadata: make(map[string]interface{}),
	}
	copyDockerJournalMetadata(instance.Metadata, req)
	require.Equal(t, req.TaskEnvironmentID, instance.Metadata[MetadataKeyTaskEnvironmentID])
	require.NoError(t, exec.StopInstance(ctx, instance, false))
	engine.mu.Lock()
	_, stillStored := engine.volumes[volumeName]
	engine.mu.Unlock()
	require.True(t, stillStored, "an ordinary stop must preserve the retained journal volume")
	require.Empty(t, engine.deletes)

	engine.mu.Lock()
	engine.volumes["unrelated-volume"] = &continuityDockerVolume{
		name: "unrelated-volume", labels: map[string]string{"example": "other"},
	}
	engine.volumes["foreign-same-environment"] = &continuityDockerVolume{
		name: "foreign-same-environment", labels: map[string]string{"example": "foreign"},
	}
	engine.mu.Unlock()
	exec.sessions["execution-session-docker-owner"] = &remoteDockerSession{
		dockerClient: client, containerMgr: NewContainerManager(client, "", newTestDockerLogger()),
	}
	instance.StopReason = StopReasonTaskArchived
	require.NoError(t, exec.StopInstance(ctx, instance, false))
	engine.mu.Lock()
	_, archivedStored := engine.volumes[volumeName]
	_, unrelatedStored := engine.volumes["unrelated-volume"]
	_, foreignStored := engine.volumes["foreign-same-environment"]
	deletes := append([]string(nil), engine.deletes...)
	engine.mu.Unlock()
	require.False(t, archivedStored, "authorized retirement must remove the owned journal volume")
	require.True(t, unrelatedStored, "unrelated volumes must remain intact")
	require.True(t, foreignStored, "foreign volumes must remain intact")
	require.Equal(t, []string{volumeName}, deletes)
	_, stillRecorded := instance.Metadata[MetadataKeyDockerJournalVolume]
	require.False(t, stillRecorded, "a retired volume binding must be cleared")
	require.NoError(t, cleanupDurableJournalVolume(ctx, client, instance, newTestDockerLogger()))
	require.Len(t, engine.deletes, 1, "retirement cleanup must not repeat")

	// Legacy container-local owners keep their original binding with no volume mount.
	legacy := continuityDockerRequest(t, "session-docker-legacy", true)
	legacyConfig, err := buildDockerContainerConfig(legacy, string(models.ExecutorTypeRemoteDocker))
	require.NoError(t, err)
	require.Empty(t, legacyConfig.JournalVolume)
	_, hasVolumeMount := dockerJournalVolumeMount(legacyConfig)
	require.False(t, hasVolumeMount, "a legacy container-local journal must never receive an empty volume mount")
	require.Equal(t, "/var/lib/kandev/agentctl-journals/session-docker-legacy/delivery.bbolt",
		legacyConfig.DurableJournalContainerPath)
}

func testRemoteContinuityDockerFailure(t *testing.T) {
	ctx := context.Background()
	engine := newContinuityDockerEngine(t)
	client := engine.client
	volumeName := dockerJournalVolumeName(&ExecutorCreateRequest{
		TaskID: "task-docker", TaskEnvironmentID: "environment-docker", SessionID: "session-docker",
	})

	t.Run("missing-expected-volume", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-missing", true)
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		req.Metadata[MetadataKeyDurableJournalPath] = "/var/lib/kandev/agentctl-journals/session-docker-missing/delivery.bbolt"
		req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-docker-missing"
		req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
		config, err := buildDockerContainerConfig(req, string(models.ExecutorTypeRemoteDocker))
		require.NoError(t, err)
		require.True(t, config.JournalVolumeRequireExisting)
		_, err = prepareDockerJournalVolume(ctx, client, config, req)
		require.Error(t, err)
		require.Zero(t, engine.creates, "a missing expected volume must never be created empty")
		engine.mu.Lock()
		_, created := engine.volumes[volumeName]
		engine.mu.Unlock()
		require.False(t, created)
	})

	t.Run("foreign-volume-label", func(t *testing.T) {
		engine.mu.Lock()
		engine.volumes[volumeName] = &continuityDockerVolume{
			name: volumeName, labels: map[string]string{
				dockerJournalVolumeLabelManaged:     "true",
				dockerJournalVolumeLabelJournalRoot: durableJournalContainerRoot,
				dockerJournalVolumeLabelEnvironment: "another-environment",
			},
		}
		engine.mu.Unlock()
		req := continuityDockerRequest(t, "session-docker-foreign", true)
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		req.Metadata[MetadataKeyDurableJournalPath] = "/var/lib/kandev/agentctl-journals/session-docker-foreign/delivery.bbolt"
		req.Metadata[MetadataKeyDurableJournalOwnerID] = "session-docker-foreign"
		req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
		config, err := buildDockerContainerConfig(req, string(models.ExecutorTypeRemoteDocker))
		require.NoError(t, err)
		_, err = prepareDockerJournalVolume(ctx, client, config, req)
		require.Error(t, err)
		engine.mu.Lock()
		stored := engine.volumes[volumeName]
		creates := engine.creates
		engine.mu.Unlock()
		require.Equal(t, "another-environment", stored.labels[dockerJournalVolumeLabelEnvironment],
			"foreign volume labels must remain untouched")
		require.Equal(t, 0, creates)
	})

	t.Run("recovery-refuses-altered-volume-and-mount", func(t *testing.T) {
		record := &models.ExecutorRunning{
			ID: "inventory-docker", AgentExecutionID: "execution-docker", SessionID: "session-docker",
			TaskID: "task-docker", Runtime: agentruntime.RuntimeRemoteDocker, ContainerID: "container-docker",
			Metadata: map[string]interface{}{
				MetadataKeySSHHost:               "build-box",
				MetadataKeyContainerID:           "container-docker",
				MetadataKeyTaskEnvironmentID:     "environment-docker",
				MetadataKeyDockerJournalVolume:   volumeName,
				MetadataKeyDurableJournalPath:    "/var/lib/kandev/agentctl-journals/session-docker/delivery.bbolt",
				MetadataKeyDurableJournalOwnerID: "session-docker",
				MetadataKeyDeliveryRetention:     DeliveryRetentionJournaled,
			},
		}
		engine.mu.Lock()
		engine.containers["container-docker"] = &continuityDockerContainer{
			id: "container-docker", state: containerStateRunning,
			mounts: []map[string]interface{}{{
				"Type": "volume", "Name": "wrong-volume", "Destination": durableJournalContainerRoot, "RW": true,
			}},
		}
		engine.mu.Unlock()
		exec := NewRemoteDockerExecutor(newTestDockerLogger())
		exec.connect = func(context.Context, *ExecutorCreateRequest) (*remoteDockerSession, error) {
			return &remoteDockerSession{
				dockerClient: client, endpoints: remoteDockerRecoveryEndpoints{},
			}, nil
		}
		exec.watchTransport = func(string, *remoteDockerSession) {}
		instances, outcomes, err := exec.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
		require.NoError(t, err)
		require.Empty(t, instances)
		require.Equal(t, RecoveryOutcomeUnknown, outcomes["session-docker"])
		engine.mu.Lock()
		creates := engine.creates
		_, volumeStillExists := engine.volumes[volumeName]
		engine.mu.Unlock()
		require.Zero(t, creates)
		require.True(t, volumeStillExists)
		require.Error(t, verifyRemoteDockerJournalStorage(ctx, client, &ExecutorCreateRequest{
			TaskID: "task-docker", TaskEnvironmentID: "environment-docker", SessionID: "session-docker",
			Metadata: record.Metadata,
		}, "container-docker"))
	})

	t.Run("foreign-mount-with-valid-volume", func(t *testing.T) {
		foreignReq := &ExecutorCreateRequest{
			TaskID: "task-docker", TaskEnvironmentID: "environment-docker", SessionID: "session-docker",
			Metadata: map[string]interface{}{
				MetadataKeyDockerJournalVolume:   volumeName,
				MetadataKeyDurableJournalPath:    "/var/lib/kandev/agentctl-journals/session-docker/delivery.bbolt",
				MetadataKeyDurableJournalOwnerID: "session-docker",
			},
		}
		info := continuityDockerContainerInfo("container-docker", "wrong-volume")
		require.Error(t, verifyDockerJournalVolumeMount(info, volumeName))
		require.Error(t, verifyRemoteDockerJournalStorage(ctx, client, foreignReq, "container-docker"))
	})

	t.Run("indeterminate-container-inspect-blocks-replacement", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-hold", true)
		req.Metadata[MetadataKeyContainerID] = "known-container"
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		err := remoteDockerJournalReplacementAllowed(cancelled, &remoteDockerSession{dockerClient: client}, req)
		require.Error(t, err, "an inconclusive inspect must not authorize replacement over retained storage")
	})

	t.Run("transient-daemon-500-blocks-replacement", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-500", true)
		req.Metadata[MetadataKeyContainerID] = "container-500"
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		engine.mu.Lock()
		engine.inspectStatus = map[string]int{"container-500": http.StatusInternalServerError}
		engine.mu.Unlock()
		t.Cleanup(func() {
			engine.mu.Lock()
			engine.inspectStatus = nil
			engine.mu.Unlock()
		})
		err := remoteDockerJournalReplacementAllowed(ctx, &remoteDockerSession{dockerClient: client}, req)
		require.Error(t, err, "a daemon 500 must not be mistaken for a missing container")
		require.Contains(t, err.Error(), "inspect remote Docker journaled container")
		require.Equal(t, volumeName, getMetadataString(req.Metadata, MetadataKeyDockerJournalVolume))
	})

	t.Run("inspect-timeout-blocks-replacement", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-timeout", true)
		req.Metadata[MetadataKeyContainerID] = "container-timeout"
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		engine.mu.Lock()
		engine.inspectDelays = map[string]time.Duration{"container-timeout": 2 * time.Second}
		engine.mu.Unlock()
		t.Cleanup(func() {
			engine.mu.Lock()
			engine.inspectDelays = nil
			engine.mu.Unlock()
		})
		timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
		defer cancel()
		err := remoteDockerJournalReplacementAllowed(timeoutCtx, &remoteDockerSession{dockerClient: client}, req)
		require.Error(t, err, "an inspection timeout must not authorize replacement")
		require.Contains(t, err.Error(), "inspect remote Docker journaled container")
	})

	t.Run("missing-container-reference-blocks-replacement", func(t *testing.T) {
		req := &ExecutorCreateRequest{
			InstanceID: "execution-docker-reference", TaskID: "task-docker", TaskEnvironmentID: "environment-docker",
			SessionID: "session-docker-reference", Metadata: map[string]interface{}{
				MetadataKeyDockerJournalVolume: volumeName,
			},
		}
		err := remoteDockerJournalReplacementAllowed(ctx, &remoteDockerSession{dockerClient: client}, req)
		require.Error(t, err, "a journaled session without a verifiable container reference must not replace")
	})

	t.Run("existing-container-blocks-replacement", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-present", true)
		req.Metadata[MetadataKeyContainerID] = "container-present"
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		engine.mu.Lock()
		engine.containers["container-present"] = &continuityDockerContainer{id: "container-present"}
		engine.mu.Unlock()
		err := remoteDockerJournalReplacementAllowed(ctx, &remoteDockerSession{dockerClient: client}, req)
		require.Error(t, err, "a live retained container must refuse replacement over its journal")
		require.Contains(t, err.Error(), "still exists")
	})

	t.Run("confirmed-missing-container-allows-replacement", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-absent", true)
		req.Metadata[MetadataKeyContainerID] = "absent-container"
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		require.NoError(t, remoteDockerJournalReplacementAllowed(ctx, &remoteDockerSession{dockerClient: client}, req))
	})

	t.Run("pinned-state-ambiguous-inspect-blocks-replacement", func(t *testing.T) {
		req := continuityDockerRequest(t, "session-docker-pinned", true)
		req.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
		req.Metadata[MetadataKeyContainerID] = "container-pinned"
		req.Metadata[MetadataKeyDockerJournalVolume] = volumeName
		stateVolume := dockerStateVolumeName(req)
		engine.mu.Lock()
		engine.volumes[stateVolume] = &continuityDockerVolume{
			name: stateVolume, labels: dockerStateVolumeLabels(req),
		}
		engine.inspectStatus = map[string]int{"container-pinned": http.StatusInternalServerError}
		engine.stops = nil
		engine.mu.Unlock()
		t.Cleanup(func() {
			engine.mu.Lock()
			engine.inspectStatus = nil
			engine.mu.Unlock()
		})
		exec := NewRemoteDockerExecutor(newTestDockerLogger())
		instance, err := exec.reconnectToContainer(ctx, &remoteDockerSession{dockerClient: client}, req)
		require.Error(t, err, "the pinned-state branch must not replace over retained storage on ambiguity")
		require.Nil(t, instance)
		engine.mu.Lock()
		stops := append([]string(nil), engine.stops...)
		engine.mu.Unlock()
		require.NotContains(t, stops, "container-pinned", "ambiguous inspect must not stop or replace the retained container")
		require.Equal(t, volumeName, getMetadataString(req.Metadata, MetadataKeyDockerJournalVolume))
	})
}

func TestRemoteContinuityDockerSiblingInitializesOnlyItsOwnJournal(t *testing.T) {
	req := &ExecutorCreateRequest{SessionID: "new", DurableJournalOwnerID: "new", Metadata: map[string]interface{}{MetadataKeyContainerID: "shared"}}
	require.Equal(t, boolPtr(true), buildReconnectCreateInstanceRequest(req, "new").DurableJournalInitialize)
	req.PreviousExecutionID = "retained"
	require.Equal(t, boolPtr(false), buildReconnectCreateInstanceRequest(req, "replacement").DurableJournalInitialize)
	req.PreviousExecutionID = ""
	req.Metadata[MetadataKeyDurableJournalPath] = "/retained"
	require.Equal(t, boolPtr(false), buildReconnectCreateInstanceRequest(req, "replacement").DurableJournalInitialize)
}
