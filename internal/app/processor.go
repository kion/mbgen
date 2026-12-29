package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"
	"unicode"

	"github.com/gorilla/feeds"
)

type renderOptions struct {
	withoutFeeds    bool
	withDraftList   bool
	withoutProgress bool
}

func (o renderOptions) printProgress(message string) {
	if !o.withoutProgress {
		sprintln(message)
	}
}

type processorOutputHandler func(outputFilePath string, data []byte) bool

type pagerData struct {
	CurrPageNum   int
	TotalPageCnt  int
	PageUriPrefix string
	IndexPageUri  string
}

type archiveIndexData struct {
	YearData []archiveYearData
}

type archiveYearData struct {
	Year      int
	MonthData []archiveMonthData
}

type archiveMonthData struct {
	Month   time.Month
	PostCnt int
}

type tagData struct {
	Title string
	URI   string
	Count int
	Ratio float64
}

type mapItem struct {
	Key, Value interface{}
}

type mapSlice []mapItem

func (ms mapSlice) MarshalJSON() ([]byte, error) {
	buf := &bytes.Buffer{}
	buf.Write([]byte{'{'})
	for i, mi := range ms {
		b, err := json.Marshal(&mi.Value)
		if err != nil {
			return nil, err
		}
		buf.WriteString(fmt.Sprintf("%q:", fmt.Sprintf("%v", mi.Key)))
		buf.Write(b)
		if i < len(ms)-1 {
			buf.Write([]byte{','})
		}
	}
	buf.Write([]byte{'}'})
	return buf.Bytes(), nil
}

func process(pages []page, posts []post,
	resLoader resourceLoader, handleOutput processorOutputHandler) stats {
	return renderSite(pages, posts, resLoader, renderOptions{}, handleOutput)
}

func renderSite(pages []page, posts []post,
	resLoader resourceLoader, options renderOptions, handleOutput processorOutputHandler) stats {
	var searchIndex = mapSlice{}
	// aggregate collections up front: embedded collection views on pages,
	// post footer back-links, and collection page generation all depend on the aggregated model
	collections := aggregateCollections(posts)
	itemPostCnt := make(map[string]int)
	for _, coll := range collections {
		for _, item := range coll.Items {
			itemPostCnt[coll.URI+"/"+item.URI] = item.PostCnt
		}
	}
	metaColls := buildMetaCollections(pages)
	for i := range posts {
		posts[i].collItemPostCnt = itemPostCnt
		for _, title := range posts[i].MetaCollections {
			if mc, ok := metaColls[normalizeURIString(title)]; ok {
				link := contentLink(contentRef{Page, mc.PageId}, resLoader.config)
				posts[i].metaCollGroups = append(posts[i].metaCollGroups, postCollectionGroup{Title: mc.Title, Link: link})
			}
		}
	}
	listPages := existingListPages(posts, collections, resLoader.config)
	pageCnt := processPages(pages, collections, listPages, &searchIndex, resLoader, options, handleOutput)
	postCnt, tagCnt, collCnt, collItemCnt := processPosts(posts, collections, listPages, &searchIndex, resLoader, options, handleOutput)
	config := resLoader.config
	if len(config.generateFeeds) > 0 && !options.withoutFeeds {
		generateFeeds(posts, listPages, config, handleOutput)
	}
	if config.enableSearch {
		options.printProgress(" - generating search files ...")
		searchIndexJson, err := json.Marshal(searchIndex)
		check(err)
		searchIndexOutputFilePath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, searchIndexFileName)
		if handleOutput != nil {
			handleOutput(searchIndexOutputFilePath, searchIndexJson)
		}
		searchTemplate := compileSearchTemplate(resLoader)
		outputFilePath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, searchPageFileName)
		var searchContentBuffer bytes.Buffer
		err = searchTemplate.Execute(&searchContentBuffer, templateContent{EntityType: Page, Title: config.siteName + " - Search", Config: buildTemplateConfigMap(config)})
		check(err)
		if handleOutput != nil {
			handleOutput(outputFilePath, searchContentBuffer.Bytes())
		}
	}
	return stats{
		pageCnt:     pageCnt,
		postCnt:     postCnt,
		tagCnt:      tagCnt,
		collCnt:     collCnt,
		collItemCnt: collItemCnt,
	}
}

func processPages(pages []page, collections []collectionData, listPages listPageLinks, searchIndex *mapSlice,
	resLoader resourceLoader, options renderOptions, handleOutput processorOutputHandler) int {
	if pages != nil {
		options.printProgress(" - processing pages ...")

		title := resLoader.config.siteName
		homePage := resLoader.config.homePage

		for _, page := range pages {
			// a page embedding collections via {collection:...} directives is always (re)processed
			// — its output depends on post data, not just its own file; the same goes for links to list pages
			if !page.skipProcessing || len(page.CollectionRefs) > 0 || listPages.isLinkedIn(page.Body) {
				page.Body = linkToHomePage(contentRef{Page, page.Id}, listPages.unlinkMissing(page.Body), resLoader.config)
				if len(page.CollectionRefs) > 0 {
					page.Body = renderEmbeddedCollections(page.Body, collections, resLoader)
				}
				pageTemplate := compilePageTemplate(page, resLoader)
				outputFileName := page.Id + contentFileExtension
				var outputFilePath string
				if homePage == page.Id {
					outputFilePath = fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, indexPageFileName)
				} else {
					outputFilePath = fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPageDirName, os.PathSeparator, outputFileName)
				}

				pTitle := title
				if page.Title != "" {
					pTitle = title + " - " + page.Title
				}

				var pageContentBuffer bytes.Buffer
				err := pageTemplate.Execute(&pageContentBuffer, templateContent{EntityType: Page, Title: pTitle, FileName: outputFileName, Content: page, Config: buildTemplateConfigMap(resLoader.config)})
				check(err)

				if handleOutput != nil {
					handleOutput(outputFilePath, pageContentBuffer.Bytes())
				}
			}
			*searchIndex = append(*searchIndex, mapItem{Key: page.SearchData.TypeId, Value: page.SearchData.Content})
		}
	}
	return len(pages)
}

