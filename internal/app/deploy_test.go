package app

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// upload order must ensure no broken links mid-deploy: content that is linked to
// uploads before the content that links to it, with a catch-all excluding
// every dir already handled by a dedicated stage, and deleting at the very end
func TestBuildDeployOptions(t *testing.T) {
	opts := buildDeployOptions("/src/deploy", "user@host:/var/www", '/')

	expectedStageOrder := []string{
		mediaDirName,
		deployPageDirName,
		deployPostDirName,
		deployPostsDirName,
		deployTagsDirName,
		deployCollectionsDirName,
		deployArchiveDirName,
	}
	if len(opts) != len(expectedStageOrder)+2 {
		t.Fatalf("expected %d deploy stages, got %d", len(expectedStageOrder)+2, len(opts))
	}
	for i, opt := range opts {
		if isLast := i == len(opts)-1; opt.deleteOnly != isLast {
			t.Errorf("stage %d: expected deleteOnly = %v", i, isLast)
		}
	}
	for i, dirName := range expectedStageOrder {
		if !strings.HasSuffix(opts[i].source, "/"+dirName+"/") {
			t.Errorf("stage %d: expected source dir %q, got %q", i, dirName, opts[i].source)
		}
		if !strings.HasSuffix(opts[i].destination, "/"+dirName) {
			t.Errorf("stage %d: expected destination dir %q, got %q", i, dirName, opts[i].destination)
		}
		if len(opts[i].exclude) != 0 {
			t.Errorf("stage %d (%s): dedicated stages must not have excludes, got %v", i, dirName, opts[i].exclude)
		}
	}

	// the catch-all stage must exclude every dir already handled by a dedicated stage
	catchAll := opts[len(opts)-2]
	if catchAll.destination != "user@host:/var/www" {
		t.Errorf("catch-all stage: expected destination %q, got %q", "user@host:/var/www", catchAll.destination)
	}
	for _, dirName := range expectedStageOrder {
		if !slices.Contains(catchAll.exclude, dirName) {
			t.Errorf("catch-all stage: missing exclude for %q (excludes: %v)", dirName, catchAll.exclude)
		}
	}
}

func TestDeployDeletesDirsThatNoLongerExist(t *testing.T) {
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is not installed")
	}
	newTestSite(t, map[string]string{
		"deploy/index.html":             "new version",
		"deploy/post/a.html":            "a",
		"deploy/res/tags/icon.svg":      "a dir of the user that is only named like one of mbgen",
		"live/index.html":               "old",
		"live/post/deleted.html":        "deleted",
		"live/collections/c/index.html": "deleted",
		"live/tags/t/index.html":        "deleted",
		"live/archive/index.html":       "deleted",
		"live/media/post/a/1.jpg":       "original",
	})
	live, err := filepath.Abs("live")
	if err != nil {
		t.Fatal(err)
	}
	rsyncDeploy(live)
	requireFiles(t, []string{"live/post/a.html", "live/res/tags/icon.svg"}, true)
	requireFiles(t, []string{"live/post/deleted.html", "live/collections/c/index.html", "live/tags/t/index.html", "live/archive/index.html", "live/media/post/a/1.jpg"}, false)
	if content := readTestFile(t, "live/index.html"); content != "new version" {
		t.Errorf("expected the new version, got %q", content)
	}
}

func TestDeployGeneratesFirst(t *testing.T) {
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is not installed")
	}
	config := newTestSite(t, map[string]string{
		"posts/a.md":              "---\ndate: 2026-01-01\n---\n\nNew text",
		"deploy/post/a.html":      "old text",
		"deploy/post/gone.html":   "deleted since",
		"live/post/gone.html":     "deleted since",
		"live/somewhere/else.txt": "",
	})
	live, err := filepath.Abs("live")
	if err != nil {
		t.Fatal(err)
	}
	config.deployPath = live
	_deploy(config)
	if !strings.Contains(readTestFile(t, "live/post/a.html"), "New text") {
		t.Error("the site must be generated before it's deployed")
	}
	requireFiles(t, []string{"live/post/gone.html"}, false)
}

func TestDeployWithoutPathGeneratesNothing(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"})
	_deploy(config)
	requireFiles(t, []string{"deploy/index.html"}, false)
}

// a visitor of the live site must not see a page whose images are already deleted
func TestDeployDeletesOnlyAfterEverythingIsUploaded(t *testing.T) {
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is not installed")
	}
	newTestSite(t, map[string]string{
		"deploy/index.html":             "new version",
		"deploy/media/post/new/1.jpg":   "new image",
		"deploy/post/new.html":          "new post",
		"deploy/tags/new/index.html":    "new tag",
		"live/index.html":               "old",
		"live/media/post/deleted/1.jpg": "deleted",
		"live/post/deleted.html":        "deleted",
		"live/tags/deleted/index.html":  "deleted",
		"live/archive/index.html":       "deleted",
		"live/deleted.txt":              "deleted",
		"deploy/res/x":                  "a file now",
		"live/res/x/file.txt":           "was a dir",
	})
	stages := buildDeployOptions(deployDirName, "live", '/')
	for i, stage := range stages {
		runDeployStage(stage)
		isLast := i == len(stages)-1
		requireFiles(t, []string{"live/media/post/deleted/1.jpg", "live/post/deleted.html",
			"live/tags/deleted/index.html", "live/archive/index.html", "live/deleted.txt"}, !isLast)
	}
	for path, expected := range map[string]string{
		"live/index.html":           "new version",
		"live/res/x":                "a file now",
		"live/media/post/new/1.jpg": "new image",
		"live/post/new.html":        "new post",
		"live/tags/new/index.html":  "new tag",
	} {
		if content := readTestFile(t, path); content != expected {
			t.Errorf("%s: expected %q, got %q", path, expected, content)
		}
	}
}
