package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

const (
	testKubernetesFileMissingMarker = "\x00KANDEV_FILE_V1:missing\x00"
	testKubernetesFilePresentMarker = "\x00KANDEV_FILE_V1:present\x00"
)

func TestKubernetesCredentialUploaderMergesRemoteAuthFile(t *testing.T) {
	tests := []struct {
		name       string
		remoteFile []byte
		readErr    error
		wantErr    string
		wantFile   string
	}{
		{
			name:       "keeps remote-only providers and replaces matching credentials",
			remoteFile: []byte(`{"remote":{"key":"keep"},"anthropic":{"key":"old"}}`),
			wantFile:   `{"anthropic":{"key":"host"},"remote":{"key":"keep"}}`,
		},
		{
			name:     "uses host file when remote file is missing",
			wantFile: `{"anthropic":{"key":"host"}}`,
		},
		{
			name:       "leaves remote file unchanged when read fails",
			remoteFile: []byte(`{"remote":{"key":"keep"}}`),
			readErr:    errors.New("permission denied"),
			wantErr:    "read existing target",
			wantFile:   `{"remote":{"key":"keep"}}`,
		},
		{
			name:       "leaves malformed remote file unchanged",
			remoteFile: []byte(`not json`),
			wantErr:    "existing target is not a JSON object",
			wantFile:   `not json`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			sourcePath := filepath.Join(home, ".pi", "agent", "auth.json")
			require.NoError(t, os.MkdirAll(filepath.Dir(sourcePath), 0o700))
			require.NoError(t, os.WriteFile(sourcePath, []byte(`{"anthropic":{"key":"host"}}`), 0o600))

			remotePath := "/run/kandev/sessions/session/home/.pi/agent/auth.json"
			podExec := &kubernetesFilePodExecutor{
				files:    map[string][]byte{},
				readErrs: map[string]error{},
			}
			if test.remoteFile != nil {
				podExec.files[remotePath] = append([]byte(nil), test.remoteFile...)
			}
			if test.readErr != nil {
				podExec.readErrs[remotePath] = test.readErr
			}
			uploader := newTestKubernetesPodFileUploader(podExec)
			catalog := remoteauth.BuildCatalogForHost([]agents.Agent{agents.NewPiACP()}, runtime.GOOS, home)
			var method remoteauth.Method
			for _, spec := range catalog.Specs {
				if spec.ID == "pi-acp" {
					method = spec.Methods[0]
					break
				}
			}
			require.NotEmpty(t, method.MethodID)

			err := UploadCredentialFiles(
				context.Background(), uploader, []remoteauth.Method{method},
				"/run/kandev/sessions/session/home", newTestLogger(),
			)

			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, test.wantFile, string(podExec.files[remotePath]))
		})
	}
}

func TestKubernetesPodFileUploaderReadFileDistinguishesMissingAndReadErrors(t *testing.T) {
	remotePath := "/run/kandev/sessions/session/home/.pi/agent/auth.json"
	podExec := &kubernetesFilePodExecutor{
		files:    map[string][]byte{},
		readErrs: map[string]error{},
	}
	uploader := newTestKubernetesPodFileUploader(podExec)

	_, err := uploader.ReadFile(context.Background(), remotePath)
	require.ErrorIs(t, err, fs.ErrNotExist)

	podExec.readErrs[remotePath] = errors.New("permission denied")
	_, err = uploader.ReadFile(context.Background(), remotePath)
	require.Error(t, err)
	require.NotErrorIs(t, err, fs.ErrNotExist)
}

