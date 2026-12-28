package app

import (
	"fmt"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type leakTestStep func(t *testing.T, config appConfig, hasDrafts bool)

func ids[T contentEntity](content []T) []string {
	var result []string
	for _, ce := range content {
		result = append(result, ce.EntityId())
	}
	return result
}

func requireIds[T contentEntity](t *testing.T, content []T, expected ...string) {
	t.Helper()
	if actual := ids(content); !slices.Equal(actual, expected) {
		t.Errorf("expected %q, got %q", expected, actual)
	}
}

func TestDraftMediaHasTheSameAddresses(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"drafts/posts/d.md":          "{media}\n\n{media:1.jpg}\n\n{media:2}\n\n{media:shared.jpg}",
		"drafts/pages/d.md":          "{media:1}",
		"deploy/media/shared/x":      "",
		"drafts/media/post/d/3.mp4":  "",
		"drafts/media/post/d/notes":  "",
		"drafts/media/page/d/1.jpeg": "",
	})
	config.thumbThreshold = 0
	config.thumbSizes = []int{10, 20}
	for _, path := range []string{"drafts/media/post/d/1.jpg", "drafts/media/post/d/2.png", "deploy/media/shared/shared.jpg"} {
		writeTestImage(t, path, 40, color.NRGBA{R: 255, A: 255}, time.Now())
	}

	posts, _ := parseDraftPosts(config, getResourceLoader(config), processImgThumbnails, false)
	requireIds(t, posts, "d")
	body := posts[0].Body
	for _, address := range []string{
		`"/media/post/d/1.jpg"`, `"/media/post/d/2.png"`, `"/media/post/d/3.mp4"`, "/media/post/d/1.jpg_10_thumb.jpg", `"/media/shared/shared.jpg"`,
	} {
		if !strings.Contains(body, address) {
			t.Errorf("%s is missing in:\n%s", address, body)
		}
	}
	requireFiles(t, []string{"drafts/media/post/d/1.jpg_10_thumb.jpg", "drafts/media/post/d/2.png_20_thumb.png"}, true)
	if dirExists("deploy/media/post") || dirExists("deploy/media/page") {
		t.Error("nothing of a draft may end up in deploy/")
	}

	pages := parseDraftPages(config, getResourceLoader(config), nil, false)
	requireIds(t, pages, "d")
	if !strings.Contains(pages[0].Body, `"/media/page/d/1.jpeg"`) {
		t.Errorf("the image is missing in:\n%s", pages[0].Body)
	}
}

func TestDraftsAreReadApartFromPublishedContent(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "A", "drafts/posts/d.md": "D",
		"pages/p.md": "P", "drafts/pages/q.md": "Q",
	})
	resLoader := getResourceLoader(config)
	for range 2 {
		for _, useCache := range []bool{false, true} {
			requireIds(t, parsePosts(config, resLoader, nil, useCache), "a")
			requireIds(t, parsePages(config, resLoader, nil, useCache), "p")
			drafts, _ := parseDraftPosts(config, resLoader, nil, useCache)
			requireIds(t, drafts, "d")
			requireIds(t, parseDraftPages(config, resLoader, nil, useCache), "q")
		}
	}
	draftPosts, _ := parseDraftPosts(config, resLoader, nil, true)
	paths := []string{
		parsePosts(config, resLoader, nil, true)[0].sourcePath(), parsePages(config, resLoader, nil, true)[0].sourcePath(),
		draftPosts[0].sourcePath(), parseDraftPages(config, resLoader, nil, true)[0].sourcePath(),
	}
	for i, path := range paths {
		if !fileExists(path) {
			t.Errorf("source path %d doesn't exist: %s", i, path)
		}
	}
	if refs := draftRefs(); !slices.Equal(refs, []contentRef{{Page, "q"}, {Post, "d"}}) {
		t.Errorf("unexpected drafts: %v", refs)
	}
}

