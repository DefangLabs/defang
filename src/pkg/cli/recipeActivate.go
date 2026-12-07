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

func RecipeActivate(ctx context.Context, fabric client.FabricClient, name string, active bool) error {
	if _, ok, _ := recipes.Get(stacks.Directory, modes.ParseRecipe(name)); ok {
		return fmt.Errorf("recipe %q is a local or built-in recipe and is always active", name)
	}
	resp, err := fabric.GetRecipe(ctx, &defangv1.GetRecipeRequest{Name: name})
	if err != nil {
		return fmt.Errorf("failed to get recipe: %w", err)
	}

	recipe := resp.GetRecipe()
	recipe.Active = active
	err = fabric.PutRecipe(ctx, &defangv1.PutRecipeRequest{
		Recipe: recipe,
	})
	if err != nil {
		return err
	}

	state := "active"
	if !recipe.Active {
		state = "inactive"
	}
	term.Info(fmt.Sprintf("Recipe %q is now %s.", recipe.Name, state))
	return nil
}
