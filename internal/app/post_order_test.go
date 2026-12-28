package app

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// postOrder returns the titles of the posts in the order in which they first appear in the file.
func postOrder(t *testing.T, path string, titles ...string) []string {
	t.Helper()
	content := strings.ToLower(readTestFile(t, path))
	found := slices.DeleteFunc(slices.Clone(titles), func(title string) bool {
		return !strings.Contains(content, strings.ToLower(title))
	})
	slices.SortFunc(found, func(a, b string) int {
		return strings.Index(content, strings.ToLower(a)) - strings.Index(content, strings.ToLower(b))
	})
	return found
}

func TestPostOrder(t *testing.T) {
	post := func(title string, metadata string) string {
		return "---\ntitle: " + title + "\n" + metadata + "tags:\n  - T\ncollections:\n  Coll:\n    - Item\n    - About " + title + "\n---\n\nText"
	}
	titles := []string{"Post-Evening", "Post-Morning", "Post-Midnight", "Post-Old", "Post-Future", "Post-Undated"}
	config := newTestSite(t, map[string]string{
		"posts/a.md": post("Post-Evening", "date: 2010-01-05\ntime: \"20:00:00\"\n"),
		"posts/b.md": post("Post-Morning", "date: 2010-01-05\ntime: \"08:00:00\"\n"),
		"posts/c.md": post("Post-Midnight", "date: 2010-01-05\n"),
		"posts/d.md": post("Post-Old", "date: 2009-01-05\n"),
		"posts/e.md": post("Post-Future", "date: 2199-01-05\n"),
		"posts/f.md": post("Post-Undated", ""),
	})
	// must not matter, unlike the creation time
	longAgo := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes("posts/f.md", longAgo, longAgo); err != nil {
		t.Fatal(err)
	}
	config.siteBaseURL = "https://example.com"
	config.enableSearch = true

	byName := []string{"Post-Undated", "Post-Future", "Post-Old", "Post-Midnight", "Post-Morning", "Post-Evening"}
	byDate := []string{"Post-Future", "Post-Undated", "Post-Evening", "Post-Morning", "Post-Midnight", "Post-Old"}
	reversed := func(titles []string) []string {
		titles = slices.Clone(titles)
		slices.Reverse(titles)
		return titles
	}
	for _, test := range []struct {
		sortBy, order string
		lists         []string
	}{
		{sortByFileName, sortOrderDesc, byName},
		{sortByFileName, sortOrderAsc, reversed(byName)},
		{sortByDateTime, sortOrderDesc, byDate},
		{sortByDateTime, sortOrderAsc, reversed(byDate)},
	} {
		config.sortPostsBy, config.sortPostsOrder = test.sortBy, test.order
		// twice, since the posts come from the cache the second time
		for range 2 {
			if errs := regenerate(config, getResourceLoader(config)); len(errs) > 0 {
				t.Fatal(errs)
			}
			for _, path := range []string{"deploy/index.html", "deploy/tags/t/index.html", "deploy/collections/coll/item/index.html", "deploy/collections/coll/index.html", "deploy/search.json"} {
				if order := postOrder(t, path, titles...); !slices.Equal(order, test.lists) {
					t.Errorf("%s %s: %s: expected %v, got %v", test.sortBy, test.order, path, test.lists, order)
				}
			}
		}
		january := slices.DeleteFunc(slices.Clone(test.lists), func(title string) bool {
			return !slices.Contains([]string{"Post-Evening", "Post-Morning", "Post-Midnight"}, title)
		})
		if order := postOrder(t, "deploy/archive/2010-01/index.html", titles...); !slices.Equal(order, january) {
			t.Errorf("%s %s: archive: expected %v, got %v", test.sortBy, test.order, january, order)
		}
	}
}

func TestPostsWithIdsThatStartTheSame(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/2026-01-01.md":   datePrefix + "Text",
		"posts/2026-01-01-2.md": datePrefix + "Text",
		"posts/2026-01-01_3.md": datePrefix + "Text",
		"posts/2026-01-02.md":   datePrefix + "Text",
	})
	for _, config.sortPostsBy = range []string{sortByFileName, sortByDateTime} {
		config.sortPostsOrder = sortOrderDesc
		requireIds(t, parsePosts(config, getResourceLoader(config), nil, false), "2026-01-02", "2026-01-01_3", "2026-01-01-2", "2026-01-01")
		config.sortPostsOrder = sortOrderAsc
		requireIds(t, parsePosts(config, getResourceLoader(config), nil, false), "2026-01-01", "2026-01-01-2", "2026-01-01_3", "2026-01-02")
	}
}

