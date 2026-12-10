package client

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/recipes"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// LocalRecipes is a FabricClient whose recipe methods are served from the
// built-in recipes and the YAML files in <defangDir>/recipes, instead of from a
// backend. All other methods are delegated to the embedded FabricClient.
type LocalRecipes struct {
	FabricClient
	dir func() string
}

// NewLocalRecipes wraps inner. The .defang directory is looked up through dir
// on every call, because it is only known once the project has been loaded.
func NewLocalRecipes(inner FabricClient, dir func() string) LocalRecipes {
	return LocalRecipes{FabricClient: inner, dir: dir}
}

func (l LocalRecipes) GetRecipe(ctx context.Context, req *defangv1.GetRecipeRequest) (*defangv1.GetRecipeResponse, error) {
	if req.GetName() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("name is required"))
	}
	recipe, ok, err := recipes.Get(l.dir(), modes.ParseRecipe(req.GetName()))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("recipe %q not found", req.GetName()))
	}
	return &defangv1.GetRecipeResponse{Recipe: recipe}, nil
}

func (l LocalRecipes) ListRecipes(ctx context.Context) (*defangv1.ListRecipesResponse, error) {
	list, err := recipes.List(l.dir())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &defangv1.ListRecipesResponse{Recipes: list}, nil
}

// PutRecipe writes the recipe to <defangDir>/recipes. Local recipes are always
// active, so deactivating one is not supported.
func (l LocalRecipes) PutRecipe(ctx context.Context, req *defangv1.PutRecipeRequest) error {
	recipe := req.GetRecipe()
	if !recipe.GetActive() {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("local recipes are always active; delete the file to remove the recipe"))
	}
	if err := recipes.Put(l.dir(), modes.ParseRecipe(recipe.GetName()), recipe.GetPulumiConfig()); err != nil {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return nil
}
