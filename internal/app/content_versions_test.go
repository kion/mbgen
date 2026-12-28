package app

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func taggedPost(date string, body string) string {
	return "---\ndate: " + date + "\ntags:\n  - X\n---\n\n" + body
}

func versionsTestSite(t *testing.T) appConfig {
	t.Helper()
	config := newTestSite(t, map[string]string{
		"posts/a.md": taggedPost("2026-01-01", "Old-A"),
		"posts/b.md": taggedPost("2026-01-02", "Old-B"),
		"posts/c.md": taggedPost("2026-01-03", "Old-C"),
		"pages/p.md": "Old-P",
		"pages/q.md": "Old-Q",
	})
	config.generateFeeds = []string{feedFormatRSS}
	config.sortPostsBy = sortByDateTime
	config.siteBaseURL = "https://example.com"
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	return config
}

var listsOfVersionsTestSite = []string{"deploy/index.html", "deploy/tags/x/index.html", "deploy/rss.xml"}

// requireTexts also checks the order, which is the one of the posts
func requireTexts(t *testing.T, path string, expected ...string) {
	t.Helper()
	content := readTestFile(t, path)
	var found []string
	for _, prefix := range []string{"Old-", "New-", "Fixed-"} {
		for rest := content; ; {
			i := strings.Index(rest, prefix)
			if i < 0 {
				break
			}
			found = append(found, rest[i:i+len(prefix)+1])
			rest = rest[i+len(prefix)+1:]
		}
	}
	slices.SortStableFunc(found, func(a, b string) int { return strings.Index(content, a) - strings.Index(content, b) })
	if found = slices.Compact(found); !slices.Equal(found, expected) {
		t.Errorf("%s: expected %q, got %q", path, expected, found)
	}
}

func siteSnapshot(t *testing.T) map[string]string {
	t.Helper()
	files := make(map[string]string)
	if err := filepath.WalkDir(deployDirName, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files[path] = readTestFile(t, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func restartServer(config appConfig) {
	clear(pageCacheData)
	clear(postCacheData)
	clear(goodPages)
	clear(goodPosts)
	initServedSite(config, getResourceLoader(config))
}

func TestOnlyPostWithMistakeKeepsItsOldVersion(t *testing.T) {
	for name, broken := range map[string]struct{ content, err string }{
		"invalid date":          {taggedPost("2026-13-45", "New-B"), "invalid date"},
		"missing date":          {"---\ntags:\n  - X\n---\n\nNew-B", "missing date"},
		"tags that are no list": {"---\ndate: 2026-01-09\ntags: X\n---\n\nNew-B", "tags: expected a list"},
		"malformed directive":   {taggedPost("2026-01-09", "New-B {media(x):1.jpg}"), "malformed property"},
		"broken link":           {taggedPost("2026-01-09", "New-B [x]({%post:gone%})"), `links to post "gone"`},
		"image of another post": {taggedPost("2026-01-09", "New-B ![x](/media/post/c/1.jpg)"), `uses "/media/post/c/1.jpg"`},
	} {
		t.Run(name, func(t *testing.T) {
			config := versionsTestSite(t)
			resLoader := getResourceLoader(config)

			writeTestFile(t, "posts/b.md", broken.content)
			writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
			writeTestFile(t, "pages/p.md", "New-P")
			for _, run := range []string{"first", "second"} {
				requireErrorsContaining(t, regenerate(config, resLoader), "b.md: "+broken.err)
				requireErrorsContaining(t, currentContentErrors(), "b.md: "+broken.err)
				for _, list := range listsOfVersionsTestSite {
					requireTexts(t, list, "Old-C", "Old-B", "New-A")
				}
				requireTexts(t, "deploy/post/a.html", "New-A")
				requireTexts(t, "deploy/post/b.html", "Old-B")
				requireTexts(t, "deploy/page/p.html", "New-P")
				if t.Failed() {
					t.Fatalf("wrong after the %s run", run)
				}
			}

			writeTestFile(t, "posts/b.md", taggedPost("2026-01-09", "Fixed-B"))
			requireErrorsContaining(t, regenerate(config, resLoader))
			for _, list := range listsOfVersionsTestSite {
				requireTexts(t, list, "Fixed-B", "Old-C", "New-A")
			}
			requireTexts(t, "deploy/post/b.html", "Fixed-B")
		})
	}
}

func TestOnlyPageWithMistakeKeepsItsOldVersion(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "pages/p.md", "New-P [x]({%post:gone%})")
	writeTestFile(t, "pages/q.md", "New-Q")
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	requireErrorsContaining(t, regenerate(config, resLoader), `p.md: links to post "gone"`)
	requireTexts(t, "deploy/page/p.html", "Old-P")
	requireTexts(t, "deploy/page/q.html", "New-Q")
	requireTexts(t, "deploy/index.html", "Old-C", "Old-B", "New-A")

	writeTestFile(t, "pages/p.md", "Fixed-P")
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireTexts(t, "deploy/page/p.html", "Fixed-P")
}

func TestHomePageWithMistakeKeepsItsOldVersion(t *testing.T) {
	config := versionsTestSite(t)
	config.homePage = "p"
	resLoader := getResourceLoader(config)
	clear(pageCacheData)
	requireErrorsContaining(t, regenerate(config, resLoader))
	writeTestFile(t, "pages/p.md", "New-P [x]({%post:gone%})")
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	requireErrorsContaining(t, regenerate(config, resLoader), `p.md: links to post "gone"`)
	requireTexts(t, "deploy/index.html", "Old-P")
	requireTexts(t, "deploy/post/a.html", "New-A")
}

func TestSeveralPostsWithMistakes(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	writeTestFile(t, "posts/c.md", taggedPost("2026-01-03", "New-C"))
	requireErrorsContaining(t, regenerate(config, resLoader), "a.md: invalid date", "b.md: invalid date")
	requireTexts(t, "deploy/index.html", "New-C", "Old-B", "Old-A")

	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "Fixed-A"))
	requireErrorsContaining(t, regenerate(config, resLoader), "b.md: invalid date")
	requireTexts(t, "deploy/index.html", "New-C", "Old-B", "Fixed-A")
}

