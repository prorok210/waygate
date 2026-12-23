package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArchitectureImportDirections(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	require.NoError(t, err)

	t.Run("internal/service never imports internal/server", func(t *testing.T) {
		cmd := exec.Command("go", "list", "-deps", "./internal/service/...")
		cmd.Dir = repoRoot
		out, cmdErr := cmd.CombinedOutput()
		require.NoError(t, cmdErr, "go list failed: %s", string(out))
		for _, dep := range strings.Fields(string(out)) {
			assert.False(t, dep == "github.com/prorok210/waygate/internal/server" ||
				strings.HasPrefix(dep, "github.com/prorok210/waygate/internal/server/"),
				"internal/service/... must not depend on internal/server (found %s)", dep)
		}
	})

	t.Run("cmd/waygate-agent excludes control-plane packages", func(t *testing.T) {
		cmd := exec.Command("go", "list", "-deps", "./cmd/waygate-agent")
		cmd.Dir = repoRoot
		out, cmdErr := cmd.CombinedOutput()
		require.NoError(t, cmdErr, "go list failed: %s", string(out))
		bannedExactOrPrefix := []string{
			"github.com/prorok210/waygate/internal/store",
			"github.com/prorok210/waygate/internal/auth",
			"github.com/prorok210/waygate/internal/sub",
			"github.com/prorok210/waygate/internal/server",
			"github.com/prorok210/waygate/internal/service",
		}
		for _, dep := range strings.Fields(string(out)) {
			for _, banned := range bannedExactOrPrefix {
				assert.False(t, dep == banned || strings.HasPrefix(dep, banned+"/"),
					"waygate-agent must not depend on %s (found %s)", banned, dep)
			}
			assert.NotContains(t, dep, "pgx", "waygate-agent must not depend on pgx (found %s)", dep)
			assert.NotContains(t, dep, "yaml", "waygate-agent must not depend on yaml (found %s)", dep)
		}
	})

	t.Run("internal/driver, internal/core, and internal/topology have zero init() functions", func(t *testing.T) {
		fset := token.NewFileSet()
		for _, sub := range []string{"driver", "core", "topology"} {
			root := filepath.Join(repoRoot, "internal", sub)
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
					return walkErr
				}
				file, parseErr := parser.ParseFile(fset, path, nil, 0)
				require.NoError(t, parseErr)
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if ok && fn.Recv == nil && fn.Name.Name == "init" {
						t.Errorf("forbidden init() function in %s", path)
					}
				}
				return nil
			})
			require.NoError(t, err)
		}
	})
}
