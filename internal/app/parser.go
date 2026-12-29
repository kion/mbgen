package app

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
	"github.com/yuin/goldmark"
	meta "github.com/yuin/goldmark-meta"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

var mainTemplateMarkup string

var (
	markdown = /* const */ newMarkdown(hashtagExtension{})
	// hashtags are not linked in feeds
	feedMarkdown = /* const */ newMarkdown()
)

type contentDirectiveData struct {
	Text                string
	Media               []media
	EmbeddedMedia       *embeddedMedia
	Props               map[string]string
	Columns             []colData
	GridTemplateColumns string
}

func (c contentDirectiveData) Images() []media {
	return c.filterMediaByType(Image)
}

func (c contentDirectiveData) Videos() []media {
	return c.filterMediaByType(Video)
}

func (c contentDirectiveData) filterMediaByType(mType mediaType) []media {
	var mList []media
	for _, m := range c.Media {
		if m.Type == mType {
			mList = append(mList, m)
		}
	}
	return mList
}

type colsBlock struct {
	ph       string
	weights  string
	inner    string
	original string
}

type colData struct {
	Body  string
	Align string
}

type embeddedMediaType int

const (
	UndefinedEmbeddedMediaType embeddedMediaType = iota
	YouTube
	Vimeo
)

var embeddedMediaTypes = /* const */ []embeddedMediaType{YouTube, Vimeo}

var embeddedMediaTypeRegexp = /* const */ map[embeddedMediaType]*regexp.Regexp{
	YouTube: regexp.MustCompile(`(?i)(youtu\.be/|youtube\.com/watch\?v=)([\w_-]+)`),
	Vimeo:   regexp.MustCompile(`(?i)vimeo\.com/([\w_-]+)`),
}

func (c embeddedMediaType) String() string {
	switch c {
	case YouTube:
		return "youtube"
	case Vimeo:
		return "vimeo"
	}
	panic("Undefined Embedded Media Type")
}

func (c embeddedMediaType) getCode(url string) string {
	var codeGroup int
	switch c {
	case YouTube:
		codeGroup = 2
	case Vimeo:
		codeGroup = 1
	default:
		panic("Undefined Embedded Media Type")
	}
	emm := embeddedMediaTypeRegexp[c].FindStringSubmatch(url)
	if emm != nil {
		return emm[codeGroup]
	}
	return ""
}

type embeddedMedia struct {
	MediaType embeddedMediaType
	Code      string
}

func newMarkdown(extensions ...goldmark.Extender) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			meta.Meta,
			extension.Strikethrough,
			extension.DefinitionList,
			extension.Table,
			extension.Linkify,
			// TODO: support an option to include extension.CJK (?)
		),
		goldmark.WithExtensions(extensions...),
		goldmark.WithRendererOptions(
			gmhtml.WithHardWraps(),
		),
	)
}

func parseContent(config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler) ([]page, []post, []string) {
	pages := parsePages(config, resLoader, thumbHandler, false)
	posts := parsePosts(config, resLoader, thumbHandler, false)
	return pages, posts, contentErrors(pages, posts, config)
}

func parsePages(config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) []page {
	return parsePageFiles(false, config, resLoader, thumbHandler, useCache)
}

func parseDraftPages(config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) []page {
	return parsePageFiles(true, config, resLoader, thumbHandler, useCache)
}

func parsePageFiles(draft bool, config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) []page {
	markdownPagesDirPath := markdownDirPath(Page, draft)
	markdownPageFiles := listMarkdownFiles(markdownPagesDirPath)
	if len(markdownPageFiles) == 0 {
		return nil
	}

	if draft {
		sprintln(" - parsing draft pages ...")
	} else {
		sprintln(" - parsing pages ...")
	}

	var pages []page
	for _, pageFile := range markdownPageFiles {
		pageEntryFileName := pageFile.Name()
		pageEntryModTime := pageFile.ModTime()
		if useCache {
			ce := getContentEntityFromCache(Page, pageEntryFileName, draft, pageEntryModTime)
			if ce != nil {
				page := ce.(page)
				page.skipProcessing = true
				pages = append(pages, page)
				continue
			}
		}
		content, ok := readMarkdownFile(markdownPagesDirPath, pageEntryFileName)
		if !ok {
			continue
		}
		pageId := contentIdOf(pageEntryFileName)
		handleThumbnails(mediaDirPath(contentRef{Page, pageId}, draft), config, thumbHandler)
		page := parsePage(pageId, string(content), config, resLoader)
		page.draft = draft
		if useCache {
			addContentEntityToCache(pageEntryFileName, pageEntryModTime, page)
		}
		pages = append(pages, page)
	}

	return pages
}

func parsePosts(config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) []post {
	posts, postFiles := parsePostFiles(config, resLoader, thumbHandler, useCache)
	sortPosts(posts, postFiles, config)
	resolveCollectionMedia(posts, config)
	return posts
}

// parsePostFiles leaves out what depends on the other posts:
// some of them may still be replaced by an older version.
func parsePostFiles(config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) ([]post, map[string]os.FileInfo) {
	return parsePostFilesOf(false, config, resLoader, thumbHandler, useCache)
}

func parseDraftPosts(config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) ([]post, map[string]os.FileInfo) {
	return parsePostFilesOf(true, config, resLoader, thumbHandler, useCache)
}

