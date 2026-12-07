// Package internal_test enforces the DDD dependency rule for every bounded
// context under internal/:
//
//	adapters  →  app  →  domain        (dependencies point inward only)
//
//   - domain/ is pure business logic: no database, HTTP, framework, provider,
//     platform, app or adapter imports.
//   - app/ (use cases) may use domain/ but never adapters/ or transport/driver code.
//
// A violation fails `go test ./...`, so the rule can't erode silently.
package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/OlayiwolaSherrifSalawu/PaySplit/backend"

// Import paths (or prefixes) that infrastructure-free layers must not use.
var infrastructure = []string{
	"database/sql",
	"net/http",
	"github.com/jackc/",   // pgx
	"github.com/go-chi/",  // router
	"github.com/pressly/", // goose
	module + "/internal/platform/",
	module + "/db",
}

type layerRule struct {
	layer     string   // directory name inside a context: "domain" or "app"
	forbidden []string // forbidden import prefixes
	forbidDir []string // forbidden path segments of our own packages
}

var rules = []layerRule{
	{layer: "domain", forbidden: infrastructure, forbidDir: []string{"/app", "/adapters"}},
	{layer: "app", forbidden: infrastructure, forbidDir: []string{"/adapters"}},
}

func TestDependencyRule(t *testing.T) {
	fset := token.NewFileSet()

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		parts := strings.Split(filepath.ToSlash(path), "/")
		if len(parts) < 3 || parts[0] == "platform" {
			return nil // only <context>/<layer>/... files are checked
		}
		layer := parts[1]

		for _, rule := range rules {
			if rule.layer != layer {
				continue
			}
			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range file.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				for _, bad := range rule.forbidden {
					if p == strings.TrimSuffix(bad, "/") || strings.HasPrefix(p, bad) {
						t.Errorf("%s: %s layer must not import %q", path, layer, p)
					}
				}
				if strings.HasPrefix(p, module+"/internal/") {
					for _, seg := range rule.forbidDir {
						if strings.Contains(p, seg+"/") || strings.HasSuffix(p, seg) {
							t.Errorf("%s: %s layer must not import %q", path, layer, p)
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
