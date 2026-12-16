package backendapp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func callPosition(fn *ast.FuncDecl, match func(*ast.CallExpr) bool) token.Pos {
	var found token.Pos
	ast.Inspect(fn, func(n ast.Node) bool {
		if found.IsValid() {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if ok && match(call) {
			found = call.Pos()
			return false
		}
		return true
	})
	return found
}

func TestOfficeVerdictReconciliationRunsAfterWorkflowDispatcherWiring(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatalf("parse main.go: %v", err)
	}
	var startFn, activateFn *ast.FuncDecl
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		switch fn.Name.Name {
		case "startSchedulingRuntime":
			startFn = fn
		case "activateOfficeServices":
			activateFn = fn
		}
	}
	if startFn == nil || activateFn == nil {
		t.Fatal("startup functions not found")
	}
	matchSelector := func(pkg, name string) func(*ast.CallExpr) bool {
		return func(call *ast.CallExpr) bool {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != name {
				return false
			}
			ident, ok := sel.X.(*ast.Ident)
			return ok && ident.Name == pkg
		}
	}
	matchOfficeReconcile := func(call *ast.CallExpr) bool {
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "ReconcileAgentErrorSessionVerdicts" {
			return false
		}
		outer, ok := sel.X.(*ast.SelectorExpr)
		if !ok || outer.Sel.Name != "Office" {
			return false
		}
		ident, ok := outer.X.(*ast.Ident)
		return ok && ident.Name == "services"
	}
	wired := callPosition(startFn, func(call *ast.CallExpr) bool {
		ident, ok := call.Fun.(*ast.Ident)
		return ok && ident.Name == "wireWorkflowEngineForOffice"
	})
	reconciled := callPosition(startFn, matchOfficeReconcile)
	scheduler := callPosition(startFn, matchSelector("runsscheduler", "New"))
	ready := callPosition(startFn, matchSelector("startup", "AfterReady"))
	if !wired.IsValid() || !reconciled.IsValid() || !scheduler.IsValid() || !ready.IsValid() {
		t.Fatalf("missing startup call: wired=%v reconciled=%v scheduler=%v ready=%v",
			wired.IsValid(), reconciled.IsValid(), scheduler.IsValid(), ready.IsValid())
	}
	if wired > reconciled {
		t.Fatal("workflow dispatcher is wired after Office verdict reconciliation")
	}
	if reconciled > scheduler || reconciled > ready {
		t.Fatal("Office verdict reconciliation starts scheduling workers before settling failures")
	}
	if callPosition(activateFn, matchOfficeReconcile).IsValid() {
		t.Fatal("activateOfficeServices still reconciles before the workflow dispatcher is wired")
	}
}
