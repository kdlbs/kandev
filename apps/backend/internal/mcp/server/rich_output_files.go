package mcp

import (
	"encoding/json"
	"slices"
	"strings"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

type richOutputFileChecker interface {
	RichOutputFileStatus(repo, filePath string) (exists, known bool)
	RepoSubpaths() []string
}

type richOutputFileReference struct {
	id   string
	path string
	repo string
}

func richOutputFileReferences(input richOutputComposition) []richOutputFileReference {
	var references []richOutputFileReference
	var visit func(string)
	visit = func(id string) {
		element := input.Spec.Elements[id]
		if element.Type == richOutputComponentFile {
			var props struct {
				Path string `json:"path"`
				Repo string `json:"repo"`
			}
			if err := json.Unmarshal(element.Props, &props); err == nil {
				references = append(references, richOutputFileReference{
					id: id, path: props.Path, repo: props.Repo,
				})
			}
		}
		for _, child := range element.Children {
			visit(child)
		}
	}
	visit(input.Spec.Root)
	return references
}

func (s *Server) richOutputMissingFileWarning(
	args map[string]interface{},
	omitForSnapshot bool,
) string {
	if omitForSnapshot {
		return ""
	}
	checker, ok := s.postedMessagePublisher.(richOutputFileChecker)
	if !ok {
		return ""
	}
	composition, err := decodeRichOutputComposition(args)
	if err != nil {
		return ""
	}
	var missing []string
	repoSet := false
	for _, reference := range richOutputFileReferences(composition) {
		exists, known := checker.RichOutputFileStatus(reference.repo, reference.path)
		if known && !exists {
			missing = append(missing, reference.id)
			repoSet = repoSet || reference.repo != ""
		}
	}
	if len(missing) == 0 {
		return ""
	}
	var warning strings.Builder
	warning.WriteString("Warning: file not found for ")
	if len(missing) == 1 {
		warning.WriteString("element ")
	} else {
		warning.WriteString("elements ")
	}
	warning.WriteString(strings.Join(missing, ", "))
	warning.WriteString(".")
	repos := slices.Clone(checker.RepoSubpaths())
	slices.Sort(repos)
	switch len(repos) {
	case 0:
		if repoSet {
			warning.WriteString(` This workspace has no named repositories. Omit "repo", check the path, and send the preview again.`)
		} else {
			warning.WriteString(" Check the path and send the preview again.")
		}
	case 1:
		warning.WriteString(" This workspace has one repository: ")
		warning.WriteString(repos[0])
		warning.WriteString(`. Set "repo" and send the preview again.`)
	default:
		warning.WriteString(" This workspace has several repositories: ")
		warning.WriteString(strings.Join(repos, ", "))
		warning.WriteString(`. Set "repo" and send the preview again.`)
	}
	return warning.String()
}

func appendRichOutputWarning(
	result *mcplib.CallToolResult,
	warning string,
) *mcplib.CallToolResult {
	if warning == "" {
		return result
	}
	copied := *result
	copied.Content = append(
		append([]mcplib.Content(nil), result.Content...),
		mcplib.NewTextContent(warning),
	)
	return &copied
}
