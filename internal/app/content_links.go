package app

import (
	"fmt"
	"html"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// linkingContent is shown as a link, so that the user gets to the place that needs a change.
type linkingContent struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// linkedContent looks at the rendered links, where `{%post:x%}` and `/post/x.html` are the same,
// and examples in code blocks aren't links.
func linkedContent(source contentRef, body string, config appConfig) []contentRef {
	var refs []contentRef
	for _, link := range linkRegexp.FindAllStringSubmatch(body, -1) {
		if ref, ok := linkTarget(source, link[1], config); ok && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	return refs
}

// linkTarget also tries relative addresses from the root, since posts are shown on the home page as well.
func linkTarget(source contentRef, href string, config appConfig) (target contentRef, ok bool) {
	address := sitePath(href, config.siteBaseURL)
	for _, dir := range []string{path.Dir(contentLink(source, config)), "/"} {
		fullPath := address
		if !path.IsAbs(address) {
			fullPath = path.Join(dir, address)
		}
		if m := contentPathRegexp.FindStringSubmatch(fullPath); m != nil {
			return contentRef{contentEntityTypeFromString(m[1]), m[2]}, true
		}
	}
	return contentRef{}, false
}

// brokenLinkErrors doesn't look for the files in `deploy/`:
// these may be missing because they are generated later, or be left over from deleted content.
func brokenLinkErrors(source contentRef, body string, pages []page, posts []post, config appConfig) []string {
	var errs []string
	for _, ref := range linkedContent(source, body, config) {
		exists := slices.ContainsFunc(pages, func(p page) bool { return ref == contentRef{Page, p.Id} }) ||
			slices.ContainsFunc(posts, func(p post) bool { return ref == contentRef{Post, p.Id} })
		if !exists {
			reason := "doesn't exist"
			if isDraft(ref) {
				reason = "is a draft"
			}
			errs = append(errs, "links to "+ref.String()+", which "+reason)
		}
	}
	return errs
}

// foreignMediaErrors reports files of another post or page: these disappear along with it.
func foreignMediaErrors(self contentRef, body string, collections []postCollectionRef, config appConfig) []string {
	var paths []string
	for _, m := range addressRegexp.FindAllStringSubmatch(body, -1) {
		paths = append(paths, sitePath(m[1], config.siteBaseURL))
	}
	for _, ref := range collections {
		for _, imageRef := range ref.MediaRefs {
			// a plain name can't lead to another dir, and is also looked up in the dirs of related posts, which is fine
			if strings.Contains(imageRef, "..") {
				paths = append(paths, collectionMediaPaths(self, imageRef)...)
			}
		}
	}
	var errs []string
	for _, p := range paths {
		// relative addresses start at the root as well, since posts are also shown on the home page
		dir, fileName := path.Split(path.Clean("/" + strings.ReplaceAll(p, `\`, "/")))
		if image := imageOfThumbnail(fileName); image != "" {
			fileName = image
		}
		m := mediaPathRegexp.FindStringSubmatch(dir)
		if m == nil || self == (contentRef{contentEntityTypeFromString(m[1]), m[2]}) {
			continue
		}
		err := fmt.Sprintf("uses %q, which belongs to %s %q (files used in more than one place belong in %s/%s/%s/)",
			dir+fileName, m[1], m[2], deployDirName, mediaDirName, sharedMediaDirName)
		if !slices.Contains(errs, err) {
			errs = append(errs, err)
		}
	}
	return errs
}

// collectionMediaPaths looks for the files in the same order as resolveCollectionMedia.
func collectionMediaPaths(self contentRef, imageRef string) []string {
	var paths []string
	for _, dir := range []string{
		path.Join(mediaDirName, strings.ToLower(self.ceType.String()), self.id),
		path.Join(mediaDirName, sharedMediaDirName),
	} {
		for _, fileName := range expandMediaFileName(imageRef, filepath.Join(deployDirName, dir)) {
			paths = append(paths, dir+"/"+fileName)
		}
		if len(paths) > 0 {
			break
		}
	}
	return paths
}

func withoutComments(html string) string {
	return htmlCommentRegexp.ReplaceAllString(html, "")
}

// includeFilesLinkingTo looks at the text of the files, since most of these are no complete HTML.
func includeFilesLinkingTo(ref contentRef, includeFiles []string, config appConfig) []string {
	regexps := contentReferenceRegexps(ref.ceType, ref.id, config.siteBaseURL)
	var paths []string
	for _, path := range includeFiles {
		content := withoutComments(string(readIncludeFile(path)))
		if slices.ContainsFunc(regexps, func(re *regexp.Regexp) bool { return re.MatchString(content) }) {
			paths = append(paths, filepath.ToSlash(path))
		}
	}
	return paths
}

// publicIncludeFiles leaves out the ones that no published page uses.
func publicIncludeFiles(config appConfig, publishing ...contentRef) []string {
	isPublishedPage := contentFileCheck(Page, false)
	var paths []string
	for _, dir := range includeDirs(config) {
		for _, entry := range readDirIfExists(dir) {
			pageId, isPageHead := strings.CutPrefix(contentIdOf(entry.Name()), pageHeadIncludePrefix)
			isUsed := !isPageHead || isPublishedPage(pageId) || slices.Contains(publishing, contentRef{Page, pageId})
			if !entry.IsDir() && filepath.Ext(entry.Name()) == templateFileExtension && isUsed {
				paths = append(paths, filepath.Join(dir, entry.Name()))
			}
		}
	}
	return paths
}

func contentLinkingTo(target contentRef, config appConfig, resLoader resourceLoader, withDrafts bool) []linkingContent {
	var linking []linkingContent
	add := func(source contentRef, draft bool, title string, body string) {
		if source == target || !slices.Contains(linkedContent(source, body, config), target) {
			return
		}
		if title == "" {
			title = filepath.ToSlash(markdownFilePath(source, draft))
		}
		linking = append(linking, linkingContent{Title: title, URL: contentLink(source, config)})
	}
	// not from the cache: what is added to it counts as generated
	pages := parsePages(config, resLoader, nil, false)
	posts := parsePosts(config, resLoader, nil, false)
	if withDrafts {
		draftPosts, _ := parseDraftPosts(config, resLoader, nil, false)
		pages = append(pages, parseDraftPages(config, resLoader, nil, false)...)
		posts = append(posts, draftPosts...)
	}
	for _, p := range pages {
		add(contentRef{Page, p.Id}, p.draft, p.Title, p.Body)
	}
	for _, p := range posts {
		add(contentRef{Post, p.Id}, p.draft, p.Title, p.Body)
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
func linkToHomePage(source contentRef, body string, config appConfig) string {
	if config.homePage == "" {
		return body
	}
	homePage := contentRef{Page, config.homePage}
	return linkRegexp.ReplaceAllStringFunc(body, func(link string) string {
		href := linkRegexp.FindStringSubmatch(link)[1]
		if target, ok := linkTarget(source, href, config); !ok || target != homePage {
			return link
		}
		homeHref := strings.Replace(href, contentPath(homePage), "/", 1)
		if !path.IsAbs(sitePath(href, config.siteBaseURL)) {
			homeHref = "/" + strings.TrimLeftFunc(href, func(r rune) bool { return r != '?' && r != '#' })
		}
		return strings.Replace(link, href, homeHref, 1)
	})
}

// sitePath returns the path of an address on this site, or an empty string if it leads elsewhere.
// The path of a relative address is relative as well.
func sitePath(href string, siteBaseURL string) string {
	address, err := url.Parse(html.UnescapeString(href))
	if err != nil || address.Host == "" && address.Scheme != "" {
		return ""
	}
	if address.Host == "" {
		return address.Path
	}
	// the same site is often available with both `http` and `https`
	base, err := url.Parse(siteBaseURL)
	if err != nil || !strings.EqualFold(address.Host, base.Host) || !slices.Contains([]string{"", "http", "https"}, address.Scheme) {
		return ""
	}
	sitePath, ok := strings.CutPrefix(address.Path, strings.TrimRight(base.Path, "/"))
	if !ok || !path.IsAbs(sitePath) {
		return ""
	}
	return sitePath
}
