package app

import (
	"encoding/json"
	"fmt"
	"image/color"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func localSite(t *testing.T) map[string]string {
	t.Helper()
	version := siteWithDrafts.Load()
	if version == nil {
		t.Fatal("there must be a site with drafts")
	}
	files := make(map[string]string)
	for path, data := range version.files {
		files[path] = string(data)
	}
	return files
}

func requireLocalTexts(t *testing.T, path string, expected ...string) {
	t.Helper()
	content, ok := localSite(t)[path]
	if !ok {
		t.Errorf("%s is missing on the local site", path)
		return
	}
	writeTestFile(t, "local.html", content)
	requireTexts(t, "local.html", expected...)
}

// publishedPath is where a file of a draft belongs once it's published.
func publishedPath(path string) string {
	if media, ok := strings.CutPrefix(path, "drafts/media/"); ok {
		return "deploy/media/" + media
	}
	return strings.TrimPrefix(path, "drafts/")
}

func TestSiteWithDraftsIsWhatGenerateWouldWrite(t *testing.T) {
	for _, homePage := range []string{"", "p", "zzdraft"} {
		for _, order := range []string{sortOrderDesc, sortOrderAsc} {
			t.Run(homePage+" "+order, func(t *testing.T) {
				configure := func(config appConfig) appConfig {
					config.homePage = homePage
					config.sortPostsOrder = order
					config.sortPostsBy = sortByDateTime
					config.pageSize = 2
					config.generateFeeds = []string{feedFormatRSS}
					config.siteBaseURL = "https://example.com"
					return config
				}
				var expected map[string]string
				t.Run("published", func(t *testing.T) {
					config := configure(newTestSite(t, publishedLeakTestFiles))
					for path, content := range draftLeakTestFiles {
						writeTestFile(t, publishedPath(path), content)
					}
					requireErrorsContaining(t, generateSite(config))
					expected = filesIn(t, deployDirName)
					maps.DeleteFunc(expected, func(path string, _ string) bool {
						return strings.HasPrefix(path, "deploy/resources/") || strings.HasPrefix(path, "deploy/media/") || path == "deploy/rss.xml"
					})
				})
				if len(expected) < 20 {
					t.Fatalf("not much of a site to compare with: %d files", len(expected))
				}
				t.Run("drafts", func(t *testing.T) {
					config := configure(newTestSite(t, publishedLeakTestFiles))
					for path, content := range draftLeakTestFiles {
						writeTestFile(t, path, content)
					}
					initServedSite(config, getResourceLoader(config))
					for _, run := range []string{"at startup", "first update", "second update"} {
						files := localSite(t)
						delete(files, "deploy/drafts/index.html")
						requireSameFiles(t, expected, files)
						if t.Failed() {
							t.Fatalf("different %s", run)
						}
						regenerate(config, getResourceLoader(config))
					}
				})
			})
		}
	}
}

func TestDraftList(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":               "---\ndate: 2026-01-07\n---\n\nOld-A",
		"drafts/pages/z.md":        "---\ntitle: About\n---\n\nText",
		"drafts/pages/projects.md": "Text",
	})
	config.sortPostsBy = sortByDateTime
	initServedSite(config, getResourceLoader(config))
	requireLocalTexts(t, "deploy/drafts/index.html")

	config.pageSize = 2
	for i := 1; i <= 5; i++ {
		writeTestFile(t, fmt.Sprintf("drafts/posts/d%d.md", i), fmt.Sprintf("---\ndate: 2026-01-0%d\ntitle: D%d\n---\n\nNew-%d {media}", i, i, i))
	}
	writeTestFile(t, "drafts/media/post/d3/1.jpg", "")
	regenerate(config, getResourceLoader(config))
	requireLocalTexts(t, "deploy/drafts/index.html", "New-5", "New-4", "New-3", "New-2", "New-1")
	requireLocalTexts(t, "deploy/index.html", "Old-A", "New-5")
	list := localSite(t)["deploy/drafts/index.html"]
	if strings.Contains(list, "/drafts/2.html") || strings.Contains(list, "/posts/2.html") {
		t.Error("all of them are on one page, so there is nothing to page through")
	}
	if !strings.Contains(list, `"/media/post/d3/1.jpg"`) {
		t.Error("the image is missing")
	}
	expected := []draftEntry{
		{"page", "projects", "projects", "/page/projects.html"},
		{"page", "z", "About", "/page/z.html"},
		{"post", "d5", "D5", "/post/d5.html"}, {"post", "d4", "D4", "/post/d4.html"}, {"post", "d3", "D3", "/post/d3.html"},
		{"post", "d2", "D2", "/post/d2.html"}, {"post", "d1", "D1", "/post/d1.html"},
	}
	if drafts := siteWithDrafts.Load().drafts; !slices.Equal(drafts, expected) {
		t.Errorf("expected:\n%v\ngot:\n%v", expected, drafts)
	}
	config.sortPostsOrder = sortOrderAsc
	regenerate(config, getResourceLoader(config))
	requireLocalTexts(t, "deploy/drafts/index.html", "New-1", "New-2", "New-3", "New-4", "New-5")
}

