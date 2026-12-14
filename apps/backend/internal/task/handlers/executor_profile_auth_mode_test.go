package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/dto"
)

func TestHTTPExecutorProfileAuthMode(t *testing.T) {
	t.Run("create and list round trip explicit choices", func(t *testing.T) {
		repo := executorFixture()
		h := newProfileHandlers(t, repo, nil)

		c, rec := newWorkflowRequest(t, http.MethodPost, "/api/v1/executors/ex-docker/profiles",
			`{"name":"Remote","config":{"auth_mode":"executor"}}`)
		c.Params = gin.Params{{Key: "id", Value: "ex-docker"}}
		h.httpCreateProfile(c)

		require.Equal(t, http.StatusOK, rec.Code)
		var created dto.ExecutorProfileDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		require.Equal(t, "executor", created.Config["auth_mode"])
		require.Len(t, repo.createdProfile, 1)
		require.Equal(t, "executor", repo.createdProfile[0].Config["auth_mode"])

		repo.profileByID["pr-2"] = repo.createdProfile[0]
		getCtx, getRec := newWorkflowRequest(t, http.MethodGet,
			"/api/v1/executors/ex-docker/profiles/pr-2", "")
		getCtx.Params = gin.Params{{Key: "id", Value: "ex-docker"}, {Key: "profileId", Value: "pr-2"}}
		h.httpGetProfile(getCtx)
		require.Equal(t, http.StatusOK, getRec.Code)
		var got dto.ExecutorProfileDTO
		require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &got))
		require.Equal(t, "executor", got.Config["auth_mode"])
	})

	t.Run("create rejects unknown modes without writing", func(t *testing.T) {
		repo := executorFixture()
		h := newProfileHandlers(t, repo, nil)

		for _, value := range []string{"MANAGED", " managed", "", "controller"} {
			c, rec := newWorkflowRequest(t, http.MethodPost, "/api/v1/executors/ex-docker/profiles",
				`{"name":"Remote","config":{"auth_mode":"`+value+`"}}`)
			c.Params = gin.Params{{Key: "id", Value: "ex-docker"}}
			h.httpCreateProfile(c)
			require.Equal(t, http.StatusBadRequest, rec.Code, value)
		}
		require.Empty(t, repo.createdProfile)
	})

	t.Run("member proxy upstream override is forbidden without writing", func(t *testing.T) {
		repo := executorFixture()
		h := newProfileHandlers(t, repo, nil)

		c, rec := newWorkflowRequest(t, http.MethodPost, "/api/v1/executors/ex-docker/profiles",
			`{"name":"Remote","config":{"proxy_upstream_url":"https://proxy.example"}}`)
		c.Params = gin.Params{{Key: "id", Value: "ex-docker"}}
		c.Request = c.Request.WithContext(kubernetesMemberContext())
		h.httpCreateProfile(c)

		require.Equal(t, http.StatusForbidden, rec.Code)
		require.NotContains(t, rec.Body.String(), "proxy.example")
		require.Empty(t, repo.createdProfile)
	})

	t.Run("admin proxy upstream override is invalid without writing", func(t *testing.T) {
		repo := executorFixture()
		h := newProfileHandlers(t, repo, nil)

		c, rec := newWorkflowRequest(t, http.MethodPost, "/api/v1/executors/ex-docker/profiles",
			`{"name":"Remote","config":{"proxy_upstream_url":"https://proxy.example"}}`)
		c.Params = gin.Params{{Key: "id", Value: "ex-docker"}}
		c.Request = c.Request.WithContext(kubernetesAdminContext())
		h.httpCreateProfile(c)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.NotContains(t, rec.Body.String(), "proxy.example")
		require.Empty(t, repo.createdProfile)
	})

	t.Run("update omission preserves the stored choice", func(t *testing.T) {
		repo := executorFixture()
		profile := repo.profileByID["pr-1"]
		profile.Config = map[string]string{"auth_mode": "managed"}
		h := newProfileHandlers(t, repo, nil)

		c, rec := newWorkflowRequest(t, http.MethodPatch, "/api/v1/executors/ex-docker/profiles/pr-1",
			`{"config":{"remote_credentials":"[]"}}`)
		c.Params = gin.Params{{Key: "id", Value: "ex-docker"}, {Key: "profileId", Value: "pr-1"}}
		h.httpUpdateProfile(c)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, repo.updatedProfile, 1)
		require.NotContains(t, repo.updatedProfile[0].Config, "auth_mode",
			"omission must reach the repository so it can preserve the concurrent choice")
	})

	t.Run("update explicit choice replaces the stored choice", func(t *testing.T) {
		repo := executorFixture()
		profile := repo.profileByID["pr-1"]
		profile.Config = map[string]string{"auth_mode": "managed"}
		h := newProfileHandlers(t, repo, nil)

		c, rec := newWorkflowRequest(t, http.MethodPatch, "/api/v1/executors/ex-docker/profiles/pr-1",
			`{"config":{"auth_mode":"executor"}}`)
		c.Params = gin.Params{{Key: "id", Value: "ex-docker"}, {Key: "profileId", Value: "pr-1"}}
		h.httpUpdateProfile(c)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, repo.updatedProfile, 1)
		require.Equal(t, "executor", repo.updatedProfile[0].Config["auth_mode"])
	})

	t.Run("legacy stored upstream is removable by a member", func(t *testing.T) {
		repo := executorFixture()
		profile := repo.profileByID["pr-1"]
		profile.Config = map[string]string{"proxy_upstream_url": "https://legacy.example"}
		h := newProfileHandlers(t, repo, nil)

		c, rec := newWorkflowRequest(t, http.MethodPatch, "/api/v1/executors/ex-docker/profiles/pr-1",
			`{"config":{}}`)
		c.Params = gin.Params{{Key: "id", Value: "ex-docker"}, {Key: "profileId", Value: "pr-1"}}
		c.Request = c.Request.WithContext(kubernetesMemberContext())
		h.httpUpdateProfile(c)

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotContains(t, repo.updatedProfile[0].Config, "proxy_upstream_url")
	})
}
