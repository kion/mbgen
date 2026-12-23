package app

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLinksToMissingContent(t *testing.T) {
	for name, test := range map[string]struct {
		body     string
		expected []string
	}{
		"directives":         {"[x]({%post:gone%}) [y]({%page: gone %})", []string{`page "gone"`, `post "gone"`}},
		"written out":        {"[x](/post/gone.html) [y](/page/gone.html \"title\")", []string{`page "gone"`, `post "gone"`}},
		"part and query":     {"[x](/post/gone.html#part) [y](/page/gone.html?a=b)", []string{`page "gone"`, `post "gone"`}},
		"full address":       {"[x](https://example.com/post/gone.html)", []string{`post "gone"`}},
		"formatted text":     {"[**x** and _y_](/post/gone.html)", []string{`post "gone"`}},
		"image as link":      {"[![x](/res/x.png)]({%post:gone%})", []string{`post "gone"`}},
		"inside a directive": {"{with-media:1}[x]({%post:gone%}){/}", []string{`post "gone"`}},
		"in a column":        {"{cols}{col}[x]({%post:gone%}){/}{col}y{/}{//}", []string{`post "gone"`}},
		"several times":      {"[x]({%post:gone%}) [y](/post/gone.html#part)", []string{`post "gone"`}},
		"different case":     {"[x](/post/B.html)", []string{`post "B"`}},
		"post is not a page": {"[x]({%page:b%})", []string{`page "b"`}},

		"existing":            {"[x]({%post:b%}) [y](/post/b.html#part) [z]({%page:p%}) [w](https://example.com/page/p.html)", nil},
		"itself":              {"[x]({%post:a%})", nil},
		"another site":        {"[x](https://example.org/post/gone.html) [y](//example.org/post/gone.html)", nil},
		"other addresses":     {"[x](/posts/2.html) [y](/tags/gone/) [w](/res/post/gone.html) [v](/)", nil},
		"in code":             {"`[x]({%post:gone%})`\n\n```\n[x](/post/gone.html)\n```", nil},
		"address, not a link": {"{%post:gone%}", nil},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md": "---\ndate: 2026-01-01\n---\n\n" + test.body,
				"posts/b.md": "---\ndate: 2026-01-02\n---\n\nText",
				"pages/p.md": "Text",
			})
			config.siteBaseURL = "https://example.com"
			var expected []string
			for _, target := range test.expected {
				expected = append(expected, "posts/a.md: links to "+target+", which doesn't exist")
			}
			requireErrorsContaining(t, generateSite(config), expected...)
		})
	}
}

func TestPagesLinkingToMissingContent(t *testing.T) {
	config := newTestSite(t, map[string]string{"pages/p.md": "[x]({%post:gone%}) [y]({%page:p%})"})
	requireErrorsContaining(t, generateSite(config), `pages/p.md: links to post "gone", which doesn't exist`)
}

func TestLinksToContentThatIsDeletedAndRestored(t *testing.T) {
	linked := "---\ndate: 2026-01-02\n---\n\nText"
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\n---\n\n[x]({%post:b%})",
		"posts/b.md": linked,
	})
	resLoader := getResourceLoader(config)
	requireErrorsContaining(t, regenerate(config, resLoader))
	deleteFile("posts/b.md")
	requireErrorsContaining(t, regenerate(config, resLoader), `posts/a.md: links to post "b", which doesn't exist`)
	writeTestFile(t, "posts/b.md", linked)
	requireErrorsContaining(t, regenerate(config, resLoader))
}

