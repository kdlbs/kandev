package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// mcpToolCall is one decoded tools/call request sent by MCPClient.
type mcpToolCall struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// newFakeMCPToolServer returns an MCPClient whose transport answers the MCP
// handshake and routes each tools/call to handle. handle returns the tool's
// text payload, or isError=true to emit an MCP tool error.
func newFakeMCPToolServer(t *testing.T, handle func(call mcpToolCall) (text string, isError bool)) *MCPClient {
	t.Helper()
	c := NewMCPClient("token-a", "cloud-1", "ws", "https://x.atlassian.net")
	setMCPTestTransport(c, mcpRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params mcpToolCall     `json:"params"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatalf("decode MCP request: %v", err)
		}
		switch body.Method {
		case "initialize":
			resp := mcpHTTPResponse(http.StatusOK, "application/json", initializeResult)
			resp.Header.Set("Mcp-Session-Id", "session-1")
			return resp, nil
		case "notifications/initialized":
			return mcpHTTPResponse(http.StatusAccepted, "application/json", ""), nil
		case "tools/call":
			text, isError := handle(body.Params)
			result := map[string]interface{}{
				"content": []map[string]string{{"type": "text", "text": text}},
				"isError": isError,
			}
			payload, err := json.Marshal(map[string]interface{}{
				"jsonrpc": "2.0", "id": body.ID, "result": result,
			})
			if err != nil {
				t.Fatalf("encode tool result: %v", err)
			}
			return mcpHTTPResponse(http.StatusOK, "application/json", string(payload)), nil
		default:
			return mcpHTTPResponse(http.StatusBadRequest, "text/plain", "unexpected method"), nil
		}
	}))
	return c
}

func argInt(t *testing.T, args map[string]interface{}, key string) int {
	t.Helper()
	v, ok := args[key]
	if !ok {
		t.Fatalf("argument %q missing from %v", key, args)
	}
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("argument %q = %#v, want number", key, v)
	}
	return int(f)
}

// projectPage renders a Jira project-search envelope for projects
// [start, start+count) with keys P000, P001, ...
func projectPage(start, count int, isLast bool) string {
	values := make([]map[string]string, 0, count)
	for i := start; i < start+count; i++ {
		values = append(values, map[string]string{
			"id": fmt.Sprintf("%d", 10000+i), "key": fmt.Sprintf("P%03d", i), "name": fmt.Sprintf("Project %d", i),
		})
	}
	body, _ := json.Marshal(map[string]interface{}{
		"startAt": start, "maxResults": mcpProjectPageSize, "isLast": isLast, "values": values,
	})
	return string(body)
}

func TestMCPClientListProjectsFollowsPagination(t *testing.T) {
	const total = 120 // three pages: 50 + 50 + 20
	var starts []int
	c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
		if call.Name != "getVisibleJiraProjects" {
			t.Fatalf("tool = %q, want getVisibleJiraProjects", call.Name)
		}
		if call.Arguments["cloudId"] != "cloud-1" {
			t.Fatalf("cloudId = %v, want cloud-1", call.Arguments["cloudId"])
		}
		start := argInt(t, call.Arguments, "startAt")
		size := argInt(t, call.Arguments, "maxResults")
		starts = append(starts, start)
		count := size
		if start+count > total {
			count = total - start
		}
		return projectPage(start, count, start+count >= total), false
	})

	projects, err := c.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != total {
		t.Fatalf("got %d projects, want %d", len(projects), total)
	}
	if projects[0].Key != "P000" || projects[total-1].Key != "P119" {
		t.Fatalf("order not preserved: first=%s last=%s", projects[0].Key, projects[total-1].Key)
	}
	if got := fmt.Sprint(starts); got != "[0 50 100]" {
		t.Fatalf("startAt sequence = %s, want [0 50 100]", got)
	}
}

func TestMCPClientListProjectsSinglePageAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		name  string
		count int
	}{{"single short page", 7}, {"empty inventory", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
				calls++
				return projectPage(0, tc.count, true), false
			})
			projects, err := c.ListProjects(context.Background())
			if err != nil {
				t.Fatalf("ListProjects: %v", err)
			}
			if projects == nil || len(projects) != tc.count {
				t.Fatalf("got %v (len %d), want non-nil len %d", projects, len(projects), tc.count)
			}
			if calls != 1 {
				t.Fatalf("calls = %d, want 1", calls)
			}
		})
	}
}

func TestMCPClientListProjectsStopsWhenProviderIgnoresStartAt(t *testing.T) {
	calls := 0
	c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
		calls++
		// Full page without isLast, identical on every request.
		return projectPage(0, mcpProjectPageSize, false), false
	})
	projects, err := c.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != mcpProjectPageSize {
		t.Fatalf("got %d projects, want %d (deduped)", len(projects), mcpProjectPageSize)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2 (stop once a page adds nothing)", calls)
	}
}

func TestMCPClientListProjectsReturnsPageError(t *testing.T) {
	c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
		if argInt(t, call.Arguments, "startAt") == 0 {
			return projectPage(0, mcpProjectPageSize, false), false
		}
		return `{"error":true,"message":"upstream failure","statusCode":503}`, true
	})
	projects, err := c.ListProjects(context.Background())
	if err == nil {
		t.Fatalf("ListProjects returned %d projects and no error, want error", len(projects))
	}
	if !strings.Contains(err.Error(), "upstream failure") {
		t.Fatalf("error = %v, want upstream diagnostic", err)
	}
}

func TestMCPClientSearchTicketsNormalizesMaxResults(t *testing.T) {
	for _, tc := range []struct {
		in, want int
	}{
		{0, searchDefaultMaxResults},
		{-3, searchDefaultMaxResults},
		{10, 10},
		{100, 100},
		{5000, searchMaxResults},
	} {
		t.Run(fmt.Sprintf("in=%d", tc.in), func(t *testing.T) {
			var sent int
			c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
				if call.Name != "searchJiraIssuesUsingJql" {
					t.Fatalf("tool = %q, want searchJiraIssuesUsingJql", call.Name)
				}
				if call.Arguments["jql"] != "project = X" {
					t.Fatalf("jql = %v", call.Arguments["jql"])
				}
				sent = argInt(t, call.Arguments, "maxResults")
				return `{"issues":[],"isLast":true}`, false
			})
			if _, err := c.SearchTickets(context.Background(), "project = X", "", tc.in); err != nil {
				t.Fatalf("SearchTickets: %v", err)
			}
			if sent != tc.want {
				t.Fatalf("maxResults sent = %d, want %d", sent, tc.want)
			}
		})
	}
}

func TestMCPClientListProjectsShortPageStopsOnlyWithoutIsLast(t *testing.T) {
	t.Run("short nonfinal page advances", func(t *testing.T) {
		var starts []int
		c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
			start := argInt(t, call.Arguments, "startAt")
			starts = append(starts, start)
			if start == 0 {
				return projectPage(0, 30, false), false
			}
			return projectPage(start, 20, true), false
		})
		projects, err := c.ListProjects(context.Background())
		if err != nil {
			t.Fatalf("ListProjects: %v", err)
		}
		if len(projects) != 50 {
			t.Fatalf("got %d projects, want 50", len(projects))
		}
		if got := fmt.Sprint(starts); got != "[0 30]" {
			t.Fatalf("startAt sequence = %s, want [0 30]", got)
		}
	})
	t.Run("short page without isLast stops", func(t *testing.T) {
		calls := 0
		c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
			calls++
			return `{"values":[{"id":"1","key":"A","name":"A"}]}`, false
		})
		projects, err := c.ListProjects(context.Background())
		if err != nil {
			t.Fatalf("ListProjects: %v", err)
		}
		if len(projects) != 1 || calls != 1 {
			t.Fatalf("got %d projects after %d calls, want 1 after 1", len(projects), calls)
		}
	})
}

func TestMCPClientListProjectsStopsAtPageCap(t *testing.T) {
	calls := 0
	c := newFakeMCPToolServer(t, func(call mcpToolCall) (string, bool) {
		start := argInt(t, call.Arguments, "startAt")
		calls++
		// Provider never reports isLast; every page is full and distinct.
		return projectPage(start, mcpProjectPageSize, false), false
	})
	projects, err := c.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if calls != mcpProjectMaxPages {
		t.Fatalf("calls = %d, want %d (page cap)", calls, mcpProjectMaxPages)
	}
	if want := mcpProjectMaxPages * mcpProjectPageSize; len(projects) != want {
		t.Fatalf("got %d projects, want %d", len(projects), want)
	}
}
