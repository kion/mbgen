package app

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"cloud.google.com/go/civil"
)

const testSiteName = "[TEST SITE]"
const globalIncludeHeaderContent = "[TEST HEADER - GLOBAL LEVEL]"
const themeIncludeHeaderContent = "[TEST HEADER - THEME LEVEL]"

var expectedNonIndexFileContent = /* const */ []string{
	"<title>" + testSiteName + " - %s</title>",
}

var trimRegexp = /* const */ regexp.MustCompile(`\n+\s+`)

func TestWithoutCustomHomePage(t *testing.T) {
	basicTest(t, false)
}

func TestWithCustomHomePage(t *testing.T) {
	basicTest(t, true)
}

func basicTest(t *testing.T, customHomePage bool) {

	page1Id := "test-page-1"
	page1 := page{
		Id:    page1Id,
		Title: "Test Page 1 Title",
		Body:  "Test Page 1 Body",
	}

	page2Id := "test-page-2"
	page2 := page{
		Id:    page2Id,
		Title: "Test Page 2 Title",
		Body:  "Test Page 2 Body",
	}

	pages := []page{page1, page2}

	tag1 := "tag1"
	tag2 := "tag2"
	tag3 := "tag3"

	tags := []string{tag1, tag2, tag3}

	post1Id := "post-1"
	post1 := post{
		Id:    post1Id,
		Title: "Test Post 1 Title",
		Body:  "Test Post 1 Body",
		Tags:  []string{tag1, tag2},
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")
	post1.Time, _ = civil.ParseTime("19:15:00")

	post2Id := "post-2"
	post2 := post{
		Id:    post2Id,
		Title: "Test Post 2 Title",
		Body:  "Test Post 2 Body",
		Tags:  []string{tag1, tag3},
	}
	post2.Date, _ = civil.ParseDate("2023-09-01")
	post2.Time, _ = civil.ParseTime("09:05:00")

	posts := []post{post1, post2}

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName

	if customHomePage {
		config.homePage = page1Id
	}

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	expectedIndexFile := deployDirName + "/" + indexPageFileName
	expectedPost1File := deployDirName + "/" + deployPostDirName + "/" + post1.Id + contentFileExtension
	expectedPost2File := deployDirName + "/" + deployPostDirName + "/" + post2.Id + contentFileExtension
	expectedPage1File := deployDirName + "/" + deployPageDirName + "/" + page1.Id + contentFileExtension
	expectedPage2File := deployDirName + "/" + deployPageDirName + "/" + page2.Id + contentFileExtension
	expectedFiles := []string{
		expectedIndexFile,
		expectedPost1File,
		expectedPost2File,
		expectedPage2File,
	}

	for _, tag := range tags {
		expectedFiles = append(expectedFiles, deployDirName+"/"+deployTagsDirName+"/"+normalizeURIString(tag)+"/"+indexPageFileName)
	}

	if !customHomePage {
		expectedFiles = append(expectedFiles, expectedPage1File)
	}

	expectedAnyFileContent := []string{
		"<header>" + globalIncludeHeaderContent + themeIncludeHeaderContent + "</header>",
	}

	var expectedIndexFileContent []string

	if customHomePage {
		expectedIndexFileContent = append(expectedIndexFileContent,
			"<title>"+testSiteName+" - "+page1.Title+"</title>")
	} else {
		expectedIndexFileContent = append(expectedIndexFileContent,
			"<title>"+testSiteName+"</title>")
		for _, post := range posts {
			expectedIndexFileContent = append(expectedIndexFileContent, "<a href=\"/"+deployPostDirName+"/"+post.Id+contentFileExtension+"\"")
			for _, epc := range getExpectedPostFileContent(post) {
				expectedIndexFileContent = append(expectedIndexFileContent, epc)
			}
		}
	}

	for _, ef := range expectedFiles {
		outputFileContent, ok := output[ef]
		if !ok {
			t.Error("Missing expected output file: " + ef)
		} else {
			for _, ec := range expectedAnyFileContent {
				if !strings.Contains(outputFileContent, ec) {
					missingExpectedContentError(t, ef, ec)
				}
			}
			if ef == expectedIndexFile {
				for _, ec := range expectedIndexFileContent {
					if !strings.Contains(outputFileContent, ec) {
						missingExpectedContentError(t, ef, ec)
					}
				}
			} else {
				for _, page := range pages {
					if strings.Contains(ef, page.Id+contentFileExtension) {
						verifyExpectedNonIndexOutputFileContentContainsPageContent(ef, outputFileContent, page, t)
					}
				}
				for _, post := range posts {
					if strings.Contains(ef, post.Id+contentFileExtension) {
						verifyExpectedNonIndexOutputFileContentContainsPostContent(ef, outputFileContent, post, t)
					}
				}
				for _, tag := range tags {
					if strings.Contains(ef, normalizeURIString(tag)+contentFileExtension) {
						for _, post := range posts {
							if slices.Contains(post.Tags, tag) {
								verifyExpectedNonIndexOutputFileContentContainsPostContent(ef, outputFileContent, post, t)
							}
						}
						break
					}
				}
			}
		}
	}

}

func TestPagination1(t *testing.T) {
	testPagination(t, 19)
}

func TestPagination2(t *testing.T) {
	testPagination(t, 40)
}

func TestPagination3(t *testing.T) {
	testPagination(t, 59)
}

func testPagination(t *testing.T, postCnt int) {

	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	tag1 := "tag1"
	tag2 := "tag2"

	tagCnt := map[string]int{tag1: 0, tag2: 0}

	for i := 1; i <= postCnt; i++ {
		pn := strconv.Itoa(i)
		p := post{
			Id:    "post-" + pn,
			Title: "Test Post " + pn + " Title",
			Body:  "Test Post " + pn + " Body",
			Tags:  []string{tag1},
		}
		tagCnt[tag1] += 1
		if i < defaultPageSize {
			p.Tags = append(p.Tags, tag2)
			tagCnt[tag2] += 1
		}
		posts = append(posts, p)
	}

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	expectedFiles := []string{
		deployDirName + "/" + indexPageFileName,
	}

	unexpectedFiles := []string{
		deployDirName + "/" + deployTagsDirName + "/" + normalizeURIString(tag2) + "/2" + contentFileExtension,
	}

	totalPageCnt := postCnt / defaultPageSize
	if postCnt%defaultPageSize > 0 {
		totalPageCnt++
	}

	for i := 2; i <= totalPageCnt; i++ {
		expectedFiles = append(expectedFiles, deployDirName+"/"+deployPostsDirName+"/"+strconv.Itoa(i)+contentFileExtension)
	}

	for tag, cnt := range tagCnt {
		expectedFiles = append(expectedFiles, deployDirName+"/"+deployTagsDirName+"/"+normalizeURIString(tag)+"/"+indexPageFileName)
		if cnt > defaultPageSize {
			tagPageCnt := cnt / defaultPageSize
			if cnt%defaultPageSize > 0 {
				tagPageCnt++
			}
			for i := 2; i <= tagPageCnt; i++ {
				expectedFiles = append(expectedFiles, deployDirName+"/"+deployTagsDirName+"/"+normalizeURIString(tag)+"/"+strconv.Itoa(i)+contentFileExtension)
			}
		}
	}

	for _, ef := range expectedFiles {
		_, ok := output[ef]
		if !ok {
			t.Error("Missing expected output file: " + ef)
		}
	}

	for _, ef := range unexpectedFiles {
		_, ok := output[ef]
		if ok {
			t.Error("Unexpected output file: " + ef)
		}
	}

	for i := 1; i <= totalPageCnt; i++ {
		var outputFile string
		if i == 1 {
			outputFile = deployDirName + "/" + indexPageFileName
		} else {
			outputFile = deployDirName + "/" + deployPostsDirName + "/" + strconv.Itoa(i) + contentFileExtension
		}
		outputFileContent := output[outputFile]
		for j := (i - 1) * defaultPageSize; j < i*defaultPageSize && j < postCnt; j++ {
			verifyExpectedOutputFileContentContainsPostContent(outputFile, outputFileContent, posts[j], t)
		}
	}

	for tag, cnt := range tagCnt {
		for i := 1; i <= cnt; i++ {
			var outputFile string
			if i == 1 {
				outputFile = deployDirName + "/" + deployTagsDirName + "/" + normalizeURIString(tag) + "/" + indexPageFileName
			} else {
				outputFile = deployDirName + "/" + deployTagsDirName + "/" + normalizeURIString(tag) + "/" + strconv.Itoa(i) + contentFileExtension
			}
			outputFileContent := output[outputFile]
			for j := (i - 1) * defaultPageSize; j < i*defaultPageSize && j < cnt; j++ {
				verifyExpectedOutputFileContentContainsPostContent(outputFile, outputFileContent, posts[j], t)
			}
		}
	}

}

func processOutput(pages []page, posts []post,
	globalIncludes map[string]string,
	themeIncludes map[string]string,
	config appConfig) map[string]string {
	clearTemplateCaches()
	output := make(map[string]string)
	defaultThemeTemplatesDir := fmt.Sprintf("%s%c%s%c%s", "../../themes", os.PathSeparator, defaultThemeName, os.PathSeparator, "templates")
	process(pages, posts,
		resourceLoader{
			config: config,
			loadTemplate: func(templateFileName string) ([]byte, error) {
				templateFilePath := fmt.Sprintf("%s%c%s", defaultThemeTemplatesDir, os.PathSeparator, templateFileName)
				return os.ReadFile(templateFilePath)
			},
			loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
				var includeContent string
				var ok bool
				switch level {
				case Global:
					includeContent, ok = globalIncludes[includeFileName]
				case Theme:
					includeContent, ok = themeIncludes[includeFileName]
				}
				if ok {
					return []byte(includeContent), nil
				} else {
					return nil, nil
				}
			},
		},
		func(outputFilePath string, data []byte) bool {
			output[outputFilePath] = strings.ReplaceAll(string(trimRegexp.ReplaceAll(data, []byte(""))), "\n", "")
			return false
		})
	return output
}