func TestDraftWithMistakeKeepsItsOldVersion(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Old-D"))
	writeTestFile(t, "drafts/posts/e.md", taggedPost("2026-01-05", "Old-E"))
	requireErrorsContaining(t, regenerate(config, resLoader))
	lists := []string{"deploy/index.html", "deploy/tags/x/index.html"}
	for _, list := range lists {
		requireLocalTexts(t, list, "Old-E", "Old-D", "Old-C", "Old-B", "Old-A")
		requireTexts(t, list, "Old-C", "Old-B", "Old-A")
	}

	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-13-45", "New-D"))
	writeTestFile(t, "drafts/posts/e.md", taggedPost("2026-01-05", "New-E"))
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	for range 2 {
		update := updateSite(config, resLoader)
		requireErrorsContaining(t, update.errs)
		requireErrorsContaining(t, currentContentErrors(), "drafts/posts/d.md: invalid date")
		if update.shows(contentRef{Post, "d"}, siteViewAll) || !update.shows(contentRef{Post, "e"}, siteViewAll) || !update.shows(contentRef{Post, "a"}, siteViewAll) {
			t.Error("only the draft with the mistake is shown in its old version")
		}
		for _, list := range lists {
			requireLocalTexts(t, list, "New-E", "Old-D", "Old-C", "Old-B", "New-A")
			requireTexts(t, list, "Old-C", "Old-B", "New-A")
		}
		requireLocalTexts(t, "deploy/drafts/index.html", "New-E", "Old-D")
		requireLocalTexts(t, "deploy/post/d.html", "Old-D")
		requireLocalTexts(t, "deploy/post/a.html", "New-A")
	}

	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Fixed-D"))
	update := updateSite(config, resLoader)
	requireErrorsContaining(t, currentContentErrors())
	if !update.shows(contentRef{Post, "d"}, siteViewAll) {
		t.Error("it's up to date again")
	}
	requireLocalTexts(t, "deploy/index.html", "New-E", "Fixed-D", "Old-C", "Old-B", "New-A")
}

func TestNewDraftWithMistakeIsShownAsItIs(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-13-45", "New-D"))
	writeTestFile(t, "drafts/pages/e.md", "New-E [x]({%post:gone%})")
	update := updateSite(config, getResourceLoader(config))
	requireErrorsContaining(t, update.errs)
	requireErrorsContaining(t, currentContentErrors(), `drafts/pages/e.md: links to post "gone", which doesn't exist`, "drafts/posts/d.md: invalid date")
	if !update.shows(contentRef{Post, "d"}, siteViewAll) || !update.shows(contentRef{Page, "e"}, siteViewAll) {
		t.Error("it's shown, even though it has a mistake")
	}
	requireLocalTexts(t, "deploy/post/d.html", "New-D")
	requireLocalTexts(t, "deploy/page/e.html", "New-E")
}

func TestLocalSiteDoesNotWaitForTheLiveSite(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Old-D"))
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	resetServerState()
	initServedSite(config, resLoader)
	requireLocalTexts(t, "deploy/post/a.html", "New-A")

	writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "New-B"))
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "New-D"))
	update := updateSite(config, resLoader)
	if !update.waiting || !update.shows(contentRef{Post, "d"}, siteViewAll) || !update.shows(contentRef{Post, "b"}, siteViewAll) {
		t.Errorf("only the live site has to wait: %+v", update)
	}
	requireTexts(t, "deploy/index.html", "Old-C", "Old-B", "Old-A")
	requireLocalTexts(t, "deploy/post/b.html", "New-B")
	requireLocalTexts(t, "deploy/post/d.html", "New-D")

	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "Fixed-B"))
	if update = updateSite(config, resLoader); update.shows(contentRef{Post, "b"}, siteViewAll) {
		t.Error("it's shown in its old version")
	}
	requireLocalTexts(t, "deploy/post/b.html", "New-B")

	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "Fixed-A"))
	writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "Fixed-B"))
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireTexts(t, "deploy/index.html", "Old-C", "Fixed-B", "Fixed-A")
	requireLocalTexts(t, "deploy/index.html", "New-D", "Old-C", "Fixed-B", "Fixed-A")
}

func TestLiveSiteWaitsWhileAnIncludeLinksToADraft(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/pages/projects.md", "Old-D")
	requireErrorsContaining(t, regenerate(config, resLoader))
	before := filesIn(t, deployDirName)

	writeTestFile(t, "include/header.html", `<a href="/page/projects.html">menu</a>`)
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", taggedPost("2026-01-01", "New-A")), http.StatusOK, "New-A")
	requireErrorsContaining(t, currentContentErrors(), `include/header.html: links to page "projects", which is a draft`)
	requireSameFiles(t, before, filesIn(t, deployDirName))
	requireLocalTexts(t, "deploy/post/a.html", "New-A")
	if page := localSite(t)["deploy/post/a.html"]; !strings.Contains(page, "/page/projects.html") {
		t.Errorf("the browser shows the menu link:\n%s", page)
	}

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=page&id=projects", ""), http.StatusOK, "")
	requireErrorsContaining(t, currentContentErrors())
	requireTexts(t, "deploy/post/a.html", "New-A")
	for _, path := range []string{"deploy/post/a.html", "deploy/post/b.html", "deploy/index.html"} {
		if !strings.Contains(readTestFile(t, path), "/page/projects.html") {
			t.Errorf("%s must have the menu link now", path)
		}
	}
}

func TestUnpublishedByHandWhileLinked(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "Old-A [b]({%post:b%})"))
	requireErrorsContaining(t, regenerate(config, resLoader))
	createDir("drafts/posts")
	renameFile("posts/b.md", "drafts/posts/b.md")
	requireErrorsContaining(t, regenerate(config, resLoader), `posts/a.md: links to post "b", which is a draft`)
	requireLocalTexts(t, "deploy/post/b.html", "Old-B")
	requireLocalTexts(t, "deploy/drafts/index.html", "Old-B")
	requireErrorsContaining(t, currentContentErrors(), "which is a draft")
}

func TestUnpublishedByHandWithAMistake(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Old-D"))
	regenerate(config, resLoader)
	deleteFile("posts/b.md")
	writeTestFile(t, "drafts/posts/b.md", taggedPost("2026-13-45", "New-B"))
	regenerate(config, resLoader)
	requireLocalTexts(t, "deploy/drafts/index.html", "Old-D", "Old-B")
}

func TestFirstDraftWhileAPostHasAMistake(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	regenerate(config, resLoader)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Old-D"))
	regenerate(config, resLoader)
	requireLocalTexts(t, "deploy/index.html", "Old-D", "Old-C", "Old-B", "Old-A")
}

