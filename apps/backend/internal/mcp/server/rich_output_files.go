package mcp

import (
	"encoding/json"
	"slices"
	"strings"
)

type richOutputFileChecker interface {
	RichOutputFileStatus(repo, filePath string) (exists, known bool)
	RepoSubpaths() []string
	TaskArtifactsAvailable() bool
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

func (s *Server) richOutputMissingFileError(args map[string]interface{}) string {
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
	var message strings.Builder
	message.WriteString("File not found for ")
	if len(missing) == 1 {
		message.WriteString("element ")
	} else {
		message.WriteString("elements ")
	}
	message.WriteString(strings.Join(missing, ", "))
	message.WriteString(". Nothing was published. Paths start in the session working directory.")
	if checker.TaskArtifactsAvailable() {
		message.WriteString(" Use .kandev-artifacts/ for task artifacts.")
	}
	repos := slices.Clone(checker.RepoSubpaths())
	slices.Sort(repos)
	switch len(repos) {
	case 0:
		if repoSet {
			message.WriteString(` This workspace has no named repositories. Omit "repo", check the path, and send the preview again.`)
		} else {
			message.WriteString(" Check the path and send the preview again.")
		}
	case 1:
		message.WriteString(" This workspace has one repository: ")
		message.WriteString(repos[0])
		message.WriteString(`. Set "repo" and send the preview again.`)
	default:
		message.WriteString(" This workspace has several repositories: ")
		message.WriteString(strings.Join(repos, ", "))
		message.WriteString(`. Set "repo" and send the preview again.`)
	}
	return message.String()
}