func verifyExpectedNonIndexOutputFileContentContainsPageContent(outputFile string, outputFileContent string, p page, t *testing.T) {
	for _, ec := range expectedNonIndexFileContent {
		etc := fmt.Sprintf(ec, p.Title)
		if !strings.Contains(outputFileContent, etc) {
			missingExpectedContentError(t, outputFile, etc)
		}
		for _, epc := range getExpectedPageFileContent(p) {
			if !strings.Contains(outputFileContent, epc) {
				missingExpectedContentError(t, outputFile, epc)
			}
		}
	}
}

func verifyExpectedNonIndexOutputFileContentContainsPostContent(outputFile string, outputFileContent string, p post, t *testing.T) {
	for _, ec := range expectedNonIndexFileContent {
		etc := fmt.Sprintf(ec, p.Title)
		if !strings.Contains(outputFileContent, etc) {
			missingExpectedContentError(t, outputFile, etc)
		}
		for _, epc := range getExpectedPostFileContent(p) {
			if !strings.Contains(outputFileContent, epc) {
				missingExpectedContentError(t, outputFile, epc)
			}
		}
	}
}

func verifyExpectedOutputFileContentContainsPostContent(outputFile string, outputFileContent string, p post, t *testing.T) {
	for _, epc := range getExpectedPostFileContent(p) {
		if !strings.Contains(outputFileContent, epc) {
			missingExpectedContentError(t, outputFile, epc)
		}
	}
}

func getExpectedPageFileContent(p page) []string {
	expectedContent := []string{
		fmt.Sprintf("<header class=\"title\"><span class=\"title\">%s</span></header>", p.Title),
		fmt.Sprintf("<section class=\"content\">%s</section>", p.Body),
	}
	return expectedContent
}

func getExpectedPostFileContent(p post) []string {
	expectedContent := []string{
		fmt.Sprintf("<span class=\"title\">%s</span>", p.Title),
		fmt.Sprintf("<section class=\"content\">%s</section>", p.Body),
	}
	if !p.Date.IsZero() {
		expectedContent = append(expectedContent, fmt.Sprintf("<span class=\"date\">%s</span>", p.FmtDate()))
	}
	if !p.Time.IsZero() {
		expectedContent = append(expectedContent, fmt.Sprintf("<span class=\"time\">%s</span>", p.FmtTime()))
	}
	if len(p.Tags) > 0 {
		expectedTagsContent := "<span class=\"tags\">"
		for _, tag := range p.Tags {
			expectedTagsContent += fmt.Sprintf("<a class=\"tag\" href=\"/tags/%s/\">%s</a>", normalizeURIString(tag), tag)
		}
		expectedTagsContent += "</span>"
		expectedContent = append(expectedContent, expectedTagsContent)
	}
	return expectedContent
}

func missingExpectedContentError(t *testing.T, fileName string, expectedContent string) {
	t.Errorf("Processed file - %s - is missing expected content: %s", fileName, expectedContent)
}

func TestFeedGenerationRSS(t *testing.T) {
	testFeedGeneration(t, []string{feedFormatRSS})
}

func TestFeedGenerationAtom(t *testing.T) {
	testFeedGeneration(t, []string{feedFormatAtom})
}

func TestFeedGenerationJSON(t *testing.T) {
	testFeedGeneration(t, []string{feedFormatJSON})
}

func TestFeedGenerationAll(t *testing.T) {
	testFeedGeneration(t, []string{feedFormatRSS, feedFormatAtom, feedFormatJSON})
}

func testFeedGeneration(t *testing.T, feedFormats []string) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	post1 := post{
		Id:          "post-1",
		Title:       "Test Post 1 Title",
		Body:        "Test Post 1 Body",
		FeedContent: "Test Post 1 Body",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")
	post1.Time, _ = civil.ParseTime("19:15:00")

	post2 := post{
		Id:          "post-2",
		Title:       "Test Post 2 Title",
		Body:        "Test Post 2 Body",
		FeedContent: "Test Post 2 Body",
	}
	post2.Date, _ = civil.ParseDate("2023-07-15")

	posts = []post{post1, post2}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = feedFormats
	config.feedPostCnt = 2
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	for _, format := range feedFormats {
		var expectedFeedFile string
		switch format {
		case feedFormatRSS:
			expectedFeedFile = deployDirName + "/" + feedFileNameRSS
		case feedFormatAtom:
			expectedFeedFile = deployDirName + "/" + feedFileNameAtom
		case feedFormatJSON:
			expectedFeedFile = deployDirName + "/" + feedFileNameJSON
		}

		feedContent, ok := output[expectedFeedFile]
		if !ok {
			t.Error("Missing expected feed file: " + expectedFeedFile)
			continue
		}

		if !strings.Contains(feedContent, config.siteBaseURL) {
			t.Errorf("Feed %s missing siteBaseURL", expectedFeedFile)
		}

		for _, post := range posts {
			if !strings.Contains(feedContent, post.FmtDate()) {
				t.Errorf("Feed %s missing post date: %s", expectedFeedFile, post.FmtDate())
			}
		}
	}
}

