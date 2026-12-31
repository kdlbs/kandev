package gitlab

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// mergeRequestPipeline returns the MR's head pipeline when it ran for the
// current head. Merge request pipelines are not listed under the source branch,
// and merged results pipelines run on a merge commit that has the head as a parent.
func (c *PATClient) mergeRequestPipeline(ctx context.Context, projectPath string, mr *MR) (*Pipeline, error) {
	if mr.HeadPipeline == nil || mr.HeadSHA == "" {
		return nil, nil
	}
	pipeline := *mr.HeadPipeline
	if !strings.EqualFold(pipeline.SHA, mr.HeadSHA) {
		if !strings.HasPrefix(pipeline.Ref, fmt.Sprintf("refs/merge-requests/%d/", mr.IID)) {
			return nil, nil
		}
		var commit struct {
			ParentIDs []string `json:"parent_ids"`
		}
		endpoint := fmt.Sprintf("/projects/%s/repository/commits/%s", projectRef(projectPath), url.PathEscape(pipeline.SHA))
		if err := c.get(ctx, endpoint, &commit); err != nil {
			return nil, fmt.Errorf("get merge request pipeline commit: %w", err)
		}
		if !slices.Contains(commit.ParentIDs, mr.HeadSHA) {
			return nil, nil
		}
	}
	if err := c.populatePipelineJobCounts(ctx, projectPath, &pipeline); err != nil {
		return nil, err
	}
	return &pipeline, nil
}
