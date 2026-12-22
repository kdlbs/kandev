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

// embeddedRepositories names the types in file whose method set contains the
// whole task repository through an embedded field.
func embeddedRepositories(file *ast.File) []string {
	repositoryPackage := ""
	for _, spec := range file.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err == nil && path == taskRepositoryImport {
			repositoryPackage = "sqlite"
			if spec.Name != nil {
				repositoryPackage = spec.Name.Name
			}
		}
	}
	embedsRepository := func(expr ast.Expr) bool {
		if pointer, ok := expr.(*ast.StarExpr); ok {
			expr = pointer.X
		}
		switch t := expr.(type) {
		case *ast.Ident:
			return t.Name == "repoDouble"
		case *ast.SelectorExpr:
			pkg, ok := t.X.(*ast.Ident)
			return ok && pkg.Name == repositoryPackage && t.Sel.Name == "Repository"
		}
		return false
	}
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
				if len(field.Names) == 0 && embedsRepository(field.Type) && names[n] != "repoDouble" {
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
	for _, path := range paths {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		require.NoError(t, err)
		assert.Empty(t, embeddedRepositories(file),
			"%s: give these types a Repository field and wrap them with newRepoDouble", path)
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
`
	file, err := parser.ParseFile(token.NewFileSet(), "sample.go", source, parser.SkipObjectResolution)
	require.NoError(t, err)

	assert.Equal(t, []string{"second", "third"}, embeddedRepositories(file))
}