func TestFeedExcerptGeneration(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test post with multiple sentences (should extract first 3)
	post1 := post{
		Id:          "post-1",
		Title:       "Multi-Sentence Post",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence here. Second sentence here. Third sentence here. Fourth sentence should not appear. Fifth sentence also not.",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	posts = []post{post1}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	config.enableSearch = false
	config.feedPostViewOnWebsiteLinkText = "Read more"

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// should contain first three sentences
	if !strings.Contains(feedContent, "First sentence here") {
		t.Error("Feed missing first sentence")
	}
	if !strings.Contains(feedContent, "Second sentence here") {
		t.Error("Feed missing second sentence")
	}
	if !strings.Contains(feedContent, "Third sentence here") {
		t.Error("Feed missing third sentence")
	}

	// should NOT contain fourth and fifth sentences
	if strings.Contains(feedContent, "Fourth sentence should not appear") {
		t.Error("Feed should not contain fourth sentence")
	}
	if strings.Contains(feedContent, "Fifth sentence also not") {
		t.Error("Feed should not contain fifth sentence")
	}

	// should contain ellipsis for truncation
	if !strings.Contains(feedContent, "...") {
		t.Error("Feed should contain ellipsis for truncated content")
	}

	// should contain view on website link
	if !strings.Contains(feedContent, "Read more") {
		t.Error("Feed missing view on website link text")
	}
	if !strings.Contains(feedContent, "https://example.com/post/post-1.html") {
		t.Error("Feed missing view on website link URL")
	}
}

func TestFeedExcerptWordFallback(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test post with very long single sentence - exceeds 3 sentence limit but tests word handling
	longText := ""
	for i := 1; i <= 100; i++ {
		longText += "word" + strconv.Itoa(i) + " "
	}
	longText = strings.TrimSpace(longText) + "."

	post1 := post{
		Id:          "post-long-sentence",
		Title:       "Post With Long Sentence",
		Body:        "<p>Test body</p>",
		FeedContent: longText,
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	posts = []post{post1}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// should contain the single long sentence (treated as 1 of 3 allowed sentences)
	if !strings.Contains(feedContent, "word1") {
		t.Error("Feed missing first word")
	}
	if !strings.Contains(feedContent, "word100") {
		t.Error("Feed missing last word of sentence")
	}

	// should NOT contain ellipsis since this is the complete content (1 sentence that is the entire post)
	if strings.Contains(feedContent, "...") {
		t.Error("Feed should not contain ellipsis when content is complete")
	}
}

func TestFeedTitleWithoutPostTitle(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// post without title but with tags: tags should NOT be added to the feed title
	post1 := post{
		Id:          "post-with-tags",
		Title:       "", // no title
		Body:        "<p>Test body</p>",
		FeedContent: "Post content here.",
		Tags:        []string{"Cycling", "Adventure", "Travel"},
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")
	post1.Time, _ = civil.ParseTime("14:30:00")

	posts = []post{post1}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	if !strings.Contains(feedContent, "2023-08-01 14:30") {
		t.Error("Feed title missing date and time")
	}
	// tags must NOT appear in the feed item title
	for _, forbidden := range []string{"#Cycling", "#Adventure", "#Travel"} {
		if strings.Contains(feedContent, forbidden) {
			t.Errorf("Feed item title should not contain tag %q", forbidden)
		}
	}

	// also verify at the function level
	title := buildFeedItemTitle(post1)
	if title != "2023-08-01 14:30" {
		t.Errorf("buildFeedItemTitle = %q, want %q", title, "2023-08-01 14:30")
	}
}

func TestFeedRelativeURLConversion(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	post1 := post{
		Id:          "post-with-links",
		Title:       "Post With Links",
		Body:        "<p>Test body</p>",
		Tags:        []string{"Technology", "Programming"},
		FeedContent: "Check out [my page](/page/about) and tags like [#Technology](/tags/technology/) and [#Programming](/tags/programming/).",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	posts = []post{post1}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// relative URLs should be converted to absolute
	if !strings.Contains(feedContent, "https://example.com/page/about") {
		t.Error("Feed should contain absolute URL for page link")
	}
	if !strings.Contains(feedContent, "https://example.com/tags/technology") {
		t.Error("Feed should contain absolute URL for technology tag")
	}
	if !strings.Contains(feedContent, "https://example.com/tags/programming") {
		t.Error("Feed should contain absolute URL for programming tag")
	}

	// should NOT contain relative URLs
	if strings.Contains(feedContent, `href="/page/about"`) {
		t.Error("Feed should not contain relative URL")
	}
}

func TestFeedExcerptNoDoublePeriods(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test post with multiple sentences - verify no double periods
	post1 := post{
		Id:          "post-periods",
		Title:       "Test Periods",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence. Second sentence. Third sentence. Fourth sentence.",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	posts = []post{post1}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// should NOT contain double periods
	if strings.Contains(feedContent, "sentence.. ") {
		t.Error("Feed should not contain double periods")
	}

	// should contain properly spaced sentences
	if !strings.Contains(feedContent, "First sentence.") {
		t.Error("Feed missing first sentence with period")
	}
	if !strings.Contains(feedContent, "Second sentence.") {
		t.Error("Feed missing second sentence with period")
	}
	if !strings.Contains(feedContent, "Third sentence.") {
		t.Error("Feed missing third sentence with period")
	}
}

func TestFeedExcerptEllipsisOnlyWhenTruncated(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test post with exactly 3 sentences - should NOT have ellipsis
	post1 := post{
		Id:          "post-exact-three",
		Title:       "Exact Three Sentences",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence here. Second sentence here. Third sentence here.",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	// test post with less than 3 sentences - should NOT have ellipsis
	post2 := post{
		Id:          "post-two-sentences",
		Title:       "Two Sentences",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence. Second sentence.",
	}
	post2.Date, _ = civil.ParseDate("2023-08-02")

	// test post with more than 3 sentences - SHOULD have ellipsis
	post3 := post{
		Id:          "post-four-sentences",
		Title:       "Four Sentences",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence. Second sentence. Third sentence. Fourth sentence.",
	}
	post3.Date, _ = civil.ParseDate("2023-08-03")

	posts = []post{post1, post2, post3}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 3
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// Extract individual feed items for each post
	// For post1 (exactly 3 sentences): should NOT have ellipsis
	if strings.Contains(feedContent, "Exact Three Sentences") {
		// Check that this post's content doesn't have ellipsis
		// This is tricky to verify in the full feed, but we can check that
		// "Third sentence here..." doesn't appear (would be double periods + ellipsis)
		if strings.Contains(feedContent, "Third sentence here...") {
			t.Error("Post with exactly 3 sentences should not have ellipsis")
		}
	}

	// For post3 (4 sentences): SHOULD have ellipsis after third sentence
	if strings.Contains(feedContent, "Four Sentences") {
		if !strings.Contains(feedContent, "Third sentence...") {
			t.Error("Post with more than 3 sentences should have ellipsis")
		}
		if strings.Contains(feedContent, "Fourth sentence") {
			t.Error("Fourth sentence should not appear in truncated excerpt")
		}
	}
}

func TestFeedExcerptAbbreviations(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test post with abbreviations - should not break on "i.e." or "e.g."
	post1 := post{
		Id:          "post-abbreviations",
		Title:       "Post With Abbreviations",
		Body:        "<p>Test body</p>",
		FeedContent: "This is about microblogging, i.e. short form content. You can use it for notes, e.g. daily observations. There are many benefits to this approach.",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	posts = []post{post1}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 1
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// should contain full sentences with abbreviations intact
	if !strings.Contains(feedContent, "i.e. short form content") {
		t.Error("Feed should preserve 'i.e.' abbreviation within sentence")
	}
	if !strings.Contains(feedContent, "e.g. daily observations") {
		t.Error("Feed should preserve 'e.g.' abbreviation within sentence")
	}

	// should extract all 3 sentences (not break on abbreviations)
	if !strings.Contains(feedContent, "This is about microblogging") {
		t.Error("Feed missing first sentence")
	}
	if !strings.Contains(feedContent, "You can use it for notes") {
		t.Error("Feed missing second sentence")
	}
	if !strings.Contains(feedContent, "There are many benefits") {
		t.Error("Feed missing third sentence")
	}
}

func TestFeedExcerptExclamationAndQuestionMarks(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test post with sentences ending in !, ?, and .
	post1 := post{
		Id:          "post-mixed-punctuation",
		Title:       "Post With Mixed Punctuation",
		Body:        "<p>Test body</p>",
		FeedContent: "This is exciting! Can you believe it? Yes, I can. This fourth sentence should not appear.",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	// test post with only exclamation marks
	post2 := post{
		Id:          "post-exclamations",
		Title:       "Post With Exclamations",
		Body:        "<p>Test body</p>",
		FeedContent: "First exciting thing! Second exciting thing! Third exciting thing! Fourth should not appear!",
	}
	post2.Date, _ = civil.ParseDate("2023-08-02")

	// test post with only question marks
	post3 := post{
		Id:          "post-questions",
		Title:       "Post With Questions",
		Body:        "<p>Test body</p>",
		FeedContent: "What is this? How does it work? Why does it matter? When will it happen?",
	}
	post3.Date, _ = civil.ParseDate("2023-08-03")

	posts = []post{post1, post2, post3}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 3
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// Post 1: mixed punctuation
	if !strings.Contains(feedContent, "This is exciting!") {
		t.Error("Feed should contain sentence ending with exclamation mark")
	}
	if !strings.Contains(feedContent, "Can you believe it?") {
		t.Error("Feed should contain sentence ending with question mark")
	}
	if !strings.Contains(feedContent, "Yes, I can.") {
		t.Error("Feed should contain sentence ending with period")
	}
	if strings.Contains(feedContent, "This fourth sentence should not appear") {
		t.Error("Fourth sentence should not appear in excerpt")
	}

	// Post 2: only exclamations - should extract 3 sentences
	// Since content is truncated, final punctuation will be replaced with ...
	if !strings.Contains(feedContent, "First exciting thing!") {
		t.Error("Feed should contain first exclamation sentence")
	}
	if !strings.Contains(feedContent, "Second exciting thing!") {
		t.Error("Feed should contain second exclamation sentence")
	}
	if !strings.Contains(feedContent, "Third exciting thing...") {
		t.Error("Feed should contain third exclamation sentence with ellipsis (truncated)")
	}
	if strings.Contains(feedContent, "Fourth should not appear") {
		t.Error("Fourth exclamation sentence should not appear in excerpt")
	}

	// Post 3: only questions - should extract 3 sentences
	// Since content is truncated, final punctuation will be replaced with ...
	if !strings.Contains(feedContent, "What is this?") {
		t.Error("Feed should contain first question")
	}
	if !strings.Contains(feedContent, "How does it work?") {
		t.Error("Feed should contain second question")
	}
	if !strings.Contains(feedContent, "Why does it matter...") {
		t.Error("Feed should contain third question with ellipsis (truncated)")
	}
	if strings.Contains(feedContent, "When will it happen") {
		t.Error("Fourth question should not appear in excerpt")
	}
}

func TestFeedExcerptEllipsisReplacementForAllPunctuation(t *testing.T) {
	var pages []page
	var posts []post

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}

	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// test truncated content ending with period - should become ...
	post1 := post{
		Id:          "post-truncated-period",
		Title:       "Truncated Period",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence. Second sentence. Third sentence. Fourth sentence not shown.",
	}
	post1.Date, _ = civil.ParseDate("2023-08-01")

	// test truncated content ending with exclamation - should become ...
	post2 := post{
		Id:          "post-truncated-exclamation",
		Title:       "Truncated Exclamation",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence! Second sentence! Third sentence! Fourth not shown!",
	}
	post2.Date, _ = civil.ParseDate("2023-08-02")

	// test truncated content ending with question - should become ...
	post3 := post{
		Id:          "post-truncated-question",
		Title:       "Truncated Question",
		Body:        "<p>Test body</p>",
		FeedContent: "First sentence? Second sentence? Third sentence? Fourth not shown?",
	}
	post3.Date, _ = civil.ParseDate("2023-08-03")

	posts = []post{post1, post2, post3}

	config := defaultConfig()
	config.siteBaseURL = "https://example.com"
	config.siteName = testSiteName
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 3
	config.enableSearch = false

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	feedFile := deployDirName + "/" + feedFileNameRSS
	feedContent, ok := output[feedFile]
	if !ok {
		t.Fatal("Missing expected feed file")
	}

	// Post 1: truncated with period - should have "..." not "...."
	if strings.Contains(feedContent, "Third sentence....") {
		t.Error("Should not have quadruple periods (period + ellipsis)")
	}
	if !strings.Contains(feedContent, "Third sentence...") {
		t.Error("Truncated content ending with period should show ellipsis")
	}

	// Post 2: truncated with exclamation - should replace ! with ...
	if strings.Contains(feedContent, "Third sentence!...") {
		t.Error("Should not have exclamation + ellipsis, should replace ! with ...")
	}
	if !strings.Contains(feedContent, "Third sentence...") {
		t.Error("Truncated content ending with exclamation should replace with ellipsis")
	}

	// Post 3: truncated with question - should replace ? with ...
	if strings.Contains(feedContent, "Third sentence?...") {
		t.Error("Should not have question mark + ellipsis, should replace ? with ...")
	}
	if !strings.Contains(feedContent, "Third sentence...") {
		t.Error("Truncated content ending with question should replace with ellipsis")
	}
}

func TestTagIndexPreservesOriginalTitles(t *testing.T) {
	var pages []page

	globalIncludes := map[string]string{
		"header.html": globalIncludeHeaderContent,
	}
	themeIncludes := map[string]string{
		"header.html": themeIncludeHeaderContent,
	}

	// three posts using differently-cased labels that normalize to the same URI
	postA := post{Id: "post-a", Title: "Post A", Body: "body A", Tags: []string{"Three Word Tag"}}
	postB := post{Id: "post-b", Title: "Post B", Body: "body B", Tags: []string{"Three word tag"}}
	postC := post{Id: "post-c", Title: "Post C", Body: "body C", Tags: []string{"Three Word Tag"}}
	posts := []post{postA, postB, postC}

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName

	output := processOutput(pages, posts, globalIncludes, themeIncludes, config)

	tagIndexPath := deployDirName + "/" + deployTagsDirName + "/" + indexPageFileName
	tagIndexContent, ok := output[tagIndexPath]
	if !ok {
		t.Fatal("Missing tag index output file: " + tagIndexPath)
	}

	// both distinct original labels should appear on the index
	if !strings.Contains(tagIndexContent, `<span class="tag-title">Three Word Tag</span>`) {
		t.Error("Tag index should render label 'Three Word Tag' as-is")
	}
	if !strings.Contains(tagIndexContent, `<span class="tag-title">Three word tag</span>`) {
		t.Error("Tag index should render label 'Three word tag' as-is")
	}

	// both entries must link to the same normalized URI
	if strings.Count(tagIndexContent, `href="/tags/three-word-tag/"`) < 2 {
		t.Error("Tag index should contain at least two links to /tags/three-word-tag/")
	}

	// per-title counts: 'Three Word Tag' => 2, 'Three word tag' => 1
	if !strings.Contains(tagIndexContent, `Three Word Tag</span>&nbsp;<span class="tag-cnt">(2)</span>`) {
		t.Error("Tag index count for 'Three Word Tag' should be 2")
	}
	if !strings.Contains(tagIndexContent, `Three word tag</span>&nbsp;<span class="tag-cnt">(1)</span>`) {
		t.Error("Tag index count for 'Three word tag' should be 1")
	}

	// exactly one per-tag listing page should be produced; it should list all three posts
	perTagPath := deployDirName + "/" + deployTagsDirName + "/" + "three-word-tag" + "/" + indexPageFileName
	perTagContent, ok := output[perTagPath]
	if !ok {
		t.Fatalf("Missing per-tag listing page: %s", perTagPath)
	}
	for _, p := range posts {
		if !strings.Contains(perTagContent, "/"+deployPostDirName+"/"+p.Id+contentFileExtension) {
			t.Errorf("Per-tag page should link to post %s", p.Id)
		}
	}

	// no per-tag page should exist under the raw/uppercased title variants
	for _, badSeg := range []string{"Three Word Tag", "Three word tag", "THREE WORD TAG"} {
		badPath := deployDirName + "/" + deployTagsDirName + "/" + badSeg + "/" + indexPageFileName
		if _, exists := output[badPath]; exists {
			t.Errorf("Unexpected per-tag page generated at %q", badPath)
		}
	}
}

func TestCollapseBlankLines(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "no blank lines",
			input:    "<h1>a</h1>\n<p>b</p>\n",
			expected: "<h1>a</h1>\n<p>b</p>\n",
		},
		{
			name:     "collapses runs of blank lines",
			input:    "<h1>a</h1>\n\n\n<p>b</p>\n",
			expected: "<h1>a</h1>\n<p>b</p>\n",
		},
		{
			name:     "collapses whitespace-only lines",
			input:    "<h1>a</h1>\n    \n\t\n   \n<p>b</p>\n",
			expected: "<h1>a</h1>\n<p>b</p>\n",
		},
		{
			name:     "preserves blank lines inside <pre>",
			input:    "<h1>a</h1>\n\n\n<pre><code>line1\n\nline3\n</code></pre>\n\n\n<p>b</p>\n",
			expected: "<h1>a</h1>\n<pre><code>line1\n\nline3\n</code></pre>\n<p>b</p>\n",
		},
		{
			name:     "handles multiple <pre> blocks",
			input:    "<pre>x\n\ny</pre>\n\n\n<pre>a\n\n\nb</pre>\n\n\n<p>c</p>\n",
			expected: "<pre>x\n\ny</pre>\n<pre>a\n\n\nb</pre>\n<p>c</p>\n",
		},
		{
			name:     "preserves content inside <pre> with attributes",
			input:    "<pre class=\"language-go\">foo\n\nbar</pre>\n\n\n<p>x</p>\n",
			expected: "<pre class=\"language-go\">foo\n\nbar</pre>\n<p>x</p>\n",
		},
		{
			name:     "removes the indentation after a blank line only",
			input:    "<ul>\n  <li>a</li>\n\n  <li>b</li>\n  <li>c</li>\n</ul>",
			expected: "<ul>\n  <li>a</li>\n<li>b</li>\n  <li>c</li>\n</ul>",
		},
		{
			name:     "blank lines at the start and the end",
			input:    "\n\n<p>a</p>\n \n  ",
			expected: "\n<p>a</p>\n",
		},
		{
			name:     "keeps trailing spaces and Windows line breaks",
			input:    "<p>a</p>  \n  \r\n\r\n<p>b</p>",
			expected: "<p>a</p>  \n  \r\n\r\n<p>b</p>",
		},
		{
			name:     "empty input",
			input:    "",
			expected: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := string(collapseBlankLines([]byte(tc.input)))
			if got != tc.expected {
				t.Errorf("collapseBlankLines mismatch:\ninput:    %q\nexpected: %q\ngot:      %q", tc.input, tc.expected, got)
			}
		})
	}
}

func TestCollapseBlankLinesMatchesRegexp(t *testing.T) {
	blankLines := regexp.MustCompile(`\n[ \t]*(?:\n[ \t]*)+`)
	// no `<pre>`, since these blocks are left out before
	parts := []string{"\n", "\n", "\n", " ", "\t", "\r", "a", "é", "<", "<p>"}
	random := rand.New(rand.NewSource(1))
	for range 20000 {
		var html strings.Builder
		for range random.Intn(25) {
			html.WriteString(parts[random.Intn(len(parts))])
		}
		expected := blankLines.ReplaceAllString(html.String(), "\n")
		if got := string(collapseBlankLines([]byte(html.String()))); got != expected {
			t.Fatalf("%q: expected %q, got %q", html.String(), expected, got)
		}
	}
}

func TestGetFirstImageFromContent(t *testing.T) {
	img1 := media{Type: Image, Uri: "/media/post/p1/image1.jpg"}
	img2 := media{Type: Image, Uri: "/media/post/p1/image2.jpg"}
	vid1 := media{Type: Video, Uri: "/media/post/p1/clip1.mp4"}

	cases := []struct {
		name        string
		content     string
		mediaList   []media
		expectedURI string // empty string means expect nil
	}{
		{
			name:        "bare {media} returns first image",
			content:     "Some text.\n\n{media}",
			mediaList:   []media{img1, img2},
			expectedURI: img1.Uri,
		},
		{
			name:        "{media:name} returns named image",
			content:     "Some text.\n\n{media:image2.jpg}",
			mediaList:   []media{img1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "{media(props)} returns first image",
			content:     "Some text.\n\n{media(cc=2)}",
			mediaList:   []media{img1, img2},
			expectedURI: img1.Uri,
		},
		{
			name:        "{media(props):name} returns named image",
			content:     "Some text.\n\n{media(cc=2):image2.jpg}",
			mediaList:   []media{img1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "{with-media:name} returns named image",
			content:     "{with-media:image1.jpg}\n\nBody.\n\n{/}",
			mediaList:   []media{img1, img2},
			expectedURI: img1.Uri,
		},
		{
			name:        "{with-media(props)} returns first image",
			content:     "{with-media(cc=2,p=r,s=l)}\n\nBody.\n\n{/}",
			mediaList:   []media{img1, img2},
			expectedURI: img1.Uri,
		},
		{
			name:        "{with-media(props):name} returns named image",
			content:     "{with-media(p=r):image2.jpg}\n\nBody.\n\n{/}",
			mediaList:   []media{img1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "skips non-image entries when falling back",
			content:     "{media(cc=2)}",
			mediaList:   []media{vid1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "explicit post-specific wins over implicit (declared after)",
			content:     "{media}\n\n{with-media(p=l,s=l):image2.jpg}\n\nBody.\n\n{/}",
			mediaList:   []media{img1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "explicit post-specific wins over implicit (declared before)",
			content:     "{with-media:image2.jpg}\n\nBody.\n\n{/}\n\n{media}",
			mediaList:   []media{img1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "pattern returns first matching image",
			content:     "{media:*2}",
			mediaList:   []media{img1, img2},
			expectedURI: img2.Uri,
		},
		{
			name:        "pattern skips matching videos",
			content:     "{media:*1}",
			mediaList:   []media{vid1, img1},
			expectedURI: img1.Uri,
		},
		{
			name:        "pattern matching no image returns nil",
			content:     "{media:clip*}",
			mediaList:   []media{vid1, img1},
			expectedURI: "",
		},
		{
			name:        "empty mediaList returns nil",
			content:     "{media}",
			mediaList:   []media{},
			expectedURI: "",
		},
		{
			name:        "mediaList with no images returns nil",
			content:     "{media(cc=2)}",
			mediaList:   []media{vid1},
			expectedURI: "",
		},
	}

	config := defaultConfig()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := getFirstImageFromContent(tc.content, tc.mediaList, config)
			if tc.expectedURI == "" {
				if got != nil {
					t.Errorf("expected nil, got media with Uri=%q", got.Uri)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected image with Uri=%q, got nil", tc.expectedURI)
			}
			if got.Uri != tc.expectedURI {
				t.Errorf("expected Uri=%q, got Uri=%q", tc.expectedURI, got.Uri)
			}
		})
	}
}

// TestGetFirstImageFromContentSharedPriority covers the interaction with shared
// media (requires filesystem because shared resolution checks for file existence).
func TestGetFirstImageFromContentSharedPriority(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	sharedDir := fmt.Sprintf("%s/%s/%s", deployDirName, mediaDirName, sharedMediaDirName)
	if err := os.MkdirAll(sharedDir, 0755); err != nil {
		t.Fatal(err)
	}
	sharedFile := "shared-bg.jpg"
	if err := os.WriteFile(sharedDir+"/"+sharedFile, []byte("fake jpg"), 0644); err != nil {
		t.Fatal(err)
	}

	postImg1 := media{Type: Image, Uri: "/media/post/p1/image1.jpg"}
	postImg2 := media{Type: Image, Uri: "/media/post/p1/image2.jpg"}
	postMedia := []media{postImg1, postImg2}

	sharedURI := "/media/" + sharedMediaDirName + "/" + sharedFile
	config := defaultConfig()

	t.Run("implicit {media} wins over explicit shared", func(t *testing.T) {
		content := fmt.Sprintf("{with-media(p=r):%s}\n\nBody.\n\n{/}\n\n{media}", sharedFile)
		got := getFirstImageFromContent(content, postMedia, config)
		if got == nil || got.Uri != postImg1.Uri {
			var uri string
			if got != nil {
				uri = got.Uri
			}
			t.Errorf("expected implicit post-specific %q to win over shared, got %q", postImg1.Uri, uri)
		}
	})

	t.Run("implicit {with-media(props)} wins over explicit shared", func(t *testing.T) {
		content := fmt.Sprintf("{with-media(p=r):%s}\n\nBody.\n\n{/}\n\n{with-media(cc=2,p=r)}\n\nSome text.\n\n{/}", sharedFile)
		got := getFirstImageFromContent(content, postMedia, config)
		if got == nil || got.Uri != postImg1.Uri {
			var uri string
			if got != nil {
				uri = got.Uri
			}
			t.Errorf("expected implicit post-specific %q (via {with-media(props)}) to win over shared, got %q", postImg1.Uri, uri)
		}
	})

	t.Run("explicit post-specific wins over explicit shared regardless of order", func(t *testing.T) {
		content := fmt.Sprintf("{with-media(p=r):%s}\n\nBody.\n\n{/}\n\n{with-media:image2.jpg}\n\nBody.\n\n{/}", sharedFile)
		got := getFirstImageFromContent(content, postMedia, config)
		if got == nil || got.Uri != postImg2.Uri {
			var uri string
			if got != nil {
				uri = got.Uri
			}
			t.Errorf("expected explicit post-specific %q to win over shared, got %q", postImg2.Uri, uri)
		}
	})

	t.Run("explicit shared used when no post-specific references resolve", func(t *testing.T) {
		content := fmt.Sprintf("{with-media(p=r):%s}\n\nBody.\n\n{/}", sharedFile)
		got := getFirstImageFromContent(content, nil, config)
		if got == nil || got.Uri != sharedURI {
			var uri string
			if got != nil {
				uri = got.Uri
			}
			t.Errorf("expected shared %q, got %q", sharedURI, uri)
		}
	})

	t.Run("implicit with empty mediaList falls through to explicit shared", func(t *testing.T) {
		content := fmt.Sprintf("{media}\n\n{with-media(p=r):%s}\n\nBody.\n\n{/}", sharedFile)
		got := getFirstImageFromContent(content, nil, config)
		if got == nil || got.Uri != sharedURI {
			var uri string
			if got != nil {
				uri = got.Uri
			}
			t.Errorf("expected shared %q when post has no media, got %q", sharedURI, uri)
		}
	})

	t.Run("pattern skips matching shared videos", func(t *testing.T) {
		writeSharedMedia(t, "a-clip.mp4", "a-pic.JPG")
		got := getFirstImageFromContent("{media:a-*}", nil, config)
		if got == nil || got.Uri != "/media/shared/a-pic.JPG" {
			t.Errorf("expected the shared image, got %+v", got)
		}
	})

	t.Run("first explicit shared wins when multiple shared are listed", func(t *testing.T) {
		otherShared := "shared-other.jpg"
		if err := os.WriteFile(sharedDir+"/"+otherShared, []byte("fake jpg"), 0644); err != nil {
			t.Fatal(err)
		}
		content := fmt.Sprintf("{with-media:%s}\n\nBody.\n\n{/}\n\n{with-media:%s}\n\nBody.\n\n{/}", sharedFile, otherShared)
		got := getFirstImageFromContent(content, nil, config)
		if got == nil || got.Uri != sharedURI {
			var uri string
			if got != nil {
				uri = got.Uri
			}
			t.Errorf("expected first shared %q, got %q", sharedURI, uri)
		}
	})
}

func TestGenerateWithCollections(t *testing.T) {
	post1 := post{
		Id:    "coll-post-1",
		Title: "Coll Post 1 Title",
		Body:  "Coll Post 1 Body",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game 1", Media: []media{
				img("/media/post/coll-post-1/a.jpg"),
				img("/media/post/coll-post-1/b.jpg"),
				img("/media/post/coll-post-1/c.jpg"),
				img("/media/post/coll-post-1/d.jpg"), // 4th image — must NOT be rendered in the tile
			}},
			{Collection: "Board Games", Item: "Game 2"},
		},
	}
	post1.Date, _ = civil.ParseDate("2023-09-03")

	post2 := post{
		Id:    "coll-post-2",
		Title: "Coll Post 2 Title",
		Body:  "Coll Post 2 Body",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game 1"},
			{Collection: "Books", Item: "Some Book", Media: []media{img("/media/shared/cover.jpg")}},
		},
	}
	post2.Date, _ = civil.ParseDate("2023-09-02")

	post3 := post{
		Id:    "coll-post-3",
		Title: "Coll Post 3 Title",
		Body:  "Coll Post 3 Body",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game 1"},
		},
	}
	post3.Date, _ = civil.ParseDate("2023-09-01")

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName
	config.pageSize = 2 // Game 1 has 3 posts -> index.html + 2.html

	output := processOutput(nil, []post{post1, post2, post3}, nil, nil, config)

	collectionsDir := deployDirName + "/" + deployCollectionsDirName

	// top-level collections index
	collIndex, ok := output[collectionsDir+"/"+indexPageFileName]
	if !ok {
		t.Fatal("missing collections index file")
	}
	for _, ec := range []string{
		"Board Games", "Books",
		`href="/` + deployCollectionsDirName + `/board-games/"`,
		`href="/` + deployCollectionsDirName + `/books/"`,
	} {
		if !strings.Contains(collIndex, ec) {
			missingExpectedContentError(t, "collections index", ec)
		}
	}

	// shelf page: items with links, images (max 3), placeholder for imageless item
	shelf, ok := output[collectionsDir+"/board-games/"+indexPageFileName]
	if !ok {
		t.Fatal("missing board-games shelf file")
	}
	for _, ec := range []string{
		"Game 1", "Game 2",
		`href="/` + deployCollectionsDirName + `/board-games/game-1/"`,
		`href="/` + deployCollectionsDirName + `/board-games/game-2/"`,
		"/media/post/coll-post-1/a.jpg",
		"/media/post/coll-post-1/b.jpg",
		"/media/post/coll-post-1/c.jpg",
	} {
		if !strings.Contains(shelf, ec) {
			missingExpectedContentError(t, "board-games shelf", ec)
		}
	}
	if strings.Contains(shelf, "/media/post/coll-post-1/d.jpg") {
		t.Error("shelf tile must render at most 3 images, found 4th image")
	}
	if !strings.Contains(shelf, "placeholder") {
		t.Error("shelf must render a placeholder tile for an item without images")
	}
	// post counts are only rendered for items with more than one associated post
	if !strings.Contains(shelf, `<span class="item-cnt">(3)</span>`) {
		missingExpectedContentError(t, "board-games shelf", `<span class="item-cnt">(3)</span>`)
	}
	if strings.Contains(shelf, "(1)") {
		t.Error("shelf must not render a post count for single-post items")
	}

	// item pages: paginated post lists like tags
	game1Page1, ok := output[collectionsDir+"/board-games/game-1/"+indexPageFileName]
	if !ok {
		t.Fatal("missing game-1 item page 1")
	}
	game1Page2, ok := output[collectionsDir+"/board-games/game-1/2"+contentFileExtension]
	if !ok {
		t.Fatal("missing game-1 item page 2")
	}
	game1Content := game1Page1 + game1Page2
	for _, p := range []post{post1, post2, post3} {
		if !strings.Contains(game1Content, p.Body) {
			missingExpectedContentError(t, "game-1 item pages", p.Body)
		}
	}
	if _, ok := output[collectionsDir+"/board-games/game-2/"+indexPageFileName]; !ok {
		t.Error("missing game-2 item page")
	}
	if _, ok := output[collectionsDir+"/books/some-book/"+indexPageFileName]; !ok {
		t.Error("missing some-book item page")
	}

	// post footer back-links: combined format, collection link + item links,
	// where item links are only rendered for items referenced by more than one post
	postFile, ok := output[deployDirName+"/"+deployPostDirName+"/coll-post-1"+contentFileExtension]
	if !ok {
		t.Fatal("missing coll-post-1 output file")
	}
	for _, ec := range []string{
		`class="collections"`,
		`<span class="separator">&bull;</span>`, // collection/item names separated by a bullet
		`href="/` + deployCollectionsDirName + `/board-games/"`,
		`href="/` + deployCollectionsDirName + `/board-games/game-1/"`, // Game 1: 3 posts -> item link rendered
	} {
		if !strings.Contains(postFile, ec) {
			missingExpectedContentError(t, "coll-post-1 footer", ec)
		}
	}
	// Game 2 is referenced by a single post -> its item link is redundant (collection link only)
	if strings.Contains(postFile, `href="/`+deployCollectionsDirName+`/board-games/game-2/"`) {
		t.Error("footer must not render an item link for a single-post item (game-2)")
	}
	// the collection icon is rendered via CSS (Font Awesome :before), not markup
	if strings.Contains(postFile, "\U000F0A1D") {
		t.Error("footer must not contain the raw \U000F0A1D glyph (icon is rendered via CSS)")
	}
	// a collection whose only referenced item is single-post still renders its collection link
	post2File, ok := output[deployDirName+"/"+deployPostDirName+"/coll-post-2"+contentFileExtension]
	if !ok {
		t.Fatal("missing coll-post-2 output file")
	}
	if !strings.Contains(post2File, `href="/`+deployCollectionsDirName+`/books/"`) {
		missingExpectedContentError(t, "coll-post-2 footer", `href="/`+deployCollectionsDirName+`/books/"`)
	}
	if strings.Contains(post2File, `href="/`+deployCollectionsDirName+`/books/some-book/"`) {
		t.Error("footer must not render an item link for a single-post item (some-book)")
	}
}

func TestGenerateWithCollectionsIndexDisabled(t *testing.T) {
	p := post{
		Id:   "coll-post-1",
		Body: "Body",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game 1"},
		},
	}
	p.Date, _ = civil.ParseDate("2023-09-01")

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName
	config.generateCollectionIndex = false

	output := processOutput(nil, []post{p}, nil, nil, config)

	if _, ok := output[deployDirName+"/"+deployCollectionsDirName+"/"+indexPageFileName]; ok {
		t.Error("collections index must not be generated when generateCollectionIndex is disabled")
	}
	// shelf and item pages are still generated
	if _, ok := output[deployDirName+"/"+deployCollectionsDirName+"/board-games/"+indexPageFileName]; !ok {
		t.Error("shelf page must still be generated when generateCollectionIndex is disabled")
	}
	if _, ok := output[deployDirName+"/"+deployCollectionsDirName+"/board-games/game-1/"+indexPageFileName]; !ok {
		t.Error("item page must still be generated when generateCollectionIndex is disabled")
	}
}

func TestGenerateWithCollectionDirective(t *testing.T) {
	post1 := post{
		Id:    "coll-post-1",
		Title: "Coll Post 1",
		Body:  "Coll Post 1 Body",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game 1", Media: []media{img("/media/post/coll-post-1/a.jpg")}},
		},
	}
	post1.Date, _ = civil.ParseDate("2023-09-01")

	embedPage := page{
		Id:             "travel",
		Title:          "Travel",
		Body:           "<p>Intro text.</p>\n<p>:@@@:collection:board-games:@@@:</p>\n<p>Outro text.</p>",
		CollectionRefs: []string{"board-games"},
	}
	unknownRefPage := page{
		Id:             "unknown-ref",
		Title:          "Unknown",
		Body:           "<p>:@@@:collection:no-such-collection:@@@:</p>",
		CollectionRefs: []string{"no-such-collection"},
	}
	// a page with collection refs must be (re)processed even when its parse-cache
	// entry is fresh, because its output depends on post data
	cachedEmbedPage := page{
		Id:             "cached-travel",
		Title:          "Cached Travel",
		Body:           "<p>:@@@:collection:board-games:@@@:</p>",
		CollectionRefs: []string{"board-games"},
		skipProcessing: true,
	}
	cachedPlainPage := page{
		Id:             "cached-plain",
		Title:          "Cached Plain",
		Body:           "<p>Plain.</p>",
		skipProcessing: true,
	}

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName

	pages := []page{embedPage, unknownRefPage, cachedEmbedPage, cachedPlainPage}
	output := processOutput(pages, []post{post1}, nil, nil, config)

	// inline embed: shelf block rendered in place of the placeholder, page text preserved
	embedFile, ok := output[deployDirName+"/"+deployPageDirName+"/travel"+contentFileExtension]
	if !ok {
		t.Fatal("missing travel page output file")
	}
	for _, ec := range []string{
		"Intro text.", "Outro text.",
		`class="collection-shelf"`,
		"Board Games",
		`href="/` + deployCollectionsDirName + `/board-games/game-1/"`,
	} {
		if !strings.Contains(embedFile, ec) {
			missingExpectedContentError(t, "travel page", ec)
		}
	}
	if strings.Contains(embedFile, ":@@@:collection:") {
		t.Error("collection placeholder left in embed page output")
	}
	// the markdown <p> wrapper around a placeholder must be stripped along with it
	// — a <section> inside a <p> is invalid HTML and leaves stray empty <p> elements behind
	if strings.Contains(embedFile, "<p><section") {
		t.Error("embedded collection block must not be wrapped in a <p> element")
	}

	// the standalone collection page is still generated
	if _, ok := output[deployDirName+"/"+deployCollectionsDirName+"/board-games/"+indexPageFileName]; !ok {
		t.Error("standalone collection page must still be generated when embedded via directive")
	}

	// unknown collection: placeholder removed, nothing rendered
	unknownFile, ok := output[deployDirName+"/"+deployPageDirName+"/unknown-ref"+contentFileExtension]
	if !ok {
		t.Fatal("missing unknown-ref page output file")
	}
	if strings.Contains(unknownFile, ":@@@:collection:") || strings.Contains(unknownFile, "collection-shelf") {
		t.Error("unknown collection directive must render nothing")
	}

	// skipProcessing override: embed page is regenerated, plain cached page is not
	if _, ok := output[deployDirName+"/"+deployPageDirName+"/cached-travel"+contentFileExtension]; !ok {
		t.Error("page with collection refs must be processed despite skipProcessing")
	}
	if _, ok := output[deployDirName+"/"+deployPageDirName+"/cached-plain"+contentFileExtension]; ok {
		t.Error("plain page with skipProcessing must not be processed")
	}
}

func TestGenerateWithMetaCollections(t *testing.T) {
	buildContent := func(homePage string) (pages []page, posts []post, config appConfig) {
		p := post{
			Id:    "meta-post",
			Title: "Meta Post",
			Body:  "Meta Post Body",
			Collections: []postCollectionRef{
				{Collection: "Board Games", Item: "Game 1"},
			},
			MetaCollections: []string{"travel destinations"}, // URI form resolves too
		}
		p.Date, _ = civil.ParseDate("2023-09-01")
		pages = []page{{
			Id:             "travel",
			Title:          "Travel Destinations",
			Body:           "<p>:@@@:collection:board-games:@@@:</p>",
			MetaCollection: "Travel Destinations",
			CollectionRefs: []string{"board-games"},
		}}
		posts = []post{p}
		config = defaultConfig()
		config.enableSearch = false
		config.siteName = testSiteName
		config.homePage = homePage
		return
	}

	// meta footer link points to the defining page, canonical title, no item links
	pages, posts, config := buildContent("")
	output := processOutput(pages, posts, nil, nil, config)
	postFile, ok := output[deployDirName+"/"+deployPostDirName+"/meta-post"+contentFileExtension]
	if !ok {
		t.Fatal("missing meta-post output file")
	}
	if !strings.Contains(postFile, `href="/`+deployPageDirName+`/travel`+contentFileExtension+`"`) {
		missingExpectedContentError(t, "meta-post footer", "link to the defining page")
	}
	if !strings.Contains(postFile, "Travel Destinations") {
		missingExpectedContentError(t, "meta-post footer", "canonical meta collection title")
	}

	// when the defining page is the home page, the meta link points to "/"
	pages, posts, config = buildContent("travel")
	output = processOutput(pages, posts, nil, nil, config)
	postFile, ok = output[deployDirName+"/"+deployPostDirName+"/meta-post"+contentFileExtension]
	if !ok {
		t.Fatal("missing meta-post output file (homePage variant)")
	}
	if !strings.Contains(postFile, `class="collection-link" href="/"`) {
		missingExpectedContentError(t, "meta-post footer (homePage variant)", `class="collection-link" href="/"`)
	}
}

func TestPageHeaderRendering(t *testing.T) {
	titledPage := page{
		Id:    "titled",
		Title: "Titled Page",
		Body:  "<p>Titled body.</p>",
	}
	titleLessPage := page{
		Id:   "title-less",
		Body: "<p>Title-less body.</p>",
	}

	config := defaultConfig()
	config.enableSearch = false
	config.siteName = testSiteName

	output := processOutput([]page{titledPage, titleLessPage}, nil, nil, nil, config)

	titledFile, ok := output[deployDirName+"/"+deployPageDirName+"/titled"+contentFileExtension]
	if !ok {
		t.Fatal("missing titled page output file")
	}
	if !strings.Contains(titledFile, `<header class="title">`) || !strings.Contains(titledFile, "Titled Page") {
		t.Error("titled page must render its title header")
	}
	if strings.Contains(titledFile, "no-title") {
		t.Error("titled page must not carry the no-title class")
	}

	titleLessFile, ok := output[deployDirName+"/"+deployPageDirName+"/title-less"+contentFileExtension]
	if !ok {
		t.Fatal("missing title-less page output file")
	}
	if !strings.Contains(titleLessFile, `class="content-entry page no-title"`) {
		missingExpectedContentError(t, "title-less page", `class="content-entry page no-title"`)
	}
	if strings.Contains(titleLessFile, `<header class="title">`) {
		t.Error("title-less page must not render an (empty) title header")
	}
}

func TestPageHeadIncludeOnlyAppliesToItsOwnPage(t *testing.T) {
	pages := []page{
		{Id: "head-page-a", Title: "A", Body: "A body"},
		{Id: "head-page-b", Title: "B", Body: "B body"},
		{Id: "head-page-c", Title: "C", Body: "C body"},
	}
	posts := []post{{
		Id:    "head-post",
		Title: "Head Post",
		Date:  civil.Date{Year: 2026, Month: 1, Day: 2},
		Tags:  []string{"tag1"},
	}}
	includeMarker := func(pageId string) string { return "[HEAD FOR " + pageId + "]" }
	includes := map[string]string{
		pageHeadIncludePrefix + "head-page-a" + contentFileExtension: includeMarker("head-page-a"),
		pageHeadIncludePrefix + "head-page-b" + contentFileExtension: includeMarker("head-page-b"),
	}
	config := defaultConfig()
	config.enableSearch = false

	output := processOutput(pages, posts, includes, nil, config)

	expectedMarkers := map[string][]string{
		"deploy/page/head-page-a.html": {includeMarker("head-page-a")},
		"deploy/page/head-page-b.html": {includeMarker("head-page-b")},
		"deploy/page/head-page-c.html": nil,
		"deploy/post/head-post.html":   nil,
		"deploy/archive/index.html":    nil,
		"deploy/tags/index.html":       nil,
	}
	markerRegexp := regexp.MustCompile(`\[HEAD FOR [\w-]+]`)
	for file, expected := range expectedMarkers {
		content, ok := output[file]
		if !ok {
			t.Errorf("missing expected output file: %s", file)
			continue
		}
		if got := markerRegexp.FindAllString(content, -1); !slices.Equal(got, expected) {
			t.Errorf("%s: expected page-head includes %v, got %v", file, expected, got)
		}
	}
}

func TestGenerateSiteWritesNothingUntilContentMistakesAreFixed(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/good.md": "---\ndate: 2026-01-01\ntitle: Good\n---\n\nGood body",
		"posts/bad.md":  "---\ndate: 2026-13-45\ntitle: Bad\n---\n\nBad body",
	})

	requireErrorsContaining(t, generateSite(config), `bad.md: invalid date "2026-13-45"`)
	if dirExists(deployDirName) {
		t.Error("nothing must be written while there are content errors")
	}

	writeTestFile(t, "posts/bad.md", "---\ndate: 2026-01-02\ntitle: Bad\n---\n\nFixed body")
	requireErrorsContaining(t, generateSite(config))
	if !strings.Contains(readTestFile(t, "deploy/index.html"), "Fixed body") {
		t.Error("the site must be generated once the mistakes are fixed")
	}
}