func processPosts(posts []post, collections []collectionData, listPages listPageLinks, searchIndex *mapSlice,
	resLoader resourceLoader, options renderOptions, handleOutput processorOutputHandler) (int, int, int, int) {
	tagCnt := 0
	collCnt := 0
	collItemCnt := 0
	draftListContent := ""
	if len(posts) == 0 && resLoader.config.homePage == "" {
		// otherwise the home page would keep showing the last deleted post
		outputFilePath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, indexPageFileName)
		processContent(indexPageFileName, Post, resLoader.config.siteName, "", outputFilePath, resLoader, handleOutput)
	}
	if posts != nil {
		options.printProgress(" - processing posts ...")

		config := resLoader.config

		title := config.siteName
		homePage := config.homePage

		pageSize := config.pageSize

		postContentTemplate := compilePostTemplate(resLoader)
		pagerTemplate := compilePagerTemplate(resLoader)

		postCnt := len(posts)
		totalPageCnt := postCnt / pageSize
		if postCnt%pageSize > 0 {
			totalPageCnt++
		}
		ppd := pagerData{
			CurrPageNum:   1,
			TotalPageCnt:  totalPageCnt,
			PageUriPrefix: "/" + deployPostsDirName,
			IndexPageUri:  "/",
		}

		if homePage != "" {
			ppd.IndexPageUri += deployPostsDirName + "/"
		}

		pagePostCnt := 0

		var postPageContent string

		var archIdxData archiveIndexData
		archivePostCnt := make(map[string]int)
		archiveContent := make(map[string][]string)

		tagPostCnt := make(map[string]int)
		tagContent := make(map[string][]string)
		tagTitlePostCnt := make(map[[2]string]int)

		collPostCnt := make(map[string]int)
		collContent := make(map[string][]string)

		for _, post := range posts {
			pagePostCnt++
			if listPages.isLinkedIn(post.Body) {
				post.Body = listPages.unlinkMissing(post.Body)
				post.skipProcessing = false
			}
			post.Body = linkToHomePage(contentRef{Post, post.Id}, post.Body, config)
			pTitle := title
			if post.Title != "" {
				pTitle = title + " - " + post.Title
			}
			outputFileName := post.Id + contentFileExtension

			var postContentBuffer bytes.Buffer
			err := postContentTemplate.Execute(&postContentBuffer, templateContent{EntityType: Post, Title: pTitle, Content: post, FileName: outputFileName, Config: buildTemplateConfigMap(resLoader.config)})
			check(err)

			postContent := strings.TrimSpace(postContentBuffer.String())

			postPageContent += postContent
			if post.draft {
				draftListContent += postContent
			}

			// the links in the footer depend on other posts and pages
			hasFooterLinks := len(post.Collections) > 0 || len(post.MetaCollections) > 0
			if !post.skipProcessing || hasFooterLinks {
				var singlePostContentBuffer bytes.Buffer
				err = postContentTemplate.Execute(&singlePostContentBuffer, templateContent{EntityType: Post, Title: pTitle, Content: post, Config: buildTemplateConfigMap(resLoader.config)})
				check(err)

				fullTemplate := compileFullTemplate(outputFileName, escapeTemplateActions(singlePostContentBuffer.String()), nil, resLoader)

				var singlePostFullContentBuffer bytes.Buffer
				err = fullTemplate.Execute(&singlePostFullContentBuffer, templateContent{EntityType: Post, Title: pTitle, Content: post, Config: buildTemplateConfigMap(resLoader.config)})
				check(err)

				outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPostDirName, os.PathSeparator, outputFileName)
				if handleOutput != nil {
					handleOutput(outputFilePath, singlePostFullContentBuffer.Bytes())
				}
			}

			if pagePostCnt == pageSize {
				var pagerBuffer bytes.Buffer
				err = pagerTemplate.Execute(&pagerBuffer, ppd)
				check(err)
				postPageContent += pagerBuffer.String()
				if ppd.CurrPageNum == 1 {
					if homePage == "" {
						outputFilePath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, indexPageFileName)
						processContent(indexPageFileName, Post, config.siteName, postPageContent, outputFilePath, resLoader, handleOutput)
					}
					outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPostsDirName, os.PathSeparator, indexPageFileName)
					processContent(deployPostsDirName+"/"+indexPageFileName, Post, config.siteName, postPageContent, outputFilePath, resLoader, handleOutput)
				} else {
					fileName := strconv.Itoa(ppd.CurrPageNum) + contentFileExtension
					outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPostsDirName, os.PathSeparator, fileName)
					processContent(fileName, Post, config.siteName, postPageContent, outputFilePath, resLoader, handleOutput)
				}
				pagePostCnt = 0
				postPageContent = ""
				ppd.CurrPageNum++
			}

			if config.generateArchive && !post.Date.IsZero() {
				year := post.Date.Year
				month := post.Date.Month
				yearIdx := slices.IndexFunc(archIdxData.YearData, func(data archiveYearData) bool {
					return data.Year == year
				})
				if yearIdx != -1 {
					monthData := archIdxData.YearData[yearIdx].MonthData
					monthIdx := slices.IndexFunc(monthData, func(data archiveMonthData) bool {
						return data.Month == month
					})
					if monthIdx != -1 {
						archIdxData.YearData[yearIdx].MonthData[monthIdx].PostCnt++
					} else {
						archIdxData.YearData[yearIdx].MonthData = append(archIdxData.YearData[yearIdx].MonthData,
							archiveMonthData{
								Month:   month,
								PostCnt: 1,
							})
					}
				} else {
					archIdxData.YearData = append(archIdxData.YearData, archiveYearData{
						Year: year,
						MonthData: []archiveMonthData{
							{
								Month:   month,
								PostCnt: 1,
							},
						},
					})
				}
				postYearAndMonth := formatYearAndMonth(year, month)
				archivePostCnt[postYearAndMonth]++
				archiveContent[postYearAndMonth] = append(archiveContent[postYearAndMonth], postContent)
			}

			if len(post.Tags) > 0 {
				seenUris := map[string]struct{}{}
				for _, tag := range post.Tags {
					uri := normalizeURIString(tag)
					tagTitlePostCnt[[2]string{tag, uri}]++
					if _, ok := seenUris[uri]; !ok {
						seenUris[uri] = struct{}{}
						tagPostCnt[uri]++
						tagContent[uri] = append(tagContent[uri], postContent)
					}
				}
			}

			if len(post.Collections) > 0 {
				seenKeys := map[string]struct{}{}
				for _, ref := range post.Collections {
					collUri := normalizeURIString(ref.Collection)
					itemUri := normalizeURIString(ref.Item)
					if collUri == "" || itemUri == "" {
						continue
					}
					key := collUri + "/" + itemUri
					if _, ok := seenKeys[key]; !ok {
						seenKeys[key] = struct{}{}
						collPostCnt[key]++
						collContent[key] = append(collContent[key], postContent)
					}
				}
			}

			*searchIndex = append(*searchIndex, mapItem{Key: post.SearchData.TypeId, Value: post.SearchData.Content})
		}

		if pagePostCnt > 0 {
			if ppd.CurrPageNum == 1 {
				if homePage == "" {
					outputFilePath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, indexPageFileName)
					processContent(indexPageFileName, Post, config.siteName, postPageContent, outputFilePath, resLoader, handleOutput)
				}
				outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPostsDirName, os.PathSeparator, indexPageFileName)
				processContent(deployPostsDirName+"/"+indexPageFileName, Post, config.siteName, postPageContent, outputFilePath, resLoader, handleOutput)
			} else {
				fileName := strconv.Itoa(ppd.CurrPageNum) + contentFileExtension
				outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPostsDirName, os.PathSeparator, fileName)
				var pagerBuffer bytes.Buffer
				err := pagerTemplate.Execute(&pagerBuffer, ppd)
				check(err)
				postPageContent += pagerBuffer.String()
				processContent(fileName, Post, config.siteName, postPageContent, outputFilePath, resLoader, handleOutput)
			}
		}

		if config.generateArchive && len(archivePostCnt) > 0 {
			options.printProgress(" - generating archive ...")
			archiveTemplate := compileArchiveTemplate(resLoader)
			outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployArchiveDirName, os.PathSeparator, indexPageFileName)
			var archiveContentBuffer bytes.Buffer
			err := archiveTemplate.Execute(&archiveContentBuffer, templateContent{EntityType: Page, Title: config.siteName + " - Archive", Content: archIdxData, Config: buildTemplateConfigMap(config)})
			check(err)
			if handleOutput != nil {
				handleOutput(outputFilePath, archiveContentBuffer.Bytes())
			}
			processPaginatedPostContent(archivePostCnt, archiveContent, pageSize, deployArchiveDirName, pagerTemplate, resLoader, handleOutput)
		}

		tagPostCntLen := len(tagPostCnt)
		if tagPostCntLen > 0 {
			if config.generateTagIndex {
				minTagPostCnt := -1
				maxTagPostCnt := 0
				for _, v := range tagTitlePostCnt {
					if minTagPostCnt == -1 || v < minTagPostCnt {
						minTagPostCnt = v
					}
					if v > maxTagPostCnt {
						maxTagPostCnt = v
					}
				}
				// ======================================================================
				// sort the tags by post count
				// ======================================================================
				var sortedTags []tagData
				for k, tc := range tagTitlePostCnt {
					var tr float64
					if maxTagPostCnt == minTagPostCnt {
						tr = 1
					} else {
						tr = float64(tc-minTagPostCnt) / float64(maxTagPostCnt-minTagPostCnt)
						tr = float64(int(tr*100))/100 + 1
					}
					sortedTags = append(sortedTags, tagData{Title: k[0], URI: k[1], Count: tc, Ratio: tr})
				}
				sort.Slice(sortedTags, func(i, j int) bool {
					iCnt := sortedTags[i].Count
					jCnt := sortedTags[j].Count
					if iCnt == jCnt {
						return sortedTags[i].Title < sortedTags[j].Title
					}
					return iCnt > jCnt
				})
				// ======================================================================
				options.printProgress(" - generating tag index ...")
				tagIndexTemplate := compileTagIndexTemplate(resLoader)
				outputFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployTagsDirName, os.PathSeparator, indexPageFileName)
				var tagIndexContentBuffer bytes.Buffer
				err := tagIndexTemplate.Execute(&tagIndexContentBuffer, templateContent{EntityType: Page, Title: config.siteName + " - Tag Index", Content: sortedTags, Config: buildTemplateConfigMap(config)})
				check(err)
				if handleOutput != nil {
					handleOutput(outputFilePath, tagIndexContentBuffer.Bytes())
				}
			}
			options.printProgress(" - generating tag pages ...")
			tagCnt = tagPostCntLen
			processPaginatedPostContent(tagPostCnt, tagContent, pageSize, deployTagsDirName, pagerTemplate, resLoader, handleOutput)
		}

		collCnt, collItemCnt = processCollections(collections, collPostCnt, collContent, pagerTemplate, resLoader, options, handleOutput)
	}
	if options.withDraftList {
		processContent(indexPageFileName, Post, resLoader.config.siteName+" - Drafts", draftListContent,
			filepath.Join(deployDirName, draftsDirName, indexPageFileName), resLoader, handleOutput)
	}
	return len(posts), tagCnt, collCnt, collItemCnt
}

