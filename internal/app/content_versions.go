package app

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The versions that were shown last, so that a mistake in one post or page doesn't hold up the others.
// All of them are kept: once there is a mistake, it's too late to look for the version before it.
var (
	goodPages = make(map[string]page)
	goodPosts = make(map[string]post)
)

type siteUpdate struct {
	errs []string
	// nothing is updated, because there is no good version of something to show instead
	waiting bool
	// shown in the last good version, or left out if there was none yet
	outdated []contentRef
	// the browser shows the site with drafts, which never waits
	hasDrafts          bool
	outdatedWithDrafts []contentRef
}

func (u siteUpdate) shows(ref contentRef, view siteView) bool {
	if u.hasDrafts && view == siteViewAll {
		return !slices.Contains(u.outdatedWithDrafts, ref)
	}
	return !u.waiting && !slices.Contains(u.outdated, ref)
}

// contentToShow expects the posts as returned by parsePostFiles.
func contentToShow(pages []page, posts []post, postFiles map[string]os.FileInfo, config appConfig, allOrNothing bool) ([]page, []post, siteUpdate) {
	forgetDeleted(goodPages, pages)
	forgetDeleted(goodPosts, posts)
	sorted := sortedPosts(posts, postFiles, config)
	errs := fileErrors(pages, sorted, config)
	// on copies, since this adds warnings
	update := siteUpdate{errs: allContentErrors(errs, slices.Clone(pages), sorted, config)}
	if allOrNothing && len(update.errs) > 0 {
		update.waiting = true
		return nil, nil, update
	}
	// more than once, because a link to something that is left out is a mistake as well
	for len(errs) > 0 {
		for ref := range errs {
			if slices.Contains(update.outdated, ref) || !canBeReplaced(ref) {
				update.waiting = true
				return nil, nil, update
			}
			update.outdated = append(update.outdated, ref)
		}
		pages = withGoodVersions(pages, goodPages, errs)
		posts = withGoodVersions(posts, goodPosts, errs)
		errs = fileErrors(pages, sortedPosts(posts, postFiles, config), config)
	}
	shownPages := slices.Clone(pages)
	shownPosts := sortedPosts(posts, postFiles, config)
	resolveCollectionMedia(shownPosts, config)
	// a link in an include would be written to every page
	if len(siteErrors(shownPages, shownPosts, config)) > 0 || len(includesLinkingToDrafts(config)) > 0 {
		update.waiting = true
		return nil, nil, update
	}
	rememberGoodVersions(pages, posts, nil)
	return shownPages, shownPosts, update
}

// canBeReplaced is false for content that was generated before the server was started, and has a mistake since then:
// leaving it out would look as if it was deleted.
func canBeReplaced(ref contentRef) bool {
	_, isGoodPage := goodPages[ref.id]
	_, isGoodPost := goodPosts[ref.id]
	return ref.ceType == Page && isGoodPage || ref.ceType == Post && isGoodPost ||
		!fileExists(filepath.Join(deployDirName, strings.ToLower(ref.ceType.String()), ref.id+contentFileExtension))
}

func withGoodVersions[T contentEntity](content []T, good map[string]T, errs map[contentRef][]string) []T {
	var result []T
	for _, ce := range content {
		if _, hasErrors := errs[contentRef{ce.ContentEntityType(), ce.EntityId()}]; !hasErrors {
			result = append(result, ce)
		} else if goodVersion, ok := good[ce.EntityId()]; ok {
			result = append(result, goodVersion)
		}
	}
	return result
}

func rememberGoodVersions(pages []page, posts []post, errs map[contentRef][]string) {
	for _, p := range pages {
		// the page may be gone by the time the old version is needed: some tools replace a file by deleting it first
		p.skipProcessing = false
		if _, hasErrors := errs[contentRef{Page, p.Id}]; !hasErrors {
			goodPages[p.Id] = p
		}
	}
	for _, p := range posts {
		p.skipProcessing = false
		if _, hasErrors := errs[contentRef{Post, p.Id}]; !hasErrors {
			goodPosts[p.Id] = p
		}
	}
}

// forgetDeleted keeps deleted content from coming back when there is a new file with the same name.
func forgetDeleted[T contentEntity](good map[string]T, content []T) {
	ids := make(map[string]struct{}, len(content))
	for _, ce := range content {
		ids[ce.EntityId()] = struct{}{}
	}
	maps.DeleteFunc(good, func(id string, _ T) bool {
		_, exists := ids[id]
		return !exists
	})
}
