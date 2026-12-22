package app

import (
	"os"
	"path/filepath"
	"testing"
)

// newTestSite switches to an empty working dir with the given files (path -> content) in place
func newTestSite(t *testing.T, files map[string]string) appConfig {
	t.Helper()
	theme, err := filepath.Abs(filepath.Join("..", "..", themesDirName, defaultThemeName))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	clear(pageCacheData)
	clear(postCacheData)
	resetTemplateState()
	t.Cleanup(resetTemplateState)
	for path, content := range files {
		writeTestFile(t, path, content)
	}
	config := defaultConfig()
	config.siteName = testSiteName
	config.theme = theme
	return config
}

// templates are compiled once per run and cached globally, with the includes of whichever test came first
func resetTemplateState() {
	mainTemplateMarkup = ""
	clear(templateCache)
	clear(templateIncludeCache)
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
