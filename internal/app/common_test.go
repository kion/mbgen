package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const commandArgsVariable = "MBGEN_TEST_COMMAND_ARGS"

type commandResult struct {
	stdout, stderr string
	exitCode       int
}

// TestMain lets the tests start mbgen as a process of its own, see runCommand.
func TestMain(m *testing.M) {
	if args := os.Getenv(commandArgsVariable); args != "" {
		if err := json.Unmarshal([]byte(args), &os.Args); err != nil {
			panic(err)
		}
		Run()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// commandTestSite has a config file, which commands started with runCommand need.
func commandTestSite(t *testing.T, files map[string]string) appConfig {
	t.Helper()
	config := newTestSite(t, files)
	config.siteName = "Test"
	writeConfig(config)
	return config
}

func testCommand(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	data, err := json.Marshal(append([]string{"mbgen"}, args...))
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), commandArgsVariable+"="+string(data))
	return command
}

// runCommand is for what only shows in a process of its own: the arguments, the exit code, and everything that is printed.
func runCommand(t *testing.T, input string, args ...string) commandResult {
	t.Helper()
	command := testCommand(t, args...)
	var stdout, stderr bytes.Buffer
	command.Stdin, command.Stdout, command.Stderr = strings.NewReader(input), &stdout, &stderr
	err := command.Run()
	if exitErr := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "panic:") {
		t.Errorf("%q must not panic:\n%s", args, stderr.String())
	}
	return commandResult{stdout.String(), stderr.String(), command.ProcessState.ExitCode()}
}

// newTestSite switches to an empty working dir with the given files (path -> content) in place
func newTestSite(t *testing.T, files map[string]string) appConfig {
	t.Helper()
	theme, err := filepath.Abs(filepath.Join("..", "..", themesDirName, defaultThemeName))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	resetServerState()
	t.Cleanup(resetServerState)
	for path, content := range files {
		writeTestFile(t, path, content)
	}
	config := defaultConfig()
	config.siteName = testSiteName
	config.theme = theme
	return config
}

// resetServerState is what a restart does.
func resetServerState() {
	clear(pageCacheData)
	clear(postCacheData)
	clear(goodPages)
	clear(goodPosts)
	clearSiteWithDrafts()
	siteSources.Store(nil)
	themeResourcesPending = false
	clearTemplateCaches()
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

func captureOutput(t *testing.T, run func()) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "output")
	output, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = output
	defer func() { os.Stdout = stdout }()
	run()
	_ = output.Close()
	return readTestFile(t, path)
}

// filesIn returns path -> content, with slashes in the paths; empty dirs don't count
func filesIn(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	for _, dir := range dirs {
		if !dirExists(dir) {
			continue
		}
		if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				files[filepath.ToSlash(path)] = readTestFile(t, path)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func requireSameFiles(t *testing.T, expected map[string]string, actual map[string]string) {
	t.Helper()
	for _, path := range slices.Sorted(maps.Keys(expected)) {
		if content, ok := actual[path]; !ok {
			t.Errorf("missing: %s", path)
		} else if content != expected[path] {
			t.Errorf("different: %s\nexpected:\n%.3000s\ngot:\n%.3000s", path, expected[path], content)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(actual)) {
		if _, ok := expected[path]; !ok {
			t.Errorf("must not be there: %s", path)
		}
	}
}
