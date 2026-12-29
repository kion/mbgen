package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const testPageTitle = "Test Page"
const testPageBody = "Test page body."
const testPostTitle = "Test Post"
const testPostBody = "Test post body."
const testEmbed1Type = Vimeo
const testEmbed1Code = "1234567890"
const testEmbed2Type = YouTube
const testEmbed2Code = "a_BcDeFgHiJ-x"
const testEmbed3Type = YouTube
const testEmbed3Code = "A_bCdEfGhIj-X"
const testEmbed1 = "http://vimeo.com/" + testEmbed1Code
const testEmbed2 = "http://youtu.be/" + testEmbed2Code
const testEmbed3 = "http://www.youtube.com/watch?v=" + testEmbed3Code
const testPageLinkPlaceholder = "{%page:sample-page-1%}"
const testPageLinkURI = "/page/sample-page-1" + contentFileExtension
const testPostLinkPlaceholder = "{%post:sample-post-1%}"
const testPostLinkURI = "/post/sample-post-1" + contentFileExtension
const testSearchLink1Placeholder = "{%search:term1 term2%}"
const testSearchLink1URI = "/search" + contentFileExtension + "?q=term1%20term2"
const testSearchLink2Placeholder = "{%search:term1+term2%}"
const testSearchLink2URI = "/search" + contentFileExtension + "?q=term1%2Bterm2"
const tag1 = "tag1"
const tag2 = "Tag2"
const tag3 = "TAG3"

const testTagAutoLinkText = "Multi Word Tag"
const testTagAutoLinkPlaceholder = "[" + testTagAutoLinkText + "]({%tag%})"
const testTagAutoLinkExpected = `href="/tags/multi-word-tag/">` + testTagAutoLinkText + `</a>`

const testTagExplicitPlaceholder = "{%tag:multi-word-tag%}"
const testTagExplicitURI = "/tags/multi-word-tag/"

const testTagMultiWordMetadata = "Multi Word Tag"
const testTagMultiWordNormalized = "multi-word-tag"

const pageContentTemplate = `---
title: %s
---

%s

{embed:%s}
{embed:%s}
{embed:%s}

[Page Link](%s)
[Post Link](%s)
[Search Link 1](%s)
[Search Link 2](%s)
%s
[Explicit Tag Link](%s)
`
const postContentTemplate = `---
title: %s
tags:
  - %s
  - %s
  - %s
---

%s

{embed:%s}
{embed:%s}
{embed:%s}

[Page Link](%s)
[Post Link](%s)
[Search Link 1](%s)
[Search Link 2](%s)
%s
[Explicit Tag Link](%s)
`

var testPageContent = fmt.Sprintf(pageContentTemplate,
	testPageTitle,
	testPageBody,
	testEmbed1,
	testEmbed2,
	testEmbed3,
	testPageLinkPlaceholder,
	testPostLinkPlaceholder,
	testSearchLink1Placeholder,
	testSearchLink2Placeholder,
	testTagAutoLinkPlaceholder,
	testTagExplicitPlaceholder,
)

var testPostContent = fmt.Sprintf(postContentTemplate,
	testPostTitle,
	tag1,
	tag2,
	tag3,
	testPostBody,
	testEmbed1,
	testEmbed2,
	testEmbed3,
	testPageLinkPlaceholder,
	testPostLinkPlaceholder,
	testSearchLink1Placeholder,
	testSearchLink2Placeholder,
	testTagAutoLinkPlaceholder,
	testTagExplicitPlaceholder,
)

func TestParser(t *testing.T) {
	expectedEmbeddedMedia := []embeddedMedia{
		{
			MediaType: testEmbed1Type,
			Code:      testEmbed1Code,
		},
		{
			MediaType: testEmbed2Type,
			Code:      testEmbed2Code,
		},
		{
			MediaType: testEmbed3Type,
			Code:      testEmbed3Code,
		},
	}

	expectedTags := []string{tag1, tag2, tag3}

	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	config := defaultConfig()

	page := parsePage("page", testPageContent, config, resLoader)
	verifyStringsEqual(page.Title, testPageTitle, t)
	verifyStringContains(page.Body, testPageBody, t)
	verifyEmbeddedMedia(page.Body, expectedEmbeddedMedia, t)
	verifyStringContains(page.Body, testPageLinkURI, t)
	verifyStringContains(page.Body, testPostLinkURI, t)
	verifyStringContains(page.Body, testSearchLink1URI, t)
	verifyStringContains(page.Body, testSearchLink2URI, t)
	verifyStringContains(page.Body, testTagAutoLinkExpected, t)
	verifyStringContains(page.Body, testTagExplicitURI, t)

	post := parsePost("post", testPostContent, config, resLoader)
	verifyStringsEqual(post.Title, testPostTitle, t)
	verifyStringContains(post.Body, testPostBody, t)
	verifyEmbeddedMedia(post.Body, expectedEmbeddedMedia, t)
	verifyStringContains(post.Body, testPageLinkURI, t)
	verifyStringContains(post.Body, testPostLinkURI, t)
	verifyStringContains(post.Body, testSearchLink1URI, t)
	verifyStringContains(post.Body, testSearchLink2URI, t)
	verifyStringContains(post.Body, testTagAutoLinkExpected, t)
	verifyStringContains(post.Body, testTagExplicitURI, t)
	verifyStringSlicesEqual(post.Tags, expectedTags, t)
}

func TestNormalizeURIString(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"tag1", "tag1"},
		{"Tag2", "tag2"},
		{"TAG3", "tag3"},
		{"Multi Word Tag", "multi-word-tag"},
		{"Sci-Fi", "sci-fi"},
		{"🚴 Multi Tag", "multi-tag"},
		{"TourDeZwift", "tourdezwift"},
	}
	for _, c := range cases {
		result := normalizeURIString(c.input)
		if result != c.expected {
			t.Errorf("normalizeURIString(%q) = %q, want %q", c.input, result, c.expected)
		}
	}
}

func TestMultiWordTagMetadata(t *testing.T) {
	postContent := `---
date: 2025-08-30
tags:
  - ` + testTagMultiWordMetadata + `
---

Post body.`

	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	config := defaultConfig()
	post := parsePost("test-post", postContent, config, resLoader)

	// verify tag is stored using its original frontmatter title (preserved as-is)
	if len(post.Tags) != 1 || post.Tags[0] != testTagMultiWordMetadata {
		t.Errorf("Expected tag %q, got %v", testTagMultiWordMetadata, post.Tags)
	}
	// verify the tag still normalizes to the expected URI
	if normalizeURIString(post.Tags[0]) != testTagMultiWordNormalized {
		t.Errorf("Expected normalized URI %q, got %q", testTagMultiWordNormalized, normalizeURIString(post.Tags[0]))
	}
}

func TestTagLinkRendering(t *testing.T) {
	postContent := `---
date: 2025-08-30
tags:
  - ExplicitTag
---

Post body with #HashTagAlpha and #HashTagBeta inline.`

	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	config := defaultConfig()
	post := parsePost("test-post", postContent, config, resLoader)

	// only the explicitly listed YAML metadata tag should be present (raw title preserved)
	if len(post.Tags) != 1 || post.Tags[0] != "ExplicitTag" {
		t.Errorf("Expected post.Tags = [ExplicitTag], got %v", post.Tags)
	}

	// hashtag links should be rendered in the body
	if !strings.Contains(post.Body, `href="/tags/hashtagalpha/"`) {
		t.Error("Body should contain rendered link for #HashTagAlpha")
	}
	if !strings.Contains(post.Body, `href="/tags/hashtagbeta/"`) {
		t.Error("Body should contain rendered link for #HashTagBeta")
	}
}

func TestRepeatedHashTagLinkRendering(t *testing.T) {
	postContent := `---
date: 2025-08-30
---

* Item one
  note: #TagAlpha #TagBeta #TagGamma
* Item two
  note: #TagAlpha #TagBeta
* Item three
  note: #TagAlpha`

	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	config := defaultConfig()
	post := parsePost("test-post", postContent, config, resLoader)

	// every hashtag occurrence must render as a proper anchor, not leaked markdown link syntax
	expectedCounts := map[string]int{
		`href="/tags/tagalpha/"`: 3,
		`href="/tags/tagbeta/"`:  2,
		`href="/tags/taggamma/"`: 1,
	}
	for href, want := range expectedCounts {
		got := strings.Count(post.Body, href)
		if got != want {
			t.Errorf("expected %d occurrences of %s, got %d\nBody:\n%s", want, href, got, post.Body)
		}
	}

	// no leftover markdown link syntax wrapping an already-rendered anchor
	if strings.Contains(post.Body, `](/tags/`) {
		t.Errorf("body still contains unrendered markdown link wrapper `](/tags/`:\n%s", post.Body)
	}
	if strings.Contains(post.Body, `[<a href="/tags/`) {
		t.Errorf("body contains anchor wrapped in leftover `[`:\n%s", post.Body)
	}
}