func TestMovedPostIsNotTakenFromTheCache(t *testing.T) {
	config := newTestSite(t, map[string]string{"drafts/posts/d.md": "Text", "drafts/pages/d.md": "Text"})
	resLoader := getResourceLoader(config)
	parseDraftPosts(config, resLoader, nil, true)
	parseDraftPages(config, resLoader, nil, true)

	createDir("posts")
	createDir("pages")
	renameFile("drafts/posts/d.md", "posts/d.md")
	renameFile("drafts/pages/d.md", "pages/d.md")
	posts, pages := parsePosts(config, resLoader, nil, true), parsePages(config, resLoader, nil, true)
	if posts[0].skipProcessing || pages[0].skipProcessing {
		t.Error("the published version has never been written, so it must not count as unchanged")
	}
	if posts = parsePosts(config, resLoader, nil, true); !posts[0].skipProcessing {
		t.Error("it is unchanged from now on")
	}

	renameFile("posts/d.md", "drafts/posts/d.md")
	drafts, _ := parseDraftPosts(config, resLoader, nil, true)
	renameFile("drafts/posts/d.md", "posts/d.md")
	if len(drafts) != 1 || !drafts[0].draft || parsePosts(config, resLoader, nil, true)[0].skipProcessing {
		t.Error("moving it back and forth must not bring back an old entry")
	}
}

func TestDraftsAreSortedAmongPosts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":          "---\ndate: 2026-01-03\n---\n\nA",
		"posts/a-b.md":        "---\ndate: 2026-01-01\n---\n\nAB",
		"posts/c.md":          "---\ndate: 2026-01-05\n---\n\nC",
		"drafts/posts/a-c.md": "---\ndate: 2026-01-04\n---\n\nAC",
		"drafts/posts/b.md":   "---\ndate: 2026-01-02\n---\n\nB",
		"drafts/posts/d.md":   "No date, so it's sorted by the creation time of its own file",
	})
	resLoader := getResourceLoader(config)
	longAgo := time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.Chtimes("drafts/posts/d.md", longAgo, longAgo); err != nil {
		t.Fatal(err)
	}
	for by, expected := range map[string][]string{
		sortByFileName: {"d", "c", "b", "a-c", "a-b", "a"},
		sortByDateTime: {"d", "c", "a-c", "a", "b", "a-b"},
	} {
		config.sortPostsBy = by
		for _, order := range []string{sortOrderDesc, sortOrderAsc} {
			config.sortPostsOrder = order
			posts, files := parsePostFiles(config, resLoader, nil, false)
			drafts, draftFiles := parseDraftPosts(config, resLoader, nil, false)
			for id, file := range draftFiles {
				files[id] = file
			}
			requireIds(t, sortedPosts(append(posts, drafts...), files, config), expected...)
			slices.Reverse(expected)
		}
	}
}

const collectionItemPost = "---\ndate: 2026-01-01\ncollections:\n  Games:\n    - One: cover.jpg\n---\n\nText"

func TestDraftImagesAreNotUsedForOtherPosts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                    collectionItemPost,
		"drafts/posts/b.md":             collectionItemPost,
		"drafts/posts/c.md":             collectionItemPost,
		"drafts/media/post/b/cover.jpg": "",
	})
	resolve := func() map[string]post {
		posts, _ := parsePostFiles(config, getResourceLoader(config), nil, false)
		drafts, _ := parseDraftPosts(config, getResourceLoader(config), nil, false)
		posts = append(posts, drafts...)
		resolveCollectionMedia(posts, config)
		byId := make(map[string]post)
		for _, p := range posts {
			byId[p.Id] = p
		}
		return byId
	}
	requireImage := func(p post, uri string) {
		t.Helper()
		var uris []string
		for _, m := range p.Collections[0].Media {
			uris = append(uris, m.Uri)
		}
		if uri != "" && !slices.Equal(uris, []string{uri}) || uri == "" && len(uris) > 0 {
			t.Errorf("%s: expected image %q, got %q", p.sourcePath(), uri, uris)
		}
		if warned := strings.Contains(strings.Join(p.Warnings, "\n"), "unresolved image reference"); warned != (uri == "") {
			t.Errorf("%s: unexpected warnings: %q", p.sourcePath(), p.Warnings)
		}
	}

	posts := resolve()
	requireImage(posts["a"], "")
	requireImage(posts["b"], "/media/post/b/cover.jpg")
	requireImage(posts["c"], "")

	createDir("deploy/media/post")
	renameFile("drafts/media/post/b", "deploy/media/post/a")
	posts = resolve()
	for _, id := range []string{"a", "b", "c"} {
		requireImage(posts[id], "/media/post/a/cover.jpg")
	}
}