func TestRegenerateKeepsLastGoodVersionAndRecovers(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\n---\n\nFirst A",
		"posts/b.md": "---\ndate: 2026-01-02\n---\n\nFirst B",
	})
	resLoader := getResourceLoader(config)
	requireErrorsContaining(t, regenerate(config, resLoader))

	writeTestFile(t, "posts/a.md", "---\ndate: 2026-13-45\n---\n\nSecond version of A")
	writeTestFile(t, "posts/b.md", "---\ndate: 2026-01-02\n---\n\nSecond version of B")
	requireErrorsContaining(t, regenerate(config, resLoader), "a.md: invalid date")
	if !strings.Contains(readTestFile(t, "deploy/post/a.html"), "First A") {
		t.Error("the last good version must stay in place while there are content errors")
	}
	if !strings.Contains(readTestFile(t, "deploy/post/b.html"), "Second version of B") {
		t.Error("a mistake in one post must not hold up the others")
	}
	requireErrorsContaining(t, currentContentErrors(), "a.md: invalid date")

	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nThird version of A")
	requireErrorsContaining(t, regenerate(config, resLoader))
	if !strings.Contains(readTestFile(t, "deploy/post/a.html"), "Third version of A") {
		t.Error("the fixed post must be generated")
	}
	if !strings.Contains(readTestFile(t, "deploy/post/b.html"), "Second version of B") {
		t.Error("changes made while there were content errors must not get lost")
	}
	requireErrorsContaining(t, currentContentErrors())
}

