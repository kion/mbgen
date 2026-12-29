package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func img(uri string) media {
	// thumbs mirror buildMediaItem's fallback behavior (original URI when no thumb file exists)
	return media{Type: Image, Uri: uri, thumbs: []thumb{{Uri: uri, Size: 480}, {Uri: uri, Size: 960}}}
}

// posts are passed newest-first (the order parsePosts returns them in by default)
func TestAggregateCollections(t *testing.T) {
	posts := []post{
		{
			Id: "newest",
			Collections: []postCollectionRef{
				{Collection: "Board Games", Item: "Zeta Game", Media: []media{img("/media/post/newest/zeta1.jpg")}},
				{Collection: "Board Games", Item: "Alpha Game"},
				{Collection: "Books", Item: "Alpha Game", Media: []media{img("/media/shared/alpha-book.jpg")}},
			},
		},
		{
			Id: "older",
			Collections: []postCollectionRef{
				{Collection: "board games", Item: "zeta game", Media: []media{
					img("/media/post/older/zeta2.jpg"),
					img("/media/post/newest/zeta1.jpg"), // same URI as in "newest" — must dedup
				}},
				{Collection: "Board Games", Item: "Alpha Game", Media: []media{img("/media/post/older/alpha.jpg")}},
			},
		},
		{
			Id: "oldest",
			Collections: []postCollectionRef{
				// same item referenced twice within one post — counts once
				{Collection: "Board Games", Item: "Zeta Game"},
				{Collection: "Board Games", Item: "Zeta Game", Media: []media{img("/media/post/oldest/zeta3.jpg")}},
			},
		},
	}

	collections := aggregateCollections(posts)

	if len(collections) != 2 {
		t.Fatalf("expected 2 collections, got %d: %+v", len(collections), collections)
	}

	// collections sorted by title
	bg, books := collections[0], collections[1]
	if bg.Title != "Board Games" || bg.URI != "board-games" {
		t.Errorf("expected first collection Board Games/board-games, got %s/%s", bg.Title, bg.URI)
	}
	if books.Title != "Books" || books.URI != "books" {
		t.Errorf("expected second collection Books/books, got %s/%s", books.Title, books.URI)
	}

	// distinct posts referencing any item of the collection
	if bg.PostCnt != 3 {
		t.Errorf("expected Board Games PostCnt 3, got %d", bg.PostCnt)
	}
	if books.PostCnt != 1 {
		t.Errorf("expected Books PostCnt 1, got %d", books.PostCnt)
	}

	// items ordered by first appearance, newest post first
	// (the newest post references Zeta Game before Alpha Game)
	if len(bg.Items) != 2 {
		t.Fatalf("expected 2 Board Games items, got %d: %+v", len(bg.Items), bg.Items)
	}
	zeta, alpha := bg.Items[0], bg.Items[1]
	// title variant: first-seen (newest post) title wins
	if zeta.Title != "Zeta Game" || zeta.URI != "zeta-game" {
		t.Errorf("expected first item Zeta Game/zeta-game, got %s/%s", zeta.Title, zeta.URI)
	}
	if alpha.Title != "Alpha Game" || alpha.URI != "alpha-game" {
		t.Errorf("expected second item Alpha Game/alpha-game, got %s/%s", alpha.Title, alpha.URI)
	}

	// per-item distinct post counts (double ref within one post counts once)
	if alpha.PostCnt != 2 {
		t.Errorf("expected Alpha Game PostCnt 2, got %d", alpha.PostCnt)
	}
	if zeta.PostCnt != 3 {
		t.Errorf("expected Zeta Game PostCnt 3, got %d", zeta.PostCnt)
	}

	// item media: aggregated across posts, deduped by URI, newest-post-first
	expectedZetaMedia := []string{
		"/media/post/newest/zeta1.jpg",
		"/media/post/older/zeta2.jpg",
		"/media/post/oldest/zeta3.jpg",
	}
	if len(zeta.Media) != len(expectedZetaMedia) {
		t.Fatalf("expected %d Zeta Game media, got %d: %+v", len(expectedZetaMedia), len(zeta.Media), zeta.Media)
	}
	for i, uri := range expectedZetaMedia {
		if zeta.Media[i].Uri != uri {
			t.Errorf("Zeta Game media[%d]: expected %q, got %q", i, uri, zeta.Media[i].Uri)
		}
	}

	// item with no image in the newest post picks up the image from an older post
	if len(alpha.Media) != 1 || alpha.Media[0].Uri != "/media/post/older/alpha.jpg" {
		t.Errorf("expected Alpha Game media [/media/post/older/alpha.jpg], got %+v", alpha.Media)
	}

	// same item title in a different collection is a separate item
	if len(books.Items) != 1 {
		t.Fatalf("expected 1 Books item, got %d", len(books.Items))
	}
	if books.Items[0].Title != "Alpha Game" || books.Items[0].PostCnt != 1 {
		t.Errorf("expected Books item Alpha Game with PostCnt 1, got %+v", books.Items[0])
	}
	if len(books.Items[0].Media) != 1 || books.Items[0].Media[0].Uri != "/media/shared/alpha-book.jpg" {
		t.Errorf("expected Books item media [/media/shared/alpha-book.jpg], got %+v", books.Items[0].Media)
	}
}

