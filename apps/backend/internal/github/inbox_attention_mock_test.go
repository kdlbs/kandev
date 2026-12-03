package github

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInboxAttentionMockPRDraftObservationRequiresExplicitValue(t *testing.T) {
	router, mock := setupMockControllerTestForAddIssues()
	response := serveMockJSON(t, router, http.MethodPost, "/api/v1/github/mock/prs", `{"prs":[
 {"number":1,"repo_owner":"owner","repo_name":"repo"},
 {"number":2,"repo_owner":"owner","repo_name":"repo","draft":null},
 {"number":3,"repo_owner":"owner","repo_name":"repo","draft":false},
 {"number":4,"repo_owner":"owner","repo_name":"repo","draft":true}
 ]}`)
	require.Equal(t, http.StatusOK, response.Code)
	for number := 1; number <= 4; number++ {
		pr, err := mock.GetPR(t.Context(), "owner", "repo", number)
		require.NoError(t, err)
		require.Equal(t, number >= 3, pr.IsDraftObserved)
		require.Equal(t, number == 4, pr.Draft)
	}
}
