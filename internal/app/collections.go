package app

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"text/template"
)

// collectionItemData is the aggregated view of a single collection item across all posts referencing it
type collectionItemData struct {
	Title   string  // display title (first-seen, i.e. from the first referencing post)
	URI     string  // normalized URI segment within the collection
	PostCnt int     // number of distinct posts referencing this item
	Media   []media // all item images across posts, deduped by URI, in the order of the posts
}

// collectionData is the aggregated view of a collection across all posts referencing its items
type collectionData struct {
	Title   string               // display title (first-seen, i.e. from the first referencing post)
	URI     string               // normalized URI segment under the collections dir
	Items   []collectionItemData // ordered by first appearance
	PostCnt int                  // number of distinct posts referencing any item of this collection
}

// metaCollection is a meta collection definition: a named grouping declared by a page
// (via the `meta-collection` frontmatter key) that embeds collections via `{collection:...}` directives;
// posts reference it via the `meta-collections` frontmatter key, and their footers link back to the defining page
type metaCollection struct {
	Title  string
	PageId string
}

// resolveCollectionMedia resolves the collection item image references (postCollectionRef.MediaRefs)
// of all the posts into postCollectionRef.Media, appending warnings to the corresponding posts
// for references that don't resolve to an existing image file.
// It runs once all posts are parsed (see parsePosts), because a reference is looked up
// (in this order) in the post's own media dir, the shared media dir, and then in the media dirs
// of the other posts referencing the same collection item (in the configured order; the first match wins)
// — so a post can list images that live in related posts' media dirs
// without moving them to the shared dir; written order is preserved.
// Resolved media carry the owning post's URI (or the shared one),
// so aggregateCollections de-duplicates them against the same images declared by the owning posts themselves.
// Posts restored from the parser cache share slice storage with the cache, so refs/warnings are cloned before writing.
func resolveCollectionMedia(posts []post, config appConfig) {
	itemKey := func(ref postCollectionRef) string {
		return normalizeURIString(ref.Collection) + "/" + normalizeURIString(ref.Item)
	}
	postMediaDir := func(postId string) string {
		return usedMediaDirPath(contentRef{Post, postId})
	}
	sharedDir := sharedMediaPath()

	// "<coll-uri>/<item-uri>" -> ids of the posts referencing the item (in the configured order, distinct)
	itemPosts := map[string][]string{}
	for _, p := range posts {
		if p.draft {
			// its images are not on the live site
			continue
		}
		for _, ref := range p.Collections {
			key := itemKey(ref)
			if !slices.Contains(itemPosts[key], p.Id) {
				itemPosts[key] = append(itemPosts[key], p.Id)
			}
		}
	}

	for i := range posts {
		p := &posts[i]
		if len(p.Collections) == 0 {
			continue
		}
		p.Collections = slices.Clone(p.Collections)
		p.Warnings = slices.Clone(p.Warnings)
		ownDir := postMediaDir(p.Id)
		for j := range p.Collections {
			ref := &p.Collections[j]
			ref.Media = nil
			for _, imageRef := range ref.MediaRefs {
				ownerId := ""
				if len(expandMediaFileName(imageRef, ownDir)) > 0 || len(expandMediaFileName(imageRef, sharedDir)) > 0 {
					ownerId = p.Id
				} else {
					for _, relatedId := range itemPosts[itemKey(*ref)] {
						if relatedId != p.Id && len(expandMediaFileName(imageRef, postMediaDir(relatedId))) > 0 {
							ownerId = relatedId
							break
						}
					}
				}
				if ownerId == "" {
					p.Warnings = append(p.Warnings, fmt.Sprintf(
						"collections: unresolved image reference \"%s\" (item \"%s\", collection \"%s\")",
						imageRef, ref.Item, ref.Collection))
					continue
				}
				for _, m := range parseMediaFileNames([]string{imageRef}, Post, ownerId, config, true, nil) {
					if m.Type != Image {
						p.Warnings = append(p.Warnings, fmt.Sprintf(
							"collections: image reference \"%s\" is not an image (item \"%s\", collection \"%s\")",
							imageRef, ref.Item, ref.Collection))
						continue
					}
					ref.Media = append(ref.Media, m)
				}
			}
		}
	}
}