func TestTemplateSyntaxInPostIsRenderedLiterally(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("template syntax in content must not panic: %v", r)
		}
	}()
	config := defaultConfig()
	config.enableSearch = false
	body := "<code>{{ foo }}</code> <code>{{{ .Title }}}</code> <code>{{@ nope.html @}}</code> {{# post-snippet.html #}}"
	posts := []post{{Id: "syntax-post", Title: "T", Body: body, Tags: []string{"tag1"}, Date: civil.Date{Year: 2026, Month: 1, Day: 1}}}

	output := processOutput(nil, posts, map[string]string{"post-snippet.html": "[SNIPPET]"}, nil, config)

	expected := "<code>{{ foo }}</code> <code>{{{ .Title }}}</code> <code>{{@ nope.html @}}</code> [SNIPPET]"
	for _, file := range []string{"deploy/index.html", "deploy/post/syntax-post.html", "deploy/tags/tag1/index.html", "deploy/archive/2026-01/index.html"} {
		if !strings.Contains(output[file], expected) {
			t.Errorf("%s: expected %q in the output, got %q", file, expected, output[file])
		}
	}
}

func TestProcessWritesNothingToDisk(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText of the post"})
	resLoader := getResourceLoader(config)
	pages, posts, _ := parseContent(config, resLoader, nil)

	output := map[string]string{}
	process(pages, posts, resLoader, func(outputFilePath string, data []byte) bool {
		output[filepath.ToSlash(outputFilePath)] = string(data)
		return true
	})

	if !strings.Contains(output["deploy/search.json"], "text of the post") {
		t.Errorf("the search index must be passed on like any other file, got %q", output["deploy/search.json"])
	}
	if dirExists(deployDirName) {
		t.Error("writing files is up to the output handler")
	}
}