func verifyStringsEqual(value string, expected string, t *testing.T) {
	if value != expected {
		t.Errorf("Expected: %s / Found: %s", expected, value)
	}
}

func verifyStringContains(value string, expected string, t *testing.T) {
	if !strings.Contains(value, expected) {
		t.Errorf("Expected to contain: %s / Found: %s", expected, value)
	}
}

func verifyStringSlicesEqual(values []string, expected []string, t *testing.T) {
	if !slices.Equal(values, expected) {
		t.Errorf("Expected: %s / Found: %s", expected, values)
	}
}

func verifyEmbeddedMedia(body string, expected []embeddedMedia, t *testing.T) {
	for _, em := range expected {
		var url string
		switch em.MediaType {
		case YouTube:
			url = "https://www.youtube.com/embed/"
		case Vimeo:
			url = "https://player.vimeo.com/video/"
		}
		url += em.Code
		if !strings.Contains(body, url) {
			t.Errorf("Expected embedded media not found for: %s", em)
		}
	}
}

func TestMetadataStripping(t *testing.T) {
	// test that YAML frontmatter is properly stripped from FeedContent and search data
	// this test uses more complex YAML with various characters (periods, brackets, etc.)
	postContent := `---
date: 2025-08-30
time: 19:30:00
title: Read a new book (and it's great!). Sci-Fi is awesome!
tags:
  - Books
  - Sci-Fi
---

This is the actual post body content. It should appear in feeds and search.

More content here with **formatting** and [links](http://example.com).`

	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	config := defaultConfig()
	post := parsePost("test-post", postContent, config, resLoader)

	// verify FeedContent does not contain YAML frontmatter
	if strings.Contains(post.FeedContent, "---") {
		t.Error("FeedContent should not contain YAML delimiters (---)")
	}
	if strings.Contains(post.FeedContent, "date: 2025-08-30") {
		t.Error("FeedContent should not contain metadata field 'date: 2025-08-30'")
	}
	if strings.Contains(post.FeedContent, "title: Read a new book") {
		t.Error("FeedContent should not contain metadata field 'title: Read a new book'")
	}
	if strings.Contains(post.FeedContent, "tags:") {
		t.Error("FeedContent should not contain metadata field 'tags:'")
	}
	if strings.Contains(post.FeedContent, "- Books") {
		t.Error("FeedContent should not contain metadata tag '- Books'")
	}
	if strings.Contains(post.FeedContent, "- Sci-Fi") {
		t.Error("FeedContent should not contain metadata tag '- Sci-Fi'")
	}

	// verify FeedContent DOES contain the actual body
	if !strings.Contains(post.FeedContent, "This is the actual post body content") {
		t.Error("FeedContent should contain the post body text")
	}
	if !strings.Contains(post.FeedContent, "More content here with") {
		t.Error("FeedContent should contain the rest of the post body")
	}

	// verify SearchData.Content does not contain YAML frontmatter
	searchContent := post.SearchData.Content
	if strings.Contains(searchContent, "date: 2025-08-30") {
		t.Error("SearchData.Content should not contain metadata field 'date: 2025-08-30'")
	}
	if strings.Contains(searchContent, "title: read a new book") { // note: search content is lowercased
		t.Error("SearchData.Content should not contain metadata field 'title: read a new book'")
	}
	if strings.Contains(searchContent, "tags:") {
		t.Error("SearchData.Content should not contain metadata field 'tags:'")
	}

	// verify SearchData.Content DOES contain the actual body (lowercased)
	if !strings.Contains(searchContent, "this is the actual post body content") {
		t.Error("SearchData.Content should contain the post body text (lowercased)")
	}
}

func TestHorizontalRulesInPostBody(t *testing.T) {
	// test that horizontal rules (---) in post body are preserved
	postContent := `---
date: 2023-06-30
title: Trek Travel - Glacier National Park
tags:
  - Cycling
  - Glacier
---

I and my best friend Javie just returned from our very first Trek Travel trip.

---

Glacier National Park isn't just another protected wildlife site. It's one of Mother Nature's most prized possessions.

---

More content here.`

	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	config := defaultConfig()
	post := parsePost("test-post", postContent, config, resLoader)

	// verify the Body contains horizontal rules (converted to <hr> tags by markdown processor)
	if !strings.Contains(post.Body, "<hr") {
		t.Error("Post Body should contain <hr> tags from markdown horizontal rules (---)")
	}

	// verify FeedContent contains the horizontal rule markers
	if !strings.Contains(post.FeedContent, "---") {
		t.Error("FeedContent should preserve horizontal rules (---) from post body")
	}

	// count how many --- appear in FeedContent (should be 2, not 0)
	count := strings.Count(post.FeedContent, "---")
	if count != 2 {
		t.Errorf("FeedContent should contain exactly 2 horizontal rules (---), found %d", count)
	}

	// verify FeedContent does NOT contain metadata
	if strings.Contains(post.FeedContent, "date: 2023-06-30") {
		t.Error("FeedContent should not contain metadata field 'date: 2023-06-30'")
	}
	if strings.Contains(post.FeedContent, "title: Trek Travel") {
		t.Error("FeedContent should not contain metadata field 'title: Trek Travel'")
	}

	// verify body content is present
	if !strings.Contains(post.FeedContent, "I and my best friend Javie") {
		t.Error("FeedContent should contain post body text")
	}
	if !strings.Contains(post.FeedContent, "Glacier National Park") {
		t.Error("FeedContent should contain post body text")
	}
}

