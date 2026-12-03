package themes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testTheme supplies a valid custom palette for catalog tests.
const testTheme = `color_scheme: dark

colors:
  background: "#000001"
  surface: "#000002"
  surface_elevated: "#000003"
  surface_hover: "#000004"
  text: "#ffffff"
  text_secondary: "#eeeeee"
  text_tertiary: "#dddddd"
  muted: "#aaaaaa"
  border: "#222222"
  border_strong: "#333333"
  border_subtle: "#111111"
  accent: "#123456"
  accent_secondary: "#234567"
  accent_soft: "#345678"
  success: "#456789"
  warning: "#56789a"
  error: "#6789ab"
  danger: "#789abc"
  selection_text: "#ffffff"
  selection_background: "#123456"
`

func TestColorSchemeValid(t *testing.T) {
	t.Parallel()

	t.Run("light", func(t *testing.T) {
		t.Parallel()

		assert.True(t, ColorSchemeLight.Valid())
	})

	t.Run("dark", func(t *testing.T) {
		t.Parallel()

		assert.True(t, ColorSchemeDark.Valid())
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		assert.False(t, ColorScheme("").Valid())
	})

	t.Run("unknown", func(t *testing.T) {
		t.Parallel()

		assert.False(t, ColorScheme("auto").Valid())
	})

	t.Run("case sensitive", func(t *testing.T) {
		t.Parallel()

		assert.False(t, ColorScheme("Light").Valid())
	})
}

func TestLoadEmbeddedThemeCatalog(t *testing.T) {
	t.Parallel()

	available, err := Load(Files, "")
	require.NoError(t, err)
	assert.Len(t, available, 16)

	t.Run("Catppuccin Frappe", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Catppuccin Frappe")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Catppuccin Latte", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Catppuccin Latte")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeLight, theme.ColorScheme)
	})

	t.Run("Catppuccin Macchiato", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Catppuccin Macchiato")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Catppuccin Mocha", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Catppuccin Mocha")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Dark", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Dark")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Dracula", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Dracula")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Gruvbox Dark", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Gruvbox Dark")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Gruvbox Light", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Gruvbox Light")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeLight, theme.ColorScheme)
	})

	t.Run("Light", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Light")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeLight, theme.ColorScheme)
	})

	t.Run("Nord", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Nord")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("One Dark", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "One Dark")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Rose Pine", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Rose Pine")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Rose Pine Dawn", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Rose Pine Dawn")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeLight, theme.ColorScheme)
	})

	t.Run("Solarized Dark", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Solarized Dark")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})

	t.Run("Solarized Light", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Solarized Light")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeLight, theme.ColorScheme)
	})

	t.Run("Tokyo Night", func(t *testing.T) {
		t.Parallel()

		theme, ok := Find(available, "Tokyo Night")

		require.True(t, ok, "embedded theme is missing")
		assert.Equal(t, ColorSchemeDark, theme.ColorScheme)
	})
}

func TestLoadUsesProvidedThemeSource(t *testing.T) {
	t.Parallel()

	available, err := Load(fstest.MapFS{
		"Fixture.yaml": {Data: []byte(testTheme)},
	}, "")

	require.NoError(t, err)
	require.Len(t, available, 1)
	assert.Equal(t, "Fixture", available[0].Title)
	assert.Equal(t, "#123456", available[0].Colors.Accent)
}

func TestLoadDoesNotFallBackToEmbeddedThemes(t *testing.T) {
	t.Parallel()

	available, err := Load(fstest.MapFS{}, "")

	require.NoError(t, err)
	assert.Empty(t, available)
}

func TestLoadRejectsInvalidProvidedTheme(t *testing.T) {
	t.Parallel()

	_, err := Load(fstest.MapFS{
		"Broken.yaml": {Data: []byte(`color_scheme: dark` + "\n")},
	}, "")

	require.Error(t, err)
	assert.ErrorContains(t, err, "load builtin themes")
	assert.ErrorContains(t, err, "theme Broken.yaml")
	assert.ErrorContains(t, err, "colors.")
	assert.ErrorContains(t, err, "is required")
}