func TestNewPostWithMistakeIsLeftOut(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "posts/n.md", taggedPost("2026-13-45", "New-N"))
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	requireErrorsContaining(t, regenerate(config, resLoader), "n.md: invalid date")
	requireFiles(t, []string{"deploy/post/n.html"}, false)
	for _, list := range listsOfVersionsTestSite {
		requireTexts(t, list, "Old-C", "Old-B", "New-A")
	}

	writeTestFile(t, "posts/n.md", taggedPost("2026-01-04", "Fixed-N"))
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireTexts(t, "deploy/post/n.html", "Fixed-N")
	for _, list := range listsOfVersionsTestSite {
		requireTexts(t, list, "Fixed-N", "Old-C", "Old-B", "New-A")
	}
}

func TestPostLinkingToNewPostWithMistake(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "posts/n.md", taggedPost("2026-13-45", "New-N"))
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A [x]({%post:n%})"))
	writeTestFile(t, "posts/c.md", taggedPost("2026-01-03", "New-C"))
	requireErrorsContaining(t, regenerate(config, resLoader), "n.md: invalid date")
	requireFiles(t, []string{"deploy/post/n.html"}, false)
	requireTexts(t, "deploy/post/a.html", "Old-A")
	requireTexts(t, "deploy/index.html", "New-C", "Old-B", "Old-A")

	writeTestFile(t, "posts/n.md", taggedPost("2026-01-04", "Fixed-N"))
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireTexts(t, "deploy/post/a.html", "New-A")
	requireTexts(t, "deploy/index.html", "Fixed-N", "New-C", "Old-B", "New-A")
}

