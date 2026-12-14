package backendapp

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
)

func TestExternalAgentAPIMatchesOpenAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	var spec struct {
		Servers []struct {
			URL string `yaml:"url"`
		} `yaml:"servers"`
		Paths map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(apiv1.OpenAPISpec(), &spec))
	require.Len(t, spec.Servers, 1)
	require.Equal(t, externalAgentBaseURL, spec.Servers[0].URL)

	template := regexp.MustCompile(`\{([^}]+)\}`)
	expected := map[string]struct{}{}
	for path, operations := range spec.Paths {
		for method := range operations {
			switch strings.ToLower(method) {
			case "get", "post", "put", "patch", "delete":
				expected[strings.ToUpper(method)+" "+externalAgentBaseURL+template.ReplaceAllString(path, ":$1")] = struct{}{}
			}
		}
	}
	actual := map[string]struct{}{}
	for _, route := range f.router.Routes() {
		if !strings.HasPrefix(route.Path, externalAgentBaseURL) {
			continue
		}
		actual[route.Method+" "+route.Path] = struct{}{}
	}
	require.NotEmpty(t, actual)
	require.Equal(t, sortedKeys(expected), sortedKeys(actual))

	readToken, _ := f.token(t, "read")
	createToken, _ := f.token(t, "create")
	launchToken, _ := f.token(t, "create_and_start")
	cases := []struct {
		name     string
		method   string
		path     string
		token    string
		body     string
		specPath string
		want     int
	}{
		{"discovery", "GET", "/api/v1/external/workspaces", readToken, "", "/workspaces", 200},
		{"missing credential", "GET", "/api/v1/external/workspaces", "", "", "/workspaces", 401},
		{"foreign workspace", "GET", "/api/v1/external/workspaces/" + f.other + "/task-options", readToken, "", "/workspaces/{workspace_id}/task-options", 404},
		{"invalid body", "POST", "/api/v1/external/workspaces/" + f.workspace + "/tasks", createToken, "{", "/workspaces/{workspace_id}/tasks", 400},
		{"foreign workflow create", "POST", "/api/v1/external/workspaces/" + f.workspace + "/tasks", createToken,
			`{"external_id":"openapi-foreign-workflow","title":"Foreign","workflow_id":"` + f.otherWorkflow + `"}`,
			"/workspaces/{workspace_id}/tasks", 404},
		{"foreign repository create", "POST", "/api/v1/external/workspaces/" + f.workspace + "/tasks", createToken,
			`{"external_id":"openapi-foreign-repository","title":"Foreign","workflow_id":"` + f.workflow +
				`","repository_ids":["` + f.otherRepository + `"]}`,
			"/workspaces/{workspace_id}/tasks", 404},
		{"foreign profile launch", "POST", "/api/v1/external/workspaces/" + f.workspace + "/tasks", launchToken,
			`{"external_id":"openapi-foreign-profile","title":"Foreign","workflow_id":"` + f.workflow +
				`","description":"Do work","start_agent":true,"agent_profile_id":"` + f.otherProfileID + `"}`,
			"/workspaces/{workspace_id}/tasks", 400},
	}
	f.handler.SetExternalAgentDependencies(failingAgentLister{}, nil)
	defer f.handler.SetExternalAgentDependencies(nil, nil)
	cases = append(cases, struct {
		name     string
		method   string
		path     string
		token    string
		body     string
		specPath string
		want     int
	}{"internal failure", "GET", "/api/v1/external/workspaces/" + f.workspace + "/task-options", readToken, "", "/workspaces/{workspace_id}/task-options", 500})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := f.do(tc.method, tc.path, tc.token, tc.body)
			require.Equal(t, tc.want, recorder.Code, recorder.Body.String())
			require.True(t, specAllowsStatus(t, spec.Paths[tc.specPath], strings.ToLower(tc.method), tc.want))
			if tc.want >= 400 {
				var body map[string]any
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
				require.NotEmpty(t, body["error"])
				require.NotContains(t, body, "creation_rejected",
					"external responses must not carry the REST-only rejection marker")
			}
		})
	}
}

func specAllowsStatus(t *testing.T, operations map[string]any, method string, status int) bool {
	t.Helper()
	operation, ok := operations[method].(map[string]any)
	if !ok {
		return false
	}
	responses, ok := operation["responses"].(map[string]any)
	if !ok {
		return false
	}
	_, ok = responses[strconv.Itoa(status)]
	return ok
}

func sortedKeys(values map[string]struct{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
