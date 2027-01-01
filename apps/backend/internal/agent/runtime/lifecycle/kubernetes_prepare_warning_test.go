package lifecycle

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
)

const expectedHistoryWarning = "Repository history is incomplete because Git could not fetch the full history."

// @covers AC-EXECUTORS-REPOSITORY-BRANCH-002.9
func TestKandevBranchCheckoutPostludeWarnsWhenUnshallowFails(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	workspace, _ := setupShallowPostludeRepo(t, "main")
	runIn(t, workspace, "git", "branch", "feature")
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	t.Cleanup(gateway.Close)
	remote := strings.Replace(gateway.URL, "://", "://test-user:test-secret@", 1) + "/repo"
	runIn(t, workspace, "git", "remote", "set-url", "origin", remote)
	script := strings.NewReplacer(
		"{{workspace.path}}", shellQuote(workspace),
		"{{worktree.branch}}", "feature",
		"{{repository.branch}}", "main",
	).Replace(KandevBranchCheckoutPostlude())
	out, err := exec.Command("sh", "-e", "-c", script).CombinedOutput()
	require.NoError(t, err, "%s", out)
	require.Equal(t, "feature", strings.TrimSpace(string(runIn(t, workspace, "git", "branch", "--show-current"))))
	require.Equal(t, "true", strings.TrimSpace(string(runIn(t, workspace, "git", "rev-parse", "--is-shallow-repository"))))
	require.Equal(t, 1, strings.Count(string(out), expectedHistoryWarning), "%s", out)
	require.NotContains(t, string(out), "test-secret")
	require.NotContains(t, string(out), gateway.URL)
}

func TestKubernetesBootstrapReportsShallowHistoryWarning(t *testing.T) {
	execs := &recordingKubernetesExec{execFunc: func(_ context.Context, request kubeexecutor.ExecRequest) error {
		if strings.Contains(strings.Join(request.Command, " "), "sh "+kubernetesPreparePath) {
			_, _ = io.WriteString(request.Stdout, "unrelated output\n")
			_, _ = io.WriteString(request.Stderr, "kandev: warning: "+expectedHistoryWarning+"\n")
		}
		return nil
	}}
	req := validKubernetesCreateRequest()
	recorder := newPrepareProgressRecorder(nil)
	recorder.SeedSteps([]PrepareStep{{Name: "Validate Kubernetes executor configuration", Status: PrepareStepCompleted}})
	req.OnProgress = recorder.NamedCallback()
	reportPortableConfigWarnings(req.OnProgress, []PortableConfigWarning{{SourcePath: "fixture", Reason: "skipped"}})
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "kandev-agents", Name: "agent-pod"}}
	executor := NewKubernetesExecutor(nil, newTestLogger())
	err := executor.bootstrapPod(
		context.Background(),
		&kubernetesRuntimeClient{streams: kubeexecutor.NewStreamOperations(execs, nil)},
		req, pod, kubeexecutor.ProfileConfig{MainContainer: "kandev-agent"}, "nonce", []byte("agentctl"),
	)
	require.NoError(t, err)
	reportPortableConfigWarnings(req.OnProgress, []PortableConfigWarning{{SourcePath: "fixture", Reason: "updated warning"}})
	steps := recorder.Steps()
	require.Len(t, steps, 4)
	require.Equal(t, "Validate Kubernetes executor configuration", steps[0].Name)
	require.Equal(t, "fixture: updated warning", steps[1].Warning)
	require.Equal(t, PrepareStepKindPrepareScript, steps[2].Kind)
	require.Equal(t, PrepareStepCompleted, steps[3].Status)
	require.Equal(t, expectedHistoryWarning, steps[3].Warning)
	require.Empty(t, steps[3].Output)
	last := execs.requests[len(execs.requests)-1].request
	require.Contains(t, strings.Join(last.Command, " "), kubernetesStartPath)
}