func processPaginatedPostContent(postCnt map[string]int, content map[string][]string, pageSize int,
	contentDeployDirName string, pagerTemplate *template.Template,
	resLoader resourceLoader, handleOutput processorOutputHandler) {
	postCntLen := len(postCnt)
	if postCntLen > 0 {
		for key, cnt := range postCnt {
			totalPageCnt := cnt / pageSize
			if cnt%pageSize > 0 {
				totalPageCnt++
			}
			pdIndexUri := "/" + contentDeployDirName + "/" + key
			pd := pagerData{
				CurrPageNum:   1,
				TotalPageCnt:  totalPageCnt,
				PageUriPrefix: pdIndexUri,
				IndexPageUri:  pdIndexUri,
			}
			pagePostCnt := 0
			pageContent := ""
			for i := 0; i < cnt; i++ {
				pagePostCnt++
				pageContent += content[key][i]
				if pagePostCnt == pageSize {
					var pagerBuffer bytes.Buffer
					err := pagerTemplate.Execute(&pagerBuffer, pd)
					check(err)
					pageContent += pagerBuffer.String()
					var fileName string
					if pd.CurrPageNum == 1 {
						fileName = indexPageFileName
					} else {
						fileName = strconv.Itoa(pd.CurrPageNum) + contentFileExtension
					}
					// key may contain a nested sub-path (e.g. collection/item), so join portably
					outputFilePath := filepath.Join(deployDirName, contentDeployDirName, filepath.FromSlash(key), fileName)
					processContent(fileName, Post, resLoader.config.siteName+" - "+key, pageContent, outputFilePath, resLoader, handleOutput)
					pagePostCnt = 0
					pageContent = ""
					pd.CurrPageNum++
				}
			}
			if pagePostCnt > 0 {
				var fileName string
				if pd.CurrPageNum == 1 {
					fileName = indexPageFileName
				} else {
					fileName = strconv.Itoa(pd.CurrPageNum) + contentFileExtension
					var pagerBuffer bytes.Buffer
					err := pagerTemplate.Execute(&pagerBuffer, pd)
					check(err)
					pageContent += pagerBuffer.String()
				}
				outputFilePath := filepath.Join(deployDirName, contentDeployDirName, filepath.FromSlash(key), fileName)
				processContent(fileName, Post, resLoader.config.siteName+" - "+key, pageContent, outputFilePath, resLoader, handleOutput)
			}
		}
	}
}