func TestImageOfAnotherPostInDraft(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"drafts/posts/d.md":         "{media:../b/1}",
		"drafts/media/post/d/2.jpg": "",
		"deploy/media/post/b/1.jpg": "",
	})
	posts, _ := parseDraftPosts(config, getResourceLoader(config), nil, false)
	if errs := foreignMediaErrors(contentRef{Post, "d"}, posts[0].Body, nil, config); len(errs) != 1 || !strings.Contains(errs[0], `belongs to post "b"`) {
		t.Errorf("expected the same mistake as in a published post, got %q", errs)
	}
}

func TestHalfMovedFiles(t *testing.T) {
	const (
		publishedFile, draftFile   = "posts/x.md", "drafts/posts/x.md"
		publishedImage, draftImage = "deploy/media/post/x/1.jpg", "drafts/media/post/x/1.jpg"
		publishedError             = `post "x" is published, but there are files for it in drafts/media/post/x/: move them to deploy/media/post/x/, or delete them`
		draftError                 = `post "x" is a draft, but there are files for it in deploy/media/post/x/: move them to drafts/media/post/x/, or delete them`
		sameIdError                = `two files with the same ID: posts/x.md and drafts/posts/x.md`
	)
	for name, test := range map[string]struct {
		files    []string
		expected []string
	}{
		"published":                               {[]string{publishedFile}, nil},
		"published with image":                    {[]string{publishedFile, publishedImage}, nil},
		"published, image not moved":              {[]string{publishedFile, draftImage}, []string{publishedError}},
		"published, one image not moved":          {[]string{publishedFile, publishedImage, draftImage}, []string{publishedError}},
		"published, file in a sub-dir":            {[]string{publishedFile, "drafts/media/post/x/sub/notes.txt"}, []string{publishedError}},
		"draft":                                   {[]string{draftFile}, nil},
		"draft with image":                        {[]string{draftFile, draftImage}, nil},
		"draft, image not moved":                  {[]string{draftFile, publishedImage}, []string{draftError}},
		"draft, one image not moved":              {[]string{draftFile, publishedImage, draftImage}, []string{draftError}},
		"both":                                    {[]string{publishedFile, draftFile}, []string{sameIdError}},
		"both, with images":                       {[]string{publishedFile, draftFile, publishedImage, draftImage}, []string{sameIdError}},
		"draft of a page with the same ID":        {[]string{publishedFile, "drafts/pages/x.md", publishedImage, "drafts/media/page/x/1.jpg"}, nil},
		"draft, but the page is still there":      {[]string{draftFile, "deploy/post/x.html"}, nil},
		"draft, but thumbnails are still there":   {[]string{draftFile, "deploy/media/post/x/1.jpg_480_thumb.jpg"}, nil},
		"published, but thumbnails in drafts too": {[]string{publishedFile, "drafts/media/post/x/1.jpg_480_thumb.jpg"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{"posts/a.md": "Text"})
			for _, path := range test.files {
				writeTestFile(t, path, "")
			}
			userFiles := func() map[string]string {
				files := filesIn(t, "posts", "pages", "drafts", "deploy/media")
				for path := range files {
					if imageOfThumbnail(path[strings.LastIndex(path, "/")+1:]) != "" {
						delete(files, path)
					}
				}
				return files
			}
			before := userFiles()

			errs := generateSite(config)
			if !slices.Equal(errs, test.expected) {
				t.Errorf("expected %q, got %q", test.expected, errs)
			}
			if deployed := fileExists("deploy/post/a.html"); deployed != (len(test.expected) == 0) {
				t.Errorf("generated: %v", deployed)
			}
			writeTestFile(t, "posts/a.md", "New-A")
			errs = regenerate(config, getResourceLoader(config))
			if !slices.Equal(errs, test.expected) {
				t.Errorf("with a server running, expected %q, got %q", test.expected, errs)
			}
			if !strings.Contains(readTestFile(t, "deploy/post/a.html"), "New-A") {
				t.Error("the other posts must be up to date while a server is running")
			}
			requireFiles(t, []string{"deploy/post/x.html"}, slices.Contains(test.files, publishedFile))
			if slices.Contains(test.files, draftFile) && !slices.Contains(test.files, publishedFile) {
				requireFiles(t, []string{"deploy/media/post/x/1.jpg_480_thumb.jpg"}, false)
			}
			before["posts/a.md"] = "New-A"
			requireSameFiles(t, before, userFiles())
		})
	}
}

