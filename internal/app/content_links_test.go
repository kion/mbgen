package app

import (
	"net/http"
	"os"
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
		"http":               {"[x](http://example.com/post/gone.html#part)", []string{`post "gone"`}},
		"without protocol":   {"[x](//example.com/post/gone.html)", []string{`post "gone"`}},
		"domain in capitals": {"[x](https://Example.COM/post/gone.html)", []string{`post "gone"`}},
		"relative":           {"[x](../post/gone.html) [y](./../page/gone.html#part)", []string{`page "gone"`, `post "gone"`}},
		"next to this one":   {"[x](gone.html) [y](./gone-2.html?a=b)", []string{`post "gone"`, `post "gone-2"`}},
		"from the home page": {"[x](post/gone.html) [y](./page/gone.html)", []string{`page "gone"`, `post "gone"`}},
		"formatted text":     {"[**x** and _y_](/post/gone.html)", []string{`post "gone"`}},
		"image as link":      {"[![x](/res/x.png)]({%post:gone%})", []string{`post "gone"`}},
		"inside a directive": {"{with-media:1}[x]({%post:gone%}){/}", []string{`post "gone"`}},
		"in a column":        {"{cols}{col}[x]({%post:gone%}){/}{col}y{/}{//}", []string{`post "gone"`}},
		"several times":      {"[x]({%post:gone%}) [y](/post/gone.html#part)", []string{`post "gone"`}},
		"different case":     {"[x](/post/B.html)", []string{`post "B"`}},
		"post is not a page": {"[x]({%page:b%})", []string{`page "b"`}},

		"existing":            {"[x]({%post:b%}) [y](/post/b.html#part) [z]({%page:p%}) [w](https://example.com/page/p.html)", nil},
		"existing, relative":  {"[x](../post/b.html) [y](b.html#part) [z](../page/p.html) [w](page/p.html) [v](http://example.com/post/b.html)", nil},
		"itself":              {"[x]({%post:a%}) [y](a.html) [z](#part) [w](?a=b)", nil},
		"another site":        {"[x](https://example.org/post/gone.html) [y](//example.org/post/gone.html) [z](http://example.community/post/gone.html)", nil},
		"another protocol":    {"[x](ftp://example.com/post/gone.html) [y](mailto:post/gone.html)", nil},
		"other addresses":     {"[x](/posts/2.html) [y](/tags/gone/) [w](/res/post/gone.html) [v](/) [u](../res/gone.html) [t](gone.pdf) [s](post/more/gone.html)", nil},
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
	config := newTestSite(t, map[string]string{"pages/p.md": "[x]({%post:gone%}) [y]({%page:p%})", "pages/q.md": "[x](p.html) [y](gone.html)"})
	requireErrorsContaining(t, generateSite(config), `pages/p.md: links to post "gone", which doesn't exist`, `pages/q.md: links to page "gone", which doesn't exist`)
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
		"http":            {"[x](http://example.com/page/about.html#part)", `<a href="http://example.com/#part">x</a>`},
		"relative":        {"[x](../page/about.html)", `<a href="/">x</a>`},
		"relative part":   {"[x](./page/about.html?a=b#part)", `<a href="/?a=b#part">x</a>`},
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
		"pattern":              {"{media:../b/*}", []string{ofPost}},
		"wrapping directive":   {"{with-media:../b/1.jpg}text{/}", []string{ofPost}},
		"thumbnail":            {"![x](/media/post/b/1.jpg_480_thumb.jpg)", []string{ofPost}},
		"several times":        {"![x](/media/post/b/1.jpg) {media:../b/1.jpg}", []string{ofPost}},
		"backslashes":          {`![x](/media/post/a\\..\\b\\1.jpg)`, []string{ofPost}},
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

func TestLinksToDraftsAreErrors(t *testing.T) {
	draftLinkError := `posts/a.md: links to post "d", which is a draft`
	for link, expected := range map[string][]string{
		"[x]({%post:d%})":                             {draftLinkError},
		"[x](/post/d.html)":                           {draftLinkError},
		"[x](/post/d.html#part)":                      {draftLinkError},
		"[x](https://example.com/post/d.html)":        {draftLinkError},
		"[x](http://example.com/post/d.html)":         {draftLinkError},
		"[x](../post/d.html)":                         {draftLinkError},
		"[x](d.html#part)":                            {draftLinkError},
		"![x](http://example.com/media/post/d/1.jpg)": {`posts/a.md: uses "/media/post/d/1.jpg", which belongs to post "d"`},
		"{col}[x]({%post:d%}){/}":                     {draftLinkError},
		"![x](/media/post/d/1.jpg)":                   {`posts/a.md: uses "/media/post/d/1.jpg", which belongs to post "d"`},
		"`{%post:d%}`":                                nil,
		"/post/d.html":                                nil,
		"[x](/post/d-2.html)":                         nil,
		"[x](https://example.org/post/d.html)":        nil,
		"[x]({%page:d%})":                             {`posts/a.md: links to page "d", which doesn't exist`},
		"[x]({%post:gone%}), [x]({%post:d%})":         {draftLinkError, `posts/a.md: links to post "gone", which doesn't exist`},
		"[x](/post/d.html), [y](/post/d.html#d2)":     {draftLinkError},
	} {
		t.Run(link, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                "Text " + link,
				"posts/d-2.md":              "Published",
				"drafts/posts/d.md":         "Draft",
				"drafts/media/post/d/1.jpg": "",
			})
			config.siteBaseURL = "https://example.com"
			requireErrorsContaining(t, generateSite(config), expected...)
		})
	}
}