func processContent(templateName string, ceType contentEntityType, title string, content string, outputFilePath string, resLoader resourceLoader, handleOutput processorOutputHandler) {
	tmplt := compileFullTemplate(templateName, escapeTemplateActions(content), nil, resLoader)
	var contentBuffer bytes.Buffer
	err := tmplt.Execute(&contentBuffer, templateContent{EntityType: ceType, Title: title, Config: buildTemplateConfigMap(resLoader.config)})
	check(err)
	if handleOutput != nil {
		handleOutput(outputFilePath, contentBuffer.Bytes())
	}
}

// escapeTemplateActions makes template syntax in already rendered content (e.g. in code samples) render literally,
// since such content becomes a part of the main template markup;
// content includes are left as they are, because they are supported in posts.
func escapeTemplateActions(content string) string {
	escape := func(s string) string { return strings.ReplaceAll(s, "{{", `{{"{{"}}`) }
	var out strings.Builder
	lastIdx := 0
	for _, loc := range includeContentFilePlaceholderRegexp.FindAllStringIndex(content, -1) {
		out.WriteString(escape(content[lastIdx:loc[0]]))
		out.WriteString(content[loc[0]:loc[1]])
		lastIdx = loc[1]
	}
	out.WriteString(escape(content[lastIdx:]))
	return out.String()
}

// collapseBlankLines removes runs of blank / whitespace-only lines from HTML
// output (a cosmetic side-effect of Go-template conditionals like `{{ if ... }}{{ end }}`
// that leave whitespace behind when the branch is empty);
// the content of `<pre>...</pre>` blocks is preserved verbatim so
// that fenced code blocks rendered by goldmark keep their original spacing
func collapseBlankLines(data []byte) []byte {
	out := make([]byte, 0, len(data))
	lastIdx := 0
	for _, loc := range preRegexp.FindAllIndex(data, -1) {
		out = appendWithoutBlankLines(out, data[lastIdx:loc[0]])
		out = append(out, data[loc[0]:loc[1]]...)
		lastIdx = loc[1]
	}
	return appendWithoutBlankLines(out, data[lastIdx:])
}