func TestSharedMediaResolution(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "mbgen-shared-media-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	// Create content-specific media dir with specific.jpg
	contentSpecificDir := fmt.Sprintf("%s/%s/%s/%s", deployDirName, mediaDirName, "post", "test-post")
	if err := os.MkdirAll(contentSpecificDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(contentSpecificDir+"/specific.jpg", []byte("fake jpg"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create shared media dir with shared.jpg
	sharedDir := fmt.Sprintf("%s/%s/%s", deployDirName, mediaDirName, sharedMediaDirName)
	if err := os.MkdirAll(sharedDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedDir+"/shared.jpg", []byte("fake jpg"), 0644); err != nil {
		t.Fatal(err)
	}

	config := defaultConfig()

	// content-specific file: should use content-specific URI (takes precedence)
	result := parseMediaFileNames([]string{"specific.jpg"}, Post, "test-post", config, true, nil)
	if len(result) != 1 {
		t.Fatalf("expected 1 media item, got %d", len(result))
	}
	if result[0].Uri != "/media/post/test-post/specific.jpg" {
		t.Errorf("expected /media/post/test-post/specific.jpg, got %s", result[0].Uri)
	}

	// shared file (not in content-specific dir): should fall back to shared URI
	result = parseMediaFileNames([]string{"shared.jpg"}, Post, "test-post", config, true, nil)
	if len(result) != 1 {
		t.Fatalf("expected 1 media item, got %d", len(result))
	}
	if result[0].Uri != "/media/shared/shared.jpg" {
		t.Errorf("expected /media/shared/shared.jpg, got %s", result[0].Uri)
	}

	// missing file (not in either dir): reported as a content error, so there is nothing to show
	result = parseMediaFileNames([]string{"missing.jpg"}, Post, "test-post", config, true, nil)
	if len(result) != 0 {
		t.Errorf("expected no media items, got %v", mediaUris(result))
	}

	// non-explicit call: shared.jpg exists in shared dir but isExplicit=false, so no fallback
	result = parseMediaFileNames([]string{"shared.jpg"}, Post, "test-post", config, false, nil)
	if len(result) != 1 {
		t.Fatalf("expected 1 media item, got %d", len(result))
	}
	if result[0].Uri != "/media/post/test-post/shared.jpg" {
		t.Errorf("expected /media/post/test-post/shared.jpg, got %s", result[0].Uri)
	}
}

func newColsTestResLoader() resourceLoader {
	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	return resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}
}

func TestColsDirectiveBasic(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

Intro paragraph.

{cols}
{col}
Left column content.
{/}
{col}
Right column content.
{/}
{//}

Outro.`

	post := parsePost("cols-basic", postContent, defaultConfig(), newColsTestResLoader())

	verifyStringContains(post.Body, `<section class="cols"`, t)
	verifyStringContains(post.Body, `grid-template-columns: 1fr 1fr`, t)
	if n := strings.Count(post.Body, `<section class="col"`); n != 2 {
		t.Errorf("expected 2 <section class=\"col\"> elements, got %d\n%s", n, post.Body)
	}
	verifyStringContains(post.Body, "Left column content.", t)
	verifyStringContains(post.Body, "Right column content.", t)
	verifyStringContains(post.Body, "Intro paragraph.", t)
	verifyStringContains(post.Body, "Outro.", t)
}

func TestColsDirectiveWithWeights(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

{cols(3:1:1)}
{col}
Wide.
{/}
{col}
N1.
{/}
{col}
N2.
{/}
{//}`

	post := parsePost("cols-weights", postContent, defaultConfig(), newColsTestResLoader())

	verifyStringContains(post.Body, `grid-template-columns: 3fr 1fr 1fr`, t)
	if n := strings.Count(post.Body, `<section class="col"`); n != 3 {
		t.Errorf("expected 3 cols, got %d\n%s", n, post.Body)
	}
}

func TestColsDirectiveWeightCountMismatch(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

{cols(3:1)}
{col}
A.
{/}
{col}
B.
{/}
{col}
C.
{/}
{//}`

	post := parsePost("cols-mismatch", postContent, defaultConfig(), newColsTestResLoader())

	// weights dropped, equal widths fallback applied
	verifyStringContains(post.Body, `grid-template-columns: 1fr 1fr 1fr`, t)
	if strings.Contains(post.Body, "3fr") {
		t.Errorf("expected no 3fr token after mismatch fallback\n%s", post.Body)
	}
}

func TestColsDirectiveEmpty(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

Before.

{cols}
{//}

After.`

	post := parsePost("cols-empty", postContent, defaultConfig(), newColsTestResLoader())

	// no cols section rendered
	if strings.Contains(post.Body, `class="cols"`) {
		t.Errorf("expected no rendered cols section for empty {cols} block\n%s", post.Body)
	}
	// the raw directive should be visible to the author (left as literal text)
	verifyStringContains(post.Body, "{cols}", t)
	verifyStringContains(post.Body, "{//}", t)
	verifyStringContains(post.Body, "Before.", t)
	verifyStringContains(post.Body, "After.", t)
}

func TestColsDirectiveAlignment(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

{cols}
{col(a=l)}
Left.
{/}
{col(a=c)}
Center.
{/}
{col(a=r)}
Right.
{/}
{col}
Plain.
{/}
{//}`

	post := parsePost("cols-align", postContent, defaultConfig(), newColsTestResLoader())

	verifyStringContains(post.Body, `<section class="col align-l"`, t)
	verifyStringContains(post.Body, `<section class="col align-c"`, t)
	verifyStringContains(post.Body, `<section class="col align-r"`, t)
	// plain {col} without props: class="col" with no align suffix
	if !strings.Contains(post.Body, `<section class="col">`) {
		t.Errorf("expected plain <section class=\"col\"> for unstyled col\n%s", post.Body)
	}
}

func TestColsDirectiveInvalidAlignment(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

{cols}
{col(a=x)}
Bogus alignment.
{/}
{col}
Normal.
{/}
{//}`

	post := parsePost("cols-invalid-align", postContent, defaultConfig(), newColsTestResLoader())

	// column still renders
	verifyStringContains(post.Body, "Bogus alignment.", t)
	// no align-x class
	if strings.Contains(post.Body, "align-x") {
		t.Errorf("expected no align-x class for invalid alignment value\n%s", post.Body)
	}
}

func TestColsDirectiveWithNestedWithMedia(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "mbgen-cols-nested-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	mediaDir := fmt.Sprintf("%s/%s/%s/%s", deployDirName, mediaDirName, "post", "cols-nested")
	if err := os.MkdirAll(mediaDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mediaDir+"/book.jpg", []byte("fake jpg"), 0644); err != nil {
		t.Fatal(err)
	}

	// resLoader needs to read templates from the real theme dir, which is relative to the
	// original working dir (not tmpDir). Resolve absolute path before chdir.
	themeTemplatesAbsDir := fmt.Sprintf("%s%c..%c..%c%s%c%s%c%s", origDir, os.PathSeparator, os.PathSeparator, os.PathSeparator, "themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			return os.ReadFile(themeTemplatesAbsDir + string(os.PathSeparator) + templateFileName)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	postContent := `---
date: 2026-04-18
---

{cols}
{col}
Left text.
{/}
{col}
{with-media(p=l,s=s):book.jpg}
Book caption.
{/}
{/}
{//}`

	post := parsePost("cols-nested", postContent, defaultConfig(), resLoader)

	verifyStringContains(post.Body, `<section class="cols"`, t)
	verifyStringContains(post.Body, `class="with-media`, t)
	verifyStringContains(post.Body, "/media/post/cols-nested/book.jpg", t)
	verifyStringContains(post.Body, "Left text.", t)
	verifyStringContains(post.Body, "Book caption.", t)
	// no stray UUID placeholders in the output
	if strings.Contains(post.Body, ":@@@:") {
		t.Errorf("output contains unresolved placeholder markers\n%s", post.Body)
	}
	// no <p> wrapper around the with-media <section> inside the col (would produce
	// empty <p></p> artifacts in the browser and misalign adjacent columns).
	if strings.Contains(post.Body, `<p><section class="with-media`) {
		t.Errorf("block-level directive should not be wrapped in <p>...</p>\n%s", post.Body)
	}
}

func TestColsDirectiveMultipleNestedWithMedia(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "mbgen-cols-multi-nested-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	mediaDir := fmt.Sprintf("%s/%s/%s/%s", deployDirName, mediaDirName, "post", "cols-multi")
	if err := os.MkdirAll(mediaDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if err := os.WriteFile(mediaDir+"/"+name, []byte("fake jpg"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	themeTemplatesAbsDir := fmt.Sprintf("%s%c..%c..%c%s%c%s%c%s", origDir, os.PathSeparator, os.PathSeparator, os.PathSeparator, "themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	resLoader := resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			return os.ReadFile(themeTemplatesAbsDir + string(os.PathSeparator) + templateFileName)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}

	// Three consecutive {with-media} blocks inside a single {col}, no blank lines
	// between them — exercises the multi-placeholder-per-paragraph code path
	// (<p>UUID1<br>UUID2<br>UUID3</p>) that goldmark's WithHardWraps produces.
	postContent := `---
date: 2026-04-18
---

{cols}
{col}
{with-media(p=l,s=s):a.jpg}
Caption A
{/}
{with-media(p=l,s=s):b.jpg}
Caption B
{/}
{with-media(p=l,s=s):c.jpg}
Caption C
{/}
{/}
{col}
right text
{/}
{//}`

	post := parsePost("cols-multi", postContent, defaultConfig(), resLoader)

	// all three captions present
	verifyStringContains(post.Body, "Caption A", t)
	verifyStringContains(post.Body, "Caption B", t)
	verifyStringContains(post.Body, "Caption C", t)
	// no <p> wrappers leaking around block-level section output
	if strings.Contains(post.Body, `<p><section class="with-media`) {
		t.Errorf("block-level directives should not be wrapped in <p>...</p>\n%s", post.Body)
	}
	// no leftover <br> between sections (would indicate we stripped <p> but not <br>)
	if strings.Contains(post.Body, `</section><br`) {
		t.Errorf("unexpected <br> between adjacent <section> elements\n%s", post.Body)
	}
	// exactly three with-media sections rendered
	if n := strings.Count(post.Body, `<section class="with-media`); n != 3 {
		t.Errorf("expected 3 with-media sections, got %d\n%s", n, post.Body)
	}
}

func TestColsDirectiveFeedContentStripping(t *testing.T) {
	postContent := `---
date: 2026-04-18
---

{cols}
{col}
Alpha text.
{/}
{col}
Beta text.
{/}
{//}`

	post := parsePost("cols-feed", postContent, defaultConfig(), newColsTestResLoader())

	// no raw directive tokens in feed content
	if strings.Contains(post.FeedContent, "{cols}") || strings.Contains(post.FeedContent, "{//}") || strings.Contains(post.FeedContent, "{col}") || strings.Contains(post.FeedContent, "{/}") {
		t.Errorf("FeedContent should not contain raw directive tokens, got %q", post.FeedContent)
	}
	// inner text preserved for search/excerpt
	verifyStringContains(post.FeedContent, "Alpha text.", t)
	verifyStringContains(post.FeedContent, "Beta text.", t)
}

// setupMediaCaptionFixture creates a temp working dir with the given media
// file names in deploy/media/post/<postId>/, chdirs into it, and returns a
// resourceLoader pointing at the default theme templates (resolved via the
// original cwd). Cleanup is handled via t.Cleanup so the caller doesn't need
// to defer anything. Returns the resourceLoader.
func setupMediaCaptionFixture(t *testing.T, postId string, mediaFiles []string) resourceLoader {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "mbgen-media-caption-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmpDir) })

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(origDir) })

	mediaDir := fmt.Sprintf("%s/%s/%s/%s", deployDirName, mediaDirName, "post", postId)
	if err := os.MkdirAll(mediaDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range mediaFiles {
		if err := os.WriteFile(mediaDir+"/"+name, []byte("fake"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	themeTemplatesAbsDir := fmt.Sprintf("%s%c..%c..%c%s%c%s%c%s", origDir, os.PathSeparator, os.PathSeparator, os.PathSeparator, "themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	return resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			return os.ReadFile(themeTemplatesAbsDir + string(os.PathSeparator) + templateFileName)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}
}

func TestSplitMediaArg(t *testing.T) {
	cases := []struct {
		name             string
		input            string
		expectedFiles    []string
		expectedCaptions map[string]string
		expectedBadCount int
	}{
		{
			name:          "bare filenames",
			input:         "a.jpg, b.png ,c.mp4",
			expectedFiles: []string{"a.jpg", "b.png", "c.mp4"},
		},
		{
			name:          "leading colon stripped",
			input:         ":a.jpg,b.png",
			expectedFiles: []string{"a.jpg", "b.png"},
		},
		{
			name:             "targeted captions",
			input:            "1,2,3 | 2: cap two | 3: cap three",
			expectedFiles:    []string{"1", "2", "3"},
			expectedCaptions: map[string]string{"2": "cap two", "3": "cap three"},
		},
		{
			name:             "single file nameless caption",
			input:            "a.jpg|Caption A",
			expectedFiles:    []string{"a.jpg"},
			expectedCaptions: map[string]string{"a.jpg": "Caption A"},
		},
		{
			name:             "nameless caption with literal colon escape",
			input:            "a.jpg|Aspect 2::1",
			expectedFiles:    []string{"a.jpg"},
			expectedCaptions: map[string]string{"a.jpg": "Aspect 2:1"},
		},
		{
			name:             "targeted caption with literal colon escape",
			input:            "1 | 1: Time:: noon",
			expectedFiles:    []string{"1"},
			expectedCaptions: map[string]string{"1": "Time: noon"},
		},
		{
			name:             "all media targeted caption",
			input:            "| 3: caption three",
			expectedFiles:    nil,
			expectedCaptions: map[string]string{"3": "caption three"},
		},
		{
			name:             "nameless with multiple files is ambiguous",
			input:            "a.jpg,b.png|Caption",
			expectedFiles:    []string{"a.jpg", "b.png"},
			expectedBadCount: 1,
		},
		{
			name:             "nameless with no files is ambiguous",
			input:            "|Caption",
			expectedFiles:    nil,
			expectedBadCount: 1,
		},
		{
			name:             "trailing pipe is malformed",
			input:            "a.jpg|Caption|",
			expectedFiles:    []string{"a.jpg"},
			expectedBadCount: 2, // "Caption" is no longer a sole spec, and the empty trailing spec
		},
		{
			name:             "dangling pipe is malformed",
			input:            "a.jpg|",
			expectedFiles:    []string{"a.jpg"},
			expectedBadCount: 1,
		},
		{
			name:             "targeted with empty caption is malformed",
			input:            "1 | 1:",
			expectedFiles:    []string{"1"},
			expectedBadCount: 1,
		},
		{
			name:             "double pipe yields empty spec",
			input:            "1,2 | 1: a || 2: b",
			expectedFiles:    []string{"1", "2"},
			expectedCaptions: map[string]string{"1": "a", "2": "b"},
			expectedBadCount: 1,
		},
		{
			name:          "empty input",
			input:         "",
			expectedFiles: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files, caps, bad := splitMediaArg(tc.input)
			if !slices.Equal(files, tc.expectedFiles) {
				t.Errorf("files: expected %v, got %v", tc.expectedFiles, files)
			}
			if len(caps) != len(tc.expectedCaptions) {
				t.Errorf("captions: expected %v, got %v", tc.expectedCaptions, caps)
			}
			for k, v := range tc.expectedCaptions {
				if caps[k] != v {
					t.Errorf("caption[%q]: expected %q, got %q", k, v, caps[k])
				}
			}
			if len(bad) != tc.expectedBadCount {
				t.Errorf("malformed count: expected %d, got %d (%v)", tc.expectedBadCount, len(bad), bad)
			}
		})
	}
}

func TestExpandMediaFileName(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmpDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"1.jpg", "1.png", "2.mov", "photo.jpeg", "3.JPG", "3.Png", "4.MP4", "5.txt", "sub/6.JPG", "7.png", "7.mp4", "7.gif"} {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name     string
		input    string
		expected []string
	}{
		{"basename multiple extensions", "1", []string{"1.jpg", "1.png"}},
		{"basename single video", "2", []string{"2.mov"}},
		{"basename of images and a video, in the order of names", "7", []string{"7.gif", "7.mp4", "7.png"}},
		{"already-extensioned passthrough", "photo.jpeg", []string{"photo.jpeg"}},
		{"miss", "missing", nil},
		{"extensioned but absent", "photo.gif", nil},
		{"upper-case and mixed-case image extensions", "3", []string{"3.JPG", "3.Png"}},
		{"upper-case video extension", "4", []string{"4.MP4"}},
		{"unsupported extension", "5", nil},
		{"upper-case extension in a sub-directory", "sub/6", []string{"sub/6.JPG"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := expandMediaFileName(tc.input, tmpDir); !slices.Equal(got, tc.expected) {
				t.Errorf("expand %q: expected %v, got %v", tc.input, tc.expected, got)
			}
		})
	}
}

func TestExpandMediaFileNamePatterns(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmpDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"a1-1.JPG", "a1-2.jpg", "a1-2.jpg_480_thumb.jpg", "a2-1.png", "a2-2.mp4", "a2-3.PNG", "a2-notes.txt",
		"b[1].jpg", "b1.jpg", "sub/a1-3.jpg",
	} {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name     string
		input    string
		expected []string
	}{
		{"extensions in any case, without thumbnails", "a1*", []string{"a1-1.JPG", "a1-2.jpg"}},
		{"in the order of names, without other files", "a2*", []string{"a2-1.png", "a2-2.mp4", "a2-3.PNG"}},
		{"optional extension", "a*-1", []string{"a1-1.JPG", "a2-1.png"}},
		{"written extension is exact", "a1*.jpg", []string{"a1-2.jpg"}},
		{"written upper-case extension is exact", "*.JPG", []string{"a1-1.JPG"}},
		{"written extension is the last one", "*2.jpg", []string{"a1-2.jpg"}},
		{"single character", "a?-1", []string{"a1-1.JPG", "a2-1.png"}},
		{"set of characters", "a[13]-*", []string{"a1-1.JPG", "a1-2.jpg"}},
		{"name is case-sensitive", "A1*", nil},
		{"sub-directory", "sub/*", []string{"sub/a1-3.jpg"}},
		{"existing file with brackets", "b[1].jpg", []string{"b[1].jpg"}},
		{"existing file with brackets, no extension", "b[1]", []string{"b[1].jpg"}},
		{"no match", "c*", nil},
		{"no match with extension", "c*.jpg", nil},
		{"unclosed bracket", "a[1", nil},
		{"missing dir", "gone/*", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := expandMediaFileName(tc.input, tmpDir); !slices.Equal(got, tc.expected) {
				t.Errorf("expand %q: expected %v, got %v", tc.input, tc.expected, got)
			}
		})
	}
}

func TestFindUnparsedDirectives(t *testing.T) {
	body := "<p>before {medai:1,2} after</p>\n" +
		"<pre><code>{media:1} inside fenced code</code></pre>\n" +
		"<p>inline <code>{with-media:x}</code> code</p>\n" +
		"<p>another {unknown} directive</p>"
	got := findUnparsedDirectives(body)
	if !slices.Equal(got, []string{"{medai:1,2}", "{unknown}"}) {
		t.Errorf("expected [{medai:1,2} {unknown}], got %v", got)
	}
}

func TestMediaDirectiveWithCaptions(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "caps-basic", []string{"a.jpg", "b.png", "c.jpg"})

	postContent := `---
date: 2026-04-18
---

{media:a.jpg,b.png,c.jpg | a.jpg: Caption A | b.png: Caption B}`

	post := parsePost("caps-basic", postContent, defaultConfig(), resLoader)

	verifyStringContains(post.Body, "/media/post/caps-basic/a.jpg", t)
	verifyStringContains(post.Body, "/media/post/caps-basic/b.png", t)
	verifyStringContains(post.Body, "/media/post/caps-basic/c.jpg", t)
	verifyStringContains(post.Body, `<div class="caption">Caption A</div>`, t)
	verifyStringContains(post.Body, `<div class="caption">Caption B</div>`, t)

	// c.jpg has no caption — exactly two caption divs should render.
	if n := strings.Count(post.Body, `class="caption"`); n != 2 {
		t.Errorf("expected 2 caption divs, got %d\n%s", n, post.Body)
	}
	if len(post.Warnings) != 0 {
		t.Errorf("expected no warnings, got %v", post.Warnings)
	}
}

func TestMediaDirectiveExtensionlessAndBasenameCaption(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "ext-less", []string{"1.jpg", "1.png", "2.mov"})

	postContent := `---
date: 2026-04-18
---

{media:1,2 | 1: Both ones | 2: The clip}`

	post := parsePost("ext-less", postContent, defaultConfig(), resLoader)

	// `1` resolves to both 1.jpg and 1.png; the base-name caption applies to both.
	verifyStringContains(post.Body, "/media/post/ext-less/1.jpg", t)
	verifyStringContains(post.Body, "/media/post/ext-less/1.png", t)
	verifyStringContains(post.Body, "/media/post/ext-less/2.mov", t)
	if n := strings.Count(post.Body, `<div class="caption">Both ones</div>`); n != 2 {
		t.Errorf("expected base-name caption on both 1.* files (2), got %d\n%s", n, post.Body)
	}
	verifyStringContains(post.Body, `<div class="caption">The clip</div>`, t)
	if len(post.Warnings) != 0 {
		t.Errorf("expected no warnings, got %v", post.Warnings)
	}
}

func TestMediaDirectiveExtensionlessWithUpperCaseExtensions(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "upper", []string{"a-1.JPG", "a-2.PNG", "a-3.GIF", "a-4.MP4"})

	postContent := `---
date: 2026-04-18
---

{media:a-1,a-2,a-3,a-4 | a-2: Second}`

	post := parsePost("upper", postContent, defaultConfig(), resLoader)

	for _, name := range []string{"a-1.JPG", "a-2.PNG", "a-3.GIF", "a-4.MP4"} {
		verifyStringContains(post.Body, `"/media/post/upper/`+name+`"`, t)
	}
	verifyStringContains(post.Body, `<div class="caption">Second</div>`, t)
}

func TestMediaDirectiveWithPattern(t *testing.T) {
	own := func(names ...string) []string {
		var uris []string
		for _, name := range names {
			uris = append(uris, "/media/post/pattern/"+name)
		}
		return uris
	}
	cases := []struct {
		name     string
		content  string
		expected []string
	}{
		{"images", "{media:a1*}", own("a1-1.JPG", "a1-2.jpg")},
		{"video and images", "{media:a2*}", own("a2-1.png", "a2-2.PNG", "a2-video.mp4")},
		{"several patterns", "{media(cc=1):a1*, a2-?}", own("a1-1.JPG", "a1-2.jpg", "a2-1.png", "a2-2.PNG")},
		{"properties", "{media(cc=2):a1*}", own("a1-1.JPG", "a1-2.jpg")},
		{"with-media", "{with-media:a1*}text{/}", own("a1-1.JPG", "a1-2.jpg")},
		{"in columns", "{cols}{col}{media:a1*}{/}{col}text{/}{//}", own("a1-1.JPG", "a1-2.jpg")},
		{"file name before the pattern", "{media:a1-2,a1*}", own("a1-2.jpg", "a1-1.JPG")},
		{"file name after the pattern", "{media:a1*,a1-1}", own("a1-1.JPG", "a1-2.jpg")},
		{"overlapping patterns", "{media:a1-2*,a1*}", own("a1-2.jpg", "a1-1.JPG")},
		{"file name twice", "{media:a1-2,a1-2.jpg}", own("a1-2.jpg", "a1-2.jpg")},
		{"rest of the media", "{media:a1*} {media}", own("a1-1.JPG", "a1-2.jpg", "a2-1.png", "a2-2.PNG", "a2-video.mp4")},
		{"own files before shared ones", "{media:*-1}", own("a1-1.JPG", "a2-1.png")},
		{"shared files", "{media:s*}", []string{"/media/shared/s-1.JPG", "/media/shared/s-2.png"}},
	}
	resLoader := setupMediaCaptionFixture(t, "pattern", []string{"a1-1.JPG", "a1-2.jpg", "a2-1.png", "a2-2.PNG", "a2-video.mp4"})
	writeSharedMedia(t, "s-1.JPG", "s-2.png")
	shownMediaRegexp := regexp.MustCompile(`(?:<a [^>]*href|<video [^>]*src)="([^"]*)"`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			post := parsePost("pattern", "---\ndate: 2026-04-18\n---\n\n"+tc.content, defaultConfig(), resLoader)
			var got []string
			for _, m := range shownMediaRegexp.FindAllStringSubmatch(post.Body, -1) {
				got = append(got, m[1])
			}
			if !slices.Equal(got, tc.expected) {
				t.Errorf("expected %v, got %v\n%s", tc.expected, got, post.Body)
			}
			if len(post.Warnings) != 0 || len(post.Errors) != 0 {
				t.Errorf("expected no warnings and errors, got %v, %v", post.Warnings, post.Errors)
			}
		})
	}
}

// Every block of images or videos is a list of columns here.
func TestMediaIsShownInOrder(t *testing.T) {
	type columns = [][]string
	cases := []struct {
		name     string
		content  string
		expected []columns
	}{
		{"all media", "{media}", []columns{{{"1.jpg"}, {"2.jpg"}}, {{"3.mp4", "4.mov"}}, {{"5.png", "8.jpg"}, {"6.jpg", "9.jpg"}, {"7.jpg"}}}},
		{"number of columns, for images only", "{media(cc=2)}",
			[]columns{{{"1.jpg"}, {"2.jpg"}}, {{"3.mp4", "4.mov"}}, {{"5.png", "7.jpg", "9.jpg"}, {"6.jpg", "8.jpg"}}}},
		{"video in between", "{media:2.jpg,3.mp4,1.jpg}", []columns{{{"2.jpg"}}, {{"3.mp4"}}, {{"1.jpg"}}}},
		{"video first", "{media:4,3,1}", []columns{{{"4.mov", "3.mp4"}}, {{"1.jpg"}}}},
		{"video last", "{media:1,2,3}", []columns{{{"1.jpg"}, {"2.jpg"}}, {{"3.mp4"}}}},
		{"pattern", "{media:[2-5]*}", []columns{{{"2.jpg"}}, {{"3.mp4", "4.mov"}}, {{"5.png"}}}},
		{"images only", "{media:1,2,5}", []columns{{{"1.jpg"}, {"2.jpg"}, {"5.png"}}}},
		{"videos only", "{media:3,4}", []columns{{{"3.mp4", "4.mov"}}}},
		{"with-media", "{with-media:2,3,5}text{/}", []columns{{{"2.jpg"}}, {{"3.mp4"}}, {{"5.png"}}}},
		{"with-media, number of columns", "{with-media(cc=2):3,1,2,5}text{/}", []columns{{{"3.mp4"}}, {{"1.jpg", "5.png"}, {"2.jpg"}}}},
		{"nothing to show", "{media:x*}", nil},
	}
	resLoader := setupMediaCaptionFixture(t, "order", []string{"9.jpg", "8.jpg", "7.jpg", "6.jpg", "5.png", "4.mov", "3.mp4", "2.jpg", "1.jpg"})
	shownMediaRegexp := regexp.MustCompile(`(?:<a [^>]*href|<video [^>]*src)="/media/post/order/([^"]*)"`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := parsePost("order", "---\ndate: 2026-04-18\n---\n\n"+tc.content, defaultConfig(), resLoader).Body
			var got []columns
			for _, block := range strings.Split(body, `<section class="items">`)[1:] {
				var blockColumns columns
				for _, column := range strings.Split(block, `<div class="column">`)[1:] {
					var names []string
					for _, m := range shownMediaRegexp.FindAllStringSubmatch(column, -1) {
						names = append(names, m[1])
					}
					blockColumns = append(blockColumns, names)
				}
				got = append(got, blockColumns)
			}
			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("expected %v, got %v\n%s", tc.expected, got, body)
			}
		})
	}
}

func TestListedMediaIsInOrder(t *testing.T) {
	setupMediaCaptionFixture(t, "order", []string{"3.jpg", "2.mp4", "1.jpg", "1.jpg_480_thumb.jpg"})
	writeSharedMedia(t, "3.mp4", "2.jpg", "1.mov")
	if got, expected := listAllMedia(Post, "order", nil), []string{"1.jpg", "2.mp4", "3.jpg"}; !slices.Equal(got, expected) {
		t.Errorf("expected %v, got %v", expected, got)
	}
	if got, expected := listSharedMedia(), []string{"1.mov", "2.jpg", "3.mp4"}; !slices.Equal(got, expected) {
		t.Errorf("shared: expected %v, got %v", expected, got)
	}
}

func TestMissingMediaFiles(t *testing.T) {
	message := func(name string, directive string) string {
		return `no media file matches "` + name + `" in {` + directive + `} directive`
	}
	cases := []struct {
		name     string
		content  string
		warnings []string
		errors   []string
	}{
		{"pattern", "{media:c*}", []string{message("c*", "media")}, nil},
		{"pattern with extension", "{media:c*.jpg}", []string{message("c*.jpg", "media")}, nil},
		{"name", "{media:c}", []string{message("c", "media")}, nil},
		{"unsupported extension", "{media:notes.txt}", []string{message("notes.txt", "media")}, nil},
		{"image with extension", "{media:c.jpg}", nil, []string{message("c.jpg", "media")}},
		{"video with extension", "{media:c.mp4}", nil, []string{message("c.mp4", "media")}},
		{"written extension in another case", "{media:a-1.jpg}", nil, []string{message("a-1.jpg", "media")}},
		{"some of the files", "{media:a-1,b*,c.png,c,s-1}", []string{message("b*", "media"), message("c", "media")}, []string{message("c.png", "media")}},
		{"with-media", "{with-media:c*,c.jpg}text{/}", []string{message("c*", "with-media")}, []string{message("c.jpg", "with-media")}},
		{"in columns", "{cols}{col}{media:c*,c.jpg}{/}{col}text{/}{//}", []string{message("c*", "media")}, []string{message("c.jpg", "media")}},
		{"same name several times", "{media:c,c,c.jpg,c.jpg} {media:c,c.jpg}", []string{message("c", "media")}, []string{message("c.jpg", "media")}},
		{"existing files", "{media:a-1,a-2.png,a*,*.JPG} {media}", nil, nil},
		{"shared files", "{media:s-1,s-1.jpg,s*}", nil, nil},
		{"all media", "{with-media}text{/}", nil, nil},
	}
	resLoader := setupMediaCaptionFixture(t, "missing", []string{"a-1.JPG", "a-2.png", "notes.txt"})
	writeSharedMedia(t, "s-1.jpg")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			post := parsePost("missing", "---\ndate: 2026-04-18\n---\n\n"+tc.content, defaultConfig(), resLoader)
			if !slices.Equal(post.Warnings, tc.warnings) {
				t.Errorf("expected warnings %q, got %q", tc.warnings, post.Warnings)
			}
			if !slices.Equal(post.Errors, tc.errors) {
				t.Errorf("expected errors %q, got %q", tc.errors, post.Errors)
			}
			for _, name := range []string{"/c*", "/c.", "/a-1.jpg"} {
				if strings.Contains(post.Body, name) {
					t.Errorf("missing file %q is shown:\n%s", name, post.Body)
				}
			}
		})
	}
}