func TestSiteWaitsWithoutAGoodVersion(t *testing.T) {
	for name, test := range map[string]struct {
		breakSite, fixSite func(t *testing.T, config *appConfig)
		err                string
	}{
		"restart with a mistake": {
			func(t *testing.T, config *appConfig) {
				writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
				restartServer(*config)
			},
			func(t *testing.T, config *appConfig) {
				writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "Old-B"))
			},
			"b.md: invalid date",
		},
		"restart with a mistake in the home page": {
			func(t *testing.T, config *appConfig) {
				config.homePage = "h"
				writeTestFile(t, "pages/h.md", "New-H [x]({%post:gone%})")
				restartServer(*config)
			},
			func(t *testing.T, config *appConfig) { config.homePage = ""; writeTestFile(t, "pages/h.md", "Text") },
			`h.md: links to post "gone"`,
		},
		"missing home page": {
			func(t *testing.T, config *appConfig) { config.homePage = "home" },
			func(t *testing.T, config *appConfig) { config.homePage = "" },
			"home page not found",
		},
		"link to a post that was deleted by hand": {
			func(t *testing.T, config *appConfig) {
				writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "Old-A [x]({%post:gone%})"))
				writeTestFile(t, "posts/gone.md", taggedPost("2025-01-01", "Text"))
				requireErrorsContaining(t, regenerate(*config, getResourceLoader(*config)))
				deleteFile("posts/gone.md")
			},
			func(t *testing.T, config *appConfig) {
				writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "Old-A"))
			},
			`a.md: links to post "gone"`,
		},
		"two pages with the same meta collection": {
			func(t *testing.T, config *appConfig) {
				writeTestFile(t, "pages/m1.md", "---\nmeta-collection: M\n---\n\nText")
				writeTestFile(t, "pages/m2.md", "---\nmeta-collection: M\n---\n\nText")
			},
			func(t *testing.T, config *appConfig) { deleteFile("pages/m2.md") },
			"defined by multiple pages",
		},
	} {
		t.Run(name, func(t *testing.T) {
			config := versionsTestSite(t)
			test.breakSite(t, &config)
			before := siteSnapshot(t)
			writeTestFile(t, "posts/c.md", taggedPost("2026-01-03", "New-C"))
			for range 2 {
				requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), test.err)
				if !maps.Equal(before, siteSnapshot(t)) {
					t.Fatal("nothing must be written without a good version to show")
				}
			}
			test.fixSite(t, &config)
			requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
			requireTexts(t, "deploy/index.html", "New-C", "Old-B", "Old-A")
			requireTexts(t, "deploy/post/c.html", "New-C")
		})
	}
}

func TestMistakesAfterRestart(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "posts/n.md", taggedPost("2026-13-45", "New-N"))
	restartServer(config)
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	writeTestFile(t, "posts/c.md", taggedPost("2026-01-03", "New-C"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "b.md: invalid date", "n.md: invalid date")
	requireTexts(t, "deploy/index.html", "New-C", "Old-B", "Old-A")
	requireTexts(t, "deploy/post/b.html", "Old-B")
}

func TestMistakesAfterRestartWithAnotherOne(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	restartServer(config)
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "New-A"))
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "b.md: invalid date")
	requireTexts(t, "deploy/index.html", "Old-C", "Old-B", "New-A")
}

func TestDeletedPostDoesNotComeBack(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	for _, path := range []string{"posts/b.md", "deploy/post/b.html"} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	requireErrorsContaining(t, regenerate(config, resLoader))
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	requireErrorsContaining(t, regenerate(config, resLoader), "b.md: invalid date")
	requireFiles(t, []string{"deploy/post/b.html"}, false)
	requireTexts(t, "deploy/index.html", "Old-C", "Old-A")
}

func TestDeletedPostDoesNotComeBackAfterWaiting(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	restartServer(config)
	for _, path := range []string{"posts/b.md", "deploy/post/b.html"} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "a.md: invalid date")
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	writeTestFile(t, "posts/a.md", taggedPost("2026-01-01", "Fixed-A"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "b.md: invalid date")
	requireFiles(t, []string{"deploy/post/b.html"}, false)
	requireTexts(t, "deploy/index.html", "Old-C", "Fixed-A")
}

func TestOldVersionAfterDeploy(t *testing.T) {
	for id, lists := range map[string][]string{
		"b": {"Old-C", "New-B", "Old-A"},
		"n": {"New-N", "Old-C", "Old-B", "Old-A"},
	} {
		t.Run(id, func(t *testing.T) {
			config := versionsTestSite(t)
			date := map[string]string{"b": "2026-01-02", "n": "2026-01-04"}[id]
			writeTestFile(t, "posts/"+id+".md", taggedPost(date, "New-"+strings.ToUpper(id)))
			requireErrorsContaining(t, generateSite(config))
			writeTestFile(t, "posts/"+id+".md", taggedPost("2026-13-45", "Text"))
			writeTestFile(t, "pages/p.md", "New-P")
			requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), id+".md: invalid date")
			requireTexts(t, "deploy/post/"+id+".html", "New-"+strings.ToUpper(id))
			requireTexts(t, "deploy/index.html", lists...)
			requireTexts(t, "deploy/page/p.html", "New-P")
		})
	}
}