func TestAdminDeleteIsRefusedWhileOthersLinkToIt(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                "---\ndate: 2026-01-01\ntitle: First post\n---\n\n[x]({%post:b%}) [y]({%page:p%})",
		"posts/b.md":                "---\ndate: 2026-01-02\n---\n\n[itself]({%post:b%})",
		"pages/p.md":                "[x](/post/b.html#part)",
		"deploy/media/post/b/1.mp4": "fake",
	})
	requireErrorsContaining(t, generateSite(config))
	files := []string{"posts/b.md", "deploy/post/b.html", "deploy/media/post/b/1.mp4", "pages/p.md", "deploy/page/p.html"}

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=b", ""),
		http.StatusConflict, `[{"title":"pages/p.md","url":"/page/p.html"},{"title":"First post","url":"/post/a.html"}]`)
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=page&id=p", ""),
		http.StatusConflict, `[{"title":"First post","url":"/post/a.html"}]`)
	requireFiles(t, files, true)

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=a", ""), http.StatusNoContent, "")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=page&id=p", ""), http.StatusNoContent, "")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=b", ""), http.StatusNoContent, "")
	requireFiles(t, files, false)
}

func TestAdminDeleteOfPostWithBrokenLink(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\n---\n\n[x]({%post:gone%})",
		"posts/b.md": "---\ndate: 2026-01-02\n---\n\nText",
	})
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=a", ""), http.StatusNoContent, "")
	requireFiles(t, []string{"posts/a.md"}, false)
}

func TestAdminCreateOfContentThatIsLinkedAlready(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\n[x]({%post:b%})"})
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&id=b", ""), http.StatusCreated, "")
	requireFiles(t, []string{"deploy/post/a.html", "deploy/post/b.html"}, true)
}

func TestLinksToHomePage(t *testing.T) {
	for name, test := range map[string]struct{ body, expected string }{
		"directive":       {"[x]({%page:about%})", `<a href="/">x</a>`},
		"written out":     {"[x](/page/about.html)", `<a href="/">x</a>`},
		"part":            {"[x]({%page:about%}#part)", `<a href="/#part">x</a>`},
		"full address":    {"[x](https://example.com/page/about.html)", `<a href="https://example.com/">x</a>`},
		"title":           {"[x]({%page:about%} \"see /page/about.html\")", `<a href="/" title="see /page/about.html">x</a>`},
		"other page":      {"[x]({%page:about-us%})", `<a href="/page/about-us.html">x</a>`},
		"post, same ID":   {"[x]({%post:about%})", `<a href="/post/about.html">x</a>`},
		"another site":    {"[x](https://example.org/page/about.html)", `<a href="https://example.org/page/about.html">x</a>`},
		"example in code": {"`[x](/page/about.html)`", `<code>[x](/page/about.html)</code>`},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":        "---\ndate: 2026-01-01\n---\n\n" + test.body,
				"posts/about.md":    "---\ndate: 2026-01-02\n---\n\nText",
				"pages/about.md":    test.body,
				"pages/about-us.md": test.body,
			})
			config.siteBaseURL = "https://example.com"
			config.homePage = "about"
			resLoader := getResourceLoader(config)
			files := []string{"deploy/post/a.html", "deploy/posts/index.html", "deploy/index.html", "deploy/page/about-us.html"}
			requireLinks := func() {
				t.Helper()
				for _, file := range files {
					if content := readTestFile(t, file); !strings.Contains(content, test.expected) {
						t.Errorf("%s: expected %q, got %q", file, test.expected, content)
					}
				}
			}
			requireErrorsContaining(t, regenerate(config, resLoader))
			requireLinks()

			// posts that didn't change are taken from the cache, but the lists are written again
			writeTestFile(t, "posts/new.md", "---\ndate: 2026-01-03\n---\n\nText")
			requireErrorsContaining(t, regenerate(config, resLoader))
			requireLinks()
		})
	}
}

func TestLinksWithoutHomePageStayAsTheyAre(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":     "---\ndate: 2026-01-01\n---\n\n[x]({%page:about%})",
		"pages/about.md": "Text",
	})
	requireErrorsContaining(t, generateSite(config))
	if content := readTestFile(t, "deploy/post/a.html"); !strings.Contains(content, `<a href="/page/about.html">x</a>`) {
		t.Errorf("unexpected link in %q", content)
	}
}

