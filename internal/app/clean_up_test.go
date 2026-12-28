package app

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const cleanUpTestPost = "---\ndate: 2026-01-01\n---\n\nText {media}"

// siteUpdates are the ways to update the output: `generate` and the serve modes.
func siteUpdates(config appConfig) map[string]func() []string {
	return map[string]func() []string{
		"generate": func() []string { return generateSite(config) },
		"serve":    func() []string { return regenerate(config, getResourceLoader(config)) },
	}
}

func TestLeftoverMediaPreventsGenerating(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                         cleanUpTestPost,
		"pages/a.md":                         "Text",
		"deploy/media/post/a/1.mp4":          "",
		"deploy/media/page/a/1.mp4":          "",
		"deploy/media/shared/1.mp4":          "",
		"deploy/media/own/1.mp4":             "",
		"deploy/media/post/gone/1.mp4":       "",
		"deploy/media/page/gone/sub/doc.pdf": "",
	})
	createDirIfNotExists("deploy/media/post/empty/sub")

	requireErrorsContaining(t, generateSite(config), "deploy/media/page/gone: ", "deploy/media/post/gone: ")
	requireFiles(t, []string{"deploy/index.html"}, false)
	requireFiles(t, []string{"deploy/media/post/gone/1.mp4", "deploy/media/page/gone/sub/doc.pdf"}, true)

	writeTestFile(t, "posts/gone.md", cleanUpTestPost)
	deleteIfExists("deploy/media/page/gone")
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, []string{"deploy/index.html"}, true)
	if !dirExists("deploy/media/post/empty/sub") {
		t.Error("an empty dir must be left alone")
	}
}

func TestLeftoverMediaIsReportedAlongWithOtherMistakes(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": badDatePost, "deploy/media/post/gone/1.mp4": ""})
	requireErrorsContaining(t, generateSite(config), "a.md: invalid date", "deploy/media/post/gone: ")
}

func TestLeftoverMediaErrorText(t *testing.T) {
	newTestSite(t, map[string]string{"deploy/media/post/x/1.mp4": "", "deploy/media/page/y/1.mp4": ""})
	cleanup := "clean them up by running `mbgen cleanup media` (deletes all orphaned media files), or move them"
	expected := []string{
		"deploy/media/page/y: orphaned media files (pages/y.md doesn't exist): " + cleanup,
		"deploy/media/post/x: orphaned media files (posts/x.md doesn't exist): " + cleanup,
	}
	if errs := leftoverMediaErrors(); !slices.Equal(errs, expected) {
		t.Errorf("expected:\n%s\ngot:\n%s", strings.Join(expected, "\n"), strings.Join(errs, "\n"))
	}
}

func TestInspectReportsLeftoverMedia(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost, "deploy/media/post/gone/1.mp4": ""})
	output := captureOutput(t, func() { _inspect(config) })
	if !strings.Contains(output, "deploy/media/post/gone: ") {
		t.Error("the files must be reported")
	}
}

func TestContentFileWithLongId(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost, "deploy/media/post/" + strings.Repeat("x", 254) + "/1.mp4": ""})
	requireErrorsContaining(t, generateSite(config), "xxx: ")
}

func TestLeftoverMediaDoesNotHoldUpTheServedSite(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost, "deploy/media/post/gone/1.mp4": ""})
	initServedSite(config, getResourceLoader(config))
	requireErrorsContaining(t, currentContentErrors())

	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	requireFiles(t, []string{"deploy/post/a.html", "deploy/media/post/gone/1.mp4"}, true)

	requireErrorsContaining(t, generateSite(config), "deploy/media/post/gone: ")
	// it has its own bar, which is up to date without another update of the site
	requireErrorsContaining(t, currentContentErrors())
}