func TestIncludeChangesAreNoticed(t *testing.T) {
	for name, update := range map[string]func(config appConfig) []string{
		"saving a post": func(config appConfig) []string { return regenerate(config, getResourceLoader(config)) },
		"deploying":     generateSite,
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":          "---\ndate: 2026-01-01\n---\n\nText",
				"include/header.html": "Old menu",
			})
			requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))

			writeTestFile(t, "include/header.html", "New menu")
			requireErrorsContaining(t, update(config))

			if home := readTestFile(t, "deploy/index.html"); strings.Contains(home, "Old menu") || !strings.Contains(home, "New menu") {
				t.Error("the current version of the include file must be used")
			}
		})
	}
}

func TestLinksToListPages(t *testing.T) {
	post := func(date string, header string, body string) string {
		return "---\ndate: " + date + "\n" + header + "---\n\n" + body
	}
	config := newTestSite(t, map[string]string{
		"posts/a.md": post("2026-01-01", "", "#used, #unused, [**x**]({%tag:Unused%} \"title\"), [y](/tags/used/), [z](https://example.com/tags/unused/#top), [w](http://example.com/tags/unused/), [v](../tags/unused/), [u](../tags/used/)"),
		"posts/b.md": post("2026-01-02", "tags:\n  - Used\n  - Тег\ncollections:\n  Coll:\n    - Item 1\n",
			"#Тег [c](/collections/coll/) [i](/collections/coll/item-1/index.html) [n](/collections/coll/item-2/) [m](/collections/none/)"),
		"posts/c.md": post("2026-01-03", "", "[idx](/tags/) [idx](/collections/) [p](/tags/used/2.html) [p](/tags/unused/2.html) [other](https://example.org/tags/unused/) [file](/tags/unused/x.txt) `<a href=\"/tags/unused/\">code</a>`"),
		"pages/p.md": "#used #unused [m](/collections/none/)",
	})
	config.siteBaseURL = "https://example.com"
	config.generateFeeds = []string{feedFormatRSS}
	if errs := generateSite(config); len(errs) > 0 {
		t.Fatal(errs)
	}
	aBody := `<p><a href="/tags/used/">#used</a>, #unused, <strong>x</strong>, <a href="/tags/used/">y</a>, z, w, v, <a href="../tags/used/">u</a></p>`
	for path, expected := range map[string]string{
		"deploy/post/a.html":                aBody,
		"deploy/index.html":                 aBody,
		"deploy/archive/2026-01/index.html": aBody,
		"deploy/post/b.html": `<p><a href="/tags/%D1%82%D0%B5%D0%B3/">#Тег</a> <a href="/collections/coll/">c</a> ` +
			`<a href="/collections/coll/item-1/index.html">i</a> n m</p>`,
		"deploy/post/c.html": `<p><a href="/tags/">idx</a> <a href="/collections/">idx</a> <a href="/tags/used/2.html">p</a> p ` +
			`<a href="https://example.org/tags/unused/">other</a> <a href="/tags/unused/x.txt">file</a> ` +
			`<code>&lt;a href=&quot;/tags/unused/&quot;&gt;code&lt;/a&gt;</code></p>`,
		"deploy/page/p.html": `<p><a href="/tags/used/">#used</a> #unused m</p>`,
	} {
		if content := readTestFile(t, path); !strings.Contains(content, expected) {
			t.Errorf("%s: expected %s in:\n%s", path, expected, content)
		}
	}
	if feed := readTestFile(t, "deploy/rss.xml"); strings.Contains(feed, `https://example.com/tags/unused/"`) || !strings.Contains(feed, "https://example.com/tags/used/") {
		t.Errorf("the feed must only link to tags that are used:\n%s", feed)
	}
}