func TestCaptionsWithoutFileWarn(t *testing.T) {
	unused := func(name string) string {
		return `caption for "` + name + `" in {media} directive matches none of its files`
	}
	const missing = `no media file matches "c" in {media} directive`
	cases := []struct {
		name     string
		content  string
		expected []string
	}{
		{"name", "{media:a* | c: Text}", []string{unused("c")}},
		{"name with extension", "{media:a* | a-1.jpg: Text}", []string{unused("a-1.jpg")}},
		{"pattern", "{media:a* | c*: Text}", []string{unused("c*")}},
		{"file that is not listed", "{media:a-1 | a-2: Text}", []string{unused("a-2")}},
		{"several, in a fixed order", "{media:a* | e: Text | c: Text | a-1: Text | d*: Text}", []string{unused("c"), unused("d*"), unused("e")}},
		{"all media", "{media | c: Text}", []string{unused("c")}},
		{"file left out of all media", "{media:a-1} {media | a-1: Text}", []string{unused("a-1")}},
		{"caption of a missing file, which is reported already", "{media:a*,c | c: Text}", []string{missing}},
		{"nameless caption of a missing file", "{media:c|Text}", []string{missing}},

		{"used names", "{media:a*,b[1] | a-1: Text | a-2.png: Text | b[1]: Text}", nil},
		{"used brackets with extension", "{media:b* | b[1].jpg: Text}", nil},
		{"used pattern", "{media:a* | *-2: Text}", nil},
		{"less specific than another one", "{media:a-1 | a*: Text | a-1: Text}", nil},
		{"nameless", "{media:a*|Text}", nil},
		{"sub-directory", "{media:sub/* | sub/a-3: Text}", nil},
	}
	resLoader := setupMediaCaptionFixture(t, "unused", []string{"a-1.JPG", "a-2.png", "b[1].jpg"})
	writeTestFile(t, "deploy/media/post/unused/sub/a-3.jpg", "fake")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			post := parsePost("unused", "---\ndate: 2026-04-18\n---\n\n"+tc.content, defaultConfig(), resLoader)
			if !slices.Equal(post.Warnings, tc.expected) {
				t.Errorf("expected warnings %q, got %q", tc.expected, post.Warnings)
			}
			if len(post.Errors) != 0 {
				t.Errorf("expected no errors, got %q", post.Errors)
			}
		})
	}
}

