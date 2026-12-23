package app

import (
	"slices"
	"testing"
)

func TestCleanupWithoutGeneratedDirs(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nA"})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("cleanup must not require the dirs to exist: %v", r)
		}
	}()
	_cleanup(config, commandCleanupTargetContent)
}

func TestCleanupWithoutTarget(t *testing.T) {
	kept := []string{
		"deploy/index.html",
		"deploy/page/a.html",
		"deploy/post/a.html",
		"deploy/tags/taga/index.html",
		"deploy/archive/2026-01/index.html",
		"deploy/collections/games/one/index.html",
		"deploy/media/post/a/1.jpg",
		"deploy/media/post/gone/1.jpg",
	}
	removed := []string{
		"deploy/page/gone.html",
		"deploy/post/gone.html",
		"deploy/media/post/a/1.jpg_480_thumb.jpg",
		"deploy/search.html",
		"deploy/search.json",
	}
	files := map[string]string{
		"pages/a.md": "A",
		// a content mistake must not get in the way
		"posts/a.md": "---\ndate: 2026-13-45\ntags: TagA\n---\n\nA",
	}
	for _, path := range append(kept, removed...) {
		files[path] = "generated earlier"
	}
	config := newTestSite(t, files)
	config.useThumbs = false
	config.enableSearch = false

	_cleanup(config, commandCleanupOptionDryRun)
	requireFiles(t, append(kept, removed...), true)

	_cleanup(config)
	requireFiles(t, kept, true)
	requireFiles(t, removed, false)
}

func TestStatsWritesNothing(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nA"})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("stats must not require the deploy dir to exist: %v", r)
		}
	}()

	_stats(config)
	createDir(deployDirName)
	_stats(config)

	if entries := readDirIfExists(deployDirName); len(entries) > 0 {
		t.Errorf("stats must not write any files, got %v", entries)
	}
}

func TestCleanupContentDeletesOldFileOfHomePage(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/about.md": "Text",
		"pages/other.md": "Text",
		"posts/about.md": "---\ndate: 2026-01-01\n---\n\nText",
	})
	requireErrorsContaining(t, generateSite(config))
	files := []string{"deploy/page/about.html", "deploy/page/other.html", "deploy/post/about.html"}

	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, files, true)

	config.homePage = "about"
	_cleanup(config, commandCleanupTargetContent, commandCleanupOptionDryRun)
	requireFiles(t, files, true)

	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, files[:1], false)
	requireFiles(t, files[1:], true)
}

func TestCleanupContentDeletesFilesThatWereNotGenerated(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\ntags:\n  - x\ncollections:\n  Games:\n    - One\n---\n\nText",
		"posts/b.md": "---\ndate: 2026-02-01\ntags:\n  - only-b\n---\n\nText",
		"pages/p.md": "Text",
	})
	requireErrorsContaining(t, generateSite(config))
	generated := []string{
		"deploy/index.html", "deploy/posts/index.html", "deploy/archive/index.html", "deploy/archive/2026-01/index.html",
		"deploy/tags/index.html", "deploy/tags/x/index.html", "deploy/collections/games/index.html", "deploy/collections/games/one/index.html",
	}
	kept := []string{
		// the root is also the place for the user's own files
		"deploy/index (conflicted).html",
		"deploy/archive/notes.txt",
		"deploy/res/own.html",
	}
	copies := []string{
		"deploy/posts/index (conflicted).html",
		"deploy/archive/index-copy.html",
		"deploy/archive/2026-01/2 (1).html",
		"deploy/archive/2026-02/index (conflicted).html",
		"deploy/tags/only-b/index (conflicted).html",
		"deploy/collections/games/one/index~.html",
	}
	for _, path := range append(slices.Clone(kept), copies...) {
		writeTestFile(t, path, "copy")
	}
	deleteFile("posts/b.md")
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, slices.Concat(generated, kept, copies), true)

	_cleanup(config, commandCleanupTargetContent, commandCleanupOptionDryRun)
	requireFiles(t, slices.Concat(generated, kept, copies), true)

	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, slices.Concat(generated, kept), true)
	requireFiles(t, copies, false)
	for _, dir := range []string{"deploy/archive/2026-02", "deploy/tags/only-b"} {
		if dirExists(dir) {
			t.Errorf("%s: an empty dir must not be left behind", dir)
		}
	}
}