// aggregateCollections builds the aggregated collections model from parsed post frontmatter.
// Posts are expected in the configured order (the one parsePosts returns them in),
// which makes first-seen titles and media win: display titles come from the first referencing post,
// and item media (deduped by URI) is ordered by post.
// Collections are sorted by title; items within each collection are ordered by first appearance
// (i.e. items referenced by posts higher up in the list come first).
func aggregateCollections(posts []post) []collectionData {
	type itemAgg struct {
		title     string
		postIds   map[string]struct{}
		media     []media
		mediaUris map[string]struct{}
	}
	type collAgg struct {
		title     string
		postIds   map[string]struct{}
		items     map[string]*itemAgg
		itemOrder []string
	}
	colls := make(map[string]*collAgg)
	for _, p := range posts {
		for _, ref := range p.Collections {
			collUri := normalizeURIString(ref.Collection)
			if collUri == "" {
				continue
			}
			itemUri := normalizeURIString(ref.Item)
			if itemUri == "" {
				continue
			}
			ca := colls[collUri]
			if ca == nil {
				ca = &collAgg{title: ref.Collection, postIds: map[string]struct{}{}, items: map[string]*itemAgg{}}
				colls[collUri] = ca
			}
			ca.postIds[p.Id] = struct{}{}
			ia := ca.items[itemUri]
			if ia == nil {
				ia = &itemAgg{title: ref.Item, postIds: map[string]struct{}{}, mediaUris: map[string]struct{}{}}
				ca.items[itemUri] = ia
				ca.itemOrder = append(ca.itemOrder, itemUri)
			}
			ia.postIds[p.Id] = struct{}{}
			for _, m := range ref.Media {
				if _, seen := ia.mediaUris[m.Uri]; !seen {
					ia.mediaUris[m.Uri] = struct{}{}
					ia.media = append(ia.media, m)
				}
			}
		}
	}
	collections := make([]collectionData, 0, len(colls))
	for collUri, ca := range colls {
		items := make([]collectionItemData, 0, len(ca.items))
		for _, itemUri := range ca.itemOrder {
			ia := ca.items[itemUri]
			items = append(items, collectionItemData{
				Title:   ia.title,
				URI:     itemUri,
				PostCnt: len(ia.postIds),
				Media:   ia.media,
			})
		}
		collections = append(collections, collectionData{
			Title:   ca.title,
			URI:     collUri,
			Items:   items,
			PostCnt: len(ca.postIds),
		})
	}
	sort.Slice(collections, func(i, j int) bool {
		return collections[i].Title < collections[j].Title
	})
	return collections
}

// buildMetaCollections returns a map of normalized URI -> meta collection definition;
// on duplicates, the first defining page (in slice order) wins
// — duplicates are fatal generate errors anyway (see validateCollectionUsage)
func buildMetaCollections(pages []page) map[string]metaCollection {
	metaColls := map[string]metaCollection{}
	for _, p := range pages {
		if p.MetaCollection == "" {
			continue
		}
		uri := normalizeURIString(p.MetaCollection)
		if uri == "" {
			continue
		}
		if _, ok := metaColls[uri]; !ok {
			metaColls[uri] = metaCollection{Title: p.MetaCollection, PageId: p.Id}
		}
	}
	return metaColls
}

// validateCollectionUsage validates collection directive and meta collection usage across pages and posts.
// It returns fatal errors (the generate command must fail without writing any files until they are fixed):
//   - the same meta collection title (URI-normalized) defined by more than one page
//   - a meta collection URI colliding with a regular collection URI
//
// and appends non-fatal warnings to the pages/posts (by index, so callers holding the slices see them):
//   - a page {collection:...} directive referencing an unknown collection
//   - a page defining a meta collection without embedding any collections
//   - a post referencing an unknown meta collection
func validateCollectionUsage(pages []page, posts []post, collections []collectionData) []string {
	var errs []string
	collUris := map[string]string{} // URI -> title
	for _, coll := range collections {
		collUris[coll.URI] = coll.Title
	}
	metaCollPages := map[string][]string{} // meta URI -> defining page ids
	for i := range pages {
		p := &pages[i]
		if p.MetaCollection != "" {
			uri := normalizeURIString(p.MetaCollection)
			metaCollPages[uri] = append(metaCollPages[uri], p.Id)
			if collTitle, ok := collUris[uri]; ok {
				errs = append(errs, fmt.Sprintf(
					"meta collection \"%s\" (defined by page \"%s\") collides with collection \"%s\" (/%s/%s/)",
					p.MetaCollection, p.Id, collTitle, deployCollectionsDirName, uri))
			}
			if len(p.CollectionRefs) == 0 {
				p.Warnings = append(p.Warnings, fmt.Sprintf(
					"meta collection \"%s\" is defined, but the page does not embed any collections via {collection:...} directives",
					p.MetaCollection))
			}
		}
		for _, ref := range p.CollectionRefs {
			if _, ok := collUris[ref]; !ok {
				p.Warnings = append(p.Warnings, "collection directive references an unknown collection: \""+ref+"\"")
			}
		}
	}
	metaUris := make([]string, 0, len(metaCollPages))
	for uri := range metaCollPages {
		metaUris = append(metaUris, uri)
	}
	sort.Strings(metaUris)
	for _, uri := range metaUris {
		if pageIds := metaCollPages[uri]; len(pageIds) > 1 {
			errs = append(errs, fmt.Sprintf(
				"meta collection \"%s\" is defined by multiple pages (titles must be unique): %s",
				uri, strings.Join(pageIds, ", ")))
		}
	}
	for i := range posts {
		p := &posts[i]
		for _, title := range p.MetaCollections {
			if _, ok := metaCollPages[normalizeURIString(title)]; !ok {
				p.Warnings = append(p.Warnings, "post references an unknown meta collection: \""+title+"\"")
			}
		}
	}
	return errs
}