func TestOnlyUnknownWrappingDirectivesAreReported(t *testing.T) {
	const failed = "failed to process "
	cases := []struct {
		name     string
		content  string
		output   string
		warnings []string
		shown    []string
	}{
		{"media in columns", "{cols}{col}{media:1}{/}{col}{media(cc=2):2} Second{/}{//}", "", nil, []string{"/1.jpg", "/2.jpg", "Second"}},
		{"all media in a column", "{cols}{col}{media}{/}{col}Text{/}{//}", "", nil, []string{"/1.jpg", "/2.jpg", "Text"}},
		{"embedded video in a column", "{cols}{col}{embed:youtu.be/abc}{/}{col}Text{/}{//}", "", nil, []string{"youtube", "abc", "Text"}},
		{"wrapping directive in a column", "{cols}{col}{with-media:1}First{/}{media:2}{/}{//}", "", nil, []string{"with-media", "/1.jpg", "First", "/2.jpg"}},
		{"media instead of with-media", "{media:1} Text{/}", "", []string{"unparsed directive: {/}"}, []string{"/1.jpg", "Text"}},
		{"unknown directive", "{with-medai:1}Text{/}", failed + "with-medai directive", []string{"unparsed directive: {with-medai:1}", "unparsed directive: {/}"}, []string{"Text"}},
	}
	resLoader := setupMediaCaptionFixture(t, "wrap", []string{"1.jpg", "2.jpg"})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var post post
			output := captureOutput(t, func() {
				post = parsePost("wrap", "---\ndate: 2026-04-18\n---\n\n"+tc.content, defaultConfig(), resLoader)
			})
			if tc.output == "" && strings.Contains(output, failed) || !strings.Contains(output, tc.output) {
				t.Errorf("expected the output %q, got %q", tc.output, output)
			}
			if !slices.Equal(post.Warnings, tc.warnings) || len(post.Errors) != 0 {
				t.Errorf("expected warnings %q and no errors, got %q, %q", tc.warnings, post.Warnings, post.Errors)
			}
			for _, text := range tc.shown {
				verifyStringContains(post.Body, text, t)
			}
		})
	}
}

