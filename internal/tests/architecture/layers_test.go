package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	modulePath      = "github.com/Joskmo/expense-splitter-bot"
	moduleInternal  = modulePath + "/internal"
	applicationRoot = "internal/application"
	adapterRoot     = "internal/adapters"
	telegram        = adapterRoot + "/telegram"
	sqlite          = adapterRoot + "/sqlite"
)

func TestProductionLayers(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	layers := map[string]bool{
		"domain": true, "application": true, "adapters": true, "bootstrap": true, "tests": true,
	}

	entries, err := os.ReadDir(filepath.Join(root, "internal"))
	if err != nil {
		t.Fatalf("internal: cannot read layer directories: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() && !layers[entry.Name()] {
			t.Errorf("internal/%s: unexpected top-level directory", entry.Name())
		}
	}
	for _, dir := range []string{
		"internal/domain",
		applicationRoot,
		telegram + "/chat",
		telegram + "/miniapp",
		telegram + "/i18n",
		sqlite,
		"internal/bootstrap",
		"internal/tests",
	} {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			t.Errorf("%s: cannot access required directory: %v", dir, err)
		} else if !info.IsDir() {
			t.Errorf("%s: required path is not a directory", dir)
		}
	}

	files := token.NewFileSet()
	for _, tree := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			filename := filepath.ToSlash(rel)
			pkg := filepath.ToSlash(filepath.Dir(rel))
			if tree == "internal" {
				layer, _, _ := strings.Cut(strings.TrimPrefix(pkg, "internal/"), "/")
				switch {
				case !layers[layer]:
					t.Errorf("%s: production files must be in an internal layer", filename)
				case layer == "tests":
					t.Errorf("%s: internal/tests may only contain test Go files", filename)
				case layer == "adapters" && adapterFamily(pkg) == "":
					t.Errorf("%s: adapter files must be in an adapter family subdirectory", filename)
				}
			}

			mode := parser.ImportsOnly
			application := inTree(pkg, applicationRoot)
			if application {
				mode = parser.SkipObjectResolution
			}
			file, err := parser.ParseFile(files, path, nil, mode)
			if err != nil {
				t.Errorf("%s: cannot parse source: %v", filename, err)
				return nil
			}
			if application {
				ast.Inspect(file, func(node ast.Node) bool {
					if spec, ok := node.(*ast.TypeSpec); ok {
						name := spec.Name.Name
						if name == "ChatDraft" || name == "MiniInput" || strings.HasPrefix(name, "Telegram") {
							t.Errorf("%s:%d: application must not declare channel-specific type %s", filename, files.Position(spec.Name.Pos()).Line, name)
						}
					}
					return true
				})
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Errorf("%s: invalid import %s: %v", filename, spec.Path.Value, err)
					continue
				}
				if reason := forbiddenImport(pkg, imported); reason != "" {
					t.Errorf("%s:%d: import %q: %s", filename, files.Position(spec.Pos()).Line, imported, reason)
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: cannot walk source tree: %v", tree, err)
		}
	}
}

func TestForbiddenImport(t *testing.T) {
	for _, tt := range []struct {
		pkg       string
		imported  string
		forbidden bool
	}{
		{"internal/domain", modulePath + "/" + applicationRoot, true},
		{applicationRoot, modulePath + "/" + telegram, true},
		{applicationRoot + "/access", modulePath + "/internal/domain", true},
		{telegram + "/chat", modulePath + "/" + telegram + "/miniapp", true},
		{adapterRoot + "/web", modulePath + "/" + telegram + "/chat", true},
		{adapterRoot + "/web", modulePath + "/" + adapterRoot + "/rest", true},
		{adapterRoot + "/web", modulePath + "/internal/tests", true},
		{adapterRoot + "/web", modulePath + "/" + applicationRoot, false},
		{adapterRoot + "/web", modulePath + "/" + adapterRoot + "/web/handlers", false},
		{adapterRoot + "/web", "database/sql", true},
		{adapterRoot + "/postgres/queries", "database/sql", false},
	} {
		if reason := forbiddenImport(tt.pkg, tt.imported); (reason != "") != tt.forbidden {
			t.Errorf("forbiddenImport(%q, %q) = %q; want forbidden = %t", tt.pkg, tt.imported, reason, tt.forbidden)
		}
	}
}

func forbiddenImport(pkg, imported string) string {
	domain := inTree(pkg, "internal/domain")
	application := inTree(pkg, applicationRoot)
	if (domain || application) && (inTree(imported, "database/sql") || inTree(imported, "net/http")) {
		return "domain and application must not depend on SQL or HTTP"
	}
	if inTree(imported, "database/sql") {
		switch adapterFamily(pkg) {
		case "sqlite", "postgres":
		default:
			return "database/sql is only allowed in storage adapters"
		}
	}
	if !inTree(imported, moduleInternal) {
		return ""
	}
	target := strings.TrimPrefix(imported, modulePath+"/")

	switch {
	case domain:
		return "domain must not import internal packages"
	case inTree(pkg, applicationRoot+"/access"):
		return "application access must not import internal packages"
	case application:
		if !inTree(target, "internal/domain") && !inTree(target, applicationRoot) {
			return "application may only import domain and application internal packages"
		}
	case inTree(pkg, "cmd/bot"):
		if !inTree(target, "internal/bootstrap") {
			return "cmd/bot may only import bootstrap internally"
		}
	case inTree(pkg, adapterRoot):
		if inTree(target, "internal/bootstrap") || inTree(target, "internal/tests") {
			return "adapters must not import bootstrap or tests"
		}
		if inTree(target, adapterRoot) && adapterFamily(pkg) != adapterFamily(target) {
			return "adapters must not import another adapter family"
		}
	}

	switch {
	case inTree(pkg, telegram+"/miniapp"):
		if telegramTree(target, "chat", "bot", "client") {
			return "miniapp must not import chat, bot, or client"
		}
	case inTree(pkg, telegram+"/chat"):
		if telegramTree(target, "miniapp", "bot") {
			return "chat must not import miniapp or bot"
		}
	case inTree(pkg, telegram+"/client"):
		if telegramTree(target, "chat", "miniapp", "bot") || inTree(target, "internal/channels") {
			return "telegram client must not import UI channels"
		}
	}
	return ""
}

func inTree(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

func adapterFamily(path string) string {
	rel, ok := strings.CutPrefix(path, adapterRoot+"/")
	if !ok {
		return ""
	}
	family, _, _ := strings.Cut(rel, "/")
	return family
}

func telegramTree(path string, names ...string) bool {
	for _, name := range names {
		if inTree(path, telegram+"/"+name) {
			return true
		}
	}
	return false
}
