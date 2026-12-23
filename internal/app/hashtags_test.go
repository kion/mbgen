package app

import (
	"strings"
	"testing"
)

func renderedBody(t *testing.T, markdownText string) string {
	t.Helper()
	config := newTestSite(t, nil)
	return parsePost("a", "---\ndate: 2026-01-01\n---\n\n"+markdownText, config, getResourceLoader(config)).Body
}

func TestHashtagsAreLinked(t *testing.T) {
	for text, expected := range map[string]string{
		"#Tag":              `<p><a href="/tags/tag/">#Tag</a></p>`,
		"#Tag_One-2.":       `<p><a href="/tags/tag-one-2/">#Tag_One-2</a>.</p>`,
		"#Тег":              `<p><a href="/tags/%D1%82%D0%B5%D0%B3/">#Тег</a></p>`,
		"#one #two":         `<p><a href="/tags/one/">#one</a> <a href="/tags/two/">#two</a></p>`,
		"#one#two":          `<p><a href="/tags/one/">#one</a><a href="/tags/two/">#two</a></p>`,
		"(#tag)":            `<p>(<a href="/tags/tag/">#tag</a>)</p>`,
		"**#tag**":          `<p><strong><a href="/tags/tag/">#tag</a></strong></p>`,
		"## Title #tag":     `<h2>Title <a href="/tags/tag/">#tag</a></h2>`,
		"[x #tag]":          `<p>[x <a href="/tags/tag/">#tag</a>]</p>`,
		"[x](/page)#tag":    `<p><a href="/page">x</a><a href="/tags/tag/">#tag</a></p>`,
		"one\n#two\nthree":  "<p>one<br>\n<a href=\"/tags/two/\">#two</a><br>\nthree</p>",
		"R&#tag":            `<p>R&amp;<a href="/tags/tag/">#tag</a></p>`,
		"* item\n  - #tag ": "<ul>\n<li>item\n<ul>\n<li><a href=\"/tags/tag/\">#tag</a></li>\n</ul>\n</li>\n</ul>",
	} {
		if body := renderedBody(t, text); body != expected {
			t.Errorf("%q:\nexpected %s\ngot      %s", text, expected, body)
		}
	}
}

func TestHashThatIsNotHashtag(t *testing.T) {
	for text, expected := range map[string]string{
		"[a](https://example.com/x#part)":           `<p><a href="https://example.com/x#part">a</a></p>`,
		"[a](/post/x.html#part)":                    `<p><a href="/post/x.html#part">a</a></p>`,
		"[a]({% post: x %}#part)":                   `<p><a href="/post/x.html#part">a</a></p>`,
		"[a](#part)":                                `<p><a href="#part">a</a></p>`,
		"[a](/x \"No #1\")":                         `<p><a href="/x" title="No #1">a</a></p>`,
		"[a][r]\n\n[r]: https://example.com/x#part": `<p><a href="https://example.com/x#part">a</a></p>`,
		"https://example.com/x#part":                `<p><a href="https://example.com/x#part">https://example.com/x#part</a></p>`,
		"<https://example.com/x#part>":              `<p><a href="https://example.com/x#part">https://example.com/x#part</a></p>`,
		`"https://example.com/x#part"`:              `<p>&quot;https://example.com/x#part&quot;</p>`,
		"![photo #1](/x.jpg#part)":                  `<p><img src="/x.jpg#part" alt="photo #1"></p>`,
		"[Issue #12](https://example.com/12)":       `<p><a href="https://example.com/12">Issue #12</a></p>`,
		"[**#12**](https://example.com/12)":         `<p><a href="https://example.com/12"><strong>#12</strong></a></p>`,
		"[#Tag]({%tag%})":                           `<p><a href="/tags/tag/">#Tag</a></p>`,
		"[a]({%search:#foo%})":                      `<p><a href="/search.html?q=%23foo">a</a></p>`,
		"`#include`":                                `<p><code>#include</code></p>`,
		"```\n#include\n```":                        "<pre><code>#include\n</code></pre>",
		`\#tag`:                                     `<p>#tag</p>`,
		"It&#39;s &#x2014; ok":                      `<p>It's — ok</p>`,
		"# Title":                                   `<h1>Title</h1>`,
		"# 1 # 2":                                   `<h1>1 # 2</h1>`,
	} {
		if body := renderedBody(t, text); body != expected {
			t.Errorf("%q:\nexpected %s\ngot      %s", text, expected, body)
		}
	}
}

func TestHashInDirectives(t *testing.T) {
	config := newTestSite(t, map[string]string{"deploy/media/post/a/1.jpg": "fake"})
	config.useThumbs = false
	body := parsePost("a", "---\ndate: 2026-01-01\n---\n\n{media:1|1: Photo #1}\n\n{cols}{col}Left #left{/}{col}[a](/x#part){/}{//}",
		config, getResourceLoader(config)).Body
	for _, expected := range []string{"Photo #1", `<a href="/tags/left/">#left</a>`, `<a href="/x#part">a</a>`} {
		if !strings.Contains(body, expected) {
			t.Errorf("expected %q in:\n%s", expected, body)
		}
	}
}

func TestHashInFrontmatter(t *testing.T) {
	config := newTestSite(t, nil)
	p := parsePost("a", "---\ndate: 2026-01-01\ntitle: \"Top #5\"\n#mood: good\ntags:\n  - \"#A\"\n---\n\nText", config, getResourceLoader(config))
	if p.Title != "Top #5" || len(p.Tags) != 1 || p.Tags[0] != "#A" || p.Date.IsZero() {
		t.Errorf("the metadata must be taken as written, got title %q, tags %q, date %v", p.Title, p.Tags, p.Date)
	}
}

func TestFeedExcerptKeepsHashtagsAsText(t *testing.T) {
	config := newTestSite(t, nil)
	config.siteBaseURL = "https://example.com"
	p := parsePost("a", "---\ndate: 2026-01-01\n---\n\nAbout #tag and [this](https://example.org/x#part).", config, getResourceLoader(config))
	expected := `<p>About #tag and <a href="https://example.org/x#part">this</a>.</p>`
	if excerpt := buildFeedItemExcerpt(p, config); !strings.HasPrefix(excerpt, expected) {
		t.Errorf("expected %s, got %s", expected, excerpt)
	}
}