func TestLinksToDraftsInIncludes(t *testing.T) {
	for _, link := range []string{
		`<a href="{%page:p%}">`, `<a href="{% page: p %}">`, `<a href="/page/p.html">`, `<a href="/page/p.html#part">`,
		`<a href="https://example.com/page/p.html">`, `<a href="http://example.com/page/p.html">`, `<a href="//Example.com/page/p.html">`,
		`<a href="../page/p.html">`, `<a href='page/p.html'>`, `<img src="../media/page/p/1.jpg">`, `<img src="/media/page/p/1.jpg">`, `<!-- x --><a href="/page/p.html"><!-- y -->`,
	} {
		for path, isError := range map[string]bool{
			"include/header.html":                    true,
			"include/pretty-dark/header.html":        true,
			"include/page-head--other.html":          true,
			"include/page-head--p.html":              false,
			"include/pretty-dark/page-head--p.html":  false,
			"include/page-head--draft.html":          false,
			"include/page-head--gone.html":           false,
			"include/another-theme/header.html":      false,
			"include/header.txt":                     false,
			"include/pretty-dark/backup/header.html": false,
		} {
			t.Run(path+" "+link, func(t *testing.T) {
				config := newTestSite(t, map[string]string{
					"pages/other.md":        "Published",
					"drafts/pages/p.md":     "Draft",
					"drafts/pages/draft.md": "Draft",
					path:                    link,
				})
				config.siteBaseURL = "https://example.com"
				var expected []string
				if isError {
					expected = []string{path + `: links to page "p", which is a draft`}
				}
				requireErrorsContaining(t, generateSite(config), expected...)
				requireErrorsContaining(t, regenerate(config, getResourceLoader(config)), expected...)
				requireFiles(t, []string{"deploy/page/other.html"}, !isError)
			})
		}
	}
}

func TestOtherLinksInIncludes(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/other.md":    "Published",
		"drafts/pages/p.md": "Draft",
		"include/header.html": `<a href="/page/missing.html"><a href="/page/other.html"><a href="/page/p-2.html"><a href="/post/p.html">` +
			`<a href="https://example.org/page/p.html"> <a href="/more/page/p.html"> <a href="../more/page/p.html"> <a href="my-page/p.html"> page/p`,
	})
	requireErrorsContaining(t, generateSite(config))
}

func TestCommentedOutLinks(t *testing.T) {
	const comment = "<!-- <a href=\"/page/p.html\">P</a>\n<img src=\"/media/page/p/1.jpg\"> <a href=\"/post/gone.html\">G</a> <a href=\"/tags/gone/\">T</a> -->"
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "Text\n\n" + comment + "\n\nText", "pages/other.md": "Published", "drafts/pages/p.md": "Draft", "include/header.html": comment,
	})
	output := captureOutput(t, func() { requireErrorsContaining(t, generateSite(config)) })
	if strings.Contains(output, "links to pages that don't exist") {
		t.Errorf("must not be a warning either:\n%s", output)
	}
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=page&id=p&newId=new", ""), http.StatusOK, "")
	for _, path := range []string{"posts/a.md", "include/header.html"} {
		if text := readTestFile(t, path); !strings.Contains(text, `<a href="/page/new.html">`) {
			t.Errorf("the ID is updated in comments as well, got:\n%s", text)
		}
	}
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-unpublish?type=page&id=new", ""), http.StatusNoContent, "")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=page&id=new", ""), http.StatusNoContent, "")
}

// Emacs creates such a link while a file has changes that aren't saved yet.
func TestIncludesThatCannotBeRead(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text", "include/header.html": "header",
	})
	if err := os.Symlink("user@host.1234", "include/.#header.html"); err != nil {
		t.Skip(err)
	}
	requireErrorsContaining(t, generateSite(config))
	initServedSite(config, getResourceLoader(config))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=post&id=d&newId=e", ""), http.StatusOK, "")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-unpublish?type=post&id=e", ""), http.StatusNoContent, "")
	writeTestFile(t, "include/header.html", `<a href="/post/e.html">`)
	requireErrorsContaining(t, generateSite(config), `post "e"`)
}

func TestLinksToHomePageNextToThisOne(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/about.md": "Text", "pages/other.md": "[x](about.html#part)", "posts/about.md": datePrefix + "Text", "posts/a.md": datePrefix + "[x](about.html)",
	})
	config.homePage = "about"
	requireErrorsContaining(t, generateSite(config))
	for path, expected := range map[string]string{
		"deploy/page/other.html": `<a href="/#part">x</a>`, "deploy/post/a.html": `<a href="about.html">x</a>`,
	} {
		if content := readTestFile(t, path); !strings.Contains(content, expected) {
			t.Errorf("%s: expected %s in:\n%s", path, expected, content)
		}
	}
}

func TestSitePath(t *testing.T) {
	for href, expected := range map[string]string{
		"https://example.com/blog/post/a.html?b=c#d": "/post/a.html",
		"http://EXAMPLE.com/blog/post/a.html":        "/post/a.html",
		"//example.com/blog/post/a%20b.html":         "/post/a b.html",
		"https://example.com/blogs/post/a.html":      "",
		"https://example.com/post/a.html":            "",
		"https://example.com/blog":                   "",
		"https://example.com:8080/blog/post/a.html":  "",
		"https://example.org/blog/post/a.html":       "",
		"ftp://example.com/blog/post/a.html":         "",
		"mailto:a@example.com":                       "",
		"/post/a.html":                               "/post/a.html",
		"../post/a.html#b":                           "../post/a.html",
		"#a":                                         "",
	} {
		if path := sitePath(href, "https://example.com/blog/"); path != expected {
			t.Errorf("%s: expected %q, got %q", href, expected, path)
		}
	}
	if path := sitePath("https://example.com/post/a.html", ""); path != "" {
		t.Errorf("the address of the site isn't known, got %q", path)
	}
}