func TestDeletedDraftDoesNotComeBack(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	for _, id := range []string{"d", "e"} {
		writeTestFile(t, "drafts/posts/"+id+".md", taggedPost("2026-01-04", "Old-"+strings.ToUpper(id)))
		writeTestFile(t, "drafts/pages/"+id+".md", "Old-"+strings.ToUpper(id))
	}
	regenerate(config, resLoader)
	deleteFile("drafts/posts/d.md")
	deleteFile("drafts/pages/d.md")
	regenerate(config, resLoader)
	if _, ok := localSite(t)["deploy/post/d.html"]; ok {
		t.Error("it's deleted")
	}
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-13-45", "New-D"))
	writeTestFile(t, "drafts/pages/d.md", "New-D [x]({%page:gone%})")
	regenerate(config, resLoader)
	requireLocalTexts(t, "deploy/post/d.html", "New-D")
	requireLocalTexts(t, "deploy/page/d.html", "New-D")
}

func TestOldVersionWithTheSameMistake(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Old-D [x]({%post:e%})"))
	writeTestFile(t, "drafts/posts/e.md", taggedPost("2026-01-05", "Old-E"))
	regenerate(config, resLoader)
	deleteFile("drafts/posts/e.md")
	for range 2 {
		regenerate(config, resLoader)
		requireErrorsContaining(t, currentContentErrors(), `drafts/posts/d.md: links to post "e", which doesn't exist`)
		requireLocalTexts(t, "deploy/index.html", "Old-D", "Old-C", "Old-B", "Old-A")
	}
}

func TestDeployKeepsMistakesInDrafts(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "drafts/posts/d.md", badDatePost)
	regenerate(config, getResourceLoader(config))
	requireErrorsContaining(t, generateSite(config))
	requireErrorsContaining(t, currentContentErrors(), "drafts/posts/d.md: invalid date")
}

func TestStartWithMistakes(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/ok.md":                  "---\ndate: 2026-01-01\n---\n\nOld-O",
		"posts/broken.md":              "---\ndate: 2026-13-45\n---\n\nNew-B {%post:gone%}",
		"posts/both.md":                "---\ndate: 2026-01-02\n---\n\nOld-P",
		"drafts/posts/both.md":         "---\ndate: 2026-01-02\n---\n\nNew-P",
		"pages/both.md":                "Old-Q",
		"drafts/pages/both.md":         "New-Q",
		"drafts/posts/date.md":         badDatePost,
		"drafts/posts/no-date.md":      "New-N",
		"drafts/posts/tags.md":         "---\ntags:\n  - yes\n---\n\nNew-T",
		"drafts/posts/link.md":         "New-L [x]({%post:gone%})",
		"drafts/posts/directive.md":    "New-D {media(x):1.jpg}",
		"drafts/posts/my.idea.md":      "New-I",
		"drafts/posts/foreign.md":      "New-F ![x](/media/post/ok/1.jpg)",
		"drafts/posts/empty.md":        "",
		"drafts/pages/meta-1.md":       "---\nmeta-collection: X\n---\n\nNew-1",
		"drafts/pages/meta-2.md":       "---\nmeta-collection: X\n---\n\nNew-2",
		"drafts/posts/half.md":         "New-H {media}",
		"deploy/media/post/half/1.jpg": "",
	})
	config.generateFeeds = []string{feedFormatJSON}
	config.homePage = "missing"
	initServedSite(config, getResourceLoader(config))
	files := localSite(t)
	for _, ref := range draftRefs() {
		if _, ok := files["deploy"+contentPath(ref)]; !ok {
			t.Errorf("%s can't be opened to fix it", ref)
		}
	}
	requireLocalTexts(t, "deploy/post/both.html", "Old-P")
	requireLocalTexts(t, "deploy/page/both.html", "Old-Q")
	requireLocalTexts(t, "deploy/post/broken.html", "New-B")
	if slices.ContainsFunc(siteWithDrafts.Load().drafts, func(d draftEntry) bool { return d.Id == "both" }) {
		t.Error("what is shown is published")
	}
	errs := strings.Join(currentContentErrors(), "\n")
	for _, expected := range []string{
		"posts/broken.md: invalid date", "home page not found", "two files with the same ID: posts/both.md and drafts/posts/both.md",
		`post "half" is a draft, but`, "drafts/posts/date.md: invalid date", "drafts/posts/tags.md: tags:", "drafts/posts/link.md: links to",
		"drafts/posts/directive.md: malformed", "drafts/posts/my.idea.md: invalid ID", "drafts/posts/foreign.md: uses",
		`meta collection "x" is defined by multiple pages`,
	} {
		if strings.Count(errs, expected) != 1 {
			t.Errorf("expected %q exactly once in:\n%s", expected, errs)
		}
	}
	if len(filesIn(t, "deploy/post", "deploy/page")) > 0 {
		t.Error("nothing is generated because of the errors")
	}
}

func TestStartGeneratesMissingPages(t *testing.T) {
	config := versionsTestSite(t)
	deleteFile("deploy/post/a.html")
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	resetServerState()
	initServedSite(config, getResourceLoader(config))
	requireFiles(t, []string{"deploy/post/a.html"}, false)

	writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "New-B"))
	resetServerState()
	initServedSite(config, getResourceLoader(config))
	requireTexts(t, "deploy/post/a.html", "Old-A")
	requireTexts(t, "deploy/post/b.html", "New-B")
}

func TestLinksOfMetaCollectionsAreNotRepeated(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/fun.md":      "---\nmeta-collection: Fun\n---\n\n{collection:Games}",
		"posts/a.md":        "---\ndate: 2026-01-01\ncollections:\n  Games:\n    - One\nmeta-collections:\n  - Fun\n---\n\nText",
		"drafts/posts/d.md": "---\ndate: 2026-01-01\nmeta-collections:\n  - Fun\n---\n\nText",
	})
	for range 3 {
		requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
		for name, content := range map[string]string{
			"deploy": readTestFile(t, "deploy/post/a.html"), "a": localSite(t)["deploy/post/a.html"], "d": localSite(t)["deploy/post/d.html"],
		} {
			if cnt := strings.Count(content, `"/page/fun.html"`); cnt != 1 {
				t.Errorf("%s: expected the link once, got it %d times", name, cnt)
			}
		}
	}
}