func parsePostFilesOf(draft bool, config appConfig, resLoader resourceLoader, thumbHandler imageThumbnailHandler, useCache bool) ([]post, map[string]os.FileInfo) {
	markdownPostsDirPath := markdownDirPath(Post, draft)
	markdownPostFiles := listMarkdownFiles(markdownPostsDirPath)
	if len(markdownPostFiles) == 0 {
		return nil, nil
	}

	if draft {
		sprintln(" - parsing draft posts ...")
	} else {
		sprintln(" - parsing posts ...")
	}

	var posts []post
	postFiles := make(map[string]os.FileInfo, len(markdownPostFiles))
	for _, postFile := range markdownPostFiles {
		postEntryFileName := postFile.Name()
		postId := contentIdOf(postEntryFileName)
		postFiles[postId] = postFile
		postEntryModTime := postFile.ModTime()
		if useCache {
			ce := getContentEntityFromCache(Post, postEntryFileName, draft, postEntryModTime)
			if ce != nil {
				post := ce.(post)
				post.skipProcessing = true
				posts = append(posts, post)
				continue
			}
		}
		content, ok := readMarkdownFile(markdownPostsDirPath, postEntryFileName)
		if !ok {
			continue
		}
		handleThumbnails(mediaDirPath(contentRef{Post, postId}, draft), config, thumbHandler)
		post := parsePost(postId, string(content), config, resLoader)
		post.draft = draft
		if useCache {
			addContentEntityToCache(postEntryFileName, postEntryModTime, post)
		}
		posts = append(posts, post)
	}

	return posts, postFiles
}

func parsePage(pageId string, content string, config appConfig, resLoader resourceLoader) page {
	page := page{Id: pageId}
	searchText := plainContent(linkDirectiveRegexp.ReplaceAllString(content, ""))
	content, cdPhReps, warnings, errs := parseContentDirectives(Page, pageId, content, config, resLoader)
	page.Errors = append(contentIdErrors(pageId), errs...)
	var buf bytes.Buffer
	context := parser.NewContext()
	err := markdown.Convert([]byte(content), &buf, parser.WithContext(context))
	check(err)
	page.Body = strings.TrimSpace(buf.String())
	page.Body = handleContentDirectivePlaceholderReplacements(page.Body, cdPhReps)
	page.Warnings = appendUnparsedDirectiveWarnings(warnings, page.Body)
	metaData := meta.Get(context)
	rawTitle := ""
	if title, ok := metaData[metaDataKeyTitle].(string); ok {
		rawTitle = title
		if strings.Contains(title, "\n") {
			title = strings.Replace(title, "\n", "<br>", -1)
		}
		page.Title = title
	}
	if metaCollection, ok := metaData[metaDataKeyMetaCollection].(string); ok {
		page.MetaCollection = strings.TrimSpace(metaCollection)
	}
	// collect the (deduplicated) collection URIs embedded via {collection:...} directives
	// — derived from the rendered body placeholders, which are deterministic and cache-safe
	for _, m := range collectionDirectivePlaceholderRegexp.FindAllStringSubmatch(page.Body, -1) {
		if !slices.Contains(page.CollectionRefs, m[1]) {
			page.CollectionRefs = append(page.CollectionRefs, m[1])
		}
	}
	page.SearchData = searchData{
		TypeId:  "page/" + page.Id,
		Content: strings.ToLower(rawTitle) + " " + strings.ToLower(searchText),
	}
	return page
}

func parsePost(postId string, content string, config appConfig, resLoader resourceLoader) post {
	post := post{Id: postId, rawContent: content}
	// ================================================================================
	// replace metadata tabs with two spaces to avoid markdown parsing issues
	// ================================================================================
	if metadataContent := findMetaData(content); metadataContent != "" {
		content = metaDataPlaceholderRegexp.ReplaceAllLiteralString(content, metadataContent)
	}
	// ================================================================================
	searchText := plainContent(linkDirectiveRegexp.ReplaceAllString(content, ""))
	post.FeedContent = plainContent(resolveLinkDirectives(content))
	content, cdPhReps, warnings, errs := parseContentDirectives(Post, postId, content, config, resLoader)
	post.Errors = append(contentIdErrors(postId), errs...)
	var buf bytes.Buffer
	context := parser.NewContext()
	err := markdown.Convert([]byte(content), &buf, parser.WithContext(context))
	check(err)
	post.Body = strings.TrimSpace(buf.String())
	post.Body = handleContentDirectivePlaceholderReplacements(post.Body, cdPhReps)
	post.Warnings = appendUnparsedDirectiveWarnings(warnings, post.Body)
	metaData := meta.Get(context)
	if date, ok := metaData[metaDataKeyDate].(string); ok {
		d, err := civil.ParseDate(date)
		if err != nil {
			post.Errors = append(post.Errors, invalidDateErrorPrefix+strconv.Quote(date)+" (expected YYYY-MM-DD)")
		}
		post.Date = d
	}
	if time, ok := metaData[metaDataKeyTime].(string); ok {
		fullTime := time
		if len(time) == 5 {
			fullTime += ":00"
		}
		t, err := civil.ParseTime(fullTime)
		if err != nil {
			post.Errors = append(post.Errors, "invalid time "+strconv.Quote(time)+" (expected HH:MM or HH:MM:SS)")
		}
		post.Time = t
	}
	rawTitle := ""
	if title, ok := metaData[metaDataKeyTitle].(string); ok {
		rawTitle = title
		if strings.Contains(title, "\n") {
			title = strings.Replace(title, "\n", "<br>", -1)
		}
		post.Title = title
	}
	tags, tagErrs := parseTagsMetaData(metaData[metaDataKeyTags])
	post.Tags = tags
	post.Errors = append(post.Errors, tagErrs...)
	collRefs, collWarnings := parseCollectionsMetaData(metaData)
	post.Collections = collRefs
	post.Warnings = append(post.Warnings, collWarnings...)
	if metaCollections := metaData[metaDataKeyMetaCollections]; metaCollections != nil {
		if mcList, ok := metaCollections.([]interface{}); ok {
			for _, v := range mcList {
				if title, ok := v.(string); ok {
					title = strings.TrimSpace(title)
					if title != "" && !slices.Contains(post.MetaCollections, title) {
						post.MetaCollections = append(post.MetaCollections, title)
					}
				} else {
					post.Warnings = append(post.Warnings, fmt.Sprintf("meta-collections: malformed entry: %v", v))
				}
			}
		} else {
			post.Warnings = append(post.Warnings, "meta-collections: malformed metadata (expected a list of meta collection names)")
		}
	}
	post.SearchData = searchData{
		TypeId:  "post/" + post.Id,
		Content: strings.ToLower(rawTitle) + " " + strings.ToLower(searchText) + " " + strings.ToLower(strings.Join(post.Tags[:], " ")),
	}
	return post
}

