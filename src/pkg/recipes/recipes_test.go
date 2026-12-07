package recipes

import (
	"testing"

	"github.com/DefangLabs/defang/src/pkg/modes"
	"gopkg.in/yaml.v3"
)

func TestBuiltInRecipesAreValidYAML(t *testing.T) {
	list := List()
	if len(list) != 3 {
		t.Fatalf("expected 3 built-in recipes, got %d", len(list))
	}
	for _, r := range list {
		var doc struct {
			Config map[string]any `yaml:"config"`
		}
		if err := yaml.Unmarshal([]byte(r.PulumiConfig), &doc); err != nil {
			t.Errorf("%s: invalid YAML: %v", r.Name, err)
		}
		if len(doc.Config) == 0 {
			t.Errorf("%s: empty config", r.Name)
		}
		if !r.Active {
			t.Errorf("%s: built-in recipes must be active", r.Name)
		}
	}
}

func TestGet(t *testing.T) {
	for _, r := range []modes.Recipe{modes.RecipeAffordable, modes.RecipeBalanced, modes.RecipeHighAvailability} {
		got, ok := Get(r)
		if !ok || got.Name != r.String() || got.PulumiConfig == "" {
			t.Errorf("Get(%q) = %v, %v", r, got, ok)
		}
	}
	if _, ok := Get(modes.ParseRecipe("custom")); ok {
		t.Error("custom recipe must not be built-in")
	}
	if _, ok := Get(modes.RecipeUnspecified); ok {
		t.Error("unspecified recipe must not be built-in")
	}
}
