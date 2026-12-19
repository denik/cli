package initplan

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Keep the evaluator independent of the CLI, clients, environment and files.
// New writes and dependencies must be reviewed as changes to the primitives.
func TestInitPlanBoundary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	fs := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fs, name, nil, parser.SkipObjectResolution)
		require.NoError(t, err)
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			require.NoError(t, err)
			switch path {
			case "errors", "fmt", "strings",
				"github.com/databricks/cli/bundle/config/variable",
				"github.com/databricks/cli/libs/dyn",
				"github.com/databricks/cli/libs/dyn/dynvar",
				"github.com/databricks/cli/libs/dyn/merge":
			default:
				t.Errorf("%s unexpected evaluator dependency %q", fs.Position(imp.Pos()), path)
			}
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if ok && strings.HasPrefix(sel.Sel.Name, "Set") {
					if name != "defaults.go" || sel.Sel.Name != "SetByPath" || (fn.Name.Name != "fill" && fn.Name.Name != "apply") {
						t.Errorf("%s unexpected writer %s", fs.Position(sel.Pos()), sel.Sel.Name)
					}
				}
				return true
			})
		}
	}
}