func TestFeedLinksToHomePage(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":     "---\ndate: 2026-01-01\n---\n\nSee [x]({%page:about%}#part).",
		"pages/about.md": "Text",
	})
	config.siteBaseURL = "https://example.com"
	config.homePage = "about"
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 5
	requireErrorsContaining(t, generateSite(config))
	content := readTestFile(t, "deploy/rss.xml")
	if !strings.Contains(content, "https://example.com/#part") || strings.Contains(content, "/page/about.html") {
		t.Errorf("unexpected link in %q", content)
	}
}

func TestMenuLinksToHomePage(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":          "---\ndate: 2026-01-01\n---\n\nText",
		"pages/about.md":      "Text",
		"include/header.html": `<nav><a href="{%page:about%}">x</a> <a href="{%post:a%}">y</a></nav>`,
	})
	config.homePage = "about"
	requireErrorsContaining(t, generateSite(config))
	if content := readTestFile(t, "deploy/post/a.html"); !strings.Contains(content, `<nav><a href="/">x</a> <a href="/post/a.html">y</a></nav>`) {
		t.Errorf("unexpected menu in %q", content)
	}
}

func TestAdminDeleteOfHomePageIsRefusedWhileOthersLinkToIt(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":     "---\ndate: 2026-01-01\n---\n\n[x]({%page:about%})",
		"pages/about.md": "Text",
	})
	config.homePage = "about"
	requireErrorsContaining(t, generateSite(config))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=page&id=about", ""),
		http.StatusConflict, `[{"title":"posts/a.md","url":"/post/a.html"}]`)
	requireFiles(t, []string{"pages/about.md"}, true)
}

func TestAdminDeleteNamesTheHomePageThatLinksToIt(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":     "---\ndate: 2026-01-01\n---\n\nText",
		"pages/about.md": "---\ntitle: About\n---\n\n[x]({%post:a%})",
	})
	config.homePage = "about"
	requireErrorsContaining(t, generateSite(config))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=a", ""),
		http.StatusConflict, `[{"title":"About","url":"/"}]`)
}