func TestNoDraftsNoSiteInMemory(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	initServedSite(config, resLoader)
	if siteWithDrafts.Load() != nil {
		t.Error("there is no draft yet")
	}
	writeTestFile(t, "drafts/posts/d.md", badDatePost)
	regenerate(config, resLoader)
	localSite(t)
	deleteFile("drafts/posts/d.md")
	regenerate(config, resLoader)
	if siteWithDrafts.Load() != nil {
		t.Error("there is no draft anymore")
	}
	requireErrorsContaining(t, currentContentErrors())
}

// The pages of the other posts are not up to date just because their own file hasn't changed.
func TestFootersFollowOtherContent(t *testing.T) {
	for name, remove := range map[string]func(path string){
		"deleted": deleteFile,
		"unpublished": func(path string) {
			createDirIfNotExists("drafts/posts")
			createDirIfNotExists("drafts/pages")
			renameFile(path, "drafts/"+path)
		},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"pages/fun.md": "---\nmeta-collection: Fun\n---\n\n{collection:Games}",
				"posts/a.md":   "---\ndate: 2026-01-01\ncollections:\n  Games:\n    - One\n---\n\nText",
				"posts/c.md":   "---\ndate: 2026-01-01\nmeta-collections:\n  - Fun\n---\n\nText",
				"posts/b.md":   "---\ndate: 2026-01-02\ncollections:\n  Games:\n    - One\n---\n\nText",
			})
			regenerate(config, getResourceLoader(config))
			if !strings.Contains(readTestFile(t, "deploy/post/a.html"), `"/collections/games/one/"`) ||
				!strings.Contains(readTestFile(t, "deploy/post/c.html"), `"/page/fun.html"`) {
				t.Fatal("both links must be there at first")
			}
			remove("pages/fun.md")
			remove("posts/b.md")
			regenerate(config, getResourceLoader(config))
			updated := filesIn(t, "deploy/post")
			resetServerState()
			requireErrorsContaining(t, generateSite(config))
			requireSameFiles(t, filesIn(t, "deploy/post"), updated)
		})
	}
}

func TestThumbnailsOfDrafts(t *testing.T) {
	config := thumbsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", cleanUpTestPost)
	const dir = "drafts/media/post/d/"
	writeTestImage(t, dir+"1.jpg", 40, color.NRGBA{R: 255, A: 255}, time.Now().Add(-time.Hour))
	requireErrorsContaining(t, generateSite(config))
	thumbs := []string{dir + "1.jpg_10_thumb.jpg", dir + "1.jpg_20_thumb.jpg"}
	requireFiles(t, thumbs, false)

	initServedSite(config, resLoader)
	requireFiles(t, thumbs, true)
	if !strings.Contains(localSite(t)["deploy/post/d.html"], "/media/post/d/1.jpg_10_thumb.jpg") {
		t.Error("the page must use the thumbnail")
	}

	config.thumbSizes = []int{20}
	clearParserCache()
	regenerate(config, resLoader)
	requireFiles(t, thumbs[:1], false)
	requireFiles(t, thumbs[1:], true)

	deleteFile(dir + "1.jpg")
	deleteFile("drafts/posts/d.md")
	regenerate(config, resLoader)
	requireFiles(t, thumbs, false)
	if dirExists("drafts/media/post/d") {
		t.Error("the empty dir must be gone")
	}
}

func serveMux(t *testing.T, mode string, config appConfig) *http.ServeMux {
	t.Helper()
	var watch chan watchReloadData
	if mode == "watch-reload" {
		watch = make(chan watchReloadData)
		t.Cleanup(func() { close(watch) })
	}
	return newServeMux("localhost:0", mode == "admin", watch, config, getResourceLoader(config))
}

func get(mux *http.ServeMux, url string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, url, nil))
	return recorder
}

func servedDraftsTestSite(t *testing.T) appConfig {
	t.Helper()
	config := newTestSite(t, map[string]string{
		"posts/a.md":                       "---\ndate: 2026-01-01\ntitle: Title A\ntags:\n  - Shared\n---\n\nOld-A",
		"drafts/posts/d.md":                "---\ndate: 2026-02-02\ntitle: Title D\ntags:\n  - Only D\n---\n\nNew-D {media}",
		"drafts/pages/d.md":                "New-P",
		"drafts/media/post/d/1.jpg":        "draft image",
		"drafts/media/post/both/1.jpg":     "draft image",
		"drafts/media/post/both/notes.txt": "draft notes",
	})
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config))
	writeTestFile(t, "deploy/media/post/both/1.jpg", "published image")
	return config
}

func TestServedDrafts(t *testing.T) {
	for _, mode := range []string{"admin", "watch-reload", "plain"} {
		t.Run(mode, func(t *testing.T) {
			config := servedDraftsTestSite(t)
			withDrafts := mode != "plain"
			if withDrafts {
				initServedSite(config, getResourceLoader(config))
			}
			mux := serveMux(t, mode, config)
			for url, content := range map[string]string{
				"/post/d.html":            "New-D",
				"/page/d.html":            "New-P",
				"/":                       "New-D",
				"/posts/":                 "New-D",
				"/tags/only-d/":           "New-D",
				"/tags/only-d/index.html": "New-D",
				"/tags/":                  "Only D",
				"/archive/":               "2026-02",
				"/archive/2026-02/":       "New-D",
				"/search.json":            "new-d",
				"/drafts/":                "New-D",
				"/media/post/d/1.jpg":     "draft image",
			} {
				if response := get(mux, url); strings.Contains(response.Body.String(), content) != withDrafts {
					t.Errorf("%s contains %q: expected %v, got HTTP %d:\n%.300s", url, content, withDrafts, response.Code, response.Body.String())
				}
			}
			if body := get(mux, "/").Body.String(); !strings.Contains(body, "Old-A") {
				t.Error("published posts are always there")
			}
			requireResponse(t, get(mux, "/media/post/both/1.jpg"), http.StatusOK, "published image")
			for url, content := range map[string]string{
				"/drafts/media/post/both/1.jpg": "draft image", "/drafts/media/post/d/1.jpg": "draft image", "/media/post/both/notes.txt": "draft notes",
			} {
				if served := get(mux, url).Body.String() == content; served != withDrafts {
					t.Errorf("%s: expected served = %v", url, withDrafts)
				}
			}
			if response := get(mux, "/drafts/"); response.Code != http.StatusOK {
				t.Errorf("nothing special about /drafts/, got HTTP %d", response.Code)
			}
			for _, url := range []string{"/drafts/posts/d.md", "/drafts/pages/d.md", "/drafts/media/", "/drafts/media/post/d/", "/drafts/media/gone.jpg", "/media/post/d/gone.jpg"} {
				if body := get(mux, url).Body.String(); body != "" {
					t.Errorf("%s must not be served, got %q", url, body)
				}
			}
		})
	}
}