func TestLinksToListPagesFollowOtherPosts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\n---\n\nPost #new",
		"pages/p.md": "Page #new",
	})
	resLoader := getResourceLoader(config)
	requireLinked := func(linked bool) {
		t.Helper()
		if errs := regenerate(config, resLoader); len(errs) > 0 {
			t.Fatal(errs)
		}
		for _, path := range []string{"deploy/post/a.html", "deploy/page/p.html", "deploy/index.html"} {
			if strings.Contains(readTestFile(t, path), `<a href="/tags/new/">#new</a>`) != linked {
				t.Errorf("%s: expected linked = %v", path, linked)
			}
		}
	}
	requireLinked(false)
	writeTestFile(t, "posts/b.md", "---\ndate: 2026-01-02\ntags:\n  - New\n---\n\nText")
	requireLinked(true)
	deleteFile("posts/b.md")
	requireLinked(false)
}

func TestFeedsWithoutPosts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":       "---\ndate: 2026-01-01\n---\n\nText",
		"deploy/other.xml": "not a feed",
		"deploy/feed.json": "from before the format was disabled",
	})
	config.siteBaseURL = "https://example.com"
	config.generateFeeds = []string{feedFormatRSS, feedFormatAtom}
	feeds := []string{"deploy/rss.xml", "deploy/atom.xml"}
	for _, update := range []func() []string{
		func() []string { return generateSite(config) },
		func() []string { return regenerate(config, getResourceLoader(config)) },
	} {
		writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nText")
		update()
		requireFiles(t, feeds, true)
		deleteFile("posts/a.md")
		update()
		requireFiles(t, feeds, false)
	}
	requireFiles(t, []string{"deploy/other.xml"}, true)
	requireFiles(t, []string{"deploy/feed.json"}, false)
}

