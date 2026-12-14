package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/discovery/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
)

const diagnosticWriteTimeout = 200 * time.Millisecond

type diagnosticResponseWrite struct{ deadline, writtenAt time.Time }

type diagnosticDeadlineWriter struct {
	http.ResponseWriter
	deadline time.Time
	writes   chan diagnosticResponseWrite
}

func (w *diagnosticDeadlineWriter) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	return http.NewResponseController(w.ResponseWriter).SetWriteDeadline(deadline)
}

func (w *diagnosticDeadlineWriter) Write(body []byte) (int, error) {
	select {
	case w.writes <- diagnosticResponseWrite{w.deadline, time.Now()}:
	default:
	}
	return w.ResponseWriter.Write(body)
}

func newHTTPDiagnosticHandler(t *testing.T) (*Handler, *streamingPodState) {
	t.Helper()
	clientset := kubernetesfake.NewSimpleClientset()
	clientset.Discovery().(*fake.FakeDiscovery).FakedServerVersion = &version.Info{GitVersion: "v1.30.1"}
	clientset.PrependReactor("create", "selfsubjectaccessreviews", allowAccessReview)
	state := installStreamingPodReactors(t, clientset)
	handler := NewHandler(nil, nil, func(agentkubernetes.ExecutorConfig) (*agentkubernetes.Client, error) {
		return &agentkubernetes.Client{Clientset: clientset}, nil
	})
	return handler, state
}

func diagnosticHTTPBody(t *testing.T) string {
	t.Helper()
	body, err := json.Marshal(TestRequest{Config: validHandlerExecutorConfig(), ProfileConfig: validHandlerProfileConfig()})
	require.NoError(t, err)
	return string(body)
}

func diagnosticHTTPRouter(handler *Handler) *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin})
		c.Next()
	})
	handler.registerHTTP(router)
	return router
}

// @covers AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.1
// @covers AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.2
// @covers AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.4
func TestHTTPTestConnectionResponseOutlivesServerWriteTimeout(t *testing.T) {
	for _, outcome := range []string{"success", "failure", "timeout"} {
		t.Run(outcome, func(t *testing.T) {
			handler, state := newHTTPDiagnosticHandler(t)
			state.deleteVisibilityGets = 2
			handler.probeStreaming = func(ctx context.Context, _ *agentkubernetes.Client, _, _, _ string) error {
				if outcome == "timeout" {
					<-ctx.Done()
					return ctx.Err()
				}
				// This integration test must cross a real socket write deadline.
				timer := time.NewTimer(3 * diagnosticWriteTimeout)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return ctx.Err()
				}
				if outcome == "failure" {
					return errors.New("simulated streaming failure")
				}
				return nil
			}
			writes := make(chan diagnosticResponseWrite, 1)
			done := make(chan struct{})
			router := diagnosticHTTPRouter(handler)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(done)
				if outcome == "timeout" {
					ctx, cancel := context.WithTimeout(r.Context(), 2*diagnosticWriteTimeout)
					defer cancel()
					r = r.WithContext(ctx)
				}
				router.ServeHTTP(&diagnosticDeadlineWriter{ResponseWriter: w, writes: writes}, r)
			}))
			t.Cleanup(server.Close)
			server.Config.WriteTimeout = diagnosticWriteTimeout
			server.Start()
			client := server.Client()
			client.Timeout = 5 * time.Second
			response, err := client.Post(server.URL+"/api/v1/kubernetes/test", "application/json", strings.NewReader(diagnosticHTTPBody(t)))
			require.NoError(t, err, "a slow diagnostic must return its result")
			t.Cleanup(func() { require.NoError(t, response.Body.Close()) })
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			<-done
			require.Equal(t, http.StatusOK, response.StatusCode, string(body))
			var result TestResult
			require.NoError(t, json.Unmarshal(body, &result))
			require.Equal(t, outcome == "success", result.Success, string(body))
			if outcome == "failure" {
				streaming := connectionStep(t, result.Steps, "streaming")
				require.False(t, streaming.Success)
				require.Contains(t, streaming.Error, "simulated streaming failure")
				require.Contains(t, result.Error, "simulated streaming failure")
			}
			if outcome == "timeout" {
				require.Contains(t, result.Error, context.DeadlineExceeded.Error())
			}
			requireStreamingPodCleaned(t, state)
			write := <-writes
			require.False(t, write.deadline.IsZero(), "response must have a finite write allowance")
			require.True(t, write.deadline.After(write.writtenAt))
			require.LessOrEqual(t, write.deadline.Sub(write.writtenAt), diagnosticWriteTimeout)
		})
	}
}

