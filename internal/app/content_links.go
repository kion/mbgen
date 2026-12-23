package app

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

type contentRef struct {
	ceType contentEntityType
	id     string
}

// linkedContent looks at the rendered links, where `{%post:x%}` and `/post/x.html` are the same,
// and examples in code blocks aren't links.
func linkedContent(body string, config appConfig) []contentRef {
	var refs []contentRef
	for _, link := range linkRegexp.FindAllStringSubmatch(body, -1) {
		m := contentPathRegexp.FindStringSubmatch(sitePath(link[1], config.siteBaseURL))
		if m == nil {
			continue
		}
		if ref := (contentRef{contentEntityTypeFromString(m[1]), m[2]}); !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	return refs
}

// brokenLinkErrors doesn't look for the files in `deploy/`:
// these may be missing because they are generated later, or be left over from deleted content.
func brokenLinkErrors(body string, pages []page, posts []post, config appConfig) []string {
	var errs []string
	for _, ref := range linkedContent(body, config) {
		exists := slices.ContainsFunc(pages, func(p page) bool { return ref == contentRef{Page, p.Id} }) ||
			slices.ContainsFunc(posts, func(p post) bool { return ref == contentRef{Post, p.Id} })
		if !exists {
			errs = append(errs, fmt.Sprintf("links to %s %q, which doesn't exist", strings.ToLower(ref.ceType.String()), ref.id))
		}
	}
	return errs
}

// linkingContent is shown as a link, so that the user gets to the place that needs a change.
type linkingContent struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

func contentLinkingTo(target contentRef, config appConfig, resLoader resourceLoader) []linkingContent {
	var linking []linkingContent
	add := func(source contentRef, title string, body string) {
		if source == target || !slices.Contains(linkedContent(body, config), target) {
			return
		}
		if title == "" {
			title = filepath.Join(markdownDirName(source.ceType), source.id+markdownFileExtension)
		}
		linking = append(linking, linkingContent{Title: title, URL: contentLink(source, config)})
	}
	// not from the cache: what is added to it counts as generated
	for _, p := range parsePages(config, resLoader, nil, false) {
		add(contentRef{Page, p.Id}, p.Title, p.Body)
	}
	for _, p := range parsePosts(config, resLoader, nil, false) {
		add(contentRef{Post, p.Id}, p.Title, p.Body)
	}
	return linking
}

func contentLink(ref contentRef, config appConfig) string {
	if ref == (contentRef{Page, config.homePage}) {
		return "/"
	}
	return contentPath(ref)
}

func contentPath(ref contentRef) string {
	return "/" + strings.ToLower(ref.ceType.String()) + "/" + ref.id + contentFileExtension
}

// linkToHomePage is only for the output:
// the parsed body has to keep the ID, to tell which content links to the home page.
func linkToHomePage(body string, config appConfig) string {
	if config.homePage == "" {
		return body
	}
	homePagePath := contentPath(contentRef{Page, config.homePage})
	return linkRegexp.ReplaceAllStringFunc(body, func(link string) string {
		if sitePath(linkRegexp.FindStringSubmatch(link)[1], config.siteBaseURL) != homePagePath {
			return link
		}
		return strings.Replace(link, homePagePath, "/", 1)
	})
}

// sitePath returns the path of an address on this site, or an empty string if it leads elsewhere.
func sitePath(href string, siteBaseURL string) string {
	u, err := url.Parse(strings.TrimPrefix(html.UnescapeString(href), strings.TrimRight(siteBaseURL, "/")))
	if err != nil || u.Host != "" {
		return ""
	}
	return u.Path
}