func TestKubernetesReadFileCommandReportsMissingAndExistingFiles(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.ToSlash(filepath.Join(root, "nested", "auth.json"))
	var output bytes.Buffer
	command := exec.Command("sh", "-c", kubernetesReadFileCommand(filePath))
	command.Stdout = &output
	require.NoError(t, command.Run())
	require.Equal(t, testKubernetesFileMissingMarker, output.String())

	require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0o700))
	require.NoError(t, os.WriteFile(filePath, []byte(`{"provider":"remote"}`), 0o600))
	output.Reset()
	command = exec.Command("sh", "-c", kubernetesReadFileCommand(filePath))
	command.Stdout = &output
	require.NoError(t, command.Run())
	require.Equal(t, testKubernetesFilePresentMarker+`{"provider":"remote"}`, output.String())

	linkPath := filepath.ToSlash(filepath.Join(root, "linked", "auth.json"))
	require.NoError(t, os.MkdirAll(filepath.Dir(linkPath), 0o700))
	require.NoError(t, os.Symlink(filePath, linkPath))
	command = exec.Command("sh", "-c", kubernetesReadFileCommand(linkPath))
	require.Error(t, command.Run())
}

func TestKubernetesFreshProvisionCopiesPortableConfigAndReconnectPreservesRemoteEdits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for name, content := range map[string]string{
		"settings.json": `{"theme":"host"}`,
		"models.json":   `{"models":["host-model"]}`,
	} {
		filePath := filepath.Join(home, ".pi", "agent", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0o700))
		require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))
	}

	files := &kubernetesFilePodExecutor{files: map[string][]byte{}, readErrs: map[string]error{}}
	streams := kubeexecutor.NewStreamOperations(files, nil)
	executor := &KubernetesExecutor{logger: newTestLogger()}
	runtime := &kubernetesRuntimeClient{streams: streams}
	req := validKubernetesCreateRequest()
	req.SessionID = "session"
	req.AgentConfig = agents.NewPiACP()
	req.Metadata[metadataKubernetesTaskOwned] = true
	req.Metadata[MetadataKeyAgentConfigBundles] = `["pi.config"]`
	req.Env = map[string]string{"OPENROUTER_API_KEY": "current-secret"}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "kandev-agents", Name: "agent-pod"}}
	settingsPath := filepath.Join(kubernetesSessionHome(req), ".pi", "agent", "settings.json")
	modelsPath := filepath.Join(kubernetesSessionHome(req), ".pi", "agent", "models.json")

	require.NoError(t, executor.materializeKubernetesRemoteFiles(context.Background(), runtime, req, pod, "kandev-agent"))
	require.Equal(t, `{"theme":"host"}`, string(files.files[settingsPath]))
	require.Equal(t, `{"models":["host-model"]}`, string(files.files[modelsPath]))

	files.files[settingsPath] = []byte(`{"theme":"remote-edit"}`)
	files.files[modelsPath] = []byte(`{"models":["remote-model"]}`)

	require.NoError(t, executor.prepareSharedKubernetesCredentials(context.Background(), runtime, req, pod, "kandev-agent"))
	require.Equal(t, `{"theme":"remote-edit"}`, string(files.files[settingsPath]))
	require.Equal(t, `{"models":["remote-model"]}`, string(files.files[modelsPath]))
	require.Contains(t, string(files.files[kubernetesSessionAuthPath(req)]), "OPENROUTER_API_KEY='current-secret'")
}

