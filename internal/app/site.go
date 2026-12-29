package app

import (
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// The site as it would be if all drafts were published.
// It only exists in memory, and is what the browser gets from `serve` with `--admin` or `--watch-reload`:
// nothing of a draft must ever be written to `deploy/`.

type draftEntry struct {
	Type  string `json:"type"`
	Id    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type draftList struct {
	Drafts []draftEntry `json:"drafts"`
	// where to go from the list of drafts
	PostsURL string `json:"postsUrl"`
}

// siteVersion is never changed after it's stored, as it's read while the next one is being built.
type siteVersion struct {
	files  map[string][]byte // by the path that `generate` would write to, with slashes
	drafts []draftEntry
}

// siteWithDrafts is nil as long as there are no drafts, since `deploy/` is all there is to show then.
var siteWithDrafts atomic.Pointer[siteVersion]

// siteView is the version of the site that a page is taken from.
type siteView string

const (
	// the browser remembers which one of these is selected, in a cookie
	siteViewAll       siteView = "all"
	siteViewPublished siteView = "published"
	// exactly what is in the `deploy/` dir, for `serve` without flags
	siteViewDeploy siteView = "deploy"
)

func (view siteView) filesInMemory() map[string][]byte {
	if version := siteWithDrafts.Load(); version != nil && view == siteViewAll {
		return version.files
	}
	return nil
}

// Kept apart from goodPages and goodPosts:
// the version with drafts is up to date even while `deploy/` is waiting.
var (
	goodPagesWithDrafts = make(map[string]page)
	goodPostsWithDrafts = make(map[string]post)
)

// siteSources is what the site was built from, to notice changes made outside of the server.
var siteSources atomic.Pointer[map[string]time.Time]

// themeResourcesPending is set when the server starts, and stays until the site is generated:
// while content errors hold it up, the old pages still need the old files.
var themeResourcesPending bool

func clearSiteWithDrafts() {
	siteWithDrafts.Store(nil)
	lastDraftErrors.Store([]string(nil))
	clear(goodPagesWithDrafts)
	clear(goodPostsWithDrafts)
}

// initServedSite generates what was changed while no server was running.
func initServedSite(config appConfig, resLoader resourceLoader) {
	processOriginalMediaFiles(slices.Concat(mediaDirs(false), mediaDirs(true)), config, false)
	themeResourcesPending = true
	if updateSite(config, resLoader).waiting {
		rememberExistingContent(config, resLoader)
	}
}

// refreshServedSite is for `--admin`, where nothing watches the files:
// otherwise, changes made outside of the server would only show up after the next one made in the browser.
func refreshServedSite(config appConfig, resLoader resourceLoader) {
	if isServedSiteCurrent(config) {
		return
	}
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	if !isServedSiteCurrent(config) {
		clearParserCache()
		updateSite(config, resLoader)
	}
}

func isServedSiteCurrent(config appConfig) bool {
	var sources map[string]time.Time
	if stored := siteSources.Load(); stored != nil {
		sources = *stored
	}
	return maps.Equal(sources, currentSources(config))
}

// currentSources has to be called before the files are read, so that a change in the meantime isn't missed.
func currentSources(config appConfig) map[string]time.Time {
	sources := make(map[string]time.Time)
	for _, draft := range []bool{false, true} {
		for _, ceType := range []contentEntityType{Page, Post} {
			for _, file := range listMarkdownFiles(markdownDirPath(ceType, draft)) {
				sources[filepath.Join(markdownDirPath(ceType, draft), file.Name())] = file.ModTime()
			}
			mediaDir := mediaDirPath(contentRef{ceType, ""}, draft)
			for _, entry := range readDirIfExists(mediaDir) {
				addMediaFileNames(sources, filepath.Join(mediaDir, entry.Name()))
			}
		}
	}
	addMediaFileNames(sources, sharedMediaPath())
	for _, dir := range append(includeDirs(config), filepath.Join(config.theme, templatesDirName)) {
		for _, entry := range readDirIfExists(dir) {
			if info, err := entry.Info(); err == nil && !entry.IsDir() {
				sources[filepath.Join(dir, entry.Name())] = info.ModTime()
			}
		}
	}
	return sources
}

// addMediaFileNames leaves out thumbnails, since building the site creates these.
func addMediaFileNames(sources map[string]time.Time, dir string) {
	for _, entry := range readDirIfExists(dir) {
		if imageOfThumbnail(entry.Name()) == "" {
			sources[filepath.Join(dir, entry.Name())] = time.Time{}
		}
	}
}

// viewOfPage is about pages that the published view doesn't have.
// Opening a draft, e.g. from a link or right after creating it, switches back to the view with everything.
// Other pages, e.g. the one of a tag that only drafts have, lead to the list of posts.
func viewOfPage(filePath string, view siteView, config appConfig) (pageView siteView, redirectTo string) {
	if siteWithDrafts.Load() == nil {
		// otherwise, the next draft would be missing in the lists because of a view that was selected long ago
		return siteViewAll, ""
	}
	if view != siteViewPublished || pageExists(filePath, siteViewPublished) || !pageExists(filePath, siteViewAll) {
		return view, ""
	}
	list := currentDraftList(config)
	isDraft := slices.ContainsFunc(list.Drafts, func(draft draftEntry) bool { return deployDirName+draft.URL == filePath })
	if isDraft || filePath == deployDirName+"/"+draftsDirName+"/"+indexPageFileName ||
		// there is nothing to go to if nothing is published
		!pageExists(deployDirName+list.PostsURL+indexPageFileName, siteViewPublished) {
		return siteViewAll, ""
	}
	return view, list.PostsURL
}

// linkToServedPage returns an empty string if there is no page to show,
// e.g. because a new post has a mistake, and there is no earlier version of it.
func linkToServedPage(ref contentRef, view siteView, config appConfig) string {
	link := contentLink(ref, config)
	filePath := deployDirName + link
	if link == "/" {
		filePath += indexPageFileName
	}
	pageView, redirectTo := viewOfPage(filePath, view, config)
	if redirectTo != "" || !pageExists(filePath, pageView) {
		return ""
	}
	return (&url.URL{Path: link}).EscapedPath()
}

func pageExists(filePath string, view siteView) bool {
	_, found := readSiteFile(filePath, view)
	return found
}

// readSiteFile expects a path in `deploy/`, with slashes.
func readSiteFile(path string, view siteView) (data []byte, found bool) {
	paths := []string{path}
	if view != siteViewDeploy {
		if data, found = view.filesInMemory()[path]; found {
			return data, true
		}
		if mediaPath, ok := strings.CutPrefix(path, deployDirName+"/"+mediaDirName+"/"); ok {
			paths = append(paths, draftsDirName+"/"+mediaDirName+"/"+mediaPath)
		}
		// `/drafts/media/...` is the address of orphaned files of drafts:
		// `/media/...` would lead to the file in `deploy/media/`, if there is one with the same name
		if draftPath, ok := strings.CutPrefix(path, deployDirName+"/"); ok && strings.HasPrefix(draftPath, draftsDirName+"/"+mediaDirName+"/") {
			paths = append(paths, draftPath)
		}
	}
	for _, p := range paths {
		if !fileExists(filepath.FromSlash(p)) {
			continue
		}
		data, err := os.ReadFile(filepath.FromSlash(p))
		if os.IsNotExist(err) {
			// deleted in the meantime
			continue
		}
		check(err)
		return data, true
	}
	return nil, false
}

// updateSiteWithDrafts expects the published content as it was parsed, mistakes included.
func updateSiteWithDrafts(pages []page, posts []post, postFiles map[string]os.FileInfo, update *siteUpdate,
	config appConfig, resLoader resourceLoader) {
	deleteLeftoverThumbnails(true)
	pages, posts, files, drafts := addDrafts(pages, posts, postFiles, config, resLoader, processImgThumbnails, true)
	if len(drafts) == 0 {
		clearSiteWithDrafts()
		return
	}
	update.hasDrafts = true
	forgetDeleted(goodPagesWithDrafts, pages)
	forgetDeleted(goodPostsWithDrafts, posts)

	errs := fileErrors(pages, sortedPosts(posts, files, config), config)
	reportDraftErrors(draftErrors(errs, pages, sortedPosts(posts, files, config), drafts, update.errs, config))
	// more than once, because the older version may lack what others link to
	for {
		outdated := slices.Concat(
			useGoodVersions(pages, errs, update.outdatedWithDrafts, goodPagesWithDrafts, goodPages),
			useGoodVersions(posts, errs, update.outdatedWithDrafts, goodPostsWithDrafts, goodPosts))
		if len(outdated) == 0 {
			break
		}
		update.outdatedWithDrafts = append(update.outdatedWithDrafts, outdated...)
		prepareForRendering(pages, posts, drafts)
		errs = fileErrors(pages, sortedPosts(posts, files, config), config)
	}
	rememberVersionsWithDrafts(pages, posts, errs)

	shownPages, shownPosts := slices.Clone(pages), sortedPosts(posts, files, config)
	resolveCollectionMedia(shownPosts, config)
	// only for the warnings
	siteErrors(shownPages, shownPosts, config)
	siteWithDrafts.Store(&siteVersion{
		files:  renderInMemory(shownPages, shownPosts, resLoader),
		drafts: listDrafts(shownPages, shownPosts, config),
	})
	deleteUnusedThumbnails(config, true)
	reportDraftWarnings(shownPages, shownPosts)
}

func reportDraftWarnings(pages []page, posts []post) bool {
	return reportContentWarnings(
		slices.DeleteFunc(slices.Clone(pages), func(p page) bool { return !p.draft }),
		slices.DeleteFunc(slices.Clone(posts), func(p post) bool { return !p.draft }))
}

// addDrafts leaves out a draft if there is a published file with the same ID.
func addDrafts(pages []page, posts []post, postFiles map[string]os.FileInfo,
	config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) (
	[]page, []post, map[string]os.FileInfo, []contentRef) {
	pages, posts = slices.Clone(pages), slices.Clone(posts)
	files := make(map[string]os.FileInfo, len(postFiles))
	maps.Copy(files, postFiles)
	var drafts []contentRef
	for _, draft := range parseDraftPages(config, resLoader, thumbHandler, useCache) {
		if !slices.ContainsFunc(pages, func(p page) bool { return p.Id == draft.Id }) {
			pages = append(pages, draft)
			drafts = append(drafts, contentRef{Page, draft.Id})
		}
	}
	draftPosts, draftFiles := parseDraftPosts(config, resLoader, thumbHandler, useCache)
	for _, draft := range draftPosts {
		if _, isPublished := postFiles[draft.Id]; !isPublished {
			posts = append(posts, draft)
			files[draft.Id] = draftFiles[draft.Id]
			drafts = append(drafts, contentRef{Post, draft.Id})
		}
	}
	prepareForRendering(pages, posts, drafts)
	return pages, posts, files, drafts
}

// prepareForRendering changes the pages and posts in place, so it has to be given copies of the lists.
// Their warnings are copied here, because the parser cache still uses the original ones.
func prepareForRendering(pages []page, posts []post, drafts []contentRef) {
	for i := range pages {
		p := &pages[i]
		p.skipProcessing = false
		// an older version may be from before it became a draft, or from before it was published
		p.draft = slices.Contains(drafts, contentRef{Page, p.Id})
		p.Warnings = slices.Clone(p.Warnings)
	}
	for i := range posts {
		p := &posts[i]
		p.skipProcessing = false
		p.draft = slices.Contains(drafts, contentRef{Post, p.Id})
		p.Warnings = slices.Clone(p.Warnings)
	}
}

// useGoodVersions keeps what has no good version as it is, unlike withGoodVersions:
// a new draft has to be visible, so that its mistake can be fixed.
func useGoodVersions[T contentEntity](content []T, errs map[contentRef][]string, replacedBefore []contentRef, goodVersions ...map[string]T) []contentRef {
	var replaced []contentRef
	for i, ce := range content {
		ref := contentRef{ce.ContentEntityType(), ce.EntityId()}
		if len(errs[ref]) == 0 || slices.Contains(replacedBefore, ref) {
			continue
		}
		for _, good := range goodVersions {
			if goodVersion, ok := good[ref.id]; ok {
				content[i] = goodVersion
				replaced = append(replaced, ref)
				break
			}
		}
	}
	return replaced
}

func rememberVersionsWithDrafts(pages []page, posts []post, errs map[contentRef][]string) {
	for _, p := range pages {
		if len(errs[contentRef{Page, p.Id}]) == 0 {
			goodPagesWithDrafts[p.Id] = p
		}
	}
	for _, p := range posts {
		if len(errs[contentRef{Post, p.Id}]) == 0 {
			goodPostsWithDrafts[p.Id] = p
		}
	}
}

// draftErrors lists what would be wrong if all drafts were published, except for what is wrong already.
func draftErrors(fileErrs map[contentRef][]string, pages []page, posts []post, drafts []contentRef, publishedErrs []string, config appConfig) []string {
	errs := append(formatFileErrors(fileErrs, drafts...), siteErrors(slices.Clone(pages), posts, config)...)
	return slices.DeleteFunc(errs, func(err string) bool { return slices.Contains(publishedErrs, err) })
}

func reportDraftErrors(errs []string) {
	lastDraftErrors.Store(errs)
	if len(errs) > 0 {
		sprintln(formatContentErrors(" - content errors in drafts", errs))
	}
}

func renderInMemory(pages []page, posts []post, resLoader resourceLoader) map[string][]byte {
	files := make(map[string][]byte)
	renderSite(pages, posts, resLoader, renderOptions{withoutFeeds: true, withDraftList: true, withoutProgress: true},
		func(outputFilePath string, data []byte) bool {
			files[filepath.ToSlash(outputFilePath)] = finishOutput(outputFilePath, data)
			return true
		})
	return files
}

func currentDraftList(config appConfig) draftList {
	list := draftList{Drafts: []draftEntry{}, PostsURL: "/"}
	if config.homePage != "" {
		list.PostsURL = "/" + deployPostsDirName + "/"
	}
	if version := siteWithDrafts.Load(); version != nil {
		list.Drafts = append(list.Drafts, version.drafts...)
	}
	return list
}

func listDrafts(pages []page, posts []post, config appConfig) []draftEntry {
	var drafts []draftEntry
	add := func(ref contentRef, title string) {
		if title == "" {
			title = ref.id
		}
		drafts = append(drafts, draftEntry{Type: strings.ToLower(ref.ceType.String()), Id: ref.id, Title: title, URL: contentLink(ref, config)})
	}
	for _, p := range pages {
		if p.draft {
			add(contentRef{Page, p.Id}, p.Title)
		}
	}
	for _, p := range posts {
		if p.draft {
			add(contentRef{Post, p.Id}, p.Title)
		}
	}
	return drafts
}