func TestFeedsStartWithNewestPost(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-03\ntitle: Post-Newest\n---\n\nText",
		"posts/b.md": "---\ndate: 2026-01-01\ntitle: Post-Oldest\n---\n\nText",
		"posts/c.md": "---\ndate: 2026-01-02\ntitle: Post-Middle\n---\n\nText",
	})
	config.siteBaseURL = "https://example.com"
	config.generateFeeds = []string{feedFormatRSS}
	config.feedPostCnt = 2
	config.sortPostsBy = sortByDateTime
	for _, order := range []string{sortOrderDesc, sortOrderAsc} {
		config.sortPostsOrder = order
		if errs := generateSite(config); len(errs) > 0 {
			t.Fatal(errs)
		}
		expected := []string{"Post-Newest", "Post-Middle"}
		if titles := postOrder(t, "deploy/rss.xml", "Post-Oldest", "Post-Middle", "Post-Newest"); !slices.Equal(titles, expected) {
			t.Errorf("%s: expected %v, got %v", order, expected, titles)
		}
	}
}

func TestPostOrderConfig(t *testing.T) {
	newTestSite(t, nil)
	for options, expected := range map[string][2]string{
		"": {sortByFileName, sortOrderDesc},
		"sortPostsBy: datetime\nsortPostsOrder: asc":  {sortByDateTime, sortOrderAsc},
		"sortPostsBy: Filename\nsortPostsOrder: DESC": {sortByFileName, sortOrderDesc},
		"sortPostsOrder: asc":                         {sortByFileName, sortOrderAsc},
		"sortPostsBy: size\nsortPostsOrder: up":       {sortByFileName, sortOrderDesc},
	} {
		writeTestFile(t, configFileName, "theme: x\n"+options+"\n")
		for _, source := range []string{"written by the user", "written by mbgen"} {
			config := readConfig()
			if config.sortPostsBy != expected[0] || config.sortPostsOrder != expected[1] {
				t.Errorf("%q, %s: expected %v, got %s %s", options, source, expected, config.sortPostsBy, config.sortPostsOrder)
			}
			writeConfig(config)
		}
	}
}

func TestCollectionsFollowPostOrder(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                    "---\ndate: 2026-01-02\ncollections:\n  COLL:\n    - ITEM: a\n---\n\nText",
		"posts/b.md":                    "---\ndate: 2026-01-01\ncollections:\n  Coll:\n    - Item: [b, other]\n---\n\nText",
		"posts/c.md":                    "---\ndate: 2026-01-03\ncollections:\n  coll:\n    - item: other\n---\n\nText",
		"deploy/media/post/a/a.jpg":     "fake",
		"deploy/media/post/a/other.jpg": "fake",
		"deploy/media/post/b/b.jpg":     "fake",
		"deploy/media/post/b/other.jpg": "fake",
	})
	config.sortPostsBy = sortByDateTime
	for order, expected := range map[string]struct {
		title, item string
		media       []string
	}{
		sortOrderDesc: {"coll", "item", []string{"/media/post/a/other.jpg", "/media/post/a/a.jpg", "/media/post/b/b.jpg", "/media/post/b/other.jpg"}},
		sortOrderAsc:  {"Coll", "Item", []string{"/media/post/b/b.jpg", "/media/post/b/other.jpg", "/media/post/a/a.jpg"}},
	} {
		config.sortPostsOrder = order
		collections := aggregateCollections(parsePosts(config, getResourceLoader(config), nil, false))
		if len(collections) != 1 || len(collections[0].Items) != 1 {
			t.Fatalf("%s: unexpected collections: %v", order, collections)
		}
		coll, item := collections[0], collections[0].Items[0]
		var mediaUris []string
		for _, m := range item.Media {
			mediaUris = append(mediaUris, m.Uri)
		}
		if coll.Title != expected.title || item.Title != expected.item || !slices.Equal(mediaUris, expected.media) {
			t.Errorf("%s: expected %v, got %s, %s, %v", order, expected, coll.Title, item.Title, mediaUris)
		}
	}
}