// renderEmbeddedCollections substitutes collection directive placeholders in a page body
// with the rendered collection shelf blocks (reusing the standalone collection.html template,
// compiled bare, i.e. without the main.html page wrapper);
// placeholders referencing unknown collections render nothing
// (validateCollectionUsage warned about them already)
func renderEmbeddedCollections(body string, collections []collectionData, resLoader resourceLoader) string {
	collByUri := make(map[string]collectionData, len(collections))
	for _, coll := range collections {
		collByUri[coll.URI] = coll
	}
	render := func(collUri string) string {
		coll, ok := collByUri[collUri]
		if !ok {
			return ""
		}
		var collContentBuffer bytes.Buffer
		err := compileCollectionBlockTemplate(resLoader).Execute(&collContentBuffer,
			templateContent{EntityType: Page, Content: coll, Config: buildTemplateConfigMap(resLoader.config)})
		check(err)
		return collContentBuffer.String()
	}
	// the <p>-wrapped form is substituted first, so the wrapper is stripped along with the placeholder;
	// the bare form handles placeholders embedded in other markup
	body = collectionDirectiveWrappedPlaceholderRegexp.ReplaceAllStringFunc(body, func(match string) string {
		return render(collectionDirectiveWrappedPlaceholderRegexp.FindStringSubmatch(match)[1])
	})
	return collectionDirectivePlaceholderRegexp.ReplaceAllStringFunc(body, func(match string) string {
		return render(collectionDirectivePlaceholderRegexp.FindStringSubmatch(match)[1])
	})
}

// inspectCollectionTitleDuplicates returns two maps of normalized URI -> sorted distinct original titles,
// for collection URIs (first) and "<collection-uri>/<item-uri>" item URIs (second)
// that appear with more than one distinct title across the given posts.
func inspectCollectionTitleDuplicates(posts []post) (map[string][]string, map[string][]string) {
	collTitles, itemTitles := collectionTitles(posts)
	return collTitles.duplicates(), itemTitles.duplicates()
}

func collectionTitles(posts []post) (collTitles titlesByURI, itemTitles titlesByURI) {
	collTitles, itemTitles = titlesByURI{}, titlesByURI{}
	for _, p := range posts {
		for _, ref := range p.Collections {
			collUri := normalizeURIString(ref.Collection)
			itemUri := normalizeURIString(ref.Item)
			if collUri == "" || itemUri == "" {
				continue
			}
			collTitles.add(collUri, ref.Collection)
			itemTitles.add(collUri+"/"+itemUri, ref.Item)
		}
	}
	return collTitles, itemTitles
}

// processCollections generates the per-collection shelf pages, the optional top-level collection index,
// and the paginated per-item post list pages (which follow the same structure as tag pages: index.html + 2.html, 3.html, ...).
// collPostCnt/collContent are keyed by "<collection-uri>/<item-uri>".
// Returns the number of collections and the total number of collection items.
func processCollections(collections []collectionData, collPostCnt map[string]int, collContent map[string][]string,
	pagerTemplate *template.Template, resLoader resourceLoader, options renderOptions, handleOutput processorOutputHandler) (int, int) {
	if len(collections) == 0 {
		return 0, 0
	}
	config := resLoader.config
	itemCnt := 0
	options.printProgress(" - generating collection pages ...")
	collectionTemplate := compileCollectionTemplate(resLoader)
	for _, coll := range collections {
		itemCnt += len(coll.Items)
		var collContentBuffer bytes.Buffer
		err := collectionTemplate.Execute(&collContentBuffer,
			templateContent{EntityType: Page, Title: config.siteName + " - " + coll.Title, Content: coll, Config: buildTemplateConfigMap(config)})
		check(err)
		outputFilePath := filepath.Join(deployDirName, deployCollectionsDirName, coll.URI, indexPageFileName)
		if handleOutput != nil {
			handleOutput(outputFilePath, collContentBuffer.Bytes())
		}
	}
	if config.generateCollectionIndex {
		options.printProgress(" - generating collection index ...")
		collectionIndexTemplate := compileCollectionIndexTemplate(resLoader)
		var collIndexContentBuffer bytes.Buffer
		err := collectionIndexTemplate.Execute(&collIndexContentBuffer,
			templateContent{EntityType: Page, Title: config.siteName + " - Collections", Content: collections, Config: buildTemplateConfigMap(config)})
		check(err)
		outputFilePath := filepath.Join(deployDirName, deployCollectionsDirName, indexPageFileName)
		if handleOutput != nil {
			handleOutput(outputFilePath, collIndexContentBuffer.Bytes())
		}
	}
	processPaginatedPostContent(collPostCnt, collContent, config.pageSize, deployCollectionsDirName, pagerTemplate, resLoader, handleOutput)
	return len(collections), itemCnt
}
