package app

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func listPagesTestSite(t *testing.T) appConfig {
	t.Helper()
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\ntags:\n  - Shared\n  - Only A\ncollections:\n  Games:\n    - One\n---\n\nPost A",
		"posts/b.md": "---\ndate: 2026-02-01\ntags:\n  - Shared\ncollections:\n  Games:\n    - Two\n---\n\nPost B",
	})
	config.pageSize = 1
	config.generateArchive = true
	config.generateTagIndex = true
	config.generateCollectionIndex = true
	regenerate(config, getResourceLoader(config))
	return config
}

var (
	listPagesOfPostA = []string{
		"deploy/posts/2.html",
		"deploy/tags/shared/2.html",
		"deploy/tags/only-a/index.html",
		"deploy/archive/2026-01/index.html",
		"deploy/collections/games/one/index.html",
	}
	remainingListPages = []string{
		"deploy/index.html",
		"deploy/posts/index.html",
		"deploy/tags/index.html",
		"deploy/tags/shared/index.html",
		"deploy/archive/index.html",
		"deploy/archive/2026-02/index.html",
		"deploy/collections/index.html",
		"deploy/collections/games/index.html",
		"deploy/collections/games/two/index.html",
	}
)

func requireFiles(t *testing.T, paths []string, exist bool) {
	t.Helper()
	for _, path := range paths {
		if fileExists(path) != exist {
			t.Errorf("%s: expected exists = %v", path, exist)
		}
	}
}

func requirePostAIsGoneFromLists(t *testing.T) {
	t.Helper()
	requireFiles(t, listPagesOfPostA, false)
	requireFiles(t, remainingListPages, true)
	for _, dir := range []string{"deploy/tags/only-a", "deploy/archive/2026-01", "deploy/collections/games/one"} {
		if dirExists(dir) {
			t.Errorf("%s: an empty dir must not be left behind", dir)
		}
	}
}

func TestGenerateRemovesListPagesOfDeletedPost(t *testing.T) {
	config := listPagesTestSite(t)
	requireFiles(t, append(listPagesOfPostA, remainingListPages...), true)

	deleteFile("posts/a.md")
	requireErrorsContaining(t, generateSite(config))

	requirePostAIsGoneFromLists(t)
}

func TestAdminDeleteRemovesListPagesOfDeletedPost(t *testing.T) {
	config := listPagesTestSite(t)

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=a", ""), http.StatusNoContent, "")

	requirePostAIsGoneFromLists(t)
	if served := adminRequest(t, config, http.MethodGet, "/posts/2.html", "").Body.String(); strings.Contains(served, "Post A") {
		t.Errorf("the deleted post must not be served anymore, got %q", served)
	}
}

func TestWatchedDeleteRemovesListPagesOfDeletedPost(t *testing.T) {
	config := listPagesTestSite(t)

	deleteFile("posts/a.md")
	handleMdContentDirWatchEvent(dirWatchEvent{filePath: "posts/a.md", op: dirWatchOpDelete},
		Post, "a", config, getResourceLoader(config), make(chan watchReloadData, 1))

	requirePostAIsGoneFromLists(t)
}

func TestRemovingTagInAdminRemovesItsPage(t *testing.T) {
	config := listPagesTestSite(t)

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", "---\ndate: 2026-01-01\ntags:\n  - Shared\n---\n\nPost A"),
		http.StatusOK, "Post A")

	requireFiles(t, []string{"deploy/tags/only-a/index.html"}, false)
	requireFiles(t, []string{"deploy/tags/shared/2.html"}, true)
}

func TestDeletingTheOnlyPostLeavesAnEmptyHomePage(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nThe only post"})
	requireErrorsContaining(t, generateSite(config))

	deleteFile("posts/a.md")
	requireErrorsContaining(t, generateSite(config))

	if strings.Contains(readTestFile(t, "deploy/index.html"), "The only post") {
		t.Error("the home page must not show the deleted post")
	}
	requireFiles(t, []string{"deploy/posts/index.html", "deploy/archive/2026-01/index.html"}, false)
}