func TestEmptyDirsAreNotMisplaced(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/x.md": "Text", "drafts/posts/y.md": "Text"})
	createDir("drafts/media/post/x/sub")
	createDir("deploy/media/post/y/sub")
	requireErrorsContaining(t, generateSite(config))
}

func TestGenerateIgnoresMistakesInDrafts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                  "---\ndate: 2026-01-01\n---\n\nText",
		"drafts/posts/date.md":        badDatePost,
		"drafts/posts/no-date.md":     "Text",
		"drafts/posts/link.md":        "[x]({%post:gone%})",
		"drafts/posts/my.idea.md":     "Text",
		"drafts/posts/directive.md":   "{media(x):1.jpg}",
		"drafts/posts/foreign.md":     "![x](/media/post/a/1.jpg)",
		"drafts/pages/collection.md":  "---\nmeta-collection: X\n---\n",
		"drafts/pages/collection2.md": "---\nmeta-collection: X\n---\n",
	})
	config.generateFeeds = []string{feedFormatJSON}
	requireErrorsContaining(t, generateSite(config))
}

func TestDraftAsHomePageIsAnError(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "Text", "drafts/pages/home.md": "Text"})
	config.homePage = "home"
	requireErrorsContaining(t, generateSite(config), "home page not found: 'home'")
}

const draftMarker = "zzdraft"

var publishedLeakTestFiles = map[string]string{
	"posts/a.md":                    "---\ndate: 2026-01-03\ntitle: A\ntags:\n  - X\ncollections:\n  Games:\n    - One: cover.jpg\nmeta-collections:\n  - Fun\n---\n\nText {media} [b]({%post:b%})",
	"posts/b.md":                    "---\ndate: 2025-12-02\ntags:\n  - Z\ncollections:\n  Games:\n    - Two\n---\n\nText #X",
	"pages/p.md":                    "---\ntitle: P\nmeta-collection: Fun\n---\n\n{collection:Games}",
	"pages/q.md":                    "Text [p]({%page:p%})",
	"deploy/media/post/a/cover.jpg": "",
	"deploy/media/shared/s.jpg":     "",
	"include/header.html":           `<a href="/">Home</a> <a href="/page/q.html">Q</a>`,
}

// Each of these contains the marker, or would change something that is on the live site already.
var draftLeakTestFiles = map[string]string{
	"drafts/posts/zzdraft.md": "---\ndate: 2026-02-02\ntitle: zzdraft\ntags:\n  - zzdraft\n  - X\ncollections:\n  Games:\n    - zzdraft: zzdraft.jpg\n    - One: zzdraft.jpg\n  zzdraft:\n    - zzdraft\n" +
		"meta-collections:\n  - Fun\n  - zzdraft fun\n---\n\nzzdraft {media} #zzdraft [a]({%post:a%}) [p]({%page:zzdraft%}) {media:s.jpg}",
	"drafts/posts/zzdraft-2.md":             "---\ndate: 2024-01-01\n---\n\nzzdraft [x]({%post:zzdraft%})",
	"drafts/pages/zzdraft.md":               "---\ntitle: zzdraft\nmeta-collection: zzdraft fun\n---\n\n{collection:zzdraft} {media}",
	"drafts/media/post/zzdraft/zzdraft.jpg": "zzdraft",
	"drafts/media/post/zzdraft/zzdraft.txt": "zzdraft",
	"drafts/media/page/zzdraft/zzdraft.mp4": "zzdraft",
	"include/page-head--zzdraft.html":       "zzdraft",
}

