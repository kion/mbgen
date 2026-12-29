package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/civil"
)

func requireErrorsContaining(t *testing.T, errs []string, expected ...string) {
	t.Helper()
	if len(errs) != len(expected) {
		t.Fatalf("expected %d errors, got %d: %q", len(expected), len(errs), errs)
	}
	for i, e := range expected {
		if !strings.Contains(errs[i], e) {
			t.Errorf("error %d: expected it to contain %q, got %q", i, e, errs[i])
		}
	}
}

func TestParsePostReportsContentMistakes(t *testing.T) {
	tests := []struct{ name, frontmatter, body, expected string }{
		{"invalid date", "date: 2026-13-45", "Body", `invalid date "2026-13-45"`},
		{"invalid time", "date: 2026-01-02\ntime: 25:99", "Body", `invalid time "25:99"`},
		{"single tag instead of a list", "tags: TagA", "Body", "tags: expected a list"},
		{"tag that YAML does not read as text", "tags:\n  - yes", "Body", "wrap it in quotes"},
		{"media property without a value", "title: T", "{media(x)}", `malformed property "x" in {media} directive`},
		{"wrap directive property without a value", "title: T", "{with-media(x)} text {/}", `malformed property "x" in {with-media} directive`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("a content mistake must not panic: %v", r)
				}
			}()
			p := parsePost("sample", "---\n"+tt.frontmatter+"\n---\n\n"+tt.body, defaultConfig(), testResLoader())
			requireErrorsContaining(t, p.Errors, tt.expected)
		})
	}
}

func TestMissingMediaFileStopsGenerating(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\n---\n\n{media:1.jpg}",
		"pages/p.md": "{media:gone*}",
	})
	requireErrorsContaining(t, generateSite(config), filepath.Join("posts", "a.md")+`: no media file matches "1.jpg" in {media} directive`)
	if fileExists("deploy/post/a.html") {
		t.Error("nothing must be generated")
	}

	writeTestFile(t, "deploy/media/post/a/1.jpg", "fake")
	requireErrorsContaining(t, generateSite(config))
	verifyStringContains(readTestFile(t, "deploy/post/a.html"), `"/media/post/a/1.jpg"`, t)
}

func TestParsePageReportsMalformedDirectiveProperty(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("a content mistake must not panic: %v", r)
		}
	}()
	p := parsePage("sample", "{cols} {col} {media(x)} {/} {//}", defaultConfig(), testResLoader())
	requireErrorsContaining(t, p.Errors, `malformed property "x" in {media} directive`)
}

func TestContentErrorsListsEveryMistakeWithItsFile(t *testing.T) {
	config := defaultConfig()
	config.homePage = "missing-home"
	config.generateFeeds = []string{feedFormatRSS}
	pages := []page{
		{Id: "page-a", MetaCollection: "Trips", CollectionRefs: []string{"games"}, Errors: []string{"page mistake"}},
		{Id: "page-b", MetaCollection: "Trips", CollectionRefs: []string{"games"}},
	}
	posts := []post{
		{Id: "post-b", Collections: []postCollectionRef{{Collection: "Games", Item: "One"}}},
		{Id: "post-a", Date: civil.Date{Year: 2026, Month: 1, Day: 1}, Errors: []string{"mistake 1", "mistake 2"}},
	}

	requireErrorsContaining(t, contentErrors(pages, posts, config),
		filepath.Join("pages", "page-a.md")+": page mistake",
		filepath.Join("posts", "post-a.md")+": mistake 1",
		filepath.Join("posts", "post-a.md")+": mistake 2",
		filepath.Join("posts", "post-b.md")+": missing date",
		`"trips" is defined by multiple pages`,
		"home page not found: 'missing-home'",
	)
}

func TestContentErrorsAllowsDatelessPostsOutsideOfFeeds(t *testing.T) {
	config := defaultConfig()
	dated := post{Id: "dated", Date: civil.Date{Year: 2026, Month: 1, Day: 1}}
	posts := []post{dated, {Id: "dateless"}, dated}

	requireErrorsContaining(t, contentErrors(nil, posts, config))

	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	requireErrorsContaining(t, contentErrors(nil, posts, config))
	config.feedPostCnt = 2
	requireErrorsContaining(t, contentErrors(nil, posts, config), "missing date")
}

// Drafts are in no feed, so they neither need a date, nor do they take the place of a published post.
func TestMissingDateNextToDrafts(t *testing.T) {
	for undated, isMistake := range map[string]bool{
		"draft-1": false, "draft-2": false, "draft-3": false,
		"newest": true, "other": false, "oldest": true,
	} {
		for _, order := range []string{sortOrderDesc, sortOrderAsc} {
			var posts []post
			for _, id := range []string{"draft-1", "newest", "draft-2", "other", "oldest", "draft-3"} {
				p := post{Id: id, Date: civil.Date{Year: 2026, Month: 1, Day: 1}, draft: strings.HasPrefix(id, "draft-")}
				if id == undated {
					p.Date = civil.Date{}
				}
				posts = append(posts, p)
			}
			if order == sortOrderAsc {
				slices.Reverse(posts)
			}
			config := defaultConfig()
			config.generateFeeds = []string{feedFormatRSS}
			config.feedPostCnt = 1
			config.sortPostsOrder = order
			var expected []string
			if isMistake {
				expected = []string{undated + ".md: " + errPostDateMissing}
			}
			requireErrorsContaining(t, formatFileErrors(fileErrors(nil, posts, config)), expected...)
		}
	}
}

func TestExistingContentErrorsAreShownWhenServerStarts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/bad.md":  "---\ndate: 2026-13-45\n---\n\nBad",
		"posts/good.md": "---\ndate: 2026-01-01\n---\n\nGood",
	})
	resLoader := getResourceLoader(config)

	initServedSite(config, resLoader)

	requireErrorsContaining(t, currentContentErrors(), filepath.Join("posts", "bad.md")+": invalid date")
	requireFiles(t, []string{"deploy/post/good.html"}, true)
	requireFiles(t, []string{"deploy/post/bad.html"}, false)

	writeTestFile(t, "posts/bad.md", "---\ndate: 2026-01-02\n---\n\nFixed")
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireErrorsContaining(t, currentContentErrors())
	requireFiles(t, []string{"deploy/post/bad.html", "deploy/post/good.html"}, true)
}

func TestMissingDateOfPostsInFeedsInAscendingOrder(t *testing.T) {
	for undated, errs := range map[string][]string{
		"p2": nil,
		"p4": {"p4.md: " + errPostDateMissing},
		"p5": {"p5.md: " + errPostDateMissing},
		// the oldest post defines when the feed was created
		"p1": {"p1.md: " + errPostDateMissing},
	} {
		t.Run(undated, func(t *testing.T) {
			files := make(map[string]string)
			for _, id := range []string{"p1", "p2", "p3", "p4", "p5"} {
				files["posts/"+id+".md"] = "---\ndate: 2026-01-0" + id[1:] + "\n---\n\nText"
			}
			files["posts/"+undated+".md"] = "Text"
			config := newTestSite(t, files)
			config.siteBaseURL = "https://example.com"
			config.generateFeeds = []string{feedFormatJSON}
			config.feedPostCnt = 2
			config.sortPostsOrder = sortOrderAsc
			requireErrorsContaining(t, generateSite(config), errs...)
		})
	}
}
