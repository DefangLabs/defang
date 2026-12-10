package recipes

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestMixedCaseFileName(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "recipes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"Custom.yaml": "config:\n  a: 1\n", "Balanced.yaml": "config:\n  b: 2\n"} {
		if err := os.WriteFile(filepath.Join(dir, "recipes", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := Get(dir, modes.ParseRecipe("custom"))
	if err != nil || !ok || got.PulumiConfig != "config:\n  a: 1\n" {
		t.Fatalf("Get(custom) = %v, %v, %v", got, ok, err)
	}
	got, _, _ = Get(dir, modes.RecipeBalanced)
	if got.PulumiConfig != "config:\n  b: 2\n" {
		t.Errorf("Balanced.yaml did not override the built-in: %q", got.PulumiConfig)
	}
	list, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range list {
		found = found || r.Name == "CUSTOM"
	}
	if !found {
		t.Errorf("List omitted Custom.yaml: %v", list)
	}
}

func TestFindDir(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "project", "child")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "project", ".defang"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := FindDir(child), filepath.Join(root, "project", ".defang"); got != want {
		t.Errorf("FindDir(child) = %q, want %q", got, want)
	}
	other := t.TempDir()
	if got, want := FindDir(other), filepath.Join(other, ".defang"); got != want {
		t.Errorf("FindDir(no .defang) = %q, want %q", got, want)
	}
}

func TestGetReturnsDirectoryReadError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Chmod does not restrict directory listing on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := t.TempDir()
	writeRecipe(t, dir, "balanced.yaml", "config:\n  a: 1\n")
	recipesDir := filepath.Join(dir, "recipes")
	require.NoError(t, os.Chmod(recipesDir, 0o300)) // traversable and writable, not listable
	t.Cleanup(func() { _ = os.Chmod(recipesDir, 0o755) })
	_, _, err := Get(dir, modes.RecipeBalanced)
	require.Error(t, err)
	assert.Error(t, Put(dir, modes.RecipeBalanced, "config: {}\n"))
}