// requireNoLeak runs the same steps on two sites that only differ in their drafts, and compares `deploy/` after each step.
func requireNoLeak(t *testing.T, steps ...leakTestStep) {
	t.Helper()
	run := func(hasDrafts bool) (snapshots []map[string]string) {
		// each in a subtest, since these change the working dir
		t.Run(fmt.Sprintf("drafts=%v", hasDrafts), func(t *testing.T) { snapshots = leakTestSnapshots(t, hasDrafts, steps) })
		return snapshots
	}
	expected, actual := run(false), run(true)
	if t.Failed() {
		return
	}
	for i := range expected {
		requireSameFiles(t, expected[i], actual[i])
		for path, content := range actual[i] {
			if strings.Contains(strings.ToLower(path+content), draftMarker) {
				t.Errorf("%s contains something of a draft", path)
			}
		}
		if t.Failed() {
			t.Fatalf("wrong after step %d", i)
		}
	}
}

func leakTestSnapshots(t *testing.T, hasDrafts bool, steps []leakTestStep) []map[string]string {
	config := newTestSite(t, publishedLeakTestFiles)
	if hasDrafts {
		for path, content := range draftLeakTestFiles {
			writeTestFile(t, path, content)
		}
	}
	config.generateFeeds = []string{feedFormatRSS, feedFormatAtom, feedFormatJSON}
	config.siteBaseURL = "https://example.com"
	config.pageSize = 1
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config))
	snapshots := []map[string]string{filesIn(t, deployDirName)}
	for _, step := range steps {
		step(t, config, hasDrafts)
		snapshots = append(snapshots, filesIn(t, deployDirName))
	}
	return snapshots
}

func regenerateStep(t *testing.T, config appConfig, _ bool) {
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
}

func TestDraftsNeverReachDeploy(t *testing.T) {
	renamedDraft := filepath.FromSlash("drafts/posts/zzdraft-2.md")
	watchStep := func(change func(), dwEvent dirWatchEvent) leakTestStep {
		dwEvent.filePath = filepath.FromSlash(dwEvent.filePath)
		return func(t *testing.T, config appConfig, hasDrafts bool) {
			if !hasDrafts {
				return
			}
			change()
			watch := make(chan watchReloadData, 1)
			handleWatchEvent(dwEvent, config, getResourceLoader(config), watch)
			if len(watch) != 1 {
				t.Errorf("%+v: expected one message", dwEvent)
			}
		}
	}
	generate := func(t *testing.T, config appConfig, _ bool) { requireErrorsContaining(t, generateSite(config)) }
	cleanup := func(args ...string) leakTestStep {
		return func(_ *testing.T, config appConfig, _ bool) { _cleanup(config, args...) }
	}
	for name, steps := range map[string][]leakTestStep{
		"generate": {generate},
		"stats":    {func(_ *testing.T, config appConfig, _ bool) { _stats(config) }},
		"inspect":  {func(_ *testing.T, config appConfig, _ bool) { _inspect(config) }, func(_ *testing.T, config appConfig, _ bool) { _inspect(config, commandInspectOptionFix) }},
		"list": {func(_ *testing.T, config appConfig, _ bool) {
			contentList(contentListOptions{}, config, getResourceLoader(config))
		}, generate},
		"watch": {
			func(_ *testing.T, config appConfig, _ bool) { initServedSite(config, getResourceLoader(config)) }, regenerateStep,
			watchStep(func() {}, dirWatchEvent{filePath: "drafts/posts/zzdraft.md", op: dirWatchOpUpdate}),
			watchStep(func() {}, dirWatchEvent{filePath: "drafts/posts/zzdraft.md", op: dirWatchOpCreate}),
			watchStep(func() {}, dirWatchEvent{filePath: "drafts/media/post/zzdraft/zzdraft.jpg", op: dirWatchOpCreate}),
			watchStep(func() { renameFile("drafts/posts/zzdraft-2.md", "drafts/posts/zzdraft-3.md") },
				dirWatchEvent{filePath: "drafts/posts/zzdraft-3.md", originalFilePath: &renamedDraft, op: dirWatchOpRename}),
			watchStep(func() { renameFile("drafts/media/page", "drafts/zzdraft") }, dirWatchEvent{filePath: "drafts/media/page", op: dirWatchOpDelete, isDir: true}),
			watchStep(func() { renameFile("drafts/zzdraft", "drafts/media/page") }, dirWatchEvent{filePath: "drafts/media/page", op: dirWatchOpCreate, isDir: true}),
			watchStep(func() { deleteFile("drafts/posts/zzdraft-3.md") }, dirWatchEvent{filePath: "drafts/posts/zzdraft-3.md", op: dirWatchOpDelete}),
			watchStep(func() { deleteFile("drafts/media/post/zzdraft/zzdraft.jpg") }, dirWatchEvent{filePath: "drafts/media/post/zzdraft/zzdraft.jpg", op: dirWatchOpDelete}),
			generate,
		},
		"cleanup": {
			cleanup(), cleanup(commandCleanupTargetContent), cleanup(commandCleanupTargetThumbs), cleanup(commandCleanupTargetSearch),
			cleanup(commandCleanupTargetMedia), generate,
		},
		"serve": {
			func(_ *testing.T, config appConfig, _ bool) { initServedSite(config, getResourceLoader(config)) }, regenerateStep, generate, regenerateStep,
		},
	} {
		t.Run(name, func(t *testing.T) { requireNoLeak(t, steps...) })
	}
}

