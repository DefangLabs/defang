package client

import (
	"testing"

	"connectrpc.com/connect"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalRecipes(t *testing.T) {
	l := NewLocalRecipes(MockFabricClient{}, constDir(t.TempDir()))

	t.Run("built-ins", func(t *testing.T) {
		resp, err := l.GetRecipe(t.Context(), &defangv1.GetRecipeRequest{Name: "balanced"})
		require.NoError(t, err)
		assert.Equal(t, "BALANCED", resp.Recipe.Name)
		assert.True(t, resp.Recipe.Active)
		assert.NotEmpty(t, resp.Recipe.PulumiConfig)

		list, err := l.ListRecipes(t.Context())
		require.NoError(t, err)
		assert.Len(t, list.Recipes, 3)
	})

	t.Run("empty name is rejected", func(t *testing.T) {
		_, err := l.GetRecipe(t.Context(), &defangv1.GetRecipeRequest{})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	})

	t.Run("unknown recipe", func(t *testing.T) {
		_, err := l.GetRecipe(t.Context(), &defangv1.GetRecipeRequest{Name: "custom"})
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})

	t.Run("put then get and list", func(t *testing.T) {
		cfg := "config:\n  defang-aws:log-retention-days: 3\n"
		require.NoError(t, l.PutRecipe(t.Context(), &defangv1.PutRecipeRequest{Recipe: &defangv1.Recipe{Name: "custom", PulumiConfig: cfg, Active: true}}))

		resp, err := l.GetRecipe(t.Context(), &defangv1.GetRecipeRequest{Name: "CUSTOM"})
		require.NoError(t, err)
		assert.Equal(t, cfg, resp.Recipe.PulumiConfig)

		list, err := l.ListRecipes(t.Context())
		require.NoError(t, err)
		assert.Len(t, list.Recipes, 4)
	})

	t.Run("put rejects inactive, bad names and bad yaml", func(t *testing.T) {
		for _, r := range []*defangv1.Recipe{
			{Name: "custom", PulumiConfig: "config: {}", Active: false},
			{Name: "../evil", PulumiConfig: "config: {}", Active: true},
			{Name: "custom", PulumiConfig: "config: [unclosed", Active: true},
		} {
			err := l.PutRecipe(t.Context(), &defangv1.PutRecipeRequest{Recipe: r})
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), r.Name)
		}
	})
}

func constDir(dir string) func() string { return func() string { return dir } }
