package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

// written by regenerate while other requests are being served
var (
	lastContentErrors atomic.Value
	// kept apart, because `generate` knows nothing about these
	lastDraftErrors atomic.Value
)

func currentContentErrors() []string {
	errs, _ := lastContentErrors.Load().([]string)
	draftErrs, _ := lastDraftErrors.Load().([]string)
	return slices.Concat(errs, draftErrs)
}

// contentErrorEntry is what the browser gets, to link the file to its page. Everywhere else, errors are just text.
type contentErrorEntry struct {
	// nil if the mistake isn't in the file of a page or post
	Source *linkingContent `json:"source,omitempty"`
	Text   string          `json:"text"`
}

func contentErrorEntries(errs []string, view siteView, config appConfig) []contentErrorEntry {
	entries := []contentErrorEntry{}
	for _, err := range errs {
		entry := contentErrorEntry{Text: err}
		if m := contentErrorRegexp.FindStringSubmatch(err); m != nil {
			ref := contentRef{Post, m[3]}
			if m[2] == markdownPagesDirName {
				ref.ceType = Page
			}
			source := linkingContent{Title: filepath.ToSlash(m[1]), URL: linkToServedPage(ref, view, config)}
			if title := readTitle(m[1]); title != "" && source.URL != "" {
				source.Title = title
			}
			entry = contentErrorEntry{&source, m[4]}
		}
		entries = append(entries, entry)
	}
	return entries
}

func formatContentErrors(header string, errs []string) string {
	return header + ":\n - " + strings.Join(errs, "\n - ")
}

// contentErrors lists the mistakes that prevent the site from being generated;
// non-fatal collection issues are appended to the warnings of the corresponding pages/posts instead.
func contentErrors(pages []page, posts []post, config appConfig) []string {
	return allContentErrors(fileErrors(pages, posts, config), pages, posts, config)
}

func allContentErrors(fileErrs map[contentRef][]string, pages []page, posts []post, config appConfig) []string {
	return slices.Concat(formatFileErrors(fileErrs), siteErrors(pages, posts, config), draftConflictErrors(config))
}

// fileErrors are the mistakes that belong to a single page or post.
func fileErrors(pages []page, posts []post, config appConfig) map[contentRef][]string {
	errs := make(map[contentRef][]string)
	add := func(ref contentRef, fileErrs ...string) {
		if len(fileErrs) > 0 {
			errs[ref] = append(errs[ref], fileErrs...)
		}
	}
	for _, p := range pages {
		ref := contentRef{Page, p.Id}
		add(ref, p.Errors...)
		add(ref, brokenLinkErrors(ref, p.Body, pages, posts, config)...)
		add(ref, foreignMediaErrors(ref, p.Body, nil, config)...)
	}
	for _, p := range posts {
		ref := contentRef{Post, p.Id}
		add(ref, p.Errors...)
		add(ref, brokenLinkErrors(ref, p.Body, pages, posts, config)...)
		add(ref, foreignMediaErrors(ref, p.Body, p.Collections, config)...)
	}
	for _, p := range postsDefiningFeeds(posts, config) {
		if p.Date.IsZero() && !slices.ContainsFunc(p.Errors, isInvalidDateError) {
			add(contentRef{Post, p.Id}, errPostDateMissing)
		}
	}
	return errs
}

func postsDefiningFeeds(posts []post, config appConfig) []post {
	if len(config.generateFeeds) == 0 {
		return nil
	}
	published := slices.DeleteFunc(slices.Clone(posts), func(p post) bool { return p.draft })
	var result []post
	for i, p := range newestPostsFirst(published, config) {
		// the first and the last post define the feed timestamps, even when they are not part of the feed
		if i == 0 || i < config.feedPostCnt || i == len(published)-1 {
			result = append(result, p)
		}
	}
	return result
}

func formatFileErrors(fileErrs map[contentRef][]string, drafts ...contentRef) []string {
	var errs []string
	for ref, refErrs := range fileErrs {
		for _, err := range refErrs {
			errs = append(errs, markdownFilePath(ref, slices.Contains(drafts, ref))+": "+err)
		}
	}
	slices.Sort(errs)
	return errs
}

func siteErrors(pages []page, posts []post, config appConfig) []string {
	errs := validateCollectionUsage(pages, posts, aggregateCollections(posts))
	if config.homePage != "" && !slices.ContainsFunc(pages, func(p page) bool { return p.Id == config.homePage }) {
		errs = append(errs, fmt.Sprintf("home page not found: '%s' (see `homePage` in %s)", config.homePage, configFileName))
	}
	return errs
}

func isInvalidDateError(err string) bool {
	return strings.HasPrefix(err, invalidDateErrorPrefix)
}

// rememberExistingContent is for a site that can't be generated when the server starts:
// the next change may fix the mistake, but add one to something else.
func rememberExistingContent(config appConfig, resLoader resourceLoader) {
	pages := parsePages(config, resLoader, nil, false)
	posts, postFiles := parsePostFiles(config, resLoader, nil, false)
	rememberGoodVersions(pages, posts, fileErrors(pages, sortedPosts(posts, postFiles, config), config))
}

func reportContentErrors(update siteUpdate) {
	lastContentErrors.Store(update.errs)
	if len(update.errs) > 0 {
		header := " - content errors found"
		if update.waiting {
			header += " (the site is not regenerated until these are fixed)"
		} else if len(update.outdated) > 0 {
			header += " (the old version is shown until these are fixed)"
		}
		sprintln(formatContentErrors(header, update.errs))
	}
}