func TestThumbnailsOfDeletedContentAreDeleted(t *testing.T) {
	for _, name := range []string{"generate", "serve"} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md": cleanUpTestPost,
				"deploy/media/post/gone/1.jpg_480_thumb.jpg":  "",
				"deploy/media/post/gone/2.PNG_960_thumb.png":  "",
				"deploy/media/page/other/1.jpg":               "",
				"deploy/media/page/other/1.jpg_480_thumb.jpg": "",
				"deploy/media/page/other/2.jpg_480_thumb.jpg": "",
			})
			errs := siteUpdates(config)[name]()
			if name == "generate" {
				requireErrorsContaining(t, errs, "deploy/media/page/other: ")
				deleteFile("deploy/media/page/other/1.jpg")
				errs = generateSite(config)
			} else {
				requireFiles(t, []string{"deploy/media/page/other/1.jpg", "deploy/media/page/other/1.jpg_480_thumb.jpg"}, true)
				requireFiles(t, []string{"deploy/media/page/other/2.jpg_480_thumb.jpg"}, false)
			}
			requireErrorsContaining(t, errs)
			if dirExists("deploy/media/post/gone") {
				t.Error("nothing is left of the post, so the dir must be gone too")
			}
		})
	}
}

func TestPagesOfDeletedContentAreDeleted(t *testing.T) {
	for _, name := range []string{"generate", "serve"} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":            cleanUpTestPost,
				"posts/b.md":            cleanUpTestPost,
				"pages/p.md":            "Text",
				"pages/b.md":            "Text",
				"deploy/post/notes.txt": "",
			})
			update := siteUpdates(config)[name]
			requireErrorsContaining(t, update())
			requireFiles(t, []string{"deploy/post/b.html", "deploy/page/p.html"}, true)

			renameFile("posts/b.md", "b.bak")
			deleteFile("pages/p.md")
			requireErrorsContaining(t, update())
			requireFiles(t, []string{"deploy/post/b.html", "deploy/page/p.html"}, false)
			requireFiles(t, []string{"deploy/post/a.html", "deploy/page/b.html", "deploy/post/notes.txt"}, true)

			// still has the same modification time
			renameFile("b.bak", "posts/b.md")
			requireErrorsContaining(t, update())
			requireFiles(t, []string{"deploy/post/b.html"}, true)
		})
	}
}

func TestContentWithUppercaseExtension(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/b.MD": cleanUpTestPost, "pages/p.MD": "Text", "deploy/media/post/b/1.mp4": ""})
	requireErrorsContaining(t, generateSite(config))

	_cleanup(config, commandCleanupTargetMedia)
	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, []string{"deploy/post/b.html", "deploy/page/p.html", "deploy/media/post/b/1.mp4"}, true)

	regenerate(config, getResourceLoader(config))
	writeTestFile(t, "deploy/media/post/b/2.mp4", "")
	removeContentEntityFromCache(Post, "b.md")
	regenerate(config, getResourceLoader(config))
	if !strings.Contains(readTestFile(t, "deploy/post/b.html"), "2.mp4") {
		t.Error("the new video must be on the page")
	}
}

func TestCleanupMedia(t *testing.T) {
	kept := []string{"deploy/media/post/a/1.mp4", "deploy/media/shared/1.mp4", "deploy/media/own/1.mp4"}
	leftovers := []string{"deploy/media/post/gone/1.mp4", "deploy/media/page/a/1.mp4", "deploy/media/page/x/1.jpg_480_thumb.jpg"}
	files := map[string]string{"posts/a.md": cleanUpTestPost}
	for _, path := range slices.Concat(kept, leftovers) {
		files[path] = ""
	}
	config := newTestSite(t, files)
	createDirIfNotExists("deploy/media/post/empty")

	_cleanup(config, commandCleanupTargetMedia, commandCleanupOptionDryRun)
	requireFiles(t, slices.Concat(kept, leftovers), true)

	_cleanup(config, commandCleanupTargetMedia)
	requireFiles(t, kept, true)
	requireFiles(t, leftovers, false)
	for _, entry := range slices.Concat(readDirIfExists("deploy/media/post"), readDirIfExists("deploy/media/page")) {
		if entry.Name() != "a" {
			t.Errorf("unexpected dir: %s", entry.Name())
		}
	}
	requireErrorsContaining(t, generateSite(config))
}

func TestGeneratingWithoutMediaDir(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost})
	requireErrorsContaining(t, generateSite(config))
	if _, err := os.Stat("deploy/media/post"); err == nil {
		t.Error("the dir must not be created")
	}
}

func TestLeftoverMediaOfDraftsDoesNotPreventGenerating(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost, "drafts/media/post/gone/1.mp4": ""})
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, []string{"deploy/post/a.html", "drafts/media/post/gone/1.mp4"}, true)
	requireErrorsContaining(t, leftoverMediaErrors())
}