func TestMediaOfDraftIsNotReported(t *testing.T) {
	newTestSite(t, map[string]string{
		"drafts/media/post/a/1.JPG":  "fake",
		"deploy/media/shared/s1.jpg": "fake",
	})
	var listed, warnings, errs []string
	media := resolveDirectiveMedia("1,1.JPG,s*", "media", Post, "a", defaultConfig(), &listed, &warnings, &errs)
	if len(media) != 3 || len(warnings) != 0 || len(errs) != 0 {
		t.Errorf("expected 3 files and nothing to report, got %v, %v, %v", mediaUris(media), warnings, errs)
	}
}

func TestMediaCaptionsWithPattern(t *testing.T) {
	cases := []struct {
		name     string
		mediaArg string
		expected []string
	}{
		{"nameless", "a*|All", []string{"All", "All", "All"}},
		{"by pattern", "a* | a*: All", []string{"All", "All", "All"}},
		{"by pattern, some of the files", "a* | *-2: Second", []string{"", "Second", ""}},
		{"by pattern, files listed by name", "a-1,a-2.jpg | a*: Both", []string{"Both", "Both"}},
		{"by pattern, all media", "| a-[13]: Odd", []string{"Odd", "", "Odd"}},
		{"by file name", "a* | a-2: Second", []string{"", "Second", ""}},
		{"file name over pattern", "a* | a*: Other | a-2: Second", []string{"Other", "Second", "Other"}},
		{"longer pattern over shorter one", "a* | *: Any | a-2*: Second", []string{"Any", "Second", "Any"}},
	}
	setupMediaCaptionFixture(t, "caps-pattern", []string{"a-1.JPG", "a-2.jpg", "a-3.png"})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var listed, warnings, errs []string
			var got []string
			for _, m := range resolveDirectiveMedia(tc.mediaArg, "media", Post, "caps-pattern", defaultConfig(), &listed, &warnings, &errs) {
				got = append(got, m.Caption)
			}
			if !slices.Equal(got, tc.expected) {
				t.Errorf("expected captions %q, got %q", tc.expected, got)
			}
			if len(warnings) != 0 {
				t.Errorf("expected no warnings, got %v", warnings)
			}
		})
	}
}

