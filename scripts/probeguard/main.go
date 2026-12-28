// Command probeguard rejects synchronous probes without cancellation in polling code.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func unbounded(expr ast.Expr, pkg string) bool {
	switch x := ast.Unparen(expr).(type) {
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		return ok && id.Name == pkg && id.Obj == nil && x.Sel.Name == "Command"
	case *ast.Ident:
		return pkg == "." && x.Name == "Command" && x.Obj == nil
	}
	return false
}

func check(path string) (bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return false, err
	}
	failed := false
	for _, imp := range file.Imports {
		name, _ := strconv.Unquote(imp.Path.Value)
		if name != "os/exec" {
			continue
		}
		pkg := "exec"
		if imp.Name != nil {
			pkg = imp.Name.Name
		}
		ast.Inspect(file, func(node ast.Node) bool {
			method, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch method.Sel.Name {
			case "Run", "Output", "CombinedOutput":
				receiver := ast.Unparen(method.X)
				if id, ok := receiver.(*ast.Ident); ok && id.Obj != nil {
					if assign, ok := id.Obj.Decl.(*ast.AssignStmt); ok && len(assign.Rhs) == 1 {
						receiver = ast.Unparen(assign.Rhs[0])
					}
				}
				if call, ok := receiver.(*ast.CallExpr); ok && unbounded(call.Fun, pkg) {
					fmt.Fprintf(os.Stderr, "%s: synchronous probe needs a deadline; use CommandContext with a timeout or a bounded helper\n", fset.Position(method.Sel.Pos()))
					failed = true
				}
			}
			return true
		})
	}
	return failed, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "missing probe directories")
		os.Exit(2)
	}
	failed := false
	for _, root := range os.Args[1:] {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			bad, err := check(path)
			failed = failed || bad
			return err
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if failed {
		os.Exit(1)
	}
}