func TestGenerateKeepsFilesItDoesNotOwn(t *testing.T) {
	config := listPagesTestSite(t)
	own := []string{
		"deploy/robots.txt",
		"deploy/2.html",
		"deploy/posts/notes.html",
		"deploy/tags/only-a/picture.jpg",
		"deploy/custom/2.html",
		"deploy/media/post/b/2.html",
	}
	for _, path := range own {
		writeTestFile(t, path, "not generated")
	}

	deleteFile("posts/a.md")
	requireErrorsContaining(t, generateSite(config))

	requireFiles(t, own, true)
	requireFiles(t, listPagesOfPostA, false)
}

// a hard link stands in for a case-insensitive file system, where both paths are the same file
func TestGenerateKeepsListPageListedInDifferentCase(t *testing.T) {
	config := listPagesTestSite(t)
	writeTestFile(t, "deploy/tags/Old/index.html", "left over from an older version")
	createDirIfNotExists("deploy/tags/Shared")
	if err := os.Link("deploy/tags/shared/index.html", "deploy/tags/Shared/index.html"); err != nil {
		t.Skip("hard links are not supported: ", err)
	}

	regenerate(config, getResourceLoader(config))

	requireFiles(t, []string{"deploy/tags/Shared/index.html"}, true)
	requireFiles(t, []string{"deploy/tags/Old/index.html"}, false)
}

func TestGenerateRemovesListPagesOfDisabledFeatures(t *testing.T) {
	all := []string{
		"deploy/archive/index.html",
		"deploy/archive/2026-01/index.html",
		"deploy/archive/2026-02/index.html",
		"deploy/tags/index.html",
		"deploy/collections/index.html",
	}
	tests := []struct {
		name    string
		disable func(config *appConfig)
		removed []string
	}{
		{"archive", func(config *appConfig) { config.generateArchive = false }, all[:3]},
		{"tag index", func(config *appConfig) { config.generateTagIndex = false }, all[3:4]},
		{"collection index", func(config *appConfig) { config.generateCollectionIndex = false }, all[4:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := listPagesTestSite(t)
			tt.disable(&config)

			requireErrorsContaining(t, generateSite(config))

			for _, path := range all {
				requireFiles(t, []string{path}, !slices.Contains(tt.removed, path))
			}
			requireFiles(t, []string{
				"deploy/posts/2.html",
				"deploy/tags/shared/2.html",
				"deploy/tags/only-a/index.html",
				"deploy/collections/games/index.html",
				"deploy/collections/games/one/index.html",
			}, true)
			if dirExists("deploy/archive") != config.generateArchive {
				t.Error("the archive dir must only be there when the archive is enabled")
			}
		})
	}
}

func TestGenerateRemovesDirsOfUnusedTagsAndCollections(t *testing.T) {
	post := func(tag string, collection string, item string) string {
		return "---\ndate: 2026-01-01\ntags:\n  - " + tag + "\ncollections:\n  " + collection + ":\n    - " + item + "\n---\n\nText"
	}
	config := newTestSite(t, map[string]string{
		"posts/a.md": post("Multi Word Tag", "Board Games", "Game One"),
		"posts/b.md": post("Old Tag", "Old Shelf", "Old Item"),
	})
	config.generateTagIndex = true
	config.generateCollectionIndex = true
	requireErrorsContaining(t, generateSite(config))
	used := []string{"deploy/tags/multi-word-tag/index.html", "deploy/collections/board-games/index.html", "deploy/collections/board-games/game-one/index.html"}
	unused := []string{"deploy/tags/old-tag/index.html", "deploy/collections/old-shelf/index.html", "deploy/collections/old-shelf/old-item/index.html"}
	requireFiles(t, append(used, unused...), true)

	writeTestFile(t, "posts/b.md", "---\ndate: 2026-01-01\n---\n\nText")
	requireErrorsContaining(t, generateSite(config))

	requireFiles(t, used, true)
	for _, dir := range []string{"deploy/tags/old-tag", "deploy/collections/old-shelf"} {
		if dirExists(dir) {
			t.Errorf("%s must be removed", dir)
		}
	}

	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nText")
	requireErrorsContaining(t, generateSite(config))
	for _, dir := range []string{"deploy/tags", "deploy/collections"} {
		if dirExists(dir) {
			t.Errorf("%s must be removed along with its index when nothing uses it anymore", dir)
		}
	}
}

