package github

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

const errMsgInvalidPRChangelogNumber = "invalid PR number"

func (c *Controller) httpPRChangelog(ctx *gin.Context) {
	number, err := strconv.Atoi(ctx.Param("number"))
	if err != nil || number <= 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{errKey: errMsgInvalidPRChangelogNumber})
		return
	}
	ref := prChangelogRef{owner: ctx.Param("owner"), repo: ctx.Param("repo"), number: number}
	if !validGitHubPathPart(ref.owner) || !validGitHubPathPart(ref.repo) {
		ctx.JSON(http.StatusBadRequest, gin.H{errKey: "invalid GitHub repository"})
		return
	}
	var save *prChangelogSave
	if ctx.Request.Method == http.MethodPut {
		save = &prChangelogSave{}
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxPRChangelogBytes+256)
		if ctx.ShouldBindJSON(save) != nil || len(save.Fragment) == 0 || !exactChangelogSHA(save.ExpectedHead) {
			ctx.JSON(http.StatusBadRequest, gin.H{errKey: "invalid PR changelog request"})
			return
		}
	}
	view, err := c.service.prChangelogForWorkspace(ctx.Request.Context(), ctx.Query("workspace_id"), currentGitHubUserID(ctx), ref, save)
	if err == nil {
		ctx.Header("Cache-Control", "no-store")
		ctx.JSON(http.StatusOK, view)
		return
	}
	if writeGitHubOperationalAuthError(ctx, err) {
		return
	}
	status, code := prChangelogHTTPError(err)
	ctx.JSON(status, struct {
		Code      string           `json:"code"`
		Error     string           `json:"error"`
		Changelog *PRChangelogView `json:"changelog"`
	}{Code: code, Error: code, Changelog: view})
}

func prChangelogHTTPError(err error) (int, string) {
	status, code := http.StatusBadGateway, "pr_changelog_unavailable"
	switch {
	case errors.Is(err, errPRChangelogDisabled):
		status, code = http.StatusNotFound, "pr_changelog_disabled"
	case errors.Is(err, errPRChangelogReadOnly):
		status, code = http.StatusForbidden, "pr_changelog_read_only"
	case errors.Is(err, errPRChangelogConflict):
		status, code = http.StatusConflict, "pr_changelog_conflict"
	case errors.Is(err, errPRChangelogUncertain):
		status, code = http.StatusBadGateway, "pr_changelog_uncertain"
	case errors.Is(err, errPRChangelogIncomplete):
		status, code = http.StatusBadGateway, "pr_changelog_incomplete"
	case errors.Is(err, errInvalidPRChangelog):
		status, code = http.StatusUnprocessableEntity, "pr_changelog_invalid"
	}
	return status, code
}
