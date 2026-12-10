// Package recipes resolves recipes: Pulumi config that is not derived from the
// Compose file.
//
// A recipe name resolves to <defangDir>/recipes/<name>.yaml if that file
// exists, and otherwise to one of the built-in recipes (affordable, balanced
// and high_availability) that are embedded in the CLI. A recipe is used as is,
// with no inheritance or merging: any setting a recipe leaves out falls back to
// the affordable default when it is applied.
//
// The built-in YAML files are copied from DefangLabs/defang-mvp
// (pulumi/ecs/recipes/); ha.yaml is stored here as high_availability.yaml to
// match the recipe name.
package recipes

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/DefangLabs/defang/src/pkg/modes"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"gopkg.in/yaml.v3"
)

//go:embed affordable.yaml balanced.yaml high_availability.yaml
var files embed.FS

var builtIn = map[modes.Recipe]string{
	modes.RecipeAffordable:       "affordable.yaml",
	modes.RecipeBalanced:         "balanced.yaml",
	modes.RecipeHighAvailability: "high_availability.yaml",
}

// Subdirectory of the .defang directory that holds the local recipes.
const subdirectory = "recipes"

var validName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// IsBuiltIn reports whether the recipe is one of the embedded built-ins.
func IsBuiltIn(r modes.Recipe) bool {
	_, ok := builtIn[r]
	return ok
}

// FindDir returns the .defang directory that applies to start: the nearest
// .defang directory in start or one of its parents, which is the one stack
// discovery uses. If there is none it returns start/.defang.
func FindDir(start string) string {
	abs, err := filepath.Abs(start)
	if err != nil {
		return ".defang"
	}
	for dir := abs; ; {
		candidate := filepath.Join(dir, ".defang")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return filepath.Join(abs, ".defang")
		}
		dir = parent
	}
}

// localFile returns the path of the local file for the recipe. The file name is
// matched case-insensitively, so Balanced.yaml and CUSTOM.yaml are found on a
// case-sensitive file system; if no file exists, the lowercase name is used.
// An error is returned when the recipes directory exists but can't be listed.
func localFile(defangDir string, r modes.Recipe) (string, error) {
	want := strings.ToLower(r.String()) + ".yaml"
	dir := filepath.Join(defangDir, subdirectory)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("failed to read recipes directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.ToLower(entry.Name()) == want {
			return filepath.Join(dir, entry.Name()), nil
		}
	}
	return filepath.Join(dir, want), nil
}

// Get returns the recipe with the given name: the local file in
// <defangDir>/recipes if there is one, otherwise the embedded built-in. The
// boolean is false when there is no such recipe. Recipes are always active.
func Get(defangDir string, r modes.Recipe) (*defangv1.Recipe, bool, error) {
	if !validName.MatchString(r.String()) {
		return nil, false, nil
	}
	path, err := localFile(defangDir, r)
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		var doc struct {
			Config map[string]any `yaml:"config"`
		}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, false, fmt.Errorf("invalid recipe %s: %w", path, err)
		}
		return &defangv1.Recipe{Name: r.String(), PulumiConfig: string(data), Active: true}, true, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, fmt.Errorf("failed to read recipe: %w", err)
	}

	file, ok := builtIn[r]
	if !ok {
		return nil, false, nil
	}
	data, err = files.ReadFile(file)
	if err != nil {
		panic(err) // can't happen: the files are embedded at build time
	}
	return &defangv1.Recipe{Name: r.String(), PulumiConfig: string(data), Active: true}, true, nil
}

// List returns the built-in recipes and the local recipes in
// <defangDir>/recipes, sorted by name. A local recipe replaces the built-in
// with the same name.
func List(defangDir string) ([]*defangv1.Recipe, error) {
	names := map[modes.Recipe]bool{}
	for r := range builtIn {
		names[r] = true
	}
	entries, err := os.ReadDir(filepath.Join(defangDir, subdirectory))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(strings.ToLower(entry.Name()), ".yaml"); ok && !entry.IsDir() {
			names[modes.ParseRecipe(name)] = true
		}
	}

	list := make([]*defangv1.Recipe, 0, len(names))
	for r := range names {
		recipe, ok, err := Get(defangDir, r)
		if err != nil {
			return nil, err
		}
		if ok {
			list = append(list, recipe)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// Put writes the recipe to <defangDir>/recipes/<name>.yaml, replacing a local
// recipe of that name and shadowing a built-in one.
func Put(defangDir string, r modes.Recipe, pulumiConfig string) error {
	if !validName.MatchString(r.String()) {
		return fmt.Errorf("invalid recipe name %q", r)
	}
	var doc struct {
		Config map[string]any `yaml:"config"`
	}
	if err := yaml.Unmarshal([]byte(pulumiConfig), &doc); err != nil {
		return fmt.Errorf("invalid recipe: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(defangDir, subdirectory), 0o755); err != nil {
		return err
	}
	path, err := localFile(defangDir, r)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(pulumiConfig), 0o644)
}
