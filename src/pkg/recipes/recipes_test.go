package recipes

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func writeRecipe(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "recipes"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "recipes", name), []byte(content), 0o644))
}

func TestBuiltInRecipesAreValidYAML(t *testing.T) {
	list, err := List(t.TempDir())
	require.NoError(t, err)
	require.Len(t, list, 3)
	for _, r := range list {
		var doc struct {
			Config map[string]any `yaml:"config"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(r.PulumiConfig), &doc), r.Name)
		assert.NotEmpty(t, doc.Config, r.Name)
		assert.True(t, r.Active, r.Name)
	}
}

func TestGetBuiltIn(t *testing.T) {
	dir := t.TempDir()
	for _, r := range []modes.Recipe{modes.RecipeAffordable, modes.RecipeBalanced, modes.RecipeHighAvailability} {
		got, ok, err := Get(dir, r)
		require.NoError(t, err)
		assert.True(t, ok, r)
		assert.Equal(t, r.String(), got.Name)
		assert.NotEmpty(t, got.PulumiConfig)
	}
}

func TestGetUnknown(t *testing.T) {
	dir := t.TempDir()
	for _, r := range []modes.Recipe{modes.ParseRecipe("custom"), modes.RecipeUnspecified, modes.Recipe("../x")} {
		_, ok, err := Get(dir, r)
		require.NoError(t, err)
		assert.False(t, ok, r)
	}
}

func TestGetLocal(t *testing.T) {
	dir := t.TempDir()
	writeRecipe(t, dir, "custom.yaml", "config:\n  defang-aws:log-retention-days: 3\n")
	got, ok, err := Get(dir, modes.ParseRecipe("custom"))
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "CUSTOM", got.Name)
	assert.Equal(t, "config:\n  defang-aws:log-retention-days: 3\n", got.PulumiConfig)
}

func TestLocalShadowsBuiltIn(t *testing.T) {
	dir := t.TempDir()
	writeRecipe(t, dir, "balanced.yaml", "config:\n  defang-aws:log-retention-days: 3\n")
	got, ok, err := Get(dir, modes.RecipeBalanced)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "config:\n  defang-aws:log-retention-days: 3\n", got.PulumiConfig) // not merged
}

func TestGetInvalidLocal(t *testing.T) {
	dir := t.TempDir()
	writeRecipe(t, dir, "broken.yaml", "config: [unclosed\n")
	_, _, err := Get(dir, modes.ParseRecipe("broken"))
	assert.ErrorContains(t, err, "invalid recipe")
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	writeRecipe(t, dir, "custom.yaml", "config: {}\n")
	writeRecipe(t, dir, "balanced.yaml", "config: {}\n")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "recipes", "subdir.yaml"), 0o755)) // ignored
	list, err := List(dir)
	require.NoError(t, err)
	var names []string
	for _, r := range list {
		names = append(names, r.Name)
	}
	assert.Equal(t, []string{"AFFORDABLE", "BALANCED", "CUSTOM", "HIGH_AVAILABILITY"}, names)
}