// All images have to be somewhere afterwards, no matter where: other tests check that they are in the right place.
func TestNoImageIsEverLost(t *testing.T) {
	type move struct {
		name  string
		steps []func(ref contentRef, draft bool)
		// without content that they belong to, so that `cleanup media` may delete them
		orphaned, deleted bool
		onlyDrafts, admin bool
	}
	var config appConfig
	command := func(args ...string) {
		if result := runCommand(t, "", args...); result.exitCode != 0 {
			t.Errorf("%q: %s", args, result.stdout)
		}
	}
	request := func(url string, body string) {
		if response := adminRequest(t, config, http.MethodPost, url, body); response.Code >= http.StatusBadRequest {
			t.Errorf("%s: %s", url, response.Body.String())
		}
	}
	moveText := func(ref contentRef, draft bool) {
		createDirIfNotExists(markdownDirPath(ref.ceType, !draft))
		renameFile(markdownFilePath(ref, draft), markdownFilePath(ref, !draft))
	}
	moveImages := func(ref contentRef, draft bool) {
		createDirIfNotExists(filepath.Dir(mediaDirPath(ref, !draft)))
		renameFile(mediaDirPath(ref, draft), mediaDirPath(ref, !draft))
	}
	steps := func(steps ...func(contentRef, bool)) []func(contentRef, bool) { return steps }
	action := map[bool]string{true: "publish", false: "unpublish"}
	// the ones that are refused while there are mistakes come first
	moves := []move{
		{name: "command", steps: steps(func(ref contentRef, draft bool) { command(action[draft], typeName(ref.ceType), ref.id) })},
		{name: "command-new-id", onlyDrafts: true, steps: steps(func(ref contentRef, _ bool) { command("publish", typeName(ref.ceType), ref.id, ref.id+"-new") })},
		{name: "button", admin: true, steps: steps(func(ref contentRef, draft bool) {
			request("/admin-"+action[draft]+"?type="+typeName(ref.ceType)+"&id="+ref.id, "")
		})},
		{name: "button-new-id", admin: true, onlyDrafts: true, steps: steps(func(ref contentRef, _ bool) {
			request("/admin-publish?type="+typeName(ref.ceType)+"&id="+ref.id+"&newId="+ref.id+"-new", "")
		})},
		{name: "save", admin: true, steps: steps(func(ref contentRef, _ bool) {
			request("/admin-edit?type="+typeName(ref.ceType)+"&id="+ref.id, datePrefix+"No images")
		})},
		{name: "delete-button", admin: true, deleted: true, steps: steps(func(ref contentRef, _ bool) {
			request("/admin-delete?type="+typeName(ref.ceType)+"&id="+ref.id, "")
		})},
		{name: "text-then-images", steps: steps(moveText, moveImages)},
		{name: "images-then-text", steps: steps(moveImages, moveText)},
		{name: "only-text", steps: steps(moveText)},
		{name: "only-images", steps: steps(moveImages)},
		{name: "rename", orphaned: true, steps: steps(func(ref contentRef, draft bool) {
			renameFile(markdownFilePath(ref, draft), markdownFilePath(contentRef{ref.ceType, ref.id + "-new"}, draft))
		})},
		{name: "delete", orphaned: true, steps: steps(func(ref contentRef, draft bool) { deleteFile(markdownFilePath(ref, draft)) })},
	}
	images := func() []string {
		var images []string
		for path, content := range filesIn(t, "deploy/media", "drafts/media") {
			if strings.HasSuffix(path, ".jpg") {
				images = append(images, content)
			}
		}
		slices.Sort(images)
		return images
	}
	requireImages := func(when string, expected []string) {
		t.Helper()
		slices.Sort(expected)
		if actual := images(); !slices.Equal(actual, expected) {
			t.Errorf("%s: expected these images:\n%s\ngot:\n%s", when, strings.Join(expected, "\n"), strings.Join(actual, "\n"))
		}
	}
	for _, watching := range []bool{false, true} {
		t.Run(fmt.Sprintf("watching=%v", watching), func(t *testing.T) {
			commandTestSite(t, map[string]string{"posts/other.md": datePrefix + "Text", "deploy/media/shared/1.jpg": "shared"})
			config = readConfig()
			config.useThumbs = false
			writeConfig(config)
			type movedContent struct {
				move
				ref   contentRef
				draft bool
			}
			var contents []movedContent
			kept, wanted := []string{"shared"}, []string{"shared"}
			for _, m := range moves {
				for _, ceType := range []contentEntityType{Post, Page} {
					for _, draft := range []bool{true, false} {
						if (watching && m.admin) || (m.onlyDrafts && !draft) {
							continue
						}
						ref := contentRef{ceType, fmt.Sprintf("%s-%v", m.name, draft)}
						contents = append(contents, movedContent{m, ref, draft})
						writeTestFile(t, markdownFilePath(ref, draft), datePrefix+"Text {media}")
						for _, name := range []string{"1.jpg", "sub/2.jpg"} {
							content := fmt.Sprintf("%s of %v", name, ref)
							writeTestFile(t, mediaDirPath(ref, draft)+"/"+name, content)
							if !m.deleted {
								kept = append(kept, content)
							}
							if !m.deleted && !m.orphaned {
								wanted = append(wanted, content)
							}
						}
					}
				}
			}
			requireErrorsContaining(t, generateSite(config))
			watch := make(chan watchReloadData)
			if watching {
				watch = watchSite(t, config)
			} else {
				initServedSite(config, getResourceLoader(config))
			}
			settle := func() {
				if watching {
					waitForWatcher(t, watch)
				} else {
					regenerate(config, getResourceLoader(config))
				}
			}
			for i := range 2 {
				for _, content := range contents {
					if i < len(content.steps) {
						content.steps[i](content.ref, content.draft)
					}
				}
				settle()
				if i == 0 && t.Failed() {
					return
				}
			}
			requireImages("moved", kept)
			for name, run := range map[string]func(){
				"generate": func() { generateSite(config) },
				"inspect":  func() { _inspect(config, commandInspectOptionFix) },
				"cleanup":  func() { _cleanup(config) },
			} {
				run()
				settle()
				requireImages(name, kept)
			}
			if watching {
				// the server renames the images along with the text
				for _, content := range contents {
					if content.name == "rename" {
						wanted = append(wanted, fmt.Sprintf("1.jpg of %v", content.ref), fmt.Sprintf("sub/2.jpg of %v", content.ref))
					}
				}
			}
			_cleanup(config, commandCleanupTargetMedia)
			requireImages("cleanup media", wanted)
		})
	}
}
