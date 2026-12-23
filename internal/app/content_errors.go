package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

// written by regenerate while other requests are being served
var lastContentErrors atomic.Value

func currentContentErrors() []string {
	errs, _ := lastContentErrors.Load().([]string)
	return errs
}

func formatContentErrors(header string, errs []string) string {
	return header + ":\n - " + strings.Join(errs, "\n - ")
}

// contentErrors lists the mistakes that prevent the site from being generated;
// non-fatal collection issues are appended to the warnings of the corresponding pages/posts instead.
func contentErrors(pages []page, posts []post, config appConfig) []string {
	return append(formatFileErrors(fileErrors(pages, posts, config)), siteErrors(pages, posts, config)...)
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
		add(ref, brokenLinkErrors(p.Body, pages, posts, config)...)
		add(ref, foreignMediaErrors(ref, p.Body, nil, config)...)
	}
	for i, p := range newestPostsFirst(posts, config) {
		ref := contentRef{Post, p.Id}
		add(ref, p.Errors...)
		add(ref, brokenLinkErrors(p.Body, pages, posts, config)...)
		add(ref, foreignMediaErrors(ref, p.Body, p.Collections, config)...)
		// the first and the last post define the feed timestamps, even when they are not part of the feed
		inFeed := len(config.generateFeeds) > 0 && (i == 0 || i < config.feedPostCnt || i == len(posts)-1)
		if inFeed && p.Date.IsZero() && !slices.ContainsFunc(p.Errors, isInvalidDateError) {
			add(ref, errPostDateMissing)
		}
	}
	return errs
}

func formatFileErrors(fileErrs map[contentRef][]string) []string {
	var errs []string
	for ref, refErrs := range fileErrs {
		for _, err := range refErrs {
			errs = append(errs, filepath.Join(markdownDirName(ref.ceType), ref.id+markdownFileExtension)+": "+err)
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

// reportExistingContentErrors makes errors that were there before the server was started visible right away.
// The parser cache is not used, so content changed while the server was down is still generated with the next change.
func reportExistingContentErrors(config appConfig, resLoader resourceLoader) {
	pages := parsePages(config, resLoader, nil, false)
	posts, postFiles := parsePostFiles(config, resLoader, nil, false)
	rememberGoodVersions(pages, posts, fileErrors(pages, sortedPosts(posts, postFiles, config), config))
	_, _, update := contentToShow(pages, posts, postFiles, config, false)
	reportContentErrors(update)
}

func reportContentErrors(update siteUpdate) {
	lastContentErrors.Store(update.errs)
	if len(update.errs) > 0 {
		consequence := "the old version is shown"
		if update.waiting {
			consequence = "the site is not regenerated"
		}
		sprintln(formatContentErrors(" - content errors found ("+consequence+" until these are fixed)", update.errs))
	}
}
