package cli

import (
	"context"
	"fmt"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/recipes"
	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// AllRecipes returns the embedded built-in recipes plus any custom recipes
// known to Fabric. The built-in recipes always come from the embedded copies.
func AllRecipes(ctx context.Context, fabric client.FabricClient) ([]*defangv1.Recipe, error) {
	all := recipes.List()
	resp, err := fabric.ListRecipes(ctx)
	if err != nil {
		return all, err
	}
	for _, r := range resp.GetRecipes() {
		if !recipes.IsBuiltIn(modes.ParseRecipe(r.GetName())) {
			all = append(all, r)
		}
	}
	return all, nil
}

func RecipeList(ctx context.Context, fabric client.FabricClient) error {
	all, err := AllRecipes(ctx, fabric)
	if err != nil {
		// Custom recipes are optional; still show the built-in ones.
		term.Debugf("could not list custom recipes: %v", err)
	}
	if len(all) == 0 {
		return fmt.Errorf("no recipes found")
	}
	return term.Table(all, "Name", "Active")
}