// appendWithoutBlankLines doesn't use a regular expression,
// because that took almost half of the time needed to render the site.
func appendWithoutBlankLines(out []byte, html []byte) []byte {
	for {
		lineEnd := bytes.IndexByte(html, '\n')
		if lineEnd == -1 {
			return append(out, html...)
		}
		out = append(out, html[:lineEnd+1]...)
		html = html[lineEnd+1:]
		text := bytes.TrimLeft(html, " \t\n")
		if bytes.IndexByte(html[:len(html)-len(text)], '\n') != -1 {
			html = text
		}
	}
}

// siteUpdateLock must be held by everything that updates the site or uses the parser/template caches:
// the server handles requests and file changes in parallel, and none of this is safe to run twice at a time.
var siteUpdateLock sync.Mutex

// generateSite does a full site generation, unless there are content errors:
// these are returned with no pages written.
func generateSite(config appConfig) []string {
	clearTemplateCaches()
	resLoader := getResourceLoader(config)
	processOriginalMediaFiles(mediaDirs(false), config, false)
	processImgThumbnails(sharedMediaPath(), config)
	pages := parsePages(config, resLoader, processImgThumbnails, false)
	posts, postFiles := parsePostFiles(config, resLoader, processImgThumbnails, false)
	pages, posts, update := contentToShow(pages, posts, postFiles, config, true)
	// without the leftover media, which has its own bar, and holds nothing up while the site is being served
	lastContentErrors.Store(update.errs)
	if errs := slices.Concat(update.errs, leftoverMediaErrors()); len(errs) > 0 {
		return errs
	}

	copyThemeResources(config)
	generateOutput(pages, posts, config, resLoader)
	return nil
}

func copyThemeResources(config appConfig) {
	sprintln(" - copying theme resources ...")
	themeResourcesDirPath := fmt.Sprintf("%s%c%s", config.theme, os.PathSeparator, resourcesDirName)
	deployResourcesDirPath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, resourcesDirName)
	recreateDir(deployResourcesDirPath)
	copyDir(themeResourcesDirPath, deployResourcesDirPath)

	if config.enableSearch {
		searchJSFilePath := fmt.Sprintf("%s%c%s", deployResourcesDirPath, os.PathSeparator, searchJSFileName)
		writeDataToFileIfChanged(searchJSFilePath, []byte(searchJS))
	}
	themeResourcesPending = false
}

func regenerate(config appConfig, resLoader resourceLoader) []string {
	return updateSite(config, resLoader).errs
}

// updateSite reflects content changes while the site is being served;
// a content error must not stop the server, so the last good version of the content stays in place then.
func updateSite(config appConfig, resLoader resourceLoader) siteUpdate {
	sources := currentSources(config)
	clearTemplateCaches()
	processImgThumbnails(sharedMediaPath(), config)
	pages := parsePages(config, resLoader, processImgThumbnails, true)
	posts, postFiles := parsePostFiles(config, resLoader, processImgThumbnails, true)
	shownPages, shownPosts, update := contentToShow(pages, posts, postFiles, config, false)
	if len(update.errs) > 0 {
		// cached entries are assumed to have their own page written already,
		// but the ones parsed just now may not get written because of a mistake,
		// or a post may lack the link to its meta collection, because the page of that collection is left out
		for _, p := range pages {
			if !p.skipProcessing {
				removeContentEntityFromCache(Page, p.Id+markdownFileExtension)
			}
		}
		for _, p := range posts {
			if !p.skipProcessing {
				removeContentEntityFromCache(Post, p.Id+markdownFileExtension)
			}
		}
	}
	reportContentErrors(update)
	if !update.waiting {
		if themeResourcesPending {
			copyThemeResources(config)
		}
		generateOutput(shownPages, shownPosts, config, resLoader)
	}
	updateSiteWithDrafts(pages, posts, postFiles, &update, config, resLoader)
	siteSources.Store(&sources)
	return update
}

func generateOutput(pages []page, posts []post, config appConfig, resLoader resourceLoader) {
	createDirIfNotExists(deployDirName)
	generatedCnt := 0
	currentFiles := make(map[string]struct{})
	pStats := process(
		pages,
		posts,
		resLoader,
		func(outputFilePath string, data []byte) bool {
			idx := strings.LastIndex(outputFilePath, string(os.PathSeparator))
			if idx != -1 {
				outputDir := outputFilePath[:idx]
				createDirIfNotExists(outputDir)
			}
			data = finishOutput(outputFilePath, data)
			currentFiles[outputFilePath] = struct{}{}
			generated := writeDataToFileIfChanged(outputFilePath, data)
			if generated {
				println(" - generated file: " + outputFilePath)
				generatedCnt++
			}
			return generated
		})
	pStats.genCnt = generatedCnt
	removeStaleListPages(currentFiles)
	removeStaleFeedAndSearchFiles(currentFiles)
	removeOldFileOfHomePage(config)
	deleteGeneratedLeftovers()
	deleteUnusedThumbnails(config, false)
	handleStats(pStats)
	// surface content-directive warnings at the very end so they are not buried
	// under the per-file "generated file:" output
	reportContentWarnings(pages, posts)
	reportIncludeWarnings(posts, config)
}