type rejectedDiagnosticDeadlineWriter struct {
	*httptest.ResponseRecorder
	err error
}

func (w *rejectedDiagnosticDeadlineWriter) SetWriteDeadline(time.Time) error { return w.err }

// @covers AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.4
// @covers AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.5
func TestHTTPTestConnectionDeadlineControl(t *testing.T) {
	for _, scenario := range []struct {
		name         string
		server       *http.Server
		controlError error
		wantStatus   int
	}{
		{name: "no server context", wantStatus: http.StatusOK},
		{name: "disabled timeout", server: &http.Server{}, wantStatus: http.StatusOK},
		{name: "unsupported writer", server: &http.Server{WriteTimeout: time.Second}, controlError: http.ErrNotSupported, wantStatus: http.StatusInternalServerError},
		{name: "failed control", server: &http.Server{WriteTimeout: time.Second}, controlError: errors.New("private transport detail"), wantStatus: http.StatusInternalServerError},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			handler, state := newHTTPDiagnosticHandler(t)
			handler.probeStreaming = successfulStreamingProbe(t, state)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/kubernetes/test", strings.NewReader(diagnosticHTTPBody(t)))
			request.Header.Set("Content-Type", "application/json")
			if scenario.server != nil {
				request = request.WithContext(context.WithValue(request.Context(), http.ServerContextKey, scenario.server))
			}
			recorder := httptest.NewRecorder()
			writer := &rejectedDiagnosticDeadlineWriter{ResponseRecorder: recorder, err: scenario.controlError}
			diagnosticHTTPRouter(handler).ServeHTTP(writer, request)
			require.Equal(t, scenario.wantStatus, recorder.Code, recorder.Body.String())
			if scenario.wantStatus == http.StatusOK {
				var result TestResult
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
				require.True(t, result.Success, recorder.Body.String())
				requireStreamingPodCleaned(t, state)
			} else {
				require.JSONEq(t, `{"error":"cannot extend diagnostic response deadline"}`, recorder.Body.String())
				require.Nil(t, state.requestedPod, "failed deadline control must not start a probe")
			}
		})
	}
}

// @covers AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.3
func TestHTTPTestConnectionDisconnectCancelsProbeAndCleansPod(t *testing.T) {
	handler, state := newHTTPDiagnosticHandler(t)
	started := make(chan struct{})
	canceled := make(chan error, 1)
	handler.probeStreaming = func(ctx context.Context, _ *agentkubernetes.Client, _, _, _ string) error {
		close(started)
		<-ctx.Done()
		canceled <- ctx.Err()
		return ctx.Err()
	}
	done := make(chan struct{})
	router := diagnosticHTTPRouter(handler)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		router.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	server.Config.WriteTimeout = diagnosticWriteTimeout
	server.Start()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/kubernetes/test", strings.NewReader(diagnosticHTTPBody(t)))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	requestDone := make(chan error, 1)
	client := server.Client()
	client.Timeout = 5 * time.Second
	go func() {
		response, requestErr := client.Do(request)
		if response != nil {
			_ = response.Body.Close()
		}
		requestDone <- requestErr
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("probe did not start")
	}
	cancel()
	require.ErrorIs(t, <-requestDone, context.Canceled)
	select {
	case probeErr := <-canceled:
		require.ErrorIs(t, probeErr, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect did not cancel the probe")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("diagnostic cleanup did not finish")
	}
	requireStreamingPodCleaned(t, state)
}