func getView(mux *http.ServeMux, view siteView, url string) *httptest.ResponseRecorder {
	return viewRequest(mux, view, http.MethodGet, url, "")
}

func viewRequest(mux *http.ServeMux, view siteView, method string, url string, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, url, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: siteViewCookieName, Value: string(view)})
	mux.ServeHTTP(recorder, request)
	return recorder
}

// requireView checks which view the page says it is, and which one the browser has to remember.
func requireView(t *testing.T, response *httptest.ResponseRecorder, view siteView, remembered string) {
	t.Helper()
	if !strings.Contains(response.Body.String(), "const pageView = '"+string(view)+"';") {
		t.Errorf("expected the view %q, got HTTP %d:\n%.200s", view, response.Code, response.Body.String())
	}
	cookie := ""
	for _, c := range response.Result().Cookies() {
		cookie += c.Name + "=" + c.Value + " " + c.Path
	}
	if remembered != "" {
		remembered = siteViewCookieName + "=" + remembered + " /"
	}
	if cookie != remembered {
		t.Errorf("expected the cookie %q, got %q", remembered, cookie)
	}
}

func TestPublishedView(t *testing.T) {
	for _, mode := range []string{"admin", "watch-reload", "plain"} {
		t.Run(mode, func(t *testing.T) {
			config := servedDraftsTestSite(t)
			if mode != "plain" {
				initServedSite(config, getResourceLoader(config))
			}
			mux := serveMux(t, mode, config)
			for _, url := range []string{"/", "/posts/", "/post/a.html", "/tags/", "/archive/", "/archive/2026-01/", "/search.json"} {
				response := getView(mux, siteViewPublished, url)
				body := response.Body.String()
				if response.Code != http.StatusOK || body == "" {
					t.Errorf("%s: got HTTP %d", url, response.Code)
				}
				for _, content := range []string{"New-D", "new-d", "New-P", "Only D", "2026-02"} {
					if strings.Contains(body, content) {
						t.Errorf("%s contains %q of a draft", url, content)
					}
				}
				if mode == "plain" {
					if body != get(mux, url).Body.String() {
						t.Errorf("%s: there is only one view", url)
					}
				} else if url != "/search.json" {
					requireView(t, response, siteViewPublished, "")
				}
			}
			if mode == "plain" {
				return
			}
			requireResponse(t, getView(mux, siteViewPublished, "/"), http.StatusOK, "Old-A")
			for _, view := range []siteView{siteViewAll, "unknown"} {
				response := getView(mux, view, "/")
				requireResponse(t, response, http.StatusOK, "New-D")
				requireView(t, response, siteViewAll, "")
				requireResponse(t, response, http.StatusOK, "const siteViewCookie = '"+siteViewCookieName+"';")
			}
			requireResponse(t, getView(mux, siteViewPublished, "/drafts/media/post/both/1.jpg"), http.StatusOK, "draft image")
		})
	}
}

func TestPagesMissingInPublishedView(t *testing.T) {
	for homePage, postsURL := range map[string]string{"": "/", "p": "/posts/"} {
		t.Run(postsURL, func(t *testing.T) {
			config := servedDraftsTestSite(t)
			config.homePage = homePage
			writeTestFile(t, "pages/p.md", "Text")
			resLoader := getResourceLoader(config)
			requireErrorsContaining(t, regenerate(config, resLoader))
			mux := serveMux(t, "admin", config)
			for _, url := range []string{"/tags/only-d/", "/archive/2026-02/"} {
				response := getView(mux, siteViewPublished, url)
				if response.Code != http.StatusFound || response.Header().Get("Location") != postsURL || len(response.Result().Cookies()) > 0 {
					t.Errorf("%s: expected a redirect to %s, got HTTP %d to %q", url, postsURL, response.Code, response.Header().Get("Location"))
				}
			}
			// opened from a link, or right after it was created
			for url, content := range map[string]string{"/drafts/": "New-D", "/post/d.html": "New-D", "/page/d.html": "New-P"} {
				response := getView(mux, siteViewPublished, url)
				requireResponse(t, response, http.StatusOK, content)
				requireView(t, response, siteViewAll, "all")
			}
			if response := getView(mux, siteViewPublished, "/post/gone.html"); response.Code != http.StatusOK || response.Body.Len() > 0 {
				t.Errorf("the same as in the other view, got HTTP %d", response.Code)
			}
		})
	}
}

func TestViewIsResetAfterLastDraftIsGone(t *testing.T) {
	config := servedDraftsTestSite(t)
	initServedSite(config, getResourceLoader(config))
	mux := serveMux(t, "admin", config)
	deleteFile("drafts/pages/d.md")
	requireView(t, getView(mux, siteViewPublished, "/"), siteViewPublished, "")

	deleteFile("drafts/posts/d.md")
	response := getView(mux, siteViewPublished, "/")
	requireResponse(t, response, http.StatusOK, "Old-A")
	requireView(t, response, siteViewAll, "all")
}

func TestPublishedViewWithOnlyDrafts(t *testing.T) {
	config := newTestSite(t, map[string]string{"drafts/posts/d.md": "New-D"})
	initServedSite(config, getResourceLoader(config))
	response := getView(serveMux(t, "admin", config), siteViewPublished, "/")
	requireView(t, response, siteViewPublished, "")
	if strings.Contains(response.Body.String(), "New-D") {
		t.Error("nothing is published")
	}
}