func finishOutput(outputFilePath string, data []byte) []byte {
	if strings.HasSuffix(outputFilePath, contentFileExtension) {
		return collapseBlankLines(data)
	}
	return data
}

// removeStaleListPages deletes the list pages left over from previous runs, since these may still show deleted posts.
// Only the dirs with list pages are checked: going through the whole deploy dir (which includes media) takes longer.
func removeStaleListPages(currentFiles map[string]struct{}) {
	for _, dirName := range listPageDirNames {
		removeStaleListPagesFromDir(filepath.Join(deployDirName, dirName), currentFiles)
	}
}

// removeStaleFeedAndSearchFiles deletes the files that are not generated anymore,
// because the feature is not enabled, or because there are no posts left:
// they still have the text of deleted posts.
func removeStaleFeedAndSearchFiles(currentFiles map[string]struct{}) {
	for _, fileName := range slices.Concat([]string{searchPageFileName, searchIndexFileName}, slices.Sorted(maps.Values(feedFileNames))) {
		path := filepath.Join(deployDirName, fileName)
		if _, ok := currentFiles[path]; !ok && deleteIfExists(path) {
			println(" - deleted file that is no longer generated: " + path)
		}
	}
}

// removeOldFileOfHomePage deletes what is left from before the page became the home page:
// it would stay online, and never be updated again.
func removeOldFileOfHomePage(config appConfig) {
	if config.homePage == "" {
		return
	}
	path := filepath.Join(deployDirName, deployPageDirName, config.homePage+contentFileExtension)
	if deleteIfExists(path) {
		println(" - deleted old file of the home page: " + path)
	}
}

func removeStaleListPagesFromDir(dir string, currentFiles map[string]struct{}) {
	for _, entry := range readDirIfExists(dir) {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			removeStaleListPagesFromDir(path, currentFiles)
		} else if listPageFileNameRegexp.MatchString(entry.Name()) && !isCurrentFile(path, currentFiles) {
			deleteFile(path)
			println(" - deleted list page that is no longer in use: " + path)
		}
	}
	// fails for a dir that is not empty, which is exactly what is needed here
	_ = os.Remove(dir)
}

func isCurrentFile(path string, currentFiles map[string]struct{}) bool {
	if _, ok := currentFiles[path]; ok {
		return true
	}
	// on a case-insensitive file system, a dir created by an older version may be listed in a different case
	currentPath := strings.ToLower(path)
	if _, ok := currentFiles[currentPath]; !ok {
		return false
	}
	info, err := os.Stat(path)
	check(err)
	currentInfo, err := os.Stat(currentPath)
	check(err)
	return os.SameFile(info, currentInfo)
}

// reportContentWarnings prints any accumulated content-directive warnings (malformed captions,
// unmatched media names, unparsed directives) for the given pages/posts, grouped by source markdown file and sorted by
// file name. Returns whether any warnings were found.
func reportContentWarnings(pages []page, posts []post) bool {
	type fileWarnings struct {
		file     string
		warnings []string
	}
	var entries []fileWarnings
	for _, p := range pages {
		if len(p.Warnings) > 0 {
			entries = append(entries, fileWarnings{p.sourcePath(), p.Warnings})
		}
	}
	for _, p := range posts {
		if len(p.Warnings) > 0 {
			entries = append(entries, fileWarnings{p.sourcePath(), p.Warnings})
		}
	}
	if len(entries) == 0 {
		return false
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].file < entries[j].file })
	sprintln(" - WARNING: content directive issues found (fix to render correctly):")
	for _, e := range entries {
		for _, w := range e.warnings {
			println("   - " + e.file + ": " + w)
		}
	}
	return true
}

