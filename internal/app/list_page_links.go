package app

import (
	"html"
	"net/url"
	"path"
	"strings"
)

// listPageLinks tells which links to tag and collection pages lead somewhere:
// such a page only exists as long as there is a post with that tag or collection.
type listPageLinks struct {
	siteBaseURL string
	existing    map[string]struct{}
}

func existingListPages(posts []post, collections []collectionData, config appConfig) listPageLinks {
	existing := make(map[string]struct{})
	for _, p := range posts {
		for _, tag := range p.Tags {
			existing[deployTagsDirName+"/"+normalizeURIString(tag)] = struct{}{}
		}
	}
	for _, coll := range collections {
		existing[deployCollectionsDirName+"/"+coll.URI] = struct{}{}
		for _, item := range coll.Items {
			existing[deployCollectionsDirName+"/"+coll.URI+"/"+item.URI] = struct{}{}
		}
	}
	return listPageLinks{siteBaseURL: strings.TrimRight(config.siteBaseURL, "/"), existing: existing}
}

func (l listPageLinks) isLinkedIn(body string) bool {
	for _, link := range linkRegexp.FindAllStringSubmatch(body, -1) {
		if l.listPage(link[1]) != "" {
			return true
		}
	}
	return false
}

func (l listPageLinks) unlinkMissing(body string) string {
	return linkRegexp.ReplaceAllStringFunc(body, func(link string) string {
		m := linkRegexp.FindStringSubmatch(link)
		listPage := l.listPage(m[1])
		if _, ok := l.existing[listPage]; ok || listPage == "" {
			return link
		}
		return m[2]
	})
}

// listPage returns e.g. `tags/x` for `/tags/x/`, or an empty string if it's not the address of a tag or a collection.
func (l listPageLinks) listPage(href string) string {
	u, err := url.Parse(strings.TrimPrefix(html.UnescapeString(href), l.siteBaseURL))
	if err != nil || u.Host != "" {
		return ""
	}
	listPage := u.Path
	if listPageFileNameRegexp.MatchString(path.Base(listPage)) {
		listPage = path.Dir(listPage)
	} else if path.Ext(listPage) != "" {
		return ""
	}
	listPage = strings.Trim(listPage, "/")
	if strings.HasPrefix(listPage, deployTagsDirName+"/") || strings.HasPrefix(listPage, deployCollectionsDirName+"/") {
		return listPage
	}
	return ""
}