// Without anything to show, there would be no button to leave the view with either.
func TestPublishedViewOfSiteThatWasNeverGenerated(t *testing.T) {
	config := newTestSite(t, map[string]string{"drafts/posts/d.md": "New-D", "posts/a.md": badDatePost, "deploy/post/a.html": "Old-A"})
	initServedSite(config, getResourceLoader(config))
	response := getView(serveMux(t, "admin", config), siteViewPublished, "/")
	requireResponse(t, response, http.StatusOK, "New-D")
	requireView(t, response, siteViewAll, "all")
}

func TestStartGeneratesTheSameAsGenerate(t *testing.T) {
	configure := func(config appConfig) appConfig {
		config.generateFeeds = []string{feedFormatRSS}
		config.siteBaseURL = "https://example.com"
		return config
	}
	var expected map[string]string
	t.Run("generate", func(t *testing.T) {
		config := configure(newTestSite(t, publishedLeakTestFiles))
		requireErrorsContaining(t, generateSite(config))
		expected = filesIn(t, deployDirName)
	})
	t.Run("start", func(t *testing.T) {
		config := configure(newTestSite(t, publishedLeakTestFiles))
		for path, content := range draftLeakTestFiles {
			writeTestFile(t, path, content)
		}
		initServedSite(config, getResourceLoader(config))
		requireSameFiles(t, expected, filesIn(t, deployDirName))
	})
}

func TestThemeResourcesAreCopiedWhenTheServerStarts(t *testing.T) {
	for _, waiting := range []bool{false, true} {
		t.Run(fmt.Sprintf("waiting: %v", waiting), func(t *testing.T) {
			config := versionsTestSite(t)
			resLoader := getResourceLoader(config)
			requireErrorsContaining(t, generateSite(config))
			current := filesIn(t, "deploy/resources")
			writeTestFile(t, "deploy/resources/styles.css", "old styles")
			writeTestFile(t, "deploy/resources/old.css", "not in the theme anymore")
			old := filesIn(t, "deploy/resources")
			if waiting {
				writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
			}
			resetServerState()
			initServedSite(config, resLoader)
			if waiting {
				requireSameFiles(t, old, filesIn(t, "deploy/resources"))
				writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
				requireErrorsContaining(t, regenerate(config, resLoader))
			}
			requireSameFiles(t, current, filesIn(t, "deploy/resources"))

			writeTestFile(t, "deploy/resources/styles.css", "old styles")
			requireErrorsContaining(t, regenerate(config, resLoader))
			if readTestFile(t, "deploy/resources/styles.css") != "old styles" {
				t.Error("only the start copies the files, not every change")
			}
		})
	}
}

func TestChangesMadeOutsideOfTheServer(t *testing.T) {
	for _, mode := range []string{"admin", "watch-reload"} {
		for _, draft := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, with a draft: %v", mode, draft), func(t *testing.T) {
				config := versionsTestSite(t)
				resLoader := getResourceLoader(config)
				if draft {
					writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Text-D"))
				}
				mux := serveMux(t, mode, config)
				requireShown := func(expected ...string) {
					t.Helper()
					for _, view := range []siteView{siteViewAll, siteViewPublished} {
						for _, text := range expected {
							if body := getView(mux, view, "/").Body.String(); !strings.Contains(body, text) {
								t.Errorf("the view %q doesn't show %s:\n%.300s", view, text, body)
							}
						}
					}
					for _, list := range listsOfVersionsTestSite {
						requireTexts(t, list, expected...)
					}
				}

				writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
				writeTestFile(t, "posts/n.md", taggedPost("2026-01-05", "New-N"))
				deleteFile("posts/b.md")
				resetServerState()
				initServedSite(config, resLoader)
				requireShown("New-N", "Old-C", "New-A")
				requireTexts(t, "deploy/post/a.html", "New-A")
				requireFiles(t, []string{"deploy/post/n.html"}, true)
				requireFiles(t, []string{"deploy/post/b.html"}, false)

				writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-E"))
				deleteFile("posts/n.md")
				if mode == "watch-reload" {
					getView(mux, siteViewAll, "/")
					requireTexts(t, "deploy/post/a.html", "New-A")
					return
				}
				requireShown("Old-C", "New-E")
				requireTexts(t, "deploy/post/a.html", "New-E")
				requireFiles(t, []string{"deploy/post/n.html"}, false)

				writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-F"))
				get(mux, "/draft-list")
				requireTexts(t, "deploy/post/a.html", "New-F")

				sources := siteSources.Load()
				get(mux, "/post/a.html")
				get(mux, "/draft-list")
				if sources == nil || siteSources.Load() != sources {
					t.Error("nothing has changed, so the site must not be updated again")
				}
			})
		}
	}
}

func TestOtherFilesChangedOutsideOfTheServer(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "{media}", "include/header.html": "Header-1", "deploy/media/post/a/1.mp4": "", "deploy/media/shared/x.txt": "",
	})
	initServedSite(config, getResourceLoader(config))
	mux := serveMux(t, "admin", config)
	for path, file := range map[string]struct{ content, shown string }{
		"include/header.html":       {"Header-22", "Header-22"},
		"deploy/media/post/a/2.mp4": {"", "/media/post/a/2.mp4"},
	} {
		writeTestFile(t, path, file.content)
		requireResponse(t, get(mux, "/post/a.html"), http.StatusOK, file.shown)
		if !strings.Contains(readTestFile(t, "deploy/post/a.html"), file.shown) {
			t.Errorf("%s: the page isn't generated", path)
		}
	}
}

func TestMistakesMadeOutsideOfTheServer(t *testing.T) {
	for _, draft := range []bool{true, false} {
		t.Run(fmt.Sprintf("with a draft: %v", draft), func(t *testing.T) {
			config := versionsTestSite(t)
			if draft {
				writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Text-D"))
			}
			before := filesIn(t, deployDirName)
			writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
			writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "New-B"))
			resetServerState()
			initServedSite(config, getResourceLoader(config))
			mux := serveMux(t, "admin", config)
			get(mux, "/")
			requireErrorsContaining(t, currentContentErrors(), "a.md: invalid date")
			requireSameFiles(t, before, filesIn(t, deployDirName))

			writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
			get(mux, "/")
			requireErrorsContaining(t, currentContentErrors())
			requireTexts(t, "deploy/index.html", "Old-C", "New-B", "New-A")

			writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-E"))
			writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "New-F"))
			get(mux, "/")
			requireErrorsContaining(t, currentContentErrors(), "a.md: invalid date")
			requireTexts(t, "deploy/index.html", "Old-C", "New-F", "New-A")
		})
	}
}