// generateFeeds creates RSS, Atom, and/or JSON feeds based on configuration
func generateFeeds(posts []post, listPages listPageLinks, config appConfig, handleOutput processorOutputHandler) {
	if len(config.generateFeeds) == 0 || len(posts) == 0 {
		return
	}

	sprintln(" - generating feeds ...")

	posts = newestPostsFirst(posts, config)

	feedTitle := config.siteBaseURL
	if config.siteName != "" {
		feedTitle = config.siteName
	}

	feedDescription := config.siteBaseURL
	if config.siteDescription != "" {
		feedDescription = config.siteDescription
	} else if config.siteName != "" {
		feedDescription = config.siteName
	}

	// feed created timestamp is based on the date/time of the very first post
	feedCreated := getPostTimestamp(posts[len(posts)-1])

	// feed updated timestamp is based on the date/time of the most recent post
	feedUpdated := getPostTimestamp(posts[0])

	feed := &feeds.Feed{
		Title:       feedTitle,
		Link:        &feeds.Link{Href: config.siteBaseURL},
		Description: feedDescription,
		Created:     feedCreated,
		Updated:     feedUpdated,
	}

	// add posts to feed (limit by feedPostCnt)
	postCount := config.feedPostCnt
	if postCount > len(posts) {
		postCount = len(posts)
	}

	for i := 0; i < postCount; i++ {
		p := posts[i]

		// build feed item title
		itemTitle := buildFeedItemTitle(p)

		// build feed item content excerpt
		itemContent := linkToHomePage(contentRef{Post, p.Id}, listPages.unlinkMissing(buildFeedItemExcerpt(p, config)), config)

		// construct item URL (deployPostDirName is "post", not "deploy/post")
		itemURL := fmt.Sprintf("%s/%s/%s%s", config.siteBaseURL, deployPostDirName, p.Id, contentFileExtension)

		// create timestamp using date at noon UTC for better timezone compatibility
		createdTime := time.Date(
			p.Date.Year, p.Date.Month, p.Date.Day,
			12, 0, 0, 0, // noon UTC
			time.UTC,
		)

		// prepend image to content if post has images
		mediaFileNames := listAllMedia(Post, p.Id, nil)
		if len(mediaFileNames) > 0 {
			mediaList := parseMediaFileNames(mediaFileNames, Post, p.Id, config, false, nil)

			if p.rawContent != "" {
				firstImage := getFirstImageFromContent(p.rawContent, mediaList, config)
				if firstImage != nil {
					// prefer smallest thumbnail over original
					imageUri := getSmallestThumbnailOrOriginal(*firstImage)
					imageAbsoluteUrl := config.siteBaseURL + imageUri

					// prepend image tag to content
					imageTag := fmt.Sprintf(`<img src="%s" />`, imageAbsoluteUrl)
					itemContent = imageTag + itemContent
				}
			}
		}

		// create feed item
		item := &feeds.Item{
			Title:   itemTitle,
			Link:    &feeds.Link{Href: itemURL},
			Id:      itemURL,
			Content: itemContent,
			Created: createdTime,
		}

		feed.Items = append(feed.Items, item)
	}

	// generate requested feed formats
	for _, format := range config.generateFeeds {
		var feedContent string
		var err error

		switch format {
		case feedFormatRSS:
			feedContent, err = feed.ToRss()
		case feedFormatAtom:
			feedContent, err = feed.ToAtom()
		case feedFormatJSON:
			feedContent, err = feed.ToJSON()
		}

		if err != nil {
			exitWithError(fmt.Sprintf("failed to generate %s feed: %s", format, err.Error()))
		}

		outputFilePath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, feedFileNames[format])
		if handleOutput != nil {
			handleOutput(outputFilePath, []byte(feedContent))
		}
	}
}

// buildFeedItemTitle creates the title for a feed item
func buildFeedItemTitle(p post) string {
	itemTitle := p.FmtDate() // always starts with date

	if !p.Time.IsZero() {
		itemTitle += " " + p.FmtTime() // add time if present
	}

	if p.Title != "" {
		itemTitle += " | " + p.Title // add title if present
	}

	return itemTitle
}

// buildFeedItemExcerpt creates an HTML excerpt from the post's cleaned markdown content,
// converts to HTML, and adds a "view on website" link
func buildFeedItemExcerpt(p post, config appConfig) string {
	// extract first N sentences from the cleaned markdown
	sentences := extractSentences(p.FeedContent, feedExcerptSentenceCnt)

	var excerptMarkdown string
	if len(sentences) > 0 {
		excerptMarkdown = strings.Join(sentences, " ")
		// add ellipsis only if content was actually truncated
		lastSentence := sentences[len(sentences)-1]
		wasTruncated := !strings.HasSuffix(strings.TrimSpace(p.FeedContent), lastSentence)
		if wasTruncated {
			// replace final punctuation (., !, or ?) with ellipsis
			if strings.HasSuffix(excerptMarkdown, ".") ||
				strings.HasSuffix(excerptMarkdown, "!") ||
				strings.HasSuffix(excerptMarkdown, "?") {
				excerptMarkdown = excerptMarkdown[:len(excerptMarkdown)-1] + "..."
			} else {
				excerptMarkdown += "..."
			}
		}
	} else {
		// fallback: use first N words if no sentences found
		excerptMarkdown = extractFirstNWords(p.FeedContent, feedExcerptFallbackWordCnt)
		if len(strings.Fields(p.FeedContent)) > feedExcerptFallbackWordCnt {
			excerptMarkdown += "..."
		}
	}

	// convert the markdown excerpt to HTML (preserves formatting)
	var buf bytes.Buffer
	err := feedMarkdown.Convert([]byte(excerptMarkdown), &buf)
	check(err)
	htmlExcerpt := strings.TrimSpace(buf.String())

	// convert relative URLs to absolute
	htmlExcerpt = convertRelativeURLsToAbsolute(htmlExcerpt, config.siteBaseURL)

	// build the "view on website" link
	postURL := fmt.Sprintf("%s/%s/%s%s", config.siteBaseURL, deployPostDirName, p.Id, contentFileExtension)
	continueLink := fmt.Sprintf(`<p><a href="%s">%s</a></p>`, postURL, config.feedPostViewOnWebsiteLinkText)

	return htmlExcerpt + continueLink
}

