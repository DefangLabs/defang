package cli

import (
	"context"
	"fmt"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/recipes"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// AllRecipes returns the built-in and local recipes, plus any custom recipes
// known to Fabric. Local and built-in recipes take precedence over Fabric's.
func AllRecipes(ctx context.Context, fabric client.FabricClient) ([]*defangv1.Recipe, error) {
	all, err := recipes.List(stacks.Directory)
	if err != nil {
		return nil, err
	}
	known := map[modes.Recipe]bool{}
	for _, r := range all {
		known[modes.ParseRecipe(r.GetName())] = true
	}
	resp, err := fabric.ListRecipes(ctx)
	if err != nil {
		return all, err
	}
	for _, r := range resp.GetRecipes() {
		if !known[modes.ParseRecipe(r.GetName())] {
			all = append(all, r)
		}
	}
	return all, nil
}

func RecipeList(ctx context.Context, fabric client.FabricClient) error {
	all, err := AllRecipes(ctx, fabric)
	if err != nil {
		// Fabric is optional; still show the local and built-in recipes.
		term.Debugf("could not list all recipes: %v", err)
	}
	if len(all) == 0 {
		return fmt.Errorf("no recipes found")
	}
	return term.Table(all, "Name", "Active")
}