func TestWithMediaDirectiveWithCaption(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "caps-wm", []string{"book.jpg"})

	postContent := `---
date: 2026-04-18
---

{with-media(p=l,s=s):book.jpg|Book title}
Commentary about the book.
{/}`

	post := parsePost("caps-wm", postContent, defaultConfig(), resLoader)

	verifyStringContains(post.Body, `class="with-media`, t)
	verifyStringContains(post.Body, "/media/post/caps-wm/book.jpg", t)
	verifyStringContains(post.Body, `<div class="caption">Book title</div>`, t)
	verifyStringContains(post.Body, "Commentary about the book.", t)
}

func TestMediaCaptionHtmlEscaping(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "caps-esc", []string{"a.jpg"})

	postContent := `---
date: 2026-04-18
---

{media:a.jpg|<script>alert(1)</script>}`

	post := parsePost("caps-esc", postContent, defaultConfig(), resLoader)

	// Raw script tag must not appear; the escaped form must.
	if strings.Contains(post.Body, "<script>alert(1)</script>") {
		t.Errorf("raw <script> tag leaked into output:\n%s", post.Body)
	}
	verifyStringContains(post.Body, "&lt;script&gt;alert(1)&lt;/script&gt;", t)
}

func TestMediaCaptionAmbiguousWarns(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "caps-amb", []string{"a.jpg", "b.png"})

	postContent := `---
date: 2026-04-18
---

{media:a.jpg,b.png|Caption}`

	post := parsePost("caps-amb", postContent, defaultConfig(), resLoader)

	// media still renders, but no caption is applied and a warning is recorded
	verifyStringContains(post.Body, "/media/post/caps-amb/a.jpg", t)
	if strings.Contains(post.Body, `class="caption"`) {
		t.Errorf("ambiguous nameless caption should not render a caption div:\n%s", post.Body)
	}
	if len(post.Warnings) == 0 {
		t.Errorf("expected a malformed-caption warning, got none")
	}
}

func TestUnparsedDirectiveWarning(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "typo", []string{"a.jpg"})

	postContent := `---
date: 2026-04-18
---

A typo'd directive {medai:a.jpg} should be flagged, but ` + "`{media:a.jpg}`" + ` in code should not.`

	post := parsePost("typo", postContent, defaultConfig(), resLoader)

	found := false
	for _, w := range post.Warnings {
		if strings.Contains(w, "{medai:a.jpg}") {
			found = true
		}
		if strings.Contains(w, "{media:a.jpg}") {
			t.Errorf("directive inside inline code should not be flagged: %q", w)
		}
	}
	if !found {
		t.Errorf("expected unparsed-directive warning for {medai:a.jpg}, got %v", post.Warnings)
	}
}

func TestInspectTagTitleDuplicates(t *testing.T) {
	posts := []post{
		{Id: "a", Tags: []string{"Three Word Tag", "Books"}},
		{Id: "b", Tags: []string{"Three word tag"}},
		{Id: "c", Tags: []string{"THREE WORD TAG", "Books"}},
		{Id: "d", Tags: []string{"Sci-Fi"}},
	}
	dupes := inspectTagTitleDuplicates(posts)

	// "three-word-tag" has 3 distinct titles; "books" and "sci-fi" have 1 each
	if len(dupes) != 1 {
		t.Fatalf("expected 1 URI with duplicates, got %d: %v", len(dupes), dupes)
	}
	titles, ok := dupes["three-word-tag"]
	if !ok {
		t.Fatalf("expected duplicates under key %q, got keys %v", "three-word-tag", dupes)
	}
	expected := []string{"THREE WORD TAG", "Three Word Tag", "Three word tag"}
	if !slices.Equal(titles, expected) {
		t.Errorf("expected sorted titles %v, got %v", expected, titles)
	}

	// confirm single-title URIs are excluded
	if _, ok := dupes["books"]; ok {
		t.Error("URI with only one distinct title should not be reported as a duplicate")
	}
}

func TestCollectionsMetadataParsing(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "coll-post",
		[]string{"game1-cover1.jpg", "game1-cover2.jpg", "game4.png"})

	sharedDir := fmt.Sprintf("%s/%s/%s", deployDirName, mediaDirName, sharedMediaDirName)
	if err := os.MkdirAll(sharedDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedDir+"/shared-cover.jpg", []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}

	postContent := `---
date: 2026-01-15
title: Collections Test
collections:
  Books:
    - Some Book
  Board Games:
    - Game 1: [game1-cover1.jpg, game1-cover2.jpg]
    - Game 2: shared-cover.jpg
    - Game 3
    - Game 4: game4
---

Post body.`

	post := parsePost("coll-post", postContent, defaultConfig(), resLoader)

	if len(post.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", post.Warnings)
	}

	type expRef struct {
		collection string
		item       string
		refs       []string
		uris       []string
	}
	expected := []expRef{
		{"Board Games", "Game 1", []string{"game1-cover1.jpg", "game1-cover2.jpg"}, []string{"/media/post/coll-post/game1-cover1.jpg", "/media/post/coll-post/game1-cover2.jpg"}},
		{"Board Games", "Game 2", []string{"shared-cover.jpg"}, []string{"/media/shared/shared-cover.jpg"}},
		{"Board Games", "Game 3", nil, nil},
		{"Board Games", "Game 4", []string{"game4"}, []string{"/media/post/coll-post/game4.png"}},
		{"Books", "Some Book", nil, nil},
	}

	if len(post.Collections) != len(expected) {
		t.Fatalf("expected %d collection refs, got %d: %+v", len(expected), len(post.Collections), post.Collections)
	}
	// parse time keeps the raw image references only (in written order); no media resolved yet
	for i, exp := range expected {
		ref := post.Collections[i]
		if !equalStringSlices(ref.MediaRefs, exp.refs) {
			t.Errorf("ref[%d] %s/%s: expected raw image refs %v, got %v", i, exp.collection, exp.item, exp.refs, ref.MediaRefs)
		}
		if len(ref.Media) != 0 {
			t.Errorf("ref[%d] %s/%s: expected no media resolved at parse time, got %v", i, exp.collection, exp.item, ref.Media)
		}
	}

	post = resolveSinglePostCollectionMedia(post, defaultConfig())

	if len(post.Warnings) != 0 {
		t.Fatalf("expected no warnings after media resolution, got %v", post.Warnings)
	}
	for i, exp := range expected {
		ref := post.Collections[i]
		if ref.Collection != exp.collection || ref.Item != exp.item {
			t.Errorf("ref[%d]: expected %s/%s, got %s/%s", i, exp.collection, exp.item, ref.Collection, ref.Item)
		}
		if len(ref.Media) != len(exp.uris) {
			t.Errorf("ref[%d] %s/%s: expected %d media, got %d", i, exp.collection, exp.item, len(exp.uris), len(ref.Media))
			continue
		}
		for j, uri := range exp.uris {
			if ref.Media[j].Uri != uri {
				t.Errorf("ref[%d] media[%d]: expected URI %q, got %q", i, j, uri, ref.Media[j].Uri)
			}
			if ref.Media[j].Type != Image {
				t.Errorf("ref[%d] media[%d]: expected Image type", i, j)
			}
		}
	}
}

func TestCollectionsMetadataWarnings(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "coll-warn-post", []string{"video.mp4"})

	postContent := `---
date: 2026-01-15
collections:
  Board Games:
    - Game 1: no-such-image.jpg
    - Game 2: video.mp4
    - 12345
  Books: not-a-list
---

Post body.`

	post := parsePost("coll-warn-post", postContent, defaultConfig(), resLoader)
	post = resolveSinglePostCollectionMedia(post, defaultConfig())

	// valid refs are kept (without the unresolvable/non-image media)
	if len(post.Collections) != 2 {
		t.Fatalf("expected 2 collection refs, got %d: %+v", len(post.Collections), post.Collections)
	}
	for _, ref := range post.Collections {
		if len(ref.Media) != 0 {
			t.Errorf("ref %s/%s: expected no media, got %+v", ref.Collection, ref.Item, ref.Media)
		}
	}

	expectedWarnings := []string{
		"no-such-image.jpg", // unresolved image reference
		"video.mp4",         // not an image
		"12345",             // malformed item entry (not a string or name→image map)
		"Books",             // malformed item list (not a list)
	}
	for _, exp := range expectedWarnings {
		found := false
		for _, w := range post.Warnings {
			if strings.Contains(w, exp) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected a warning mentioning %q, got %v", exp, post.Warnings)
		}
	}
}