// extractSentences splits text into sentences and returns up to maxSentences
func extractSentences(text string, maxSentences int) []string {
	var sentences []string
	var current strings.Builder

	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		current.WriteRune(runes[i])

		// check if we hit a sentence boundary (., !, or ? followed by space/end)
		isSentenceEnding := runes[i] == '.' || runes[i] == '!' || runes[i] == '?'

		if isSentenceEnding {
			if i+1 >= len(runes) {
				// end of text - definitely a sentence boundary
				sentence := strings.TrimSpace(current.String())
				if sentence != "" {
					sentences = append(sentences, sentence)
					if len(sentences) >= maxSentences {
						break
					}
				}
				current.Reset()
			} else if runes[i+1] == ' ' || runes[i+1] == '\n' {
				// punctuation followed by whitespace - check if it's a sentence boundary
				isSentenceBoundary := true

				// for periods, check if next non-whitespace char is uppercase
				// to avoid treating abbreviations (i.e., e.g., etc.) as sentence boundaries
				if runes[i] == '.' {
					nextCharIdx := i + 1
					for nextCharIdx < len(runes) && (runes[nextCharIdx] == ' ' || runes[nextCharIdx] == '\n' || runes[nextCharIdx] == '\t') {
						nextCharIdx++
					}

					// only treat as sentence boundary if next char is uppercase or end of text
					if nextCharIdx < len(runes) && !unicode.IsUpper(runes[nextCharIdx]) {
						isSentenceBoundary = false
					}
				}

				if isSentenceBoundary {
					sentence := strings.TrimSpace(current.String())
					if sentence != "" {
						sentences = append(sentences, sentence)
						if len(sentences) >= maxSentences {
							break
						}
					}
					current.Reset()
				}
			}
		}
	}

	// add any remaining text as the last sentence if we haven't reached the limit
	if current.Len() > 0 && len(sentences) < maxSentences {
		sentence := strings.TrimSpace(current.String())
		if sentence != "" {
			sentences = append(sentences, sentence)
		}
	}

	return sentences
}

// extractFirstNWords extracts the first N words from text
func extractFirstNWords(text string, n int) string {
	words := strings.Fields(text)
	if len(words) <= n {
		return text
	}
	return strings.Join(words[:n], " ")
}

func getPostTimestamp(post post) time.Time {
	loc := time.Now().Location()
	hour, minute, sec := 12, 0, 0
	if !post.Time.IsZero() {
		hour = post.Time.Hour
		minute = post.Time.Minute
		sec = post.Time.Second
	}

	return time.Date(post.Date.Year, post.Date.Month, post.Date.Day, hour, minute, sec, 0, loc).UTC()
}

// convertRelativeURLsToAbsolute converts relative URLs in href attributes to absolute URLs
func convertRelativeURLsToAbsolute(htmlContent string, siteBaseURL string) string {
	return relativeURLHrefRegexp.ReplaceAllString(htmlContent, `href="`+siteBaseURL+`$1"`)
}

// getSmallestThumbnailOrOriginal returns the URI of the smallest thumbnail if available, otherwise the original media URI
func getSmallestThumbnailOrOriginal(m media) string {
	if len(m.thumbs) > 0 {
		// find smallest thumbnail by size
		smallest := m.thumbs[0]
		for _, thumb := range m.thumbs[1:] {
			if thumb.Size < smallest.Size {
				smallest = thumb
			}
		}
		return smallest.Uri
	}
	return m.Uri
}

// getFirstImageFromContent parses post content for media directives and returns
// the first referenced image to prepend to a feed item, applying the priorities:
//  1. first post-specific image referenced explicitly by name
//  2. first post-specific image pulled in implicitly by any filename-less `{media}` or `{with-media}` directive
//  3. first shared image referenced explicitly by name
func getFirstImageFromContent(content string, mediaList []media, config appConfig) *media {
	findInMediaList := func(filename string) *media {
		for i := range mediaList {
			isListed := strings.Contains(mediaList[i].Uri, filename) || matchesMediaPattern(filename, path.Base(mediaList[i].Uri))
			if mediaList[i].Type == Image && isListed {
				return &mediaList[i]
			}
		}
		return nil
	}
	firstPostSpecificImage := func() *media {
		for i := range mediaList {
			if mediaList[i].Type == Image {
				return &mediaList[i]
			}
		}
		return nil
	}
	sharedMediaDir := fmt.Sprintf("%s%c%s%c%s",
		deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, sharedMediaDirName)
	resolveShared := func(filename string) *media {
		// the reference may omit the extension or be a pattern — resolve it to the actual shared files first
		for _, fileName := range expandMediaFileName(filename, sharedMediaDir) {
			if m := buildMediaItem(fileName, sharedMediaDirName, sharedMediaDir, config); m != nil && m.Type == Image {
				return m
			}
		}
		return nil
	}

	var firstSharedExplicit *media
	var hasImplicitMedia bool

	for _, match := range wrapPlaceholderOpeningRegexp.FindAllStringSubmatch(content, -1) {
		if len(match) < 4 {
			continue
		}
		name := match[1]
		if name != "media" && name != "with-media" {
			continue
		}
		fileNames, _, _ := splitMediaArg(match[3])
		if len(fileNames) == 0 {
			hasImplicitMedia = true // filename-less directive → all media
			continue
		}
		filename := fileNames[0]
		if m := findInMediaList(filename); m != nil {
			return m // priority 1
		}
		if firstSharedExplicit == nil {
			if m := resolveShared(filename); m != nil {
				firstSharedExplicit = m // priority 3 candidate
			}
		}
	}

	if hasImplicitMedia {
		if m := firstPostSpecificImage(); m != nil {
			return m // priority 2
		}
	}

	return firstSharedExplicit // priority 3, or nil
}

func buildTemplateConfigMap(config appConfig) map[string]any {
	configMap := map[string]any{
		"PageSize": config.pageSize,
	}
	if len(config.generateFeeds) > 0 {
		configMap["GenerateFeeds"] = config.generateFeeds
		configMap["SiteBaseURL"] = config.siteBaseURL
		configMap["SiteName"] = config.siteName
	}
	return configMap
}