func TestPageOfOldVersionIsWrittenAgain(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	// b comes from the parser cache now
	requireErrorsContaining(t, regenerate(config, resLoader))
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	writeTestFile(t, "pages/p.md", "New-P [x]({%post:gone%})")
	// the watcher does this when a tool replaces the file by deleting it first
	deleteFile("deploy/post/b.html")
	deleteFile("deploy/page/p.html")
	requireErrorsContaining(t, regenerate(config, resLoader), "p.md: links to", "b.md: invalid date")
	requireTexts(t, "deploy/post/b.html", "Old-B")
	requireTexts(t, "deploy/page/p.html", "Old-P")
}

func TestLinksToContentThatWasLeftOut(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	metaPage := "---\nmeta-collection: Meta\n---\n\nText "
	writeTestFile(t, "pages/m.md", metaPage+"[x]({%post:gone%})")
	writeTestFile(t, "posts/n.md", "---\ndate: 2026-01-04\nmeta-collections:\n  - Meta\n---\n\nNew-N")
	requireErrorsContaining(t, regenerate(config, resLoader), "m.md: links to")
	writeTestFile(t, "pages/m.md", metaPage)
	requireErrorsContaining(t, regenerate(config, resLoader))
	for _, path := range []string{"deploy/index.html", "deploy/post/n.html"} {
		if !strings.Contains(readTestFile(t, path), "/page/m.html") {
			t.Errorf("%s: the link to the meta collection must be there once its page is fixed", path)
		}
	}
}

func TestPageChangedWhileTheSiteWaits(t *testing.T) {
	config := versionsTestSite(t)
	config.homePage = "home"
	writeTestFile(t, "pages/p.md", "New-P")
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "home page not found")
	config.homePage = ""
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	requireTexts(t, "deploy/page/p.html", "New-P")
}

// a is not shown by an update between the restart and its mistake: the site waits for b all the time
func TestMistakeMadeWhileTheSiteWaits(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))
	restartServer(config)
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "a.md: invalid date", "b.md: invalid date")
	writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "Fixed-B"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "a.md: invalid date")
	requireTexts(t, "deploy/index.html", "Old-C", "Fixed-B", "Old-A")
}

func TestFeedImageOfOldVersion(t *testing.T) {
	config := versionsTestSite(t)
	config.useThumbs = false
	writeTestFile(t, "deploy/media/post/b/1.jpg", "fake")
	writeTestFile(t, "deploy/media/post/b/2.jpg", "fake")
	writeTestFile(t, "posts/b.md", taggedPost("2026-01-02", "{media:2.jpg}"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "{media:1.jpg}"))
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "b.md: invalid date")
	if feed := readTestFile(t, "deploy/rss.xml"); !strings.Contains(feed, "/post/b/2.jpg") || strings.Contains(feed, "/post/b/1.jpg") {
		t.Error("the feed must have the image of the old version")
	}
}

func TestWarningsAreNotRepeated(t *testing.T) {
	config := newTestSite(t, map[string]string{"pages/p.md": "{collection:missing}", "posts/a.md": taggedPost("2026-01-01", "Text")})
	pages := parsePages(config, getResourceLoader(config), nil, false)
	posts, postFiles := parsePostFiles(config, getResourceLoader(config), nil, false)
	shownPages, _, _ := contentToShow(pages, posts, postFiles, config, false)
	if warnings := shownPages[0].Warnings; len(warnings) != 1 {
		t.Errorf("expected a single warning, got %q", warnings)
	}
}

func TestCollectionsOfOldVersion(t *testing.T) {
	item := func(date string, item string) string {
		return "---\ndate: " + date + "\ncollections:\n  Games:\n    - " + item + "\n---\n\nText"
	}
	config := newTestSite(t, map[string]string{
		"posts/a.md":                item("2026-01-01", "One"),
		"posts/b.md":                item("2026-01-02", "One: [1.jpg, missing.jpg]"),
		"deploy/media/post/a/1.jpg": "fake",
	})
	config.useThumbs = false
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	writeTestFile(t, "posts/b.md", item("2026-13-45", "Two"))
	for range 2 {
		requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), "b.md: invalid date")
		requireFiles(t, []string{"deploy/collections/games/one/index.html"}, true)
		requireFiles(t, []string{"deploy/collections/games/two/index.html"}, false)
		if !strings.Contains(readTestFile(t, "deploy/collections/games/index.html"), "/media/post/a/1.jpg") {
			t.Error("the old version must still have the image of the related post")
		}
		if warnings := goodPosts["b"].Warnings; len(warnings) > 0 {
			t.Errorf("warnings about other files must not pile up, got %q", warnings)
		}
	}
}