func TestAggregateCollectionsEmpty(t *testing.T) {
	if collections := aggregateCollections([]post{{Id: "p1"}, {Id: "p2"}}); len(collections) != 0 {
		t.Errorf("expected no collections for posts without collection refs, got %+v", collections)
	}
}

func TestInspectCollectionTitleDuplicates(t *testing.T) {
	posts := []post{
		{Id: "a", Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game One"},
			{Collection: "Books", Item: "Some Book"},
		}},
		{Id: "b", Collections: []postCollectionRef{
			{Collection: "board games", Item: "game one"},
		}},
		{Id: "c", Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Game one"},
			{Collection: "Books", Item: "Some Book"},
		}},
	}

	collDupes, itemDupes := inspectCollectionTitleDuplicates(posts)

	if len(collDupes) != 1 {
		t.Fatalf("expected 1 collection URI with duplicates, got %d: %v", len(collDupes), collDupes)
	}
	expectedCollTitles := []string{"Board Games", "board games"}
	if titles, ok := collDupes["board-games"]; !ok || !equalStringSlices(titles, expectedCollTitles) {
		t.Errorf("expected collection duplicates %v under %q, got %v", expectedCollTitles, "board-games", collDupes)
	}

	if len(itemDupes) != 1 {
		t.Fatalf("expected 1 item URI with duplicates, got %d: %v", len(itemDupes), itemDupes)
	}
	expectedItemTitles := []string{"Game One", "Game one", "game one"}
	if titles, ok := itemDupes["board-games/game-one"]; !ok || !equalStringSlices(titles, expectedItemTitles) {
		t.Errorf("expected item duplicates %v under %q, got %v", expectedItemTitles, "board-games/game-one", itemDupes)
	}
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCollectionGroupsSuppressSinglePostItems(t *testing.T) {
	p := post{
		Id: "p1",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Chess"},
			{Collection: "Board Games", Item: "Checkers"},
			{Collection: "Books", Item: "Some Book"},
		},
		collItemPostCnt: map[string]int{
			"board-games/chess":    3,
			"board-games/checkers": 1,
			"books/some-book":      1,
		},
	}

	groups := p.CollectionGroups()

	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d: %+v", len(groups), groups)
	}
	// multi-post item is kept, single-post item is suppressed
	if len(groups[0].Items) != 1 || groups[0].Items[0].URI != "chess" {
		t.Errorf("expected Board Games group with only the chess item, got %+v", groups[0].Items)
	}
	// a collection whose only item is single-post still gets a group (collection link only)
	if groups[1].Title != "Books" || len(groups[1].Items) != 0 {
		t.Errorf("expected Books group with no items, got %+v", groups[1])
	}
}

func TestCollectionGroupsWithoutPostCounts(t *testing.T) {
	// without post-count data (nil map), all item links are kept
	p := post{
		Id: "p1",
		Collections: []postCollectionRef{
			{Collection: "Books", Item: "Some Book"},
		},
	}
	groups := p.CollectionGroups()
	if len(groups) != 1 || len(groups[0].Items) != 1 {
		t.Errorf("expected all items kept when no post-count data is available, got %+v", groups)
	}
}

func TestValidateCollectionUsageErrors(t *testing.T) {
	collections := []collectionData{
		{Title: "Board Games", URI: "board-games"},
	}

	// duplicate meta collection titles (URI-normalized) across pages
	pages := []page{
		{Id: "page-a", MetaCollection: "Travel Destinations", CollectionRefs: []string{"board-games"}},
		{Id: "page-b", MetaCollection: "travel destinations", CollectionRefs: []string{"board-games"}},
	}
	errs := validateCollectionUsage(pages, nil, collections)
	if len(errs) != 1 || !strings.Contains(errs[0], "page-a") || !strings.Contains(errs[0], "page-b") {
		t.Errorf("expected a duplicate meta collection error naming both pages, got %v", errs)
	}

	// meta collection URI colliding with a regular collection URI
	pages = []page{
		{Id: "page-a", MetaCollection: "Board Games", CollectionRefs: []string{"board-games"}},
	}
	errs = validateCollectionUsage(pages, nil, collections)
	if len(errs) != 1 || !strings.Contains(errs[0], "board-games") || !strings.Contains(errs[0], "page-a") {
		t.Errorf("expected a meta/regular collision error, got %v", errs)
	}

	// valid setup -> no errors
	pages = []page{
		{Id: "page-a", MetaCollection: "Travel Destinations", CollectionRefs: []string{"board-games"}},
	}
	if errs = validateCollectionUsage(pages, nil, collections); len(errs) != 0 {
		t.Errorf("expected no errors, got %v", errs)
	}
}

