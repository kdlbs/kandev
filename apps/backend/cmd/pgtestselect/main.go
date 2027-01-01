// Command pgtestselect prints the tests that can reach the PostgreSQL test database.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const dsnEnv = "KANDEV_TEST_POSTGRES_DSN"

func main() {
	flag.Parse()
	lines, err := selectTests(flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, line := range lines {
		fmt.Println(line)
	}
}

// selectTests returns "import/path TestName" for every test that refers, directly
// or through other declarations in the loaded packages, to the database variable.
// A helper package outside patterns is not followed, so callers must include it.
func selectTests(patterns []string) ([]string, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedImports,
		Tests:      true,
		BuildFlags: []string{"-tags=postgres_integration"},
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}
	if count := packages.PrintErrors(pkgs); count > 0 {
		return nil, fmt.Errorf("load packages: %d errors", count)
	}
	g := newGraph()
	for _, pkg := range pkgs {
		g.add(pkg)
	}
	return g.selected(), nil
}

type graph struct {
	users map[string][]string
	seeds map[string]bool
	tests map[string]string
	// setup lists each package's TestMain and init declarations, which run
	// before every test in it without being referenced by one.
	setup map[string][]string
}

func newGraph() *graph {
	return &graph{
		users: map[string][]string{}, seeds: map[string]bool{},
		tests: map[string]string{}, setup: map[string][]string{},
	}
}

// key identifies a declaration across the test and non-test variants of a package.
func key(fset *token.FileSet, obj types.Object) string {
	pos := fset.Position(obj.Pos())
	return fmt.Sprintf("%s:%d:%d", pos.Filename, pos.Line, pos.Column)
}

func (g *graph) add(pkg *packages.Package) {
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			for _, name := range declaredNames(decl) {
				obj := pkg.TypesInfo.Defs[name]
				if obj == nil || name.Name == "_" {
					continue
				}
				g.visit(pkg, decl, obj)
			}
		}
	}
}

func (g *graph) visit(pkg *packages.Package, decl ast.Decl, obj types.Object) {
	from := key(pkg.Fset, obj)
	if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
		g.classify(pkg, fn, from)
	}
	ast.Inspect(decl, func(node ast.Node) bool {
		if expr, ok := node.(ast.Expr); ok && mentionsDSN(pkg, expr) {
			g.seeds[from] = true
		}
		if ident, ok := node.(*ast.Ident); ok {
			if used := pkg.TypesInfo.Uses[ident]; used != nil && used.Pkg() != nil {
				g.users[key(pkg.Fset, used)] = append(g.users[key(pkg.Fset, used)], from)
			}
		}
		return true
	})
}

func (g *graph) classify(pkg *packages.Package, fn *ast.FuncDecl, from string) {
	path := strings.TrimSuffix(pkg.PkgPath, "_test")
	switch name := fn.Name.Name; {
	case name == "init" || name == "TestMain":
		g.setup[path] = append(g.setup[path], from)
	case isTest(pkg, fn):
		g.tests[from] = path + " " + name
		if strings.Contains(name, "Postgres") {
			g.seeds[from] = true
		}
	}
}

func (g *graph) setupReachesDSN(path string) bool {
	return slices.ContainsFunc(g.setup[path], func(decl string) bool { return g.seeds[decl] })
}

func mentionsDSN(pkg *packages.Package, expr ast.Expr) bool {
	value := pkg.TypesInfo.Types[expr].Value
	return value != nil && value.Kind() == constant.String && strings.Contains(constant.StringVal(value), dsnEnv)
}

func isTest(pkg *packages.Package, fn *ast.FuncDecl) bool {
	file := pkg.Fset.Position(fn.Pos()).Filename
	return strings.HasSuffix(file, "_test.go") &&
		(strings.HasPrefix(fn.Name.Name, "Test") || strings.HasPrefix(fn.Name.Name, "Fuzz"))
}

func declaredNames(decl ast.Decl) []*ast.Ident {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return []*ast.Ident{d.Name}
	case *ast.GenDecl:
		var names []*ast.Ident
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.ValueSpec:
				names = append(names, s.Names...)
			case *ast.TypeSpec:
				names = append(names, s.Name)
			}
		}
		return names
	}
	return nil
}

func (g *graph) selected() []string {
	queue := make([]string, 0, len(g.seeds))
	for seed := range g.seeds {
		queue = append(queue, seed)
	}
	for len(queue) > 0 {
		next := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, user := range g.users[next] {
			if !g.seeds[user] {
				g.seeds[user] = true
				queue = append(queue, user)
			}
		}
	}
	unique := map[string]bool{}
	for decl, test := range g.tests {
		path, _, _ := strings.Cut(test, " ")
		if g.seeds[decl] || g.setupReachesDSN(path) {
			unique[test] = true
		}
	}
	lines := make([]string, 0, len(unique))
	for line := range unique {
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines
}