func TestServeWithoutFlagsOnlyShowsTheDeployDir(t *testing.T) {
	config := versionsTestSite(t)
	before := filesIn(t, deployDirName)
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	resetServerState()
	mux := serveMux(t, "plain", config)
	requireResponse(t, get(mux, "/post/a.html"), http.StatusOK, "Old-A")
	requireSameFiles(t, before, filesIn(t, deployDirName))
}

// The site can't be generated, so what was there before is all there is to show.
func TestPublishedViewWhileTheSiteIsWaiting(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Text-D"))
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	initServedSite(config, resLoader)
	mux := serveMux(t, "admin", config)
	save := func(view siteView, id string, text string) *httptest.ResponseRecorder {
		return viewRequest(mux, view, http.MethodPost, "/admin-edit?type=post&id="+id, taggedPost("2026-01-01", text))
	}
	writeTestFile(t, "include/header.html", `<a href="/post/d.html">D</a>`)
	requireResponse(t, save(siteViewAll, "a", "New-E"), http.StatusOK, "New-E")
	requireResponse(t, getView(mux, siteViewPublished, "/post/a.html"), http.StatusOK, "New-A")
	requireResponse(t, save(siteViewPublished, "a", "New-F"), http.StatusUnprocessableEntity, "only show up once")
	// e.g. in a tab from before the view was changed
	requireResponse(t, save(siteViewPublished, "d", "New-D"), http.StatusOK, "New-D")

	deleteFile("include/header.html")
	requireResponse(t, save(siteViewPublished, "a", "New-G"), http.StatusOK, "New-G")
	requireTexts(t, "deploy/post/a.html", "New-G")
}

func TestDraftsPageWithoutDrafts(t *testing.T) {
	for _, mode := range []string{"admin", "watch-reload"} {
		t.Run(mode, func(t *testing.T) {
			config := servedDraftsTestSite(t)
			resLoader := getResourceLoader(config)
			initServedSite(config, resLoader)
			mux := serveMux(t, mode, config)
			requireResponse(t, get(mux, "/drafts/"), http.StatusOK, "New-D")
			deleteFile("drafts/posts/d.md")
			deleteFile("drafts/pages/d.md")
			regenerate(config, resLoader)
			response := get(mux, "/drafts/")
			if response.Code != http.StatusFound || response.Header().Get("Location") != "/" {
				t.Errorf("expected a redirect to the home page, got HTTP %d to %q", response.Code, response.Header().Get("Location"))
			}
			writeTestFile(t, "deploy/drafts/index.html", "<html>the user's own dir</html>")
			requireResponse(t, get(mux, "/drafts/"), http.StatusOK, "the user's own dir")
		})
	}
}

