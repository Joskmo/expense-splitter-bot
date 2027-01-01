package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/Joskmo/expense-splitter-bot"

func TestProductionPackageBoundaries(t *testing.T) {
	repo := filepath.Join("..", "..")
	required := []string{
		"internal/bootstrap",
		"internal/application",
		"internal/chat",
		"internal/i18n",
		"internal/miniapp",
	}
	found := make(map[string]bool, len(required))
	files := token.NewFileSet()

	for _, tree := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(repo, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				t.Errorf("scan %s: %v", path, err)
				return nil
			}
			name := entry.Name()
			if entry.IsDir() {
				if name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return nil
			}

			rel, err := filepath.Rel(repo, path)
			if err != nil {
				return err
			}
			dir := filepath.ToSlash(filepath.Dir(rel))
			for _, pkg := range required {
				if inPackageTree(dir, pkg) {
					found[pkg] = true
				}
			}

			file, err := parser.ParseFile(files, path, nil, parser.ImportsOnly)
			if err != nil {
				t.Errorf("parse imports in %s: %v", rel, err)
				return nil
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				line := files.Position(spec.Pos()).Line
				if err != nil {
					t.Errorf("%s:%d: invalid import path %s: %v", rel, line, spec.Path.Value, err)
					continue
				}
				if reason := forbiddenImport(dir, imported); reason != "" {
					t.Errorf("%s:%d: forbidden import %q: %s", rel, line, imported, reason)
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("scan %s: %v", tree, err)
		}
	}

	for _, pkg := range required {
		if !found[pkg] {
			t.Errorf("%s: expected production Go files; _test.go files do not count", pkg)
		}
	}
}

func forbiddenImport(dir, imported string) string {
	internal := inPackageTree(imported, modulePath+"/internal")
	dep := strings.TrimPrefix(imported, modulePath+"/")

	switch {
	case inPackageTree(dir, "internal/domain"), inPackageTree(dir, "internal/access"):
		if internal || imported == "database/sql" || imported == "net/http" {
			return "domain and access must not depend on other internal packages, SQL, or HTTP"
		}
	case inPackageTree(dir, "internal/application"):
		if imported == "database/sql" || imported == "net/http" {
			return "application must not depend on SQL or HTTP"
		}
		if internal && !inPackageTree(dep, "internal/domain") && !inPackageTree(dep, "internal/access") && !inPackageTree(dep, "internal/application") {
			return "application may import only domain, access, and application packages internally"
		}
	case dir == "cmd/bot":
		if internal && dep != "internal/bootstrap" {
			return "cmd/bot must delegate to internal/bootstrap, its only allowed internal dependency"
		}
	}

	chat := inPackageTree(dir, "internal/chat")
	mini := inPackageTree(dir, "internal/miniapp") || inPackageTree(dir, "internal/mini")
	if inPackageTree(dir, "internal/app") || chat || mini {
		if imported == "database/sql" || (internal && (inPackageTree(dep, "internal/sqlite") || inPackageTree(dep, "internal/vision") || inPackageTree(dep, "internal/fiscal"))) {
			return "app, chat, miniapp, and mini must not depend directly on SQL, sqlite, vision, or fiscal"
		}
	}
	if mini && internal && (inPackageTree(dep, "internal/app") || inPackageTree(dep, "internal/chat") || inPackageTree(dep, "internal/telegram")) {
		return "miniapp and mini must not depend on app, chat, or telegram"
	}
	if chat && internal && (inPackageTree(dep, "internal/miniapp") || inPackageTree(dep, "internal/mini")) {
		return "chat must not depend on miniapp or mini"
	}
	return ""
}

func inPackageTree(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}