func findMetaData(content string) string {
	return strings.ReplaceAll(metaDataPlaceholderRegexp.FindString(content), "\t", "  ")
}

// readTitle returns an empty string if there is no title, or no way to tell.
func readTitle(filePath string) string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	context := parser.NewContext()
	if err := markdown.Convert([]byte(findMetaData(string(content))), io.Discard, parser.WithContext(context)); err != nil {
		return ""
	}
	title, _ := meta.Get(context)[metaDataKeyTitle].(string)
	return strings.Join(strings.Fields(title), " ")
}

func parseTagsMetaData(raw interface{}) (tags []string, errs []string) {
	if raw == nil {
		return nil, nil
	}
	items, ok := raw.([]interface{})
	if !ok {
		return nil, []string{"tags: expected a list (one `- tag` per line)"}
	}
	for _, item := range items {
		var tag string
		switch v := item.(type) {
		case nil:
			continue
		case string:
			tag = strings.TrimSpace(v)
		case int:
			tag = strconv.Itoa(v)
		default:
			// the original text is lost at this point (e.g. `yes` -> true, `1.10` -> 1.1)
			errs = append(errs, fmt.Sprintf("tags: \"%v\" is not a text value (wrap it in quotes)", v))
			continue
		}
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags, errs
}

// toStringKeyMap normalizes a YAML-decoded map value: depending on the YAML library version,
// nested maps decode as either map[string]interface{} or map[interface{}]interface{}
func toStringKeyMap(v interface{}) (map[string]interface{}, bool) {
	switch m := v.(type) {
	case map[string]interface{}:
		return m, true
	case map[interface{}]interface{}:
		result := make(map[string]interface{}, len(m))
		for k, val := range m {
			ks, ok := k.(string)
			if !ok {
				return nil, false
			}
			result[ks] = val
		}
		return result, true
	}
	return nil, false
}

// parseCollectionsMetaData parses the `collections` frontmatter section of a post:
// a map of collection name -> ordered list of items, where each item is either
// a bare string (no images) or a single-entry `name: image(s)` map (a string or a list of strings).
// Images resolve like all other post media (post media dir first, shared media fallback).
// Returned refs are sorted by collection title (YAML map order is not preserved by the metadata parser,
// and deterministic order keeps generated output stable across runs);
// item order within each collection is preserved as written.
// Image references are kept as written (see postCollectionRef.MediaRefs) — they are resolved later
// by resolveCollectionMedia, once all posts are parsed.
func parseCollectionsMetaData(metaData map[string]interface{}) ([]postCollectionRef, []string) {
	raw := metaData[metaDataKeyCollections]
	if raw == nil {
		return nil, nil
	}
	var warnings []string
	collMap, ok := toStringKeyMap(raw)
	if !ok {
		warnings = append(warnings, "collections: malformed metadata (expected a map of collection name to item list)")
		return nil, warnings
	}
	collTitles := make([]string, 0, len(collMap))
	for collTitle := range collMap {
		collTitles = append(collTitles, collTitle)
	}
	sort.Strings(collTitles)
	var refs []postCollectionRef
	for _, collTitle := range collTitles {
		items, ok := collMap[collTitle].([]interface{})
		if !ok {
			warnings = append(warnings, "collections: malformed item list for collection \""+collTitle+"\" (expected a list of items)")
			continue
		}
		for _, entry := range items {
			var itemTitle string
			var imageRefs []string
			malformed := false
			switch e := entry.(type) {
			case string:
				itemTitle = strings.TrimSpace(e)
			default:
				entryMap, ok := toStringKeyMap(entry)
				if !ok || len(entryMap) != 1 {
					malformed = true
					break
				}
				for name, images := range entryMap {
					itemTitle = strings.TrimSpace(name)
					switch img := images.(type) {
					case nil:
						// `- Item Name:` — same as a bare string item
					case string:
						imageRefs = append(imageRefs, strings.TrimSpace(img))
					case []interface{}:
						for _, v := range img {
							if s, ok := v.(string); ok {
								imageRefs = append(imageRefs, strings.TrimSpace(s))
							} else {
								warnings = append(warnings, fmt.Sprintf("collections: malformed image reference %v (item \"%s\", collection \"%s\")", v, itemTitle, collTitle))
							}
						}
					default:
						warnings = append(warnings, fmt.Sprintf("collections: malformed image value %v (item \"%s\", collection \"%s\")", images, itemTitle, collTitle))
					}
				}
			}
			if malformed || itemTitle == "" {
				warnings = append(warnings, fmt.Sprintf("collections: malformed item entry in collection \"%s\": %v", collTitle, entry))
				continue
			}
			refs = append(refs, postCollectionRef{
				Collection: collTitle,
				Item:       itemTitle,
				MediaRefs:  slices.DeleteFunc(imageRefs, func(ref string) bool { return ref == "" }),
			})
		}
	}
	return refs, warnings
}

func handleThumbnails(mediaDirPath string, config appConfig, thumbHandler imageThumbnailHandler) {
	if thumbHandler != nil {
		thumbHandler(mediaDirPath, config)
	}
}

// plainContent returns the Markdown for feeds and search: without the metadata and media,
// but with all the text around and inside of the directives.
func plainContent(content string) string {
	content = metaDataPlaceholderRegexp.ReplaceAllString(content, "")
	for _, directive := range []*regexp.Regexp{
		includeContentFilePlaceholderRegexp, mediaPlaceholderRegexp, embedMediaPlaceholderRegexp, collectionDirectiveRegexp,
	} {
		content = directive.ReplaceAllString(content, " ")
	}
	// inner directives first, e.g. `{with-media}...{/}` in a `{col}...{/}`
	for wrapPlaceholderRegexp.MatchString(content) {
		content = wrapPlaceholderRegexp.ReplaceAllString(content, " $4 ")
	}
	content = colsPlaceholderRegexp.ReplaceAllString(content, " $3 ")
	return strings.TrimSpace(whitespacePlaceholderRegexp.ReplaceAllString(content, " "))
}

func parseContentDirectives(ceType contentEntityType, ceId string, content string, config appConfig, resLoader resourceLoader) (string, map[string]string, []string, []string) {
	phReps := make(map[string]string)
	var expListMedia []string
	var warnings []string
	var errs []string

	// extract {cols}...{//} blocks first so inner {col}...{/} tokens don't get
	// misinterpreted as generic wrap directives by wrapPlaceholderRegexp downstream
	var colsBlocks []colsBlock
	colsMatches := colsPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	for _, m := range colsMatches {
		ph := fmt.Sprintf(directivePlaceholderReplacementFormat, uuid.New().String())
		colsBlocks = append(colsBlocks, colsBlock{ph: ph, weights: m[2], inner: m[3], original: m[0]})
		content = strings.Replace(content, m[0], ph, 1)
	}

	content = processInnerDirectives(content, ceType, ceId, config, resLoader, phReps, &expListMedia, &warnings, &errs)

	for _, cb := range colsBlocks {
		rendered := processColsBlock(cb, ceType, ceId, config, resLoader, phReps, &expListMedia, &warnings, &errs)
		phReps[cb.ph] = rendered
	}

	return content, phReps, warnings, errs
}

// resolveDirectiveMedia parses a media/with-media directive argument into rendered media items;
// an empty file list means "all media".
func resolveDirectiveMedia(mediaArg string, directive string, ceType contentEntityType, ceId string, config appConfig, expListMedia *[]string, warnings *[]string, errs *[]string) []media {
	fileNames, captions, malformed := splitMediaArg(mediaArg)
	for _, bad := range malformed {
		*warnings = append(*warnings, "malformed caption \""+strings.TrimSpace(bad)+"\" in {"+directive+"} directive (expected: name: caption)")
	}
	reportOnce := func(messages *[]string, message string) {
		if !slices.Contains(*messages, message) {
			*messages = append(*messages, message)
		}
	}
	isExplicit := len(fileNames) > 0
	var shown, missing []string
	if !isExplicit {
		fileNames = listAllMedia(ceType, ceId, *expListMedia)
		shown = fileNames
	} else {
		for _, name := range fileNames {
			found, _, _ := findListedMedia(name, contentRef{ceType, ceId})
			shown = append(shown, found...)
			if len(found) > 0 {
				continue
			}
			missing = append(missing, name)
			messages := warnings
			if hasMediaFileExtension(name) && !isMediaPattern(name) {
				// unlike the others, it stands for exactly one file
				messages = errs
			}
			reportOnce(messages, fmt.Sprintf("no media file matches \"%s\" in {%s} directive", name, directive))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(captions)) {
		isUsed := slices.ContainsFunc(shown, func(fileName string) bool { return isCaptionOf(name, fileName) })
		if !isUsed && !slices.Contains(missing, name) {
			reportOnce(warnings, fmt.Sprintf("caption for \"%s\" in {%s} directive matches none of its files", name, directive))
		}
	}
	return parseMediaFileNames(fileNames, ceType, ceId, config, isExplicit, captions)
}

func parseDirectiveProps(propStr string, directive string, errs *[]string) map[string]string {
	props := make(map[string]string)
	for _, prop := range strings.Split(propStr, ",") {
		prop = strings.TrimSpace(prop)
		if prop == "" {
			continue
		}
		key, val, ok := strings.Cut(prop, "=")
		if !ok {
			*errs = append(*errs, fmt.Sprintf("malformed property \"%s\" in {%s} directive (expected: name=value)", prop, directive))
			continue
		}
		props[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	return props
}

func resolveLinkDirectives(content string) string {
	tagAutoLinkPlaceholders := tagAutoLinkPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if tagAutoLinkPlaceholders != nil {
		for _, talp := range tagAutoLinkPlaceholders {
			placeholder := talp[0]
			linkText := talp[1]
			tagURI := normalizeURIString(linkText)
			replacement := fmt.Sprintf("[%s](/%s/%s/)", linkText, deployTagsDirName, tagURI)
			content = strings.Replace(content, placeholder, replacement, 1)
		}
	}
	tagLinkPlaceholders := tagLinkPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if tagLinkPlaceholders != nil {
		for _, tlp := range tagLinkPlaceholders {
			placeholder := tlp[0]
			tagText := strings.TrimSpace(tlp[1])
			link := "/" + deployTagsDirName + "/" + normalizeURIString(tagText) + "/"
			content = strings.Replace(content, placeholder, link, 1)
		}
	}
	contentLinkPlaceholders := contentLinkPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if contentLinkPlaceholders != nil {
		for _, clp := range contentLinkPlaceholders {
			placeholder := clp[0]
			entityType := strings.ToLower(clp[1])
			entryId := clp[2]
			var linkCeType contentEntityType
			switch entityType {
			case "page":
				linkCeType = Page
			case "post":
				linkCeType = Post
			}
			var link string
			if linkCeType != UndefinedContentEntityType {
				link = "/" + strings.ToLower(linkCeType.String()) + "/" + entryId + contentFileExtension
			}
			content = strings.Replace(content, placeholder, link, 1)
		}
	}
	searchLinkPlaceholders := searchLinkPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if searchLinkPlaceholders != nil {
		for _, slp := range searchLinkPlaceholders {
			placeholder := slp[0]
			searchQuery := url.QueryEscape(strings.ToLower(strings.TrimSpace(slp[1])))
			searchQuery = strings.ReplaceAll(searchQuery, "+", "%20")
			link := "/" + searchPageFileName + "?q=" + searchQuery
			content = strings.Replace(content, placeholder, link, 1)
		}
	}
	return content
}

func processInnerDirectives(content string, ceType contentEntityType, ceId string, config appConfig, resLoader resourceLoader, phReps map[string]string, expListMedia *[]string, warnings *[]string, errs *[]string) string {
	content = resolveLinkDirectives(content)
	// collection directives are handled before the generic wrap pipeline
	// so a stray `{/}` further down the content can never swallow one as a wrap directive;
	// they resolve to deterministic placeholders substituted at process time
	// (collection data is aggregated from posts, while pages are parsed/cached independently)
	content = collectionDirectiveRegexp.ReplaceAllStringFunc(content, func(match string) string {
		m := collectionDirectiveRegexp.FindStringSubmatch(match)
		if ceType != Page {
			*warnings = append(*warnings, "collection directive is only supported in pages: "+match)
			return ""
		}
		uri := normalizeURIString(strings.TrimSpace(m[1]))
		if uri == "" {
			*warnings = append(*warnings, "collection directive references an invalid collection name: "+match)
			return ""
		}
		return fmt.Sprintf(collectionDirectivePlaceholderFormat, uri)
	})
	wrapPlaceholders := wrapPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if wrapPlaceholders != nil {
		sortContentDirectivePlaceholders(wrapPlaceholders)
		for _, wp := range wrapPlaceholders {
			if fileNames, _, _ := splitMediaArg(wp[3]); fileNames != nil {
				*expListMedia = append(*expListMedia, fileNames...)
			}
		}
	}
	mediaPlaceholders := mediaPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if mediaPlaceholders != nil {
		sortContentDirectivePlaceholders(mediaPlaceholders)
		for _, mp := range mediaPlaceholders {
			if fileNames, _, _ := splitMediaArg(mp[2]); fileNames != nil {
				*expListMedia = append(*expListMedia, fileNames...)
			}
		}
	}
	if wrapPlaceholders != nil {
		for _, wp := range wrapPlaceholders {
			placeholder := wp[0]
			directive := wp[1]
			if slices.Contains([]string{"col", "media", "embed"}, directive) {
				// {col}...{/} is a child of a {cols}...{//} block, handled by processColsBlock.
				// The others don't wrap anything: the {/} belongs to the {col} that they are in.
				continue
			}
			contentDirectiveTemplate, err := compileContentDirectiveTemplate(directive, resLoader)
			if err != nil {
				println(" - failed to process " + directive + " directive for " + ceId + ": " + err.Error())
			} else {
				propStr := strings.Trim(wp[2], "()")
				mediaArg := wp[3]
				text := strings.TrimSpace(wp[4])
				var buf bytes.Buffer
				err := markdown.Convert([]byte(text), &buf)
				check(err)
				text = strings.TrimSpace(buf.String())
				props := parseDirectiveProps(propStr, directive, errs)
				allMedia := resolveDirectiveMedia(mediaArg, directive, ceType, ceId, config, expListMedia, warnings, errs)
				var contentDirectiveMarkupBuffer bytes.Buffer
				err = contentDirectiveTemplate.Execute(&contentDirectiveMarkupBuffer, contentDirectiveData{
					Text:  text,
					Media: allMedia,
					Props: props,
				})
				check(err)
				ph := fmt.Sprintf(directivePlaceholderReplacementFormat, uuid.New().String())
				phReps[ph] = strings.TrimSpace(contentDirectiveMarkupBuffer.String())
				content = strings.Replace(content, placeholder, ph, 1)
			}
		}
	}
	if mediaPlaceholders != nil {
		for _, mp := range mediaPlaceholders {
			placeholder := mp[0]
			propStr := strings.Trim(mp[1], "()")
			mediaArg := mp[2]
			props := parseDirectiveProps(propStr, "media", errs)
			allMedia := resolveDirectiveMedia(mediaArg, "media", ceType, ceId, config, expListMedia, warnings, errs)
			if allMedia != nil {
				inlineMediaTemplate := compileMediaTemplate(resLoader)
				var inlineMediaMarkupBuffer bytes.Buffer
				err := inlineMediaTemplate.Execute(&inlineMediaMarkupBuffer, contentDirectiveData{
					Media: allMedia,
					Props: props,
				})
				check(err)
				ph := fmt.Sprintf(directivePlaceholderReplacementFormat, uuid.New().String())
				phReps[ph] = strings.TrimSpace(inlineMediaMarkupBuffer.String())
				content = strings.Replace(content, placeholder, ph, 1)
			} else {
				content = strings.Replace(content, placeholder, "", 1)
			}
		}
	}
	embedMediaPlaceholders := embedMediaPlaceholderRegexp.FindAllStringSubmatch(content, -1)
	if embedMediaPlaceholders != nil {
		for _, emp := range embedMediaPlaceholders {
			var em *embeddedMedia
			placeholder := emp[0]
			emUrl := emp[1]
			for _, emt := range embeddedMediaTypes {
				code := emt.getCode(emUrl)
				if code != "" {
					em = &embeddedMedia{
						MediaType: emt,
						Code:      code,
					}
					break
				}
			}
			if em != nil {
				inlineMediaTemplate := compileMediaTemplate(resLoader)
				var inlineMediaMarkupBuffer bytes.Buffer
				err := inlineMediaTemplate.Execute(&inlineMediaMarkupBuffer, contentDirectiveData{
					EmbeddedMedia: em,
				})
				check(err)
				ph := fmt.Sprintf(directivePlaceholderReplacementFormat, uuid.New().String())
				phReps[ph] = strings.TrimSpace(inlineMediaMarkupBuffer.String())
				content = strings.Replace(content, placeholder, ph, 1)
			} else {
				content = strings.Replace(content, placeholder, "", 1)
			}
		}
	}
	return content
}

func processColsBlock(cb colsBlock, ceType contentEntityType, ceId string, config appConfig, resLoader resourceLoader, phReps map[string]string, expListMedia *[]string, warnings *[]string, errs *[]string) string {
	weights, weightsErr := parseColsWeights(cb.weights)
	if weightsErr != "" {
		println(" - " + weightsErr + " for " + ceId + "; falling back to equal widths")
		weights = nil
	}

	// pre-process inner directives on the whole cols body first so that nested
	// {/} closers (e.g., from {with-media}...{/}) become UUID placeholders and
	// don't confuse the {col}...{/} matcher's lazy quantifier downstream
	inner := processInnerDirectives(cb.inner, ceType, ceId, config, resLoader, phReps, expListMedia, warnings, errs)

	colMatches := colPlaceholderRegexp.FindAllStringSubmatch(inner, -1)
	if len(colMatches) == 0 {
		println(" - {cols} directive has no {col} children for " + ceId + "; leaving raw directive in content")
		return cb.original
	}

	if weights != nil && len(weights) != len(colMatches) {
		println(fmt.Sprintf(" - {cols} weight count (%d) does not match {col} child count (%d) for %s; falling back to equal widths", len(weights), len(colMatches), ceId))
		weights = nil
	}

	columns := make([]colData, 0, len(colMatches))
	for _, cm := range colMatches {
		propsStr := cm[2]
		body := cm[3]
		align := parseColAlign(propsStr, ceId)

		var buf bytes.Buffer
		err := markdown.Convert([]byte(strings.TrimSpace(body)), &buf)
		check(err)
		// Goldmark wraps standalone UUID placeholders in `<p>...</p>`, and with
		// WithHardWraps multiple consecutive placeholders collapse into a single
		// paragraph joined by `<br>` tags. When fixed-point replacement later
		// substitutes block-level directives (e.g., `{with-media}`), the result is
		// `<p><section>...</section>[<br><section>...</section>]*</p>`, which
		// browsers parse into empty `<p></p>` artifacts that misalign adjacent
		// columns. Strip the `<p>` wrapper (and any inter-placeholder `<br>`s) from
		// paragraphs whose content is only placeholders, whitespace, and `<br>`s.
		rendered := pWrapperAroundPlaceholdersRegexp.ReplaceAllStringFunc(buf.String(), func(match string) string {
			sub := pWrapperAroundPlaceholdersRegexp.FindStringSubmatch(match)
			if len(sub) < 2 {
				return match
			}
			inner := brTagRegexp.ReplaceAllString(sub[1], "\n")
			return strings.TrimSpace(inner)
		})
		columns = append(columns, colData{
			Body:  strings.TrimSpace(rendered),
			Align: align,
		})
	}

	gtc := buildGridTemplateColumns(weights, len(columns))

	tmplt, err := compileContentDirectiveTemplate("cols", resLoader)
	if err != nil {
		println(" - failed to process cols directive for " + ceId + ": " + err.Error())
		return cb.original
	}
	var out bytes.Buffer
	err = tmplt.Execute(&out, contentDirectiveData{
		Columns:             columns,
		GridTemplateColumns: gtc,
	})
	check(err)
	return strings.TrimSpace(out.String())
}

func parseColsWeights(raw string) ([]int, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ""
	}
	parts := strings.Split(raw, ":")
	weights := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		w, err := strconv.Atoi(p)
		if err != nil || w <= 0 {
			return nil, "failed to parse cols weight '" + p + "'"
		}
		weights = append(weights, w)
	}
	if len(weights) == 0 {
		return nil, ""
	}
	return weights, ""
}

func parseColAlign(propsStr, ceId string) string {
	propsStr = strings.TrimSpace(propsStr)
	if propsStr == "" {
		return ""
	}
	for _, pStr := range strings.Split(propsStr, ",") {
		pStr = strings.TrimSpace(pStr)
		if pStr == "" {
			continue
		}
		kv := strings.SplitN(pStr, "=", 2)
		if len(kv) != 2 {
			println(" - malformed {col} prop '" + pStr + "' for " + ceId)
			continue
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])
		if key == "a" {
			if val == "l" || val == "c" || val == "r" {
				return val
			}
			println(" - unknown {col} alignment value '" + val + "' for " + ceId + "; ignoring")
			continue
		}
		println(" - unknown {col} prop '" + key + "' for " + ceId + "; ignoring")
	}
	return ""
}

func buildGridTemplateColumns(weights []int, colCount int) string {
	parts := make([]string, 0, colCount)
	if weights == nil {
		for i := 0; i < colCount; i++ {
			parts = append(parts, "1fr")
		}
	} else {
		for _, w := range weights {
			parts = append(parts, fmt.Sprintf("%dfr", w))
		}
	}
	return strings.Join(parts, " ")
}

func sortContentDirectivePlaceholders(cdPlaceholders [][]string) {
	// ==================================================
	// directives with explicitly listed media
	// should be processed before the ones
	// that do not explicitly list any media
	// ==================================================
	sort.Slice(cdPlaceholders, func(i, j int) bool {
		return strings.Compare(
			cdPlaceholders[i][0],
			cdPlaceholders[j][0]) == -1
	})
	// ==================================================
}

func handleContentDirectivePlaceholderReplacements(content string, phReps map[string]string) string {
	if phReps == nil {
		return content
	}
	// iterate to a fixed point: a replacement may itself contain placeholders
	// (e.g., `{cols}` HTML embeds `{with-media}` UUIDs), and Go's map iteration order
	// is random; each UUID is unique, so termination is bounded by `len(phReps)`
	for {
		changed := false
		for placeholder, replacement := range phReps {
			if strings.Contains(content, placeholder) {
				content = strings.Replace(content, placeholder, replacement, 1)
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return content
}

// findUnparsedDirectives returns any leftover `{...}` directives in rendered HTML body
// that no handler consumed (typos / invalid directives).
// Code regions (`<pre>` fenced blocks and inline `<code>` spans)
// are masked first so braces inside code are not flagged.
func findUnparsedDirectives(body string) []string {
	masked := preRegexp.ReplaceAllString(body, "")
	masked = codeSpanRegexp.ReplaceAllString(masked, "")
	return unparsedDirectiveRegexp.FindAllString(masked, -1)
}

// appendUnparsedDirectiveWarnings appends a warning for each leftover `{...}` directive
// found in the rendered body to the given (parse-time) warnings list.
func appendUnparsedDirectiveWarnings(warnings []string, body string) []string {
	for _, match := range findUnparsedDirectives(body) {
		warnings = append(warnings, "unparsed directive: "+match)
	}
	return warnings
}

func listAllMedia(contentEntityType contentEntityType, contentEntityId string, skipFiles []string) []string {
	mDirPath := usedMediaDirPath(contentRef{contentEntityType, contentEntityId})
	var listed []string
	for _, name := range skipFiles {
		listed = append(listed, expandMediaFileName(name, mDirPath)...)
	}
	return slices.DeleteFunc(listMediaFiles(mDirPath), func(file string) bool {
		return slices.Contains(listed, file)
	})
}

func listSharedMedia() []string {
	return listMediaFiles(sharedMediaPath())
}

// listMediaFiles returns the files in the order of their names, which is how they are shown, without thumbnails.
func listMediaFiles(dir string) []string {
	if !dirExists(dir) {
		return nil
	}
	files, err := listFilesByExt(dir, mediaFileExtensions...)
	check(err)
	return slices.DeleteFunc(files, func(file string) bool {
		return strings.Contains(file, thumbImgFileSuffix)
	})
}

func buildMediaItem(mediaFileName string, uriSubPath string, dirPath string, config appConfig) *media {
	mediaUri := "/" + mediaDirName + "/" + uriSubPath + "/" + mediaFileName
	mediaFileExt := strings.ToLower(filepath.Ext(mediaFileName))
	if slices.Contains(imageFileExtensions, mediaFileExt) {
		var thumbs []thumb
		for _, thSize := range config.thumbSizes {
			thFileSuffix := "_" + strconv.Itoa(thSize) + thumbImgFileSuffix + mediaFileExt
			thumbFile := mediaFileName + thFileSuffix
			if config.useThumbs && fileExists(filepath.Join(dirPath, thumbFile)) {
				thumbs = append(thumbs, thumb{Uri: "/" + mediaDirName + "/" + uriSubPath + "/" + thumbFile, Size: thSize})
			} else {
				thumbs = append(thumbs, thumb{Uri: mediaUri, Size: thSize})
			}
		}
		return &media{Type: Image, Uri: mediaUri, thumbs: thumbs}
	} else if slices.Contains(videoFileExtensions, mediaFileExt) {
		return &media{Type: Video, Uri: mediaUri}
	}
	return nil
}

// splitMediaArg parses the inner argument of a `{media...}` / `{with-media...}` directive.
// The argument is `[: ]file1,file2,...` (a comma-separated file list, optionally empty for all media)
// optionally followed by `|`-separated caption specs:
//   - `name: caption` — targeted caption for a specific file (name with or without extension)
//   - `caption`       — nameless caption, valid only when exactly one file is listed
//
// `::` is an escape for a literal `:` inside caption text. Empty/dangling/trailing `|` segments are rejected.
// It returns the list of filenames in input order, a map of name -> caption
// for the captions that were specified, and the list of malformed/ambiguous caption segments (so callers can warn).
// Captions are HTML-escaped because templates are text/template (no auto-escaping).
func splitMediaArg(mediaArg string) ([]string, map[string]string, []string) {
	mediaArg = strings.TrimSpace(mediaArg)
	// strip a single leading file-list separator `:` (the media regex captures it)
	mediaArg = strings.TrimSpace(strings.TrimPrefix(mediaArg, ":"))
	if mediaArg == "" {
		return nil, nil, nil
	}

	// the file list is everything before the first `|`; the rest is the caption section
	fileListPart := mediaArg
	captionSection := ""
	hasCaptionSection := false
	if i := strings.IndexByte(mediaArg, '|'); i >= 0 {
		fileListPart = mediaArg[:i]
		captionSection = mediaArg[i+1:]
		hasCaptionSection = true
	}

	var fileNames []string
	for _, f := range strings.Split(fileListPart, ",") {
		if f = strings.TrimSpace(f); f != "" {
			fileNames = append(fileNames, f)
		}
	}

	if !hasCaptionSection {
		return fileNames, nil, nil
	}

	var captions map[string]string
	var malformed []string
	specs := strings.Split(captionSection, "|")
	const sentinel = "\x00" // placeholder for the `::` literal-colon escape
	for _, raw := range specs {
		spec := strings.TrimSpace(raw)
		if spec == "" {
			// dangling/trailing/double pipe — always an error, never silently ignored
			malformed = append(malformed, raw)
			continue
		}
		masked := strings.ReplaceAll(spec, "::", sentinel)
		unescape := func(s string) string {
			return strings.ReplaceAll(s, sentinel, ":")
		}
		if i := strings.IndexByte(masked, ':'); i >= 0 {
			// targeted: `name: caption`
			name := strings.TrimSpace(unescape(masked[:i]))
			caption := strings.TrimSpace(unescape(masked[i+1:]))
			if name == "" || caption == "" {
				malformed = append(malformed, spec)
				continue
			}
			if captions == nil {
				captions = make(map[string]string)
			}
			captions[name] = html.EscapeString(caption)
			continue
		}
		// nameless: valid only when it is the sole spec and exactly one file is listed
		if len(specs) != 1 || len(fileNames) != 1 {
			malformed = append(malformed, spec)
			continue
		}
		if captions == nil {
			captions = make(map[string]string)
		}
		captions[fileNames[0]] = html.EscapeString(unescape(masked))
	}
	return fileNames, captions, malformed
}

// stripExt returns the file name without its (last) extension.
func stripExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func hasMediaFileExtension(name string) bool {
	return slices.Contains(mediaFileExtensions, strings.ToLower(filepath.Ext(name)))
}

func isMediaPattern(name string) bool {
	return strings.ContainsAny(name, "*?[")
}

func matchesMediaPattern(pattern string, fileName string) bool {
	if ok, _ := path.Match(pattern, fileName); ok {
		return true
	}
	// the extension is optional in patterns as well, e.g. `*-1`
	ok, _ := path.Match(pattern, stripExt(fileName))
	return ok && !hasMediaFileExtension(pattern)
}

// expandMediaFileName resolves a media reference to the actual file name(s) present in dir:
// a full file name, a base name (every `<name>.<ext>` with a supported extension), or a pattern.
func expandMediaFileName(name string, dir string) []string {
	if hasMediaFileExtension(name) && fileExists(filepath.Join(dir, name)) {
		return []string{name}
	}
	// a file like `1[a].jpg` can still be listed by its name
	matches := expandMediaBaseName(name, dir)
	if len(matches) == 0 && isMediaPattern(name) {
		matches = expandMediaPattern(name, dir)
	}
	return matches
}

func expandMediaBaseName(name string, dir string) []string {
	if hasMediaFileExtension(name) {
		return nil
	}
	var matches []string
	subDir, baseName := filepath.Split(name)
	for _, entry := range readDirIfExists(filepath.Join(dir, subDir)) {
		if hasMediaFileExtension(entry.Name()) && stripExt(entry.Name()) == baseName && fileExists(filepath.Join(dir, subDir, entry.Name())) {
			matches = append(matches, name+filepath.Ext(entry.Name()))
		}
	}
	return matches
}

func expandMediaPattern(pattern string, dir string) []string {
	var matches []string
	subDir, _ := filepath.Split(pattern)
	for _, fileName := range listMediaFiles(filepath.Join(dir, subDir)) {
		if matchesMediaPattern(pattern, subDir+fileName) {
			matches = append(matches, subDir+fileName)
		}
	}
	return matches
}

// findListedMedia looks for the file(s) of a name or pattern in the media dir of the page or post, then in the shared one.
func findListedMedia(name string, ref contentRef) (fileNames []string, uriSubPath string, dirPath string) {
	// from a draft, `../` doesn't lead to the files of published posts, which are a mistake there as well
	for _, dirPath := range []string{usedMediaDirPath(ref), mediaDirPath(ref, false)} {
		if fileNames := expandMediaFileName(name, dirPath); len(fileNames) > 0 {
			return fileNames, strings.ToLower(ref.ceType.String()) + "/" + ref.id, dirPath
		}
	}
	return expandMediaFileName(name, sharedMediaPath()), sharedMediaDirName, sharedMediaPath()
}

// findMediaCaption prefers the most specific caption: by file name, then by base name, then by pattern.
func findMediaCaption(captions map[string]string, fileName string) string {
	for _, name := range []string{fileName, stripExt(fileName)} {
		if caption, ok := captions[name]; ok {
			return caption
		}
	}
	longestPattern := ""
	for pattern := range captions {
		// the order of a map is random, so patterns of the same length need a fixed one
		isPreferred := len(pattern) > len(longestPattern) || len(pattern) == len(longestPattern) && pattern < longestPattern
		if isPreferred && matchesMediaPattern(pattern, fileName) {
			longestPattern = pattern
		}
	}
	return captions[longestPattern]
}

func isCaptionOf(name string, fileName string) bool {
	return name == fileName || name == stripExt(fileName) || matchesMediaPattern(name, fileName)
}

func parseMediaFileNames(mediaFileNames []string, contentEntityType contentEntityType, contentEntityId string, config appConfig, isExplicit bool, captions map[string]string) []media {
	var allMedia []media
	ref := contentRef{contentEntityType, contentEntityId}
	contentUriSubPath := strings.ToLower(contentEntityType.String()) + "/" + contentEntityId
	contentDir := usedMediaDirPath(ref)
	addedByPattern := make(map[string]bool)
	add := func(fileName string, uriSubPath string, dirPath string, byPattern bool) {
		m := buildMediaItem(fileName, uriSubPath, dirPath, config)
		if m == nil {
			return
		}
		// patterns are likely to overlap with other files on the list,
		// but a file that is listed by name twice should be shown twice
		if previousByPattern, added := addedByPattern[m.Uri]; added && (byPattern || previousByPattern) {
			return
		}
		addedByPattern[m.Uri] = byPattern
		m.Caption = findMediaCaption(captions, fileName)
		allMedia = append(allMedia, *m)
	}
	for _, mediaFileName := range mediaFileNames {
		if strings.Contains(mediaFileName, thumbImgFileSuffix) {
			continue
		}
		if !isExplicit {
			// names came from listAllMedia — already actual content-specific file names
			add(mediaFileName, contentUriSubPath, contentDir, false)
			continue
		}
		found, uriSubPath, dirPath := findListedMedia(mediaFileName, ref)
		for _, fileName := range found {
			add(fileName, uriSubPath, dirPath, isMediaPattern(mediaFileName))
		}
	}
	return allMedia
}

func parseSharedMediaFileNames(mediaFileNames []string, config appConfig) []media {
	var allMedia []media
	for _, mediaFileName := range mediaFileNames {
		if strings.Contains(mediaFileName, thumbImgFileSuffix) {
			continue
		}
		if m := buildMediaItem(mediaFileName, sharedMediaDirName, sharedMediaPath(), config); m != nil {
			allMedia = append(allMedia, *m)
		}
	}
	return allMedia
}

// inspectTagTitleDuplicates returns a map of normalized tag URI -> sorted distinct original titles,
// for URIs that appear with more than one distinct title across the given posts.
func inspectTagTitleDuplicates(posts []post) map[string][]string {
	return tagTitles(posts).duplicates()
}

func tagTitles(posts []post) titlesByURI {
	titles := titlesByURI{}
	for _, p := range posts {
		for _, t := range p.Tags {
			titles.add(normalizeURIString(t), t)
		}
	}
	return titles
}
