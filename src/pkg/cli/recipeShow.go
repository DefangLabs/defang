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

func RecipeShow(ctx context.Context, fabric client.FabricClient, recipeName string) error {
	local, ok, err := recipes.Get(stacks.Directory, modes.ParseRecipe(recipeName))
	if err != nil {
		return err
	}
	if ok {
		_, err := term.Println(local.GetPulumiConfig())
		return err
	}
	resp, err := fabric.GetRecipe(ctx, &defangv1.GetRecipeRequest{Name: recipeName})
	if err != nil {
		return fmt.Errorf("failed to get recipe: %w", err)
	}

	_, err = term.Println(resp.Recipe.GetPulumiConfig())
	return err
}