func TestImagesOfOtherContent(t *testing.T) {
	const hint = " (files used in more than one place belong in deploy/media/shared/)"
	const ofPost = `uses "/media/post/b/1.jpg", which belongs to post "b"` + hint
	for name, test := range map[string]struct {
		body     string
		expected []string
	}{
		"image":                {"![x](/media/post/b/1.jpg)", []string{ofPost}},
		"link":                 {"[x](/media/post/b/1.jpg)", []string{ofPost}},
		"full address":         {"![x](https://example.com/media/post/b/1.jpg)", []string{ofPost}},
		"relative":             {"![x](../media/post/b/1.jpg)", []string{ofPost}},
		"relative to the home": {"![x](media/post/b/1.jpg)", []string{ofPost}},
		"through its own dir":  {"![x](/media/post/a/../b/1.jpg)", []string{ofPost}},
		"encoded":              {"![x](/media/post/a/%2e%2e/%62/1.jpg)", []string{ofPost}},
		"query":                {"![x](/media/post/b/1.jpg?x#y)", []string{ofPost}},
		"directive":            {"{media:../b/1.jpg}", []string{ofPost}},
		"without extension":    {"{media:../b/1}", []string{ofPost}},
		"wrapping directive":   {"{with-media:../b/1.jpg}text{/}", []string{ofPost}},
		"thumbnail":            {"![x](/media/post/b/1.jpg_480_thumb.jpg)", []string{ofPost}},
		"several times":        {"![x](/media/post/b/1.jpg) {media:../b/1.jpg}", []string{ofPost}},
		"backslashes":          {`{media:..\b\1.jpg}`, []string{ofPost}},
		"several files": {"![x](/media/post/b/1.jpg) ![y](/media/post/b/2.mp4)",
			[]string{ofPost, `uses "/media/post/b/2.mp4", which belongs to post "b"` + hint}},
		"missing post":      {"![x](/media/post/gone/1.jpg)", []string{`uses "/media/post/gone/1.jpg", which belongs to post "gone"` + hint}},
		"page":              {"![x](/media/page/p/1.jpg)", []string{`uses "/media/page/p/1.jpg", which belongs to page "p"` + hint}},
		"page with same ID": {"![x](/media/page/a/1.jpg)", []string{`uses "/media/page/a/1.jpg", which belongs to page "a"` + hint}},

		"own":           {"![x](/media/post/a/1.jpg) ![y](../media/post/a/1.jpg) {media}", nil},
		"shared":        {"{media:shared.jpg} ![x](/media/shared/shared.jpg) {media:../../shared/shared.jpg}", nil},
		"in code":       {"`![x](/media/post/b/1.jpg)`\n\n```\n<img src=\"/media/post/b/1.jpg\">\n```", nil},
		"just text":     {"/media/post/b/1.jpg", nil},
		"another site":  {"![x](https://example.org/media/post/b/1.jpg)", nil},
		"other address": {"![x](/res/media/post/b/1.jpg) [y](/media/postcards/b/1.jpg)", nil},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                     "---\ndate: 2026-01-01\n---\n\n" + test.body,
				"posts/b.md":                     "---\ndate: 2026-01-02\n---\n\nText",
				"pages/p.md":                     "Text",
				"deploy/media/post/a/1.jpg":      "fake",
				"deploy/media/post/b/1.jpg":      "fake",
				"deploy/media/shared/shared.jpg": "fake",
			})
			config.useThumbs = false
			config.siteBaseURL = "https://example.com"
			var expected []string
			for _, err := range test.expected {
				expected = append(expected, filepath.Join("posts", "a.md")+": "+err)
			}
			if errs := generateSite(config); !slices.Equal(errs, expected) {
				t.Errorf("expected %q, got %q", expected, errs)
			}
		})
	}
}

func TestThumbnailsOfOtherContentAreNotListedSeparately(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/p.md":                "{media:../../post/b/1.jpg}",
		"posts/b.md":                "---\ndate: 2026-01-02\n---\n\nText",
		"deploy/media/post/b/1.jpg": "fake",
		"deploy/media/post/b/1.jpg_480_thumb.jpg": "fake",
	})
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config), `pages/p.md: uses "/media/post/b/1.jpg", which belongs to post "b"`)
}

func TestImagesOfCollectionItems(t *testing.T) {
	for image, expected := range map[string][]string{
		"1.jpg":               nil,
		"../b/1.jpg":          {`posts/a.md: uses "/media/post/b/1.jpg", which belongs to post "b"`},
		"../b/1":              {`posts/a.md: uses "/media/post/b/1.jpg", which belongs to post "b"`},
		"../post/b/1.jpg":     {`posts/a.md: uses "/media/post/b/1.jpg", which belongs to post "b"`},
		"s.jpg":               nil,
		"../shared/s.jpg":     nil,
		"../../shared/s":      nil,
		"[1.jpg, ../b/1.jpg]": {`posts/a.md: uses "/media/post/b/1.jpg", which belongs to post "b"`},
	} {
		t.Run(image, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                "---\ndate: 2026-01-01\ncollections:\n  Games:\n    - One: " + image + "\n---\n\nText",
				"posts/b.md":                "---\ndate: 2026-01-02\ncollections:\n  Games:\n    - One: 1.jpg\n---\n\nText",
				"pages/p.md":                "{collection:games}",
				"deploy/media/post/b/1.jpg": "fake",
				"deploy/media/shared/s.jpg": "fake",
			})
			config.useThumbs = false
			requireErrorsContaining(t, generateSite(config), expected...)
		})
	}
}