func TestValidateCollectionUsageWarnings(t *testing.T) {
	collections := []collectionData{
		{Title: "Board Games", URI: "board-games"},
	}
	pages := []page{
		// unknown collection embedded via directive
		{Id: "page-a", CollectionRefs: []string{"no-such-collection"}},
		// meta collection defined without embedding any collections
		{Id: "page-b", MetaCollection: "Lonely Meta"},
	}
	posts := []post{
		// unknown meta collection reference
		{Id: "post-a", MetaCollections: []string{"No Such Meta"}},
		// valid meta collection reference
		{Id: "post-b", MetaCollections: []string{"Lonely Meta"}},
	}

	errs := validateCollectionUsage(pages, posts, collections)
	if len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}

	expectWarning := func(warnings []string, substr string, entity string) {
		for _, w := range warnings {
			if strings.Contains(w, substr) {
				return
			}
		}
		t.Errorf("expected %s warning mentioning %q, got %v", entity, substr, warnings)
	}
	expectWarning(pages[0].Warnings, "no-such-collection", "page-a")
	expectWarning(pages[1].Warnings, "Lonely Meta", "page-b")
	expectWarning(posts[0].Warnings, "No Such Meta", "post-a")
	if len(posts[1].Warnings) != 0 {
		t.Errorf("expected no warnings for a valid meta reference, got %v", posts[1].Warnings)
	}
}

func TestCollectionGroupsWithMetaCollections(t *testing.T) {
	p := post{
		Id: "p1",
		Collections: []postCollectionRef{
			{Collection: "Board Games", Item: "Chess"},
		},
		collItemPostCnt: map[string]int{"board-games/chess": 2},
		metaCollGroups: []postCollectionGroup{
			{Title: "Travel Destinations", Link: "/page/travel.html"},
		},
	}

	groups := p.CollectionGroups()

	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d: %+v", len(groups), groups)
	}
	// meta group first, linking to the defining page, no items
	if groups[0].Title != "Travel Destinations" || groups[0].Link != "/page/travel.html" || len(groups[0].Items) != 0 {
		t.Errorf("expected meta group linking to /page/travel.html with no items, got %+v", groups[0])
	}
	// regular group after, with a collections link
	if groups[1].Title != "Board Games" || groups[1].Link != "/collections/board-games/" {
		t.Errorf("expected regular group with /collections/board-games/ link, got %+v", groups[1])
	}
}

// requireTempCwd fails the test unless the working dir is the throwaway temp dir
// set up by setupMediaCaptionFixture (see parser_test.go)
// — guards against the helpers below ever writing fake content into the source tree
func requireTempCwd(t *testing.T) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cwd, os.TempDir()) {
		t.Fatalf("refusing to write test files outside the temp dir (cwd: %s); call setupMediaCaptionFixture first", cwd)
	}
}

