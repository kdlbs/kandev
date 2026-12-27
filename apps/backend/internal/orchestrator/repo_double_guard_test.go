package orchestrator

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const taskRepositoryImport = "github.com/kandev/kandev/internal/task/repository/sqlite"

// repositoryImportName is the name file uses for the task repository package.
func repositoryImportName(file *ast.File) string {
	for _, spec := range file.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err == nil && path == taskRepositoryImport {
			if spec.Name != nil {
				return spec.Name.Name
			}
			return "sqlite"
		}
	}
	return ""
}

// isRepository reports whether expr names the task repository, repoDouble, or an
// alias of either.
func isRepository(expr ast.Expr, repositoryPackage string, aliases map[string]bool) bool {
	if pointer, ok := expr.(*ast.StarExpr); ok {
		expr = pointer.X
	}
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name == "repoDouble" || aliases[t.Name]
	case *ast.SelectorExpr:
		pkg, ok := t.X.(*ast.Ident)
		return ok && pkg.Name == repositoryPackage && t.Sel.Name == "Repository"
	}
	return false
}

// repositoryAliases collects the package's aliases of the task repository,
// following aliases of aliases across files.
func repositoryAliases(files []*ast.File) map[string]bool {
	aliases := map[string]bool{}
	for added := true; added; {
		added = false
		for _, file := range files {
			repositoryPackage := repositoryImportName(file)
			ast.Inspect(file, func(node ast.Node) bool {
				spec, ok := node.(*ast.TypeSpec)
				if ok && spec.Assign.IsValid() && !aliases[spec.Name.Name] &&
					isRepository(spec.Type, repositoryPackage, aliases) {
					aliases[spec.Name.Name], added = true, true
				}
				return true
			})
		}
	}
	return aliases
}

// embeddedRepositories names the types in file whose method set contains the
// whole task repository through an embedded field.
func embeddedRepositories(file *ast.File, aliases map[string]bool) []string {
	repositoryPackage := repositoryImportName(file)
	var found []string
	names := map[*ast.StructType]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.TypeSpec:
			if st, ok := n.Type.(*ast.StructType); ok {
				names[st] = n.Name.Name
			}
		case *ast.StructType:
			for _, field := range n.Fields.List {
				if len(field.Names) == 0 && isRepository(field.Type, repositoryPackage, aliases) && names[n] != "repoDouble" {
					found = append(found, names[n])
				}
			}
		}
		return true
	})
	return found
}

func TestRepoDoubleIsTheOnlyRepositoryEmbedding(t *testing.T) {
	paths, err := filepath.Glob("*_test.go")
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	files := make([]*ast.File, len(paths))
	for i, path := range paths {
		files[i], err = parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		require.NoError(t, err)
	}
	aliases := repositoryAliases(files)
	for i, file := range files {
		assert.Empty(t, embeddedRepositories(file, aliases),
			"%s: give these types a Repository field and wrap them with newRepoDouble", paths[i])
	}
}

func TestRepoDoubleGuardNamesEmbeddingTypes(t *testing.T) {
	const source = `package orchestrator
import tasks "` + taskRepositoryImport + `"
type repoDouble struct{ *tasks.Repository }
type second struct{ *tasks.Repository }
type third struct{ *repoDouble }
type named struct{ Repository *tasks.Repository }
type narrow struct{ repository.SessionRepository }
type aliased struct{ *chained }
type chained = taskRepo
type taskRepo = tasks.Repository
`
	file, err := parser.ParseFile(token.NewFileSet(), "sample.go", source, parser.SkipObjectResolution)
	require.NoError(t, err)

	aliases := repositoryAliases([]*ast.File{file})

	assert.Equal(t, []string{"second", "third", "aliased"}, embeddedRepositories(file, aliases))
}
