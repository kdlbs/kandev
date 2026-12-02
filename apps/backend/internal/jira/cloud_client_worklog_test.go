package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestJiraWorklogPayload(t *testing.T) {
	started := time.Date(2026, 11, 30, 9, 15, 0, 0, time.UTC)
	t.Run("cloud uses document format and v3", func(t *testing.T) {
		var gotPath, gotQuery, gotBody string
		ts := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
			raw, _ := io.ReadAll(r.Body)
			gotBody = string(raw)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"worklog-7"}`))
		})
		id, err := clientTo(ts, AuthMethodAPIToken, "token").AddWorklog(
			context.Background(), "ENG-7", 900, started, "Pairing session",
		)
		if err != nil || id != "worklog-7" {
			t.Fatalf("AddWorklog = %q err=%v", id, err)
		}
		if gotPath != "/rest/api/3/issue/ENG-7/worklog" || gotQuery != "adjustEstimate=leave" {
			t.Fatalf("worklog path/query = %q %q", gotPath, gotQuery)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(gotBody), &payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["timeSpentSeconds"] != float64(900) || payload["started"] != "2026-11-30T09:15:00.000+0000" {
			t.Fatalf("worklog payload = %#v", payload)
		}
		comment, ok := payload["comment"].(map[string]any)
		if !ok || comment["type"] != "doc" {
			t.Fatalf("cloud comment is not Atlassian Document Format: %s", gotBody)
		}
		content, _ := comment["content"].([]any)
		if len(content) != 1 {
			t.Fatalf("cloud comment content = %#v", comment["content"])
		}
		paragraph, _ := content[0].(map[string]any)
		texts, _ := paragraph["content"].([]any)
		if len(texts) != 1 {
			t.Fatalf("cloud comment paragraph = %#v", paragraph)
		}
		text, _ := texts[0].(map[string]any)
		if text["text"] != "Pairing session" {
			t.Fatalf("cloud comment text = %#v", text)
		}
	})

	t.Run("server uses plain text and v2", func(t *testing.T) {
		var gotPath, gotQuery, gotBody string
		ts := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
			raw, _ := io.ReadAll(r.Body)
			gotBody = string(raw)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"worklog-8"}`))
		})
		client := NewCloudClient(&JiraConfig{
			SiteURL: ts.URL, AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer,
		}, "token")
		id, err := client.AddWorklog(context.Background(), "ENG-8", 1800, started, "Server pairing")
		if err != nil || id != "worklog-8" {
			t.Fatalf("AddWorklog = %q err=%v", id, err)
		}
		if gotPath != "/rest/api/2/issue/ENG-8/worklog" || gotQuery != "adjustEstimate=leave" {
			t.Fatalf("worklog path/query = %q %q", gotPath, gotQuery)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(gotBody), &payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["comment"] != "Server pairing" || payload["timeSpentSeconds"] != float64(1800) {
			t.Fatalf("server worklog payload = %#v", payload)
		}
	})

	t.Run("unconfirmed response has no worklog id", func(t *testing.T) {
		var posts int
		ts := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			posts++
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		})
		_, err := clientTo(ts, AuthMethodAPIToken, "token").AddWorklog(
			context.Background(), "ENG-10", 60, started, "",
		)
		if !errors.Is(err, ErrWorklogReceiptMissing) || posts != 1 {
			t.Fatalf("unconfirmed worklog = err:%v posts:%d", err, posts)
		}
	})

	t.Run("omits an empty comment", func(t *testing.T) {
		var gotBody string
		ts := newMockServer(t, func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			gotBody = string(raw)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"worklog-9"}`))
		})
		if _, err := clientTo(ts, AuthMethodAPIToken, "token").AddWorklog(
			context.Background(), "ENG-9", 60, started, "   ",
		); err != nil {
			t.Fatalf("AddWorklog: %v", err)
		}
		if strings.Contains(gotBody, `"comment"`) {
			t.Fatalf("empty worklog comment was sent: %s", gotBody)
		}
	})
}