func TestDraftListEndpoint(t *testing.T) {
	for _, mode := range []string{"admin", "watch-reload"} {
		t.Run(mode, func(t *testing.T) {
			config := newTestSite(t, map[string]string{"posts/a.md": "Text"})
			resLoader := getResourceLoader(config)
			initServedSite(config, resLoader)
			requireResponse(t, get(serveMux(t, mode, config), "/draft-list"), http.StatusOK, `{"drafts":[],"postsUrl":"/"}`)

			writeTestFile(t, "drafts/posts/d.md", "---\ntitle: '</script><b>\"x\"'\n---\n\nText")
			config.homePage = "p"
			writeTestFile(t, "pages/p.md", "Text")
			regenerate(config, resLoader)
			response := get(serveMux(t, mode, config), "/draft-list")
			var list struct {
				Drafts   []draftEntry `json:"drafts"`
				PostsURL string       `json:"postsUrl"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil {
				t.Fatal(err)
			}
			if expected := []draftEntry{{"post", "d", `</script><b>"x"`, "/post/d.html"}}; !slices.Equal(list.Drafts, expected) || list.PostsURL != "/posts/" {
				t.Errorf("unexpected list: %+v", list)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Error("going back in the browser must not show an old list")
			}
		})
	}
	config := newTestSite(t, map[string]string{"drafts/posts/d.md": "Text"})
	if body := get(serveMux(t, "plain", config), "/draft-list").Body.String(); strings.Contains(body, "drafts") {
		t.Errorf("only available with drafts, got %q", body)
	}
}

// With `--admin`, nothing watches the files.
func TestChangesMadeOutsideAreShown(t *testing.T) {
	config := versionsTestSite(t)
	resetServerState()
	initServedSite(config, getResourceLoader(config))
	mux := serveMux(t, "admin", config)
	requireServed := func(url string, expected ...string) {
		t.Helper()
		writeTestFile(t, "served.html", get(mux, url).Body.String())
		requireTexts(t, "served.html", expected...)
	}
	requireServed("/", "Old-C", "Old-B", "Old-A")

	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "Old-D"))
	requireServed("/", "Old-D", "Old-C", "Old-B", "Old-A")
	requireServed("/drafts/", "Old-D")
	version := siteWithDrafts.Load()
	requireServed("/post/a.html", "Old-A")
	if siteWithDrafts.Load() != version {
		t.Error("nothing has changed, so there is no need to build it again")
	}

	renameFile("drafts/posts/d.md", "drafts/posts/d2.md")
	// going back in the browser only loads the list
	requireResponse(t, get(mux, "/draft-list"), http.StatusOK, `"id":"d2"`)
	renameFile("drafts/posts/d2.md", "drafts/posts/d.md")

	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	requireServed("/post/a.html", "New-A")

	writeTestFile(t, "include/header.html", "New-H")
	requireServed("/post/a.html", "New-H", "New-A")
	deleteFile("include/header.html")

	writeTestFile(t, "drafts/posts/d.md", taggedPost("2026-01-04", "New-D {media}"))
	requireServed("/post/d.html", "New-D")
	writeTestFile(t, "drafts/media/post/d/1.jpg", "")
	if !strings.Contains(get(mux, "/post/d.html").Body.String(), `"/media/post/d/1.jpg"`) {
		t.Error("the image was added")
	}

	writeTestFile(t, "drafts/posts/b.md", readTestFile(t, "posts/b.md"))
	deleteFile("posts/b.md")
	requireServed("/drafts/", "New-D", "Old-B")
	writeTestFile(t, "posts/d.md", taggedPost("2026-13-45", "Text"))
	deleteFile("drafts/posts/d.md")
	requireServed("/drafts/", "Old-B")
	if errs := strings.Join(currentContentErrors(), "\n"); !strings.Contains(errs, "posts/d.md: invalid date") {
		t.Errorf("the mistake must be reported, got:\n%s", errs)
	}

	deleteFile("drafts/posts/b.md")
	if response := get(mux, "/drafts/"); response.Code != http.StatusFound {
		t.Error("there is no draft anymore")
	}

}

func TestOwnChangesAreNotTakenForOutsideOnes(t *testing.T) {
	config := thumbsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "drafts/posts/d.md", cleanUpTestPost)
	initServedSite(config, resLoader)
	mux := serveMux(t, "admin", config)
	writeTestImage(t, "drafts/media/post/d/1.jpg", 40, red, time.Now())
	writeTestFile(t, "drafts/posts/d.md", cleanUpTestPost+" changed")
	regenerate(config, resLoader)
	requireFiles(t, []string{"drafts/media/post/d/1.jpg_10_thumb.jpg"}, true)
	output := captureOutput(t, func() { requireResponse(t, get(mux, "/post/d.html"), http.StatusOK, "changed") })
	if strings.Contains(output, "parsing") {
		t.Errorf("the server knows its own changes:\n%s", output)
	}
}

func TestDraftWithTakenIdDoesNotSlowDownEveryPage(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "drafts/posts/a.md", "Text")
	resLoader := getResourceLoader(config)
	initServedSite(config, resLoader)
	output := captureOutput(t, func() { get(serveMux(t, "admin", config), "/post/a.html") })
	if strings.Contains(output, "parsing") {
		t.Errorf("nothing has changed since the start:\n%s", output)
	}
}

// A command moves files without changing their time, so nothing about the files themselves says that they are different.
func TestChangesMadeOutsideAreNotMixedWithTheCache(t *testing.T) {
	const menu = `<a href="/page/projects.html">Projects</a>`
	files := map[string]string{
		"posts/a.md": datePrefix + "Text-A {media}", "posts/b.md": datePrefix + "Text-B", "pages/p.md": "Text-P", "include/header.html": "header",
	}
	save := func(t *testing.T, config appConfig) {
		requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=b", datePrefix+"New-B"), http.StatusOK, "New-B")
	}
	for name, test := range map[string]struct {
		files  map[string]string
		change func(t *testing.T, config appConfig)
	}{
		"moved by a command, and back in the browser": {nil, func(t *testing.T, config appConfig) {
			createDir("drafts/posts")
			renameFile("posts/a.md", "drafts/posts/a.md")
			deleteFile("deploy/post/a.html") // not with `generateSite`, which would know the cache of the server here
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=post&id=a", ""), http.StatusOK, "")
		}},
		"new page in the menu": {map[string]string{"drafts/pages/projects.md": "Projects"}, func(t *testing.T, config appConfig) {
			writeTestFile(t, "include/header.html", menu)
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=page&id=projects", ""), http.StatusOK, "")
		}},
		"page removed from the menu": {map[string]string{"pages/projects.md": "Projects", "include/header.html": menu}, func(t *testing.T, config appConfig) {
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-unpublish?type=page&id=projects", ""), http.StatusConflict, "")
			writeTestFile(t, "include/header.html", "header")
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-unpublish?type=page&id=projects", ""), http.StatusNoContent, "")
		}},
		"image added": {nil, func(t *testing.T, config appConfig) {
			writeTestFile(t, "deploy/media/post/a/new.jpg", "")
			save(t, config)
		}},
		"image added, and shown before the next change": {nil, func(t *testing.T, config appConfig) {
			writeTestFile(t, "deploy/media/post/a/new.jpg", "")
			requireResponse(t, adminRequest(t, config, http.MethodGet, "/post/a.html", ""), http.StatusOK, "/media/post/a/new.jpg")
			save(t, config)
		}},
		"image added to a draft": {map[string]string{"drafts/posts/d.md": datePrefix + "Text-D {media}"}, func(t *testing.T, config appConfig) {
			writeTestFile(t, "drafts/media/post/d/new.jpg", "")
			requireResponse(t, adminRequest(t, config, http.MethodGet, "/post/d.html", ""), http.StatusOK, "/media/post/d/new.jpg")
			save(t, config)
		}},
	} {
		for _, otherDraft := range []bool{false, true} {
			if strings.HasPrefix(name, "image added") && !otherDraft {
				continue // without drafts, `--admin` never noticed new images
			}
			t.Run(fmt.Sprintf("%s/other draft=%v", name, otherDraft), func(t *testing.T) {
				config := newTestSite(t, files)
				config.useThumbs = false
				for path, content := range test.files {
					writeTestFile(t, path, content)
				}
				if otherDraft {
					writeTestFile(t, "drafts/posts/other.md", datePrefix+"Other")
				}
				requireErrorsContaining(t, generateSite(config))
				initServedSite(config, getResourceLoader(config))
				save(t, config)
				test.change(t, config)

				served := func() map[string]string {
					result := filesIn(t, deployDirName)
					if version := siteWithDrafts.Load(); version != nil {
						for path, content := range version.files {
							result["with drafts: "+path] = string(content)
						}
					}
					return result
				}
				before := served()
				resetServerState()
				requireErrorsContaining(t, generateSite(config))
				initServedSite(config, getResourceLoader(config))
				requireSameFiles(t, served(), before)
			})
		}
	}
}