func TestLoadSortsProvidedThemes(t *testing.T) {
	t.Parallel()

	available, err := Load(fstest.MapFS{
		"Zulu.yaml":  {Data: []byte(testTheme)},
		"alpha.yaml": {Data: []byte(testTheme)},
	}, "")

	require.NoError(t, err)
	require.Len(t, available, 2)
	assert.Equal(t, "alpha", available[0].Title)
	assert.Equal(t, "Zulu", available[1].Title)
}

func TestFindIsCaseInsensitive(t *testing.T) {
	t.Parallel()

	available, err := Load(Files, "")
	require.NoError(t, err)

	theme, ok := Find(available, "catppuccin mocha")

	require.True(t, ok)
	assert.Equal(t, "Catppuccin Mocha", theme.Title)
}

func TestLoadOverlaysThemeByFilename(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(directory, "Dark.yaml"), []byte(testTheme), 0o600))

	available, err := Load(Files, directory)
	require.NoError(t, err)

	theme, ok := Find(available, "dark")

	require.True(t, ok)
	assert.Equal(t, "#123456", theme.Colors.Accent)
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	custom := `color_scheme: dark
unknown: value
`

	require.NoError(t, os.WriteFile(filepath.Join(directory, "Broken.yaml"), []byte(custom), 0o600))

	_, err := Load(Files, directory)

	require.Error(t, err)
}

func TestLoadYAMLValidation(t *testing.T) {
	t.Parallel()

	t.Run("rejects unsupported color scheme", func(t *testing.T) {
		t.Parallel()

		custom := strings.Replace(testTheme, "color_scheme: dark", "color_scheme: auto", 1)
		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(custom)},
		}, "")

		require.ErrorContains(t, err, "color_scheme must be light or dark")
	})

	t.Run("rejects missing color scheme", func(t *testing.T) {
		t.Parallel()

		custom := strings.TrimPrefix(testTheme, "color_scheme: dark\n")
		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(custom)},
		}, "")

		require.ErrorContains(t, err, "color_scheme must be light or dark")
	})

	t.Run("rejects unknown color fields", func(t *testing.T) {
		t.Parallel()

		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(testTheme + "  unknown: value\n")},
		}, "")

		require.ErrorContains(t, err, "parse theme Broken.yaml")
	})

	t.Run("rejects duplicate fields", func(t *testing.T) {
		t.Parallel()

		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte("color_scheme: light\n" + testTheme)},
		}, "")

		require.ErrorContains(t, err, "parse theme Broken.yaml")
	})

	t.Run("rejects duplicate colors", func(t *testing.T) {
		t.Parallel()

		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(testTheme + `  accent: "#654321"` + "\n")},
		}, "")

		require.ErrorContains(t, err, "parse theme Broken.yaml")
	})

	t.Run("rejects multiple documents", func(t *testing.T) {
		t.Parallel()

		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(testTheme + "---\n" + testTheme)},
		}, "")

		require.ErrorContains(t, err, "parse theme Broken.yaml")
	})

	t.Run("rejects invalid hex colors", func(t *testing.T) {
		t.Parallel()

		custom := strings.Replace(testTheme, `accent: "#123456"`, `accent: "red"`, 1)
		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(custom)},
		}, "")

		require.ErrorContains(t, err, "colors.accent must be a hex color")
	})

	t.Run("rejects unquoted hex colors", func(t *testing.T) {
		t.Parallel()

		custom := strings.Replace(testTheme, `accent: "#123456"`, `accent: #123456`, 1)
		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte(custom)},
		}, "")

		require.ErrorContains(t, err, "colors.accent is required")
	})

	t.Run("rejects explicit title", func(t *testing.T) {
		t.Parallel()

		_, err := Load(fstest.MapFS{
			"Broken.yaml": {Data: []byte("title: Override\n" + testTheme)},
		}, "")

		require.ErrorContains(t, err, "parse theme Broken.yaml")
	})

	t.Run("ignores non-YAML files", func(t *testing.T) {
		t.Parallel()

		available, err := Load(fstest.MapFS{
			"Legacy.toml":  {Data: []byte(`color_scheme = "dark"`)},
			"Fixture.yaml": {Data: []byte(testTheme)},
			"README.md":    {Data: []byte("not a theme")},
		}, "")

		require.NoError(t, err)
		require.Len(t, available, 1)
		assert.Equal(t, "Fixture", available[0].Title)
	})
}