func TestKubernetesManagedAuthSetupExecStreams(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	credentialPath := filepath.Join(home, ".credential-agent", "creds.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(credentialPath), 0o700))
	require.NoError(t, os.WriteFile(credentialPath, []byte(`{"token":"host"}`), 0o600))

	agent := newCredentialAgent(".credential-agent/creds.json")
	tests := []struct {
		name       string
		authMode   authmode.Mode
		wantSetups int
	}{
		{name: "managed runs the setup script", authMode: authmode.Managed, wantSetups: 1},
		{name: "executor skips the setup script", authMode: authmode.Executor, wantSetups: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			execs := &recordingKubernetesExec{}
			runtime := &kubernetesRuntimeClient{streams: kubeexecutor.NewStreamOperations(execs, nil)}
			req := validKubernetesCreateRequest()
			req.SessionID = "session"
			req.AgentAuthMode = test.authMode
			req.AgentConfig = agent
			req.Metadata[metadataKubernetesTaskOwned] = true
			req.Metadata["remote_credentials"] = `["` + agent.fileMethodID("0") + `"]`
			req.Env = map[string]string{"CREDENTIAL_AGENT_TOKEN": "secret-1"}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
				Namespace: "kandev-agents", Name: "agent-pod", UID: types.UID("pod-uid"),
			}}

			require.NoError(t, (&KubernetesExecutor{logger: newTestLogger()}).prepareSharedKubernetesCredentials(
				context.Background(), runtime, req, pod, "kandev-agent",
			))

			execs.mu.Lock()
			requests := append([]recordedKubernetesExec(nil), execs.requests...)
			execs.mu.Unlock()

			authPath := kubernetesSessionAuthPath(req)
			setupCommand := ". " + shellQuote(authPath) + "; set +a; " +
				"printf %s \"$CREDENTIAL_AGENT_TOKEN\" > ~/.credential-agent/token"
			authUploadIndex := -1
			var setupIndices []int
			for index, recorded := range requests {
				command := strings.Join(recorded.request.Command, " ")
				if strings.Contains(command, authPath) &&
					strings.Contains(string(recorded.stdin), "CREDENTIAL_AGENT_TOKEN='secret-1'") {
					authUploadIndex = index
				}
				if strings.Contains(command, setupCommand) {
					setupIndices = append(setupIndices, index)
				}
			}

			require.Len(t, setupIndices, test.wantSetups)
			if test.wantSetups == 0 {
				return
			}
			require.GreaterOrEqual(t, authUploadIndex, 0, "session auth file upload was not recorded")
			require.Less(t, authUploadIndex, setupIndices[0], "auth file must be staged before the setup exec")

			setup := requests[setupIndices[0]].request
			require.Equal(t, "kandev-agents", setup.Namespace)
			require.Equal(t, "agent-pod", setup.Pod)
			require.Equal(t, types.UID("pod-uid"), setup.PodUID)
			require.Equal(t, "kandev-agent", setup.Container)
			require.Contains(t, strings.Join(setup.Command, " "), "export HOME="+shellQuote(kubernetesSessionHome(req)))
			require.Nil(t, setup.Stdin)
			require.Equal(t, io.Discard, setup.Stdout)
			require.Equal(t, io.Discard, setup.Stderr)
			require.False(t, setup.TTY)
		})
	}
}

func newTestKubernetesPodFileUploader(executor kubeexecutor.PodExecutor) kubernetesPodFileUploader {
	return kubernetesPodFileUploader{
		streams: kubeexecutor.NewStreamOperations(executor, nil),
		pod: &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Namespace: "kandev-agents", Name: "agent-pod",
		}},
		container: "kandev-agent",
	}
}

type kubernetesFilePodExecutor struct {
	mu       sync.Mutex
	files    map[string][]byte
	readErrs map[string]error
}

func (e *kubernetesFilePodExecutor) Exec(_ context.Context, request kubeexecutor.ExecRequest) error {
	command := strings.Join(request.Command, " ")
	destination := shellAssignmentValue(command, "destination")
	if destination == "" {
		destination = shellAssignmentValue(command, "source")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if strings.Contains(command, "KANDEV_FILE_V1:missing") {
		if err := e.readErrs[destination]; err != nil {
			return err
		}
		marker := testKubernetesFileMissingMarker
		if content, ok := e.files[destination]; ok {
			marker = testKubernetesFilePresentMarker
			marker += string(content)
		}
		_, err := io.WriteString(request.Stdout, marker)
		return err
	}
	if strings.Contains(command, `cat > "$temporary"`) {
		data, err := io.ReadAll(request.Stdin)
		if err != nil {
			return err
		}
		e.files[destination] = data
	}
	return nil
}

func shellAssignmentValue(command, name string) string {
	prefix := name + "="
	for _, line := range strings.Split(command, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.Trim(strings.TrimPrefix(line, prefix), "'")
		}
	}
	return ""
}