// writePostMedia creates fake media files under deploy/media/post/<postId>/ within the temp dir
// set up by setupMediaCaptionFixture (which removes it on cleanup) — for tests involving several posts' media dirs
func writePostMedia(t *testing.T, postId string, files ...string) {
	t.Helper()
	requireTempCwd(t)
	dir := filepath.Join(deployDirName, mediaDirName, deployPostDirName, postId)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("fake"), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// writeSharedMedia creates fake media files under deploy/media/shared/ within the same temp dir
func writeSharedMedia(t *testing.T, files ...string) {
	t.Helper()
	requireTempCwd(t)
	dir := filepath.Join(deployDirName, mediaDirName, sharedMediaDirName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("fake"), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func mediaUris(ms []media) []string {
	uris := make([]string, 0, len(ms))
	for _, m := range ms {
		uris = append(uris, m.Uri)
	}
	return uris
}

// resolveSinglePostCollectionMedia runs resolveCollectionMedia over a single post
// (for tests holding a `post` local that shadows the type name)
func resolveSinglePostCollectionMedia(p post, config appConfig) post {
	posts := []post{p}
	resolveCollectionMedia(posts, config)
	return posts[0]
}

func collRef(coll string, item string, refs ...string) postCollectionRef {
	return postCollectionRef{Collection: coll, Item: item, MediaRefs: refs}
}

func TestResolveCollectionMediaViaRelatedPosts(t *testing.T) {
	setupMediaCaptionFixture(t, "rel-post-3", []string{"c.jpg"})
	writePostMedia(t, "rel-post-2", "b.jpg")
	writePostMedia(t, "rel-post-1", "a.jpg")

	// newest-first, as parsePosts returns them by default; only the newest post lists the images
	posts := []post{
		{Id: "rel-post-3", Collections: []postCollectionRef{collRef("Books", "Item 1", "a.jpg", "b.jpg", "c.jpg")}},
		{Id: "rel-post-2", Collections: []postCollectionRef{collRef("Books", "Item 1")}},
		{Id: "rel-post-1", Collections: []postCollectionRef{collRef("Books", "Item 1")}},
	}

	resolveCollectionMedia(posts, defaultConfig())

	for _, p := range posts {
		if len(p.Warnings) != 0 {
			t.Errorf("post %s: expected no warnings, got %v", p.Id, p.Warnings)
		}
	}
	expected := []string{"/media/post/rel-post-1/a.jpg", "/media/post/rel-post-2/b.jpg", "/media/post/rel-post-3/c.jpg"}
	if got := mediaUris(posts[0].Collections[0].Media); !equalStringSlices(got, expected) {
		t.Errorf("expected newest post media %v (written order), got %v", expected, got)
	}

	// the aggregated item keeps the newest post's written order
	colls := aggregateCollections(posts)
	if len(colls) != 1 || len(colls[0].Items) != 1 {
		t.Fatalf("expected a single collection with a single item, got %+v", colls)
	}
	if got := mediaUris(colls[0].Items[0].Media); !equalStringSlices(got, expected) {
		t.Errorf("expected aggregated item media %v, got %v", expected, got)
	}
}

func TestResolveCollectionMediaOwnAndSharedTakePriority(t *testing.T) {
	setupMediaCaptionFixture(t, "own-post", []string{"x.jpg"})
	writePostMedia(t, "other-post", "x.jpg", "y.jpg")
	writeSharedMedia(t, "y.jpg")

	posts := []post{
		{Id: "own-post", Collections: []postCollectionRef{collRef("Books", "Item 1", "x.jpg", "y.jpg")}},
		{Id: "other-post", Collections: []postCollectionRef{collRef("Books", "Item 1")}},
	}

	resolveCollectionMedia(posts, defaultConfig())

	expected := []string{"/media/post/own-post/x.jpg", "/media/shared/y.jpg"}
	if got := mediaUris(posts[0].Collections[0].Media); !equalStringSlices(got, expected) {
		t.Errorf("expected %v, got %v", expected, got)
	}
}

func TestResolveCollectionMediaIgnoresUnrelatedPosts(t *testing.T) {
	setupMediaCaptionFixture(t, "post-a", nil)
	writePostMedia(t, "post-b", "z.jpg") // same item title, but a different collection
	writePostMedia(t, "post-c", "z.jpg") // no collections at all

	posts := []post{
		{Id: "post-a", Collections: []postCollectionRef{collRef("Books", "Item 1", "z.jpg")}},
		{Id: "post-b", Collections: []postCollectionRef{collRef("Games", "Item 1")}},
		{Id: "post-c"},
	}

	resolveCollectionMedia(posts, defaultConfig())

	if got := posts[0].Collections[0].Media; len(got) != 0 {
		t.Errorf("expected no media resolved via unrelated posts, got %v", mediaUris(got))
	}
	found := false
	for _, w := range posts[0].Warnings {
		if strings.Contains(w, "z.jpg") && strings.Contains(w, "unresolved") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected an unresolved image reference warning for z.jpg, got %v", posts[0].Warnings)
	}
}

func TestResolveCollectionMediaExtensionlessViaRelatedPost(t *testing.T) {
	setupMediaCaptionFixture(t, "post-1", nil)
	writePostMedia(t, "post-2", "b.png")

	posts := []post{
		{Id: "post-1", Collections: []postCollectionRef{collRef("Books", "Item 1", "b")}},
		{Id: "post-2", Collections: []postCollectionRef{collRef("Books", "Item 1")}},
	}

	resolveCollectionMedia(posts, defaultConfig())

	expected := []string{"/media/post/post-2/b.png"}
	if got := mediaUris(posts[0].Collections[0].Media); !equalStringSlices(got, expected) {
		t.Errorf("expected %v, got %v", expected, got)
	}
}

func TestResolveCollectionMediaWithPattern(t *testing.T) {
	setupMediaCaptionFixture(t, "post-1", []string{"a-1.JPG", "a-2.png"})
	writePostMedia(t, "post-2", "a-3.jpg", "b-1.jpg", "b-2.PNG")
	writeSharedMedia(t, "c-1.jpg")

	posts := []post{
		{Id: "post-1", Collections: []postCollectionRef{collRef("Books", "Item 1", "a-2", "a*", "b*", "c*", "d*")}},
		{Id: "post-2", Collections: []postCollectionRef{collRef("Books", "Item 1")}},
	}

	resolveCollectionMedia(posts, defaultConfig())

	expected := []string{
		"/media/post/post-1/a-2.png", "/media/post/post-1/a-1.JPG",
		"/media/post/post-2/b-1.jpg", "/media/post/post-2/b-2.PNG", "/media/shared/c-1.jpg",
	}
	if got := mediaUris(aggregateCollections(posts)[0].Items[0].Media); !equalStringSlices(got, expected) {
		t.Errorf("expected %v, got %v", expected, got)
	}
	if w := posts[0].Warnings; len(w) != 1 || !strings.Contains(w[0], `unresolved image reference "d*"`) {
		t.Errorf("expected a single warning about d*, got %v", w)
	}
}

func TestResolveCollectionMediaNonImageViaRelatedPostWarns(t *testing.T) {
	setupMediaCaptionFixture(t, "post-1", nil)
	writePostMedia(t, "post-2", "clip.mp4")

	posts := []post{
		{Id: "post-1", Collections: []postCollectionRef{collRef("Books", "Item 1", "clip.mp4")}},
		{Id: "post-2", Collections: []postCollectionRef{collRef("Books", "Item 1")}},
	}

	resolveCollectionMedia(posts, defaultConfig())

	if got := posts[0].Collections[0].Media; len(got) != 0 {
		t.Errorf("expected no media, got %v", mediaUris(got))
	}
	found := false
	for _, w := range posts[0].Warnings {
		if strings.Contains(w, "clip.mp4") && strings.Contains(w, "not an image") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a not-an-image warning for clip.mp4, got %v", posts[0].Warnings)
	}
}

// parsePosts wires the cross-post resolution in, for both fresh and cached posts
func TestParsePostsResolvesCollectionMediaAcrossPosts(t *testing.T) {
	resLoader := setupMediaCaptionFixture(t, "rel-post-3", []string{"c.jpg"})
	writePostMedia(t, "rel-post-2", "b.jpg")
	writePostMedia(t, "rel-post-1", "a.jpg")

	requireTempCwd(t)
	if err := os.MkdirAll(markdownPostsDirName, 0755); err != nil {
		t.Fatal(err)
	}
	writePost := func(id string, collections string) {
		content := "---\ndate: 2026-01-01\ntitle: " + id + "\ncollections:\n  Books:\n    - " + collections + "\n---\n\nBody of " + id + "."
		if err := os.WriteFile(filepath.Join(markdownPostsDirName, id+markdownFileExtension), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writePost("rel-post-3", "Item 1: [a.jpg, b.jpg, c.jpg]")
	writePost("rel-post-2", "Item 1")
	writePost("rel-post-1", "Item 1")

	expected := []string{"/media/post/rel-post-1/a.jpg", "/media/post/rel-post-2/b.jpg", "/media/post/rel-post-3/c.jpg"}
	verify := func(label string, posts []post) {
		t.Helper()
		if len(posts) != 3 || posts[0].Id != "rel-post-3" {
			t.Fatalf("%s: unexpected posts: %+v", label, posts)
		}
		if got := mediaUris(posts[0].Collections[0].Media); !equalStringSlices(got, expected) {
			t.Errorf("%s: expected %v, got %v", label, expected, got)
		}
		for _, p := range posts {
			if len(p.Warnings) != 0 {
				t.Errorf("%s: post %s: expected no warnings, got %v", label, p.Id, p.Warnings)
			}
		}
	}

	config := defaultConfig()
	verify("no cache", parsePosts(config, resLoader, nil, false))

	for name := range postCacheData {
		delete(postCacheData, name)
	}
	t.Cleanup(func() {
		for name := range postCacheData {
			delete(postCacheData, name)
		}
	})
	verify("cache miss", parsePosts(config, resLoader, nil, true))
	verify("cache hit", parsePosts(config, resLoader, nil, true))
}
