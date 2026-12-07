// Package recipes embeds the built-in recipes (affordable, balanced and
// high_availability) so that the CLI can resolve them without asking Fabric.
//
// The YAML files are copied from DefangLabs/defang-mvp (pulumi/ecs/recipes/);
// ha.yaml is stored here as high_availability.yaml to match the recipe name.
package recipes

import (
	"embed"
	"sort"

	"github.com/DefangLabs/defang/src/pkg/modes"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

//go:embed affordable.yaml balanced.yaml high_availability.yaml
var files embed.FS

var builtIn = map[modes.Recipe]string{
	modes.RecipeAffordable:       "affordable.yaml",
	modes.RecipeBalanced:         "balanced.yaml",
	modes.RecipeHighAvailability: "high_availability.yaml",
}

// IsBuiltIn reports whether the recipe is one of the embedded built-ins.
func IsBuiltIn(r modes.Recipe) bool {
	_, ok := builtIn[r]
	return ok
}

// Get returns the embedded recipe, which is always active. The boolean is
// false for anything that isn't a built-in recipe.
func Get(r modes.Recipe) (*defangv1.Recipe, bool) {
	file, ok := builtIn[r]
	if !ok {
		return nil, false
	}
	data, err := files.ReadFile(file)
	if err != nil {
		panic(err) // can't happen: the files are embedded at build time
	}
	return &defangv1.Recipe{Name: r.String(), PulumiConfig: string(data), Active: true}, true
}

// List returns all built-in recipes, sorted by name.
func List() []*defangv1.Recipe {
	list := make([]*defangv1.Recipe, 0, len(builtIn))
	for r := range builtIn {
		recipe, _ := Get(r)
		list = append(list, recipe)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}