func TestSearchFilesAreDeletedWhenDisabled(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"})
	files := []string{"deploy/search.html", "deploy/search.json"}
	config.enableSearch = true
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, files, true)
	config.enableSearch = false
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, files, false)
}

func TestDisabledFeedsAreDeleted(t *testing.T) {
	for _, name := range []string{"generate", "serve"} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"})
			config.siteBaseURL = "https://example.com"
			config.generateFeeds = []string{feedFormatRSS, feedFormatJSON}
			requireErrorsContaining(t, siteUpdates(config)[name]())
			requireFiles(t, []string{"deploy/rss.xml", "deploy/feed.json"}, true)
			config.generateFeeds = []string{feedFormatJSON}
			requireErrorsContaining(t, siteUpdates(config)[name]())
			requireFiles(t, []string{"deploy/rss.xml"}, false)
			requireFiles(t, []string{"deploy/feed.json"}, true)
			config.generateFeeds = nil
			requireErrorsContaining(t, siteUpdates(config)[name]())
			requireFiles(t, []string{"deploy/feed.json"}, false)
		})
	}
}

func TestMediaInSubdirsIsNotListed(t *testing.T) {
	media := []string{"deploy/media/post/a/1.jpg", "deploy/media/post/a/sub/2.jpg", "deploy/media/post/a/sub/3.mp4"}
	files := map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\n{media}"}
	for _, path := range media {
		files[path] = "fake"
	}
	config := newTestSite(t, files)
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config))
	html := readTestFile(t, "deploy/post/a.html")
	if !strings.Contains(html, "/media/post/a/1.jpg") || strings.Contains(html, "2.jpg") || strings.Contains(html, "3.mp4") {
		t.Errorf("expected only 1.jpg on the page:\n%s", html)
	}
	requireFiles(t, media, true)
}

func TestMediaInSubdirCanBeReferredToByName(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                    "---\ndate: 2026-01-01\n---\n\n{media:sub/2.jpg}",
		"deploy/media/post/a/sub/2.jpg": "fake",
	})
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config))
	if !strings.Contains(readTestFile(t, "deploy/post/a.html"), `src="/media/post/a/sub/2.jpg"`) {
		t.Error("the page must show the image")
	}
}
