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
	var errs []string
	addFileError := func(dir string, id string, err string) {
		errs = append(errs, filepath.Join(dir, id+markdownFileExtension)+": "+err)
	}
	for _, p := range pages {
		for _, err := range append(brokenLinkErrors(p.Body, pages, posts, config), p.Errors...) {
			addFileError(markdownPagesDirName, p.Id, err)
		}
	}
	for i, p := range posts {
		for _, err := range append(brokenLinkErrors(p.Body, pages, posts, config), p.Errors...) {
			addFileError(markdownPostsDirName, p.Id, err)
		}
		// the first and the last post define the feed timestamps, even when they are not part of the feed
		inFeed := len(config.generateFeeds) > 0 && (i == 0 || i < config.feedPostCnt || i == len(posts)-1)
		if inFeed && p.Date.IsZero() && !slices.ContainsFunc(p.Errors, isInvalidDateError) {
			addFileError(markdownPostsDirName, p.Id, errPostDateMissing)
		}
	}
	slices.Sort(errs)
	errs = append(errs, validateCollectionUsage(pages, posts, aggregateCollections(posts))...)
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
	_, _, errs := parseContent(config, resLoader, nil, false)
	reportContentErrors(errs)
}

func reportContentErrors(errs []string) {
	lastContentErrors.Store(errs)
	if len(errs) > 0 {
		sprintln(formatContentErrors(" - content errors found (the site is not regenerated until these are fixed)", errs))
	}
}