func TestListPagesAreKeptWhileThereAreContentErrors(t *testing.T) {
	config := listPagesTestSite(t)
	all := append(slices.Clone(listPagesOfPostA), remainingListPages...)
	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\ntags: Shared\n---\n\nPost A")

	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "a.md: tags: expected a list")
	requireFiles(t, all, true)
	requireErrorsContaining(t, generateSite(config), "a.md: tags: expected a list")
	requireFiles(t, all, true)
}

func TestPageThatBecomesHomePageLosesItsOldFile(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/about.md": "---\ndate: 2026-01-01\n---\n\nText",
		"pages/about.md": "About text",
		"pages/other.md": "Other text",
	})
	generate := map[string]func() []string{
		"generate": func() []string { return generateSite(config) },
		"serve":    func() []string { return regenerate(config, getResourceLoader(config)) },
	}
	for name, run := range generate {
		t.Run(name, func(t *testing.T) {
			config.homePage = ""
			requireErrorsContaining(t, generateSite(config))
			requireFiles(t, []string{"deploy/page/about.html"}, true)

			config.homePage = "about"
			clear(pageCacheData)
			requireErrorsContaining(t, run())
			requireFiles(t, []string{"deploy/page/about.html"}, false)
			requireFiles(t, []string{"deploy/page/other.html", "deploy/post/about.html"}, true)
			if content := readTestFile(t, "deploy/index.html"); !strings.Contains(content, "About text") {
				t.Errorf("unexpected home page: %q", content)
			}

			config.homePage = "other"
			clear(pageCacheData)
			requireErrorsContaining(t, run())
			requireFiles(t, []string{"deploy/page/other.html"}, false)
			requireFiles(t, []string{"deploy/page/about.html"}, true)
		})
	}
}

func TestOldFileOfHomePageStaysWhileThereAreContentErrors(t *testing.T) {
	config := newTestSite(t, map[string]string{"pages/about.md": "Text"})
	requireErrorsContaining(t, generateSite(config))
	writeTestFile(t, "pages/about.md", "[x]({%post:gone%})")
	config.homePage = "about"
	requireErrorsContaining(t, generateSite(config), `links to post "gone"`)
	requireFiles(t, []string{"deploy/page/about.html"}, true)
}

func TestTagLinksInIncludes(t *testing.T) {
	post := func(name string) string {
		return "---\ndate: 2026-01-01\ntags:\n  - " + name + "\ncollections:\n  C-" + name + ":\n    - I-" + name + "\n---\nText"
	}
	header := `<a href="/tags/">all</a> <a href="/tags/old/">old</a> <a class="x" href="/tags/new/">new</a> <a href="/tags/new/">again</a> <a href='https://example.com/collections/c-new/'>
		<a href="/collections/c-new/i-new/index.html"> <a href="/collections/c-old/i-old/"> <a href="/tags/New/x.png"> <a href="https://other.com/tags/new/"> <b data-href="/tags/gone/">`
	config := newTestSite(t, map[string]string{
		"posts/a.md": post("old"), "drafts/posts/d.md": post("new"), "drafts/pages/p.md": "Text",
		"include/header.html": header, "include/page-head--p.html": `<a href="/tags/new/">`,
	})
	config.siteBaseURL = "https://example.com"
	expected := "   - include/header.html: links to /collections/c-new/, but no published post is in that collection\n" +
		"   - include/header.html: links to /collections/c-new/i-new/, but no published post is in that collection\n" +
		"   - include/header.html: links to /tags/new/, but no published post has that tag\n"
	runs := map[string]func(){
		"generate": func() { generateSite(config) },
		"serve":    func() { regenerate(config, getResourceLoader(config)) },
		"inspect":  func() { _inspect(config) },
	}
	for name, run := range runs {
		output := captureOutput(t, run)
		if strings.Count(output, expected) != 1 || strings.Count(output, "links to /") != 3 || strings.Contains(output, "no issues found") {
			t.Errorf("%s: expected:\n%s\ngot:\n%s", name, expected, output)
		}
	}
	if readTestFile(t, "include/header.html") != header {
		t.Error("the file must not be changed")
	}
	renameFile("drafts/posts/d.md", "posts/d.md")
	for name, run := range runs {
		if output := captureOutput(t, run); strings.Contains(output, "links to /") {
			t.Errorf("%s: these exist now:\n%s", name, output)
		}
	}
}
