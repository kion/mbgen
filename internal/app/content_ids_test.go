package app

import (
	"os"
	"strings"
	"testing"
)

func TestValidIdFor(t *testing.T) {
	for id, expected := range map[string]string{
		"my.idea":     "my-idea",
		"my..idea":    "my_idea",
		"my idea":     "my-idea",
		"a. b":        "a_b",
		"a.b...c":     "a-b_c",
		"a-.b":        "a--b",
		"idea!":       "idea-",
		"idée":        "id-e",
		"идея-2":      "_-2",
		"my-idea_2":   "my-idea_2",
		"My_Idea-02!": "My_Idea-02-",
	} {
		if validId := validIdFor(id); validId != expected {
			t.Errorf("%q: expected %q, got %q", id, expected, validId)
		}
	}
}

func TestInvalidIdIsContentError(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/a..b.md":      "Text",
		"pages/valid-1.md":   "Text",
		"posts/my idea.md":   "---\ndate: 2026-01-01\n---\n\nText",
		"posts/Valid_2.md":   "---\ndate: 2026-01-01\n---\n\nText",
		"deploy/index.html":  "last good version",
		"deploy/post/x.html": "last good version",
	})
	config.homePage = ""
	errs := generateSite(config)
	requireErrorsContaining(t, errs, `pages/a..b.md: invalid ID "a..b"`, `posts/my idea.md: invalid ID "my idea"`)
	if len(errs) != 2 {
		t.Errorf("expected 2 errors, got %q", errs)
	}
	if !strings.Contains(errs[0], "mbgen inspect --fix") {
		t.Errorf("the error must say how to fix it, got %q", errs[0])
	}
}

func TestInspectFixRenamesFilesWithInvalidIds(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"config.yml":       "siteName: a.b # my.idea\nhomePage: \"start..page\" # the first page\ntheme: x\n",
		"posts/my.idea.md": "---\r\ndate: 2026-01-01\r\n---\r\n\r\nSelf: [a](/post/my.idea.html#part), ![b](/media/post/my.idea/1.jpg)\r\n",
		"posts/other.md": "---\ndate: 2026-01-02\n---\n\n" +
			"[a](/post/my.idea.html) [b]({% Post : my.idea %}) [c](https://example.com/post/my.idea.html) /post/my.idea.html\n" +
			"[d](/page/start..page.html) [e](</post/my new idea.html>) [f](/post/my%20new%20idea.html)\n\n" +
			"[r]: /post/my.idea.html\n",
		"posts/untouched.md": "---\ndate: 2026-01-03\n---\n\n" +
			"my.idea /post/my.idea.2.html /post/myxidea.html /page/my.idea.html /post/my.idea.htmlx {% page: my.idea %} " +
			"https://example.org/post/my.idea.html https://example.org/media/post/my.idea/1.jpg https://пример.рф/post/my.idea.html\n",
		"posts/my new idea.md":                "---\ndate: 2026-01-04\n---\n\nText",
		"pages/start..page.md":                "Text",
		"include/x/menu.html":                 `<a href="/post/my.idea.html">a</a><a href='/page/start..page.html'>b</a>`,
		"deploy/media/post/my.idea/1.mp4":     "fake",
		"deploy/media/page/start..page/2.mp4": "fake",
		"deploy/post/my.idea.html":            "old page",
		"deploy/page/start..page.html":        "old page",
	})
	config.siteBaseURL = "https://example.com"
	config.homePage = "start..page"
	untouched := readTestFile(t, "posts/untouched.md")

	_inspect(config, commandInspectOptionFix)

	requireFiles(t, []string{
		"posts/my-idea.md", "posts/my-new-idea.md", "pages/start_page.md",
		"deploy/media/post/my-idea/1.mp4", "deploy/media/page/start_page/2.mp4",
	}, true)
	requireFiles(t, []string{
		"posts/my.idea.md", "posts/my new idea.md", "pages/start..page.md",
		"deploy/media/post/my.idea/1.mp4", "deploy/media/page/start..page/2.mp4",
		"deploy/post/my.idea.html", "deploy/page/start..page.html",
	}, false)
	for path, expected := range map[string]string{
		"config.yml":       "siteName: a.b # my.idea\nhomePage: \"start_page\" # the first page\ntheme: x\n",
		"posts/my-idea.md": "---\r\ndate: 2026-01-01\r\n---\r\n\r\nSelf: [a](/post/my-idea.html#part), ![b](/media/post/my-idea/1.jpg)\r\n",
		"posts/other.md": "---\ndate: 2026-01-02\n---\n\n" +
			"[a](/post/my-idea.html) [b]({% Post : my-idea %}) [c](https://example.com/post/my-idea.html) /post/my-idea.html\n" +
			"[d](/page/start_page.html) [e](</post/my-new-idea.html>) [f](/post/my-new-idea.html)\n\n" +
			"[r]: /post/my-idea.html\n",
		"posts/untouched.md":  untouched,
		"include/x/menu.html": `<a href="/post/my-idea.html">a</a><a href='/page/start_page.html'>b</a>`,
	} {
		if content := readTestFile(t, path); content != expected {
			t.Errorf("%s:\nexpected %q\ngot      %q", path, expected, content)
		}
	}
	config.homePage = "start_page"
	if errs := generateSite(config); len(errs) > 0 {
		t.Errorf("the site must be generated after the fix, got %q", errs)
	}
}

func TestInspectFixLeavesFileThatCannotBeRenamed(t *testing.T) {
	post := "---\ndate: 2026-01-01\n---\n\n[a](/post/taken.id.html)"
	files := map[string]string{
		"posts/taken.id.md":                   post,
		"posts/taken-id.md":                   post,
		"posts/taken.media.md":                post,
		"deploy/media/post/taken.media/1.mp4": "fake",
		"deploy/media/post/taken-media/2.mp4": "fake",
		"posts/план.md":                       post,
		"posts/same.id.md":                    post,
		"posts/same id.md":                    post,
	}
	config := newTestSite(t, files)

	_inspect(config, commandInspectOptionFix)

	requireFiles(t, []string{
		"posts/taken.id.md", "posts/taken-id.md", "posts/taken.media.md", "posts/план.md", "posts/same-id.md",
		"deploy/media/post/taken.media/1.mp4", "deploy/media/post/taken-media/2.mp4",
	}, true)
	requireFiles(t, []string{"deploy/media/post/taken-media/1.mp4", "posts/_.md"}, false)
	entries, err := os.ReadDir("posts")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 {
		t.Errorf("no post must be overwritten, got %v", entries)
	}
	if content := readTestFile(t, "posts/taken-id.md"); content != post {
		t.Errorf("references to a file that is not renamed must stay, got %q", content)
	}
}