func TestCollectionDirectiveInPage(t *testing.T) {
	pageContent := `---
title: Travel Destinations
meta-collection: Travel Destinations
---

Intro text.

{collection: Board Games}

More text.

{collection:board-games}
{collection: Настольные игры}
`

	resLoader := testResLoader()
	page := parsePage("travel", pageContent, defaultConfig(), resLoader)

	if len(page.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", page.Warnings)
	}

	// directive is replaced with a deterministic placeholder (expanded at process time)
	expectedPlaceholder := ":@@@:collection:board-games:@@@:"
	if cnt := strings.Count(page.Body, expectedPlaceholder); cnt != 2 {
		t.Errorf("expected 2 %q placeholders in body, got %d (body: %s)", expectedPlaceholder, cnt, page.Body)
	}
	if !strings.Contains(page.Body, ":@@@:collection:настольные-игры:@@@:") {
		t.Errorf("expected unicode collection placeholder in body, got: %s", page.Body)
	}
	if strings.Contains(page.Body, "{collection") {
		t.Errorf("raw directive left in body: %s", page.Body)
	}

	// referenced collection URIs are recorded (deduplicated)
	expectedRefs := []string{"board-games", "настольные-игры"}
	if !slices.Equal(page.CollectionRefs, expectedRefs) {
		t.Errorf("expected CollectionRefs %v, got %v", expectedRefs, page.CollectionRefs)
	}

	// meta collection definition is parsed
	if page.MetaCollection != "Travel Destinations" {
		t.Errorf("expected MetaCollection %q, got %q", "Travel Destinations", page.MetaCollection)
	}
}

func TestCollectionDirectiveInPostWarns(t *testing.T) {
	postContent := `---
date: 2026-07-01
---

Post body.

{collection: Board Games}
`

	resLoader := testResLoader()
	post := parsePost("test-post", postContent, defaultConfig(), resLoader)

	found := false
	for _, w := range post.Warnings {
		if strings.Contains(w, "only supported in pages") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a pages-only warning, got %v", post.Warnings)
	}
	if strings.Contains(post.Body, "{collection") || strings.Contains(post.Body, ":@@@:collection:") {
		t.Errorf("collection directive must render nothing in posts, body: %s", post.Body)
	}
}

func TestMetaCollectionsMetadata(t *testing.T) {
	postContent := `---
date: 2026-07-01
meta-collections:
  - Travel Destinations
  - " Travel Destinations "
  - Another Meta
  - 12345
---

Post body.`

	resLoader := testResLoader()
	post := parsePost("test-post", postContent, defaultConfig(), resLoader)

	// trimmed, deduplicated, valid entries kept
	expected := []string{"Travel Destinations", "Another Meta"}
	if !slices.Equal(post.MetaCollections, expected) {
		t.Errorf("expected MetaCollections %v, got %v", expected, post.MetaCollections)
	}
	// malformed (non-string) entry produces a warning
	found := false
	for _, w := range post.Warnings {
		if strings.Contains(w, "12345") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a malformed meta-collections warning mentioning 12345, got %v", post.Warnings)
	}
}

// testResLoader returns a resourceLoader backed by the default theme templates
// (resolved relative to the repo layout) with no includes.
func testResLoader() resourceLoader {
	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	return resourceLoader{
		config: defaultConfig(),
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			return nil, nil
		},
	}
}

func TestNumericTagIsReadAsText(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("a numeric tag must not panic: %v", r)
		}
	}()
	p := parsePost("sample", "---\ntags:\n  - 2026\n  - TagA\n---\n\nBody", defaultConfig(), testResLoader())
	if !slices.Equal(p.Tags, []string{"2026", "TagA"}) || len(p.Errors) != 0 {
		t.Errorf("unexpected tags %q, errors %q", p.Tags, p.Errors)
	}
}

func TestOnlyMarkdownFilesAreContent(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":          "---\ndate: 2026-01-01\n---\n\nCurrent text",
		"posts/a.md~":         "Backup text",
		"posts/a.md___old___": "Backup text",
		"posts/.a.md.swp":     "Backup text",
		"posts/._a.md":        "Backup text",
		"posts/todo.txt":      "Backup text",
		"pages/b.md":          "Page text",
		"pages/b.md~":         "Backup text",
		"pages/.b.md.swp":     "Backup text",
		"posts/UPPERCASE.MD":  "---\ndate: 2026-01-01\n---\n\nUppercase text",
	})
	// this is how emacs marks a file that is being edited: a link that leads nowhere
	if err := os.Symlink("user@host.123", "posts/.#a.md"); err != nil {
		t.Log("symlinks are not supported: ", err)
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("other files must be ignored: %v", r)
		}
	}()

	requireErrorsContaining(t, generateSite(config))

	home := readTestFile(t, "deploy/index.html")
	if !strings.Contains(home, "Current text") || !strings.Contains(home, "Uppercase text") {
		t.Error("all the markdown files must be generated")
	}
	if strings.Contains(home, "Backup text") || strings.Contains(readTestFile(t, "deploy/search.json"), "backup") {
		t.Error("other files must not be published")
	}
	pages, posts := readDirIfExists("deploy/page"), readDirIfExists("deploy/post")
	if len(pages) != 1 || len(posts) != 2 {
		t.Errorf("expected 1 page and 2 posts, got %d and %d", len(pages), len(posts))
	}
}

func TestParsingSkipsFileThatDisappears(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "A", "posts/b.md": "B", "pages/a.md": "A"})
	for _, dir := range []string{markdownPostsDirName, markdownPagesDirName} {
		entries := listMarkdownFiles(dir)
		deleteFile(filepath.Join(dir, "a.md"))
		for _, entry := range entries {
			_, ok := readMarkdownFile(dir, entry.Name())
			if ok != (entry.Name() == "b.md") {
				t.Errorf("%s/%s: unexpected result: %v", dir, entry.Name(), ok)
			}
		}
	}
	if posts := parsePosts(config, getResourceLoader(config), nil, false); len(posts) != 1 {
		t.Errorf("expected 1 post, got %d", len(posts))
	}
}

func TestTextAroundDirectivesInFeedAndSearch(t *testing.T) {
	config := newTestSite(t, nil)
	resLoader := getResourceLoader(config)
	for body, expected := range map[string][2]string{
		"See [one]({%post:b%}) and also [Two]({% page: c %}) for more.": {
			"See [one](/post/b.html) and also [Two](/page/c.html) for more.",
			"see [one]() and also [two]() for more.",
		},
		"[Some Tag]({%tag%}), [x]({%tag:Other Tag%}), [y]({%search:a b%})": {
			"[Some Tag](/tags/some-tag/), [x](/tags/other-tag/), [y](/search.html?q=a%20b)",
			"[some tag](), [x](), [y]()",
		},
		"a {media:1|1: caption} b {media} c":             {"a b c", "a b c"},
		"{with-media(p=1):1} Text {/} end":               {"Text end", "text end"},
		"{cols(3:1)}{col(a=l)}Left{/}{col}Right{/}{//}":  {"Left Right", "left right"},
		"{embed:youtu.be/x} t {collection: Some Name} u": {"t u", "t u"},
		"x {{# file.html #}} y {{# file.html #}} z":      {"x y z", "x y z"},
		"`{\"a\": {\"b\": 1}}` and `{{ .Title }}` stay, as on the page": {
			"`{\"a\": {\"b\": 1}}` and `{{ .Title }}` stay, as on the page",
			"`{\"a\": {\"b\": 1}}` and `{{ .title }}` stay, as on the page",
		},
	} {
		p := parsePost("a", "---\ndate: 2026-01-01\n---\n\n"+body, config, resLoader)
		if p.FeedContent != expected[0] {
			t.Errorf("%q in the feed:\nexpected %q\ngot      %q", body, expected[0], p.FeedContent)
		}
		if search := strings.TrimSpace(p.SearchData.Content); search != expected[1] {
			t.Errorf("%q in the search:\nexpected %q\ngot      %q", body, expected[1], search)
		}
	}
}

func TestDollarSignsInMetadata(t *testing.T) {
	config := newTestSite(t, nil)
	p := parsePost("a", "---\ndate: 2026-01-01\ntitle: Costs $5 and ${x} or $name today\ntags:\n\t- US$1\n---\n\nPay $5 or ${x}", config, getResourceLoader(config))
	if expected := "Costs $5 and ${x} or $name today"; p.Title != expected {
		t.Errorf("expected title %q, got %q", expected, p.Title)
	}
	if !slices.Equal(p.Tags, []string{"US$1"}) {
		t.Errorf("unexpected tags: %q", p.Tags)
	}
	if !strings.Contains(p.Body, "Pay $5 or ${x}") {
		t.Errorf("unexpected body: %s", p.Body)
	}
}
