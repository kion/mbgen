package app

import (
	"context"
	_ "embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var (
	commandVersion = /* const */ appCommandDescriptor{
		command:     "version",
		description: "print out version info",
		usage:       "mbgen version\n",
		reqConfig:   false,
	}
	commandHelp = /* const */ appCommandDescriptor{
		command:     "help",
		description: "print out help/usage information",
		usage: "mbgen help <command>\n\n" +
			"where <command> is one of the following supported commands to print out help/usage information for:\n\n" +
			"init, create, publish, unpublish, delete, list, generate, serve, deploy, inspect, cleanup, theme, stats, version\n",
		reqConfig: false,
		optArgCnt: 1,
	}
	commandInit = /* const */ appCommandDescriptor{
		command: "init",
		description: "initialize working dir:\n\n" +
			" - generate sample " + configFileName + " file\n" +
			" - download content samples\n" +
			" - install and activate default theme",
		usage:     "mbgen init\n\n",
		reqConfig: false,
	}
	commandCleanup = /* const */ appCommandDescriptor{
		command:     "cleanup",
		description: "perform a cleanup",
		usage: "mbgen cleanup [<target>] [" + commandCleanupOptionDryRun + "]\n\n" +
			" - <target> (optional) is one of the following:\n\n" +
			"   - " + commandCleanupTargetContent + ": deletes all previously generated content (" + contentFileExtension + ") files\n" +
			"     for which markdown (" + markdownFileExtension + ") content files no longer exist,\n" +
			"     the old file of a page that became the home page, and the " + contentFileExtension + " files that were not generated\n" +
			"     in " + deployDirName + "/" + strings.Join(listPageDirNames, "/, "+deployDirName+"/") + "/ (e.g. copies made by a file sync tool)\n\n" +
			"   - " + commandCleanupTargetThumbs + ": deletes all previously generated thumbnail files\n\n" +
			"   - " + commandCleanupTargetSearch + ": deletes all previously generated search files\n\n" +
			"   - " + commandCleanupTargetMedia + ": deletes all orphaned media directories, i.e. the ones\n" +
			"     in " + deployDirName + "/" + mediaDirName + "/" + deployPageDirName + "/ and " + deployDirName + "/" + mediaDirName + "/" + deployPostDirName + "/, " +
			"as well as in " + draftsDirName + "/" + mediaDirName + "/, for which\n" +
			"     the corresponding markdown (" + markdownFileExtension + ") content files no longer exist\n\n" +
			" - if no <target> is specified, each target is performed based on the following conditions:\n\n" +
			"   - " + commandCleanupTargetContent + ": always\n\n" +
			"   - " + commandCleanupTargetThumbs + ": if `useThumbs` config option is disabled\n\n" +
			"   - " + commandCleanupTargetSearch + ": if `enableSearch` config option is disabled\n\n" +
			"   - " + commandCleanupTargetMedia + ": never (must be specified explicitly)\n\n" +
			" - optional flags:\n\n" +
			"   " + commandCleanupOptionDryRun + ": lists files that would be deleted without actually deleting them\n\n",
		reqConfig:   true,
		printConfig: true,
		optArgCnt:   2,
	}
	commandGenerate = /* const */ appCommandDescriptor{
		command:     "generate",
		description: "parse content and generate site",
		usage:       "mbgen generate\n\n",
		reqConfig:   true,
		printConfig: true,
	}
	commandInspect = /* const */ appCommandDescriptor{
		command:     "inspect",
		description: "inspect content and report/fix any issues found",
		usage: "mbgen inspect [" + commandInspectOptionFix + "]\n\n" +
			"reports all detected issues; namely:\n" +
			" - original images that exceed the `maxImgSize` config option value\n" +
			" - tag URIs that appear with more than one distinct title across posts (report-only, no auto-fix)\n" +
			" - collection/item URIs that appear with more than one distinct title across posts (report-only, no auto-fix)\n" +
			" - content errors (e.g. invalid IDs, missing media files, invalid dates, malformed tags or directive properties, meta collection conflicts) that would fail the generate command\n" +
			" - content directive issues (malformed captions, captions or patterns that match no media file, unparsed directives)\n" +
			" - collection directive and meta collection reference issues (unknown collections, directive used in a post, etc.)\n" +
			" - links in the " + includeDirName + " files to tag/collection pages that don't exist\n\n" +
			"drafts are checked too, but content errors in drafts are listed separately, as they don't fail the generate command\n\n" +
			"optional flags:\n" +
			" " + commandInspectOptionFix + ": automatically fixes all auto-fixable issues; namely:\n" +
			"   - resize and replace the original images that exceed the `maxImgSize` config option value\n" +
			"   - rename the pages/posts with invalid characters in the ID (a single one is replaced with `-`, several in a row with `_`),\n" +
			"     along with their media dirs, and update the links to them\n\n",
		reqConfig:   true,
		printConfig: true,
		optArgCnt:   1,
	}
	commandStats = /* consts */ appCommandDescriptor{
		command:     "stats",
		description: "parse content and print out stats",
		usage: "mbgen stats\n\n" +
			"drafts are only counted, and not included in any other numbers\n\n",
		reqConfig: true,
	}
	commandServe = /* const */ appCommandDescriptor{
		command:     "serve",
		description: "start a web server to serve the site",
		usage: "mbgen serve [" + commandServeOptionAdmin + " | " + commandServeOptionWatchReload + "]\n\n" +
			"drafts are only shown if ONE of the following flags is specified:\n" +
			" " + commandServeOptionAdmin + " - to render content admin links\n" +
			" " + commandServeOptionWatchReload + " - to automatically regenerate the site and see the changes being reflected in the browser in real-time when you change any of the markdown content (" + markdownFileExtension + ") files in the " + markdownPagesDirName + ", " + markdownPostsDirName + ", or " + draftsDirName + " dirs, or any of the media files\n\n",
		reqConfig:   true,
		printConfig: true,
		optArgCnt:   1,
	}
	commandTheme = /* const */ appCommandDescriptor{
		command:     "theme",
		description: "install/update and/or activate a theme",
		reqArgCnt:   2,
		usage: "mbgen theme <action> <theme-name>\n\n" +
			" - <action> is one of the following:\n\n" +
			"   - " + commandThemeActionActivate + ": checks if the specified theme is installed,\n" +
			"     and modifies the " + configFileName + " file to make it active\n\n" +
			"   - " + commandThemeActionInstall + ": downloads and installs the specified theme if it's not yet installed,\n" +
			"     and copies all the relevant/missing theme include files into the " + includeDirName + " dir inside the working dir\n\n" +
			"   - " + commandThemeActionUpdate + ": downloads and installs the required updates for the specified theme (must be already installed),\n" +
			"     and copies all the relevant/missing theme include files into the " + includeDirName + " dir inside the working dir\n\n" +
			"   - " + commandThemeActionRefresh + ": copies all the relevant/missing theme include files into the " + includeDirName + " dir inside the working dir\n\n" +
			"   - " + commandThemeActionDelete + ": deletes all the assets of the specified theme, if it's not being currently in use\n\n" +
			" - <theme-name> is the name of a theme to perform the specified action on,\n\n" +
			"   - the default theme name is: \"" + defaultThemeName + "\", but you can also use the \"" + defaultThemeAlias + "\" alias instead\n\n",
		reqConfig: true,
	}
	commandDeploy = /* const */ appCommandDescriptor{
		command: "deploy",
		description: "generate site and deploy it to a remote server\n\n" +
			" - runs the `generate` command first; nothing is deployed if there are any content errors\n\n" +
			" - requires the `deployPath`, `deployHost`, and `deployUsername` config options to be set in the `" + configFileName + "`",
		usage:       "mbgen deploy\n\n",
		reqConfig:   true,
		printConfig: true,
	}
)

func getSupportedCommands() map[string]tuple2[appCommand, appCommandDescriptor] {
	return map[string]tuple2[appCommand, appCommandDescriptor]{
		commandVersion.command:   {_version, commandVersion},
		commandHelp.command:      {_help, commandHelp},
		commandInit.command:      {_init, commandInit},
		commandCleanup.command:   {_cleanup, commandCleanup},
		commandCreate.command:    {_create, commandCreate},
		commandGenerate.command:  {_generate, commandGenerate},
		commandPublish.command:   {_publish, commandPublish},
		commandUnpublish.command: {_unpublish, commandUnpublish},
		commandDelete.command:    {_delete, commandDelete},
		commandInspect.command:   {_inspect, commandInspect},
		commandList.command:      {_list, commandList},
		commandStats.command:     {_stats, commandStats},
		commandServe.command:     {_serve, commandServe},
		commandTheme.command:     {_theme, commandTheme},
		commandDeploy.command:    {_deploy, commandDeploy},
	}
}

func _version(config appConfig, commandArgs ...string) {
	println("mbgen " + appVersion)
}

func _help(config appConfig, commandArgs ...string) {
	if commandArgs != nil && len(commandArgs) > 0 {
		arg := commandArgs[0]
		var cmdDescr appCommandDescriptor
		if cmd, ok := getSupportedCommands()[arg]; ok {
			cmdDescr = cmd.V2
			usageHelp := cmdDescr.description + "\n\nusage:\n\n" + cmdDescr.usage
			usage(usageHelp, 0)
		} else {
			sprintln("error: unknown help <command> argument: " + arg)
			usage("", 1)
		}
	} else {
		usage("", 0)
	}
}

func _init(config appConfig, commandArgs ...string) {
	// generate sample config file
	if fileExists(configFileName) {
		println(" - config file already exists: " + configFileName)
	} else {
		config = defaultConfig()
		config.siteName = "Sample Site Name"
		writeConfig(config)
		sprintln(" - generated sample config file: " + configFileName)
	}
	// download content samples
	if dirExists(markdownPagesDirName) {
		println(" - page content dir already exists: " + markdownPagesDirName)
	} else {
		createDir(markdownPagesDirName)
		err := download(defaultGitHubRepoPageContentSamplesUrl, markdownPagesDirName)
		if err != nil {
			println(fmt.Sprintf("error downloading page content samples:\n\n%s", err.Error()))
		} else {
			println(" - downloaded page content samples")
		}
	}
	if dirExists(markdownPostsDirName) {
		println(" - post content dir already exists: " + markdownPostsDirName)
	} else {
		createDir(markdownPostsDirName)
		err := download(defaultGitHubRepoPostContentSamplesUrl, markdownPostsDirName)
		if err != nil {
			println(fmt.Sprintf("error downloading post content samples:\n\n%s", err.Error()))
		} else {
			println(" - downloaded post content samples")
		}
	}
	if dirExists(deployDirName) {
		println(" - deploy dir already exists: " + deployDirName)
	} else {
		createDir(deployDirName)
		err := download(defaultGitHubRepoDeployDirContentSamplesUrl, deployDirName)
		if err != nil {
			println(fmt.Sprintf("error downloading deploy dir content samples:\n\n%s", err.Error()))
		} else {
			println(" - downloaded deploy dir content samples")
		}
	}
	// install and activate default theme
	_theme(config, "install", defaultThemeName)
	_theme(config, "activate", defaultThemeName)
	copyThemeIncludes(defaultThemeName)
}

func _cleanup(config appConfig, commandArgs ...string) {
	dryRun := false
	target := ""
	for _, arg := range commandArgs {
		switch arg {
		case commandCleanupOptionDryRun:
			dryRun = true
		case commandCleanupTargetContent, commandCleanupTargetThumbs,
			commandCleanupTargetSearch, commandCleanupTargetMedia:
			target = arg
		default:
			sprintln("error: invalid cleanup command argument: " + arg)
			usage("usage:\n\n"+commandCleanup.usage, 1)
		}
	}

	cleanupContent, cleanupThumbs, cleanupSearch, cleanupMedia := false, false, false, false

	if target == "" {
		cleanupContent = true
		cleanupThumbs = !config.useThumbs
		cleanupSearch = !config.enableSearch
		// cleanupMedia intentionally stays false
	} else {
		switch target {
		case commandCleanupTargetContent:
			cleanupContent = true
		case commandCleanupTargetThumbs:
			cleanupThumbs = true
		case commandCleanupTargetSearch:
			cleanupSearch = true
		case commandCleanupTargetMedia:
			cleanupMedia = true
		}
	}

	targetCnt := map[string]int{
		commandCleanupTargetContent: 0,
		commandCleanupTargetThumbs:  0,
		commandCleanupTargetSearch:  0,
		commandCleanupTargetMedia:   0,
	}

	if cleanupContent {
		deployPageDirPath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, deployPageDirName)
		deployPageDirEntries := readDirIfExists(deployPageDirPath)
		if len(deployPageDirEntries) > 0 {
			isPage := contentFileCheck(Page, false)
			for _, deployPageEntry := range deployPageDirEntries {
				deployPageEntryInfo, err := deployPageEntry.Info()
				check(err)
				if !deployPageEntryInfo.IsDir() {
					deployPageEntryFileName := deployPageEntryInfo.Name()
					pageId := deployPageEntryFileName[:len(deployPageEntryFileName)-len(filepath.Ext(deployPageEntryFileName))]
					markdownPageFilePath := fmt.Sprintf("%s%c%s", markdownPagesDirName, os.PathSeparator, pageId+markdownFileExtension)
					reason := ""
					if !isPage(pageId) {
						reason = "page markdown file no longer exists: " + markdownPageFilePath
					} else if pageId == config.homePage {
						reason = "page is the home page now: " + markdownPageFilePath
					}
					if reason != "" {
						deployPageFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPageDirName, os.PathSeparator, deployPageEntryFileName)
						if dryRun {
							sprintln(" - [dry-run] delete page content file: " + deployPageFilePath)
						} else {
							sprintln(" - " + reason)
							deleteFile(deployPageFilePath)
							sprintln(" - deleted page content file: " + deployPageFilePath)
						}
						targetCnt[commandCleanupTargetContent]++
					}
				}
			}
		}
		deployPostDirPath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, deployPostDirName)
		deployPostDirEntries := readDirIfExists(deployPostDirPath)
		if len(deployPostDirEntries) > 0 {
			isPost := contentFileCheck(Post, false)
			for _, deployPostEntry := range deployPostDirEntries {
				deployPostEntryInfo, err := deployPostEntry.Info()
				check(err)
				if !deployPostEntryInfo.IsDir() {
					deployPostEntryFileName := deployPostEntryInfo.Name()
					postId := deployPostEntryFileName[:len(deployPostEntryFileName)-len(filepath.Ext(deployPostEntryFileName))]
					markdownPostFilePath := fmt.Sprintf("%s%c%s", markdownPostsDirName, os.PathSeparator, postId+markdownFileExtension)
					if !isPost(postId) {
						deployPostFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, deployPostDirName, os.PathSeparator, deployPostEntryFileName)
						if dryRun {
							sprintln(" - [dry-run] delete post content file: " + deployPostFilePath)
						} else {
							sprintln(" - post markdown file no longer exists: " + markdownPostFilePath)
							deleteFile(deployPostFilePath)
							sprintln(" - deleted post content file: " + deployPostFilePath)
						}
						targetCnt[commandCleanupTargetContent]++
					}
				}
			}
		}
		for _, dirName := range listPageDirNames {
			targetCnt[commandCleanupTargetContent] += cleanupNotGeneratedFiles(filepath.Join(deployDirName, dirName), dryRun)
		}
	}
	if cleanupThumbs {
		thumbHandler := deleteImgThumbnails
		if dryRun {
			thumbHandler = func(imgDirPath string, cfg appConfig) {
				for _, thumb := range listThumbnails(imgDirPath) {
					sprintln(" - [dry-run] delete thumbnail: " + thumb.path)
					targetCnt[commandCleanupTargetThumbs]++
				}
			}
		}
		for _, dir := range slices.Concat(mediaDirs(false), mediaDirs(true)) {
			thumbHandler(dir, config)
		}
	}
	if cleanupSearch {
		deploySearchIndexPath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, searchIndexFileName)
		deploySearchPath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, searchPageFileName)
		deployResourcesDirPath := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, resourcesDirName)
		searchJSFilePath := fmt.Sprintf("%s%c%s", deployResourcesDirPath, os.PathSeparator, searchJSFileName)
		if dryRun {
			if fileExists(deploySearchIndexPath) {
				sprintln(" - [dry-run] delete search index file: " + deploySearchIndexPath)
				targetCnt[commandCleanupTargetSearch]++
			}
			if fileExists(deploySearchPath) {
				sprintln(" - [dry-run] delete search page file: " + deploySearchPath)
				targetCnt[commandCleanupTargetSearch]++
			}
			if fileExists(searchJSFilePath) {
				sprintln(" - [dry-run] delete search JS file: " + searchJSFilePath)
				targetCnt[commandCleanupTargetSearch]++
			}
		} else {
			if deleteIfExists(deploySearchIndexPath) {
				sprintln(" - deleted search index file: " + deploySearchIndexPath)
				targetCnt[commandCleanupTargetSearch]++
			}
			if deleteIfExists(deploySearchPath) {
				sprintln(" - deleted search page file: " + deploySearchPath)
				targetCnt[commandCleanupTargetSearch]++
			}
			if deleteIfExists(searchJSFilePath) {
				sprintln(" - deleted search JS file: " + searchJSFilePath)
				targetCnt[commandCleanupTargetSearch]++
			}
		}
	}
	if cleanupMedia {
		for _, drafts := range []bool{false, true} {
			for _, ref := range mediaDirsWithoutContent(drafts) {
				orphanPath := mediaDirPath(ref, drafts)
				if dryRun {
					sprintln(" - [dry-run] delete orphaned media dir: " + orphanPath)
				} else {
					sprintln(" - markdown file no longer exists: " + markdownFilePath(ref, drafts))
					deleteIfExists(orphanPath)
					sprintln(" - deleted orphaned media dir: " + orphanPath)
				}
				targetCnt[commandCleanupTargetMedia]++
			}
		}
	}
	orderedTargets := []string{
		commandCleanupTargetContent,
		commandCleanupTargetMedia,
		commandCleanupTargetThumbs,
		commandCleanupTargetSearch,
	}
	lines := []interface{}{"[------ cleanup -------]\n"}
	for _, t := range orderedTargets {
		lines = append(lines, fmt.Sprintf(" - %s: %d", t, targetCnt[t]))
	}
	sprintln(lines...)
}

// cleanupNotGeneratedFiles deletes e.g. the copies made by a file sync tool:
// these still have the text of deleted posts, and would be deployed.
func cleanupNotGeneratedFiles(listPagesDir string, dryRun bool) int {
	cnt := 0
	for _, entry := range readDirIfExists(listPagesDir) {
		path := filepath.Join(listPagesDir, entry.Name())
		if entry.IsDir() {
			cnt += cleanupNotGeneratedFiles(path, dryRun)
		} else if filepath.Ext(path) == contentFileExtension && !listPageFileNameRegexp.MatchString(entry.Name()) {
			cnt++
			if dryRun {
				sprintln(" - [dry-run] delete file that was not generated: " + path)
			} else {
				deleteFile(path)
				sprintln(" - deleted file that was not generated: " + path)
			}
		}
	}
	if !dryRun {
		// fails for a dir that is not empty, which is exactly what is needed here
		_ = os.Remove(listPagesDir)
	}
	return cnt
}

func _generate(config appConfig, commandArgs ...string) {
	if errs := generateSite(config); len(errs) > 0 {
		exitWithError("\n" + formatContentErrors("content errors found (nothing is generated until these are fixed)", errs))
	}
}

func _inspect(config appConfig, commandArgs ...string) {
	if commandArgs != nil && len(commandArgs) > 0 {
		if len(commandArgs) == 1 {
			if commandArgs[0] == commandInspectOptionFix {
				fixInvalidContentIds(config)
				processOriginalMediaFiles(slices.Concat(mediaDirs(false), mediaDirs(true)), config, false)
			} else {
				sprintln("error: invalid inspect command argument: " + commandArgs[0])
				usageHelp := "usage:\n\n" + commandInspect.usage
				usage(usageHelp, 1)
			}
		} else {
			sprintln("error: invalid number of inspect command arguments (max allowed: " + strconv.Itoa(commandInspect.optArgCnt) + ")")
			usageHelp := "usage:\n\n" + commandInspect.usage
			usage(usageHelp, 1)
		}
	} else {
		mediaIssues := processOriginalMediaFiles(slices.Concat(mediaDirs(false), mediaDirs(true)), config, true)
		resLoader := getResourceLoader(config)
		pages := parsePages(config, resLoader, nil, false)
		posts, postFiles := parsePostFiles(config, resLoader, nil, false)
		allPages, allPosts, allPostFiles, drafts := addDrafts(pages, posts, postFiles, config, resLoader, nil, false)
		allPosts = sortedPosts(allPosts, allPostFiles, config)
		posts = sortedPosts(posts, postFiles, config)

		tagIssues := reportTitleDuplicates(" - tag URIs with duplicate titles (fix manually in post frontmatter):", tagTitles(allPosts), tagTitles(posts))
		collTitles, itemTitles := collectionTitles(posts)
		allCollTitles, allItemTitles := collectionTitles(allPosts)
		collectionIssues := reportTitleDuplicates(" - collection URIs with duplicate titles (fix manually in post frontmatter):", allCollTitles, collTitles)
		itemIssues := reportTitleDuplicates(" - collection item URIs with duplicate titles (fix manually in post frontmatter):", allItemTitles, itemTitles)

		// appends non-fatal usage warnings to pages/posts (surfaced via reportContentWarnings below)
		contentErrs := contentErrors(pages, posts, config)
		draftErrs := draftErrors(fileErrors(allPages, allPosts, config), allPages, slices.Clone(allPosts), drafts, contentErrs, config)
		siteErrors(allPages, allPosts, config)
		contentErrs = append(contentErrs, leftoverMediaErrors()...)
		draftErrs = append(draftErrs, leftoverMediaErrorsOf(true)...)
		printErrors := func(header string, errs []string) {
			if len(errs) > 0 {
				sprintln(header)
				for _, e := range errs {
					sprintln("   - " + e)
				}
			}
		}
		printErrors(" - content errors (the generate command will fail until these are fixed):", contentErrs)
		printErrors(" - content errors in drafts (the generate command isn't affected):", draftErrs)
		directiveIssues := reportContentWarnings(pages, posts)
		draftDirectiveIssues := reportDraftWarnings(allPages, allPosts)
		includeIssues := reportIncludeWarnings(posts, config)
		if mediaIssues || hasInvalidContentIds() {
			sprintln(" - run the following command to fix the media issues and invalid IDs found:\n\n" +
				"   mbgen inspect " + commandInspectOptionFix)
		}
		if !mediaIssues && !tagIssues && !collectionIssues && !itemIssues && len(contentErrs) == 0 && len(draftErrs) == 0 &&
			!directiveIssues && !draftDirectiveIssues && !includeIssues {
			sprintln(" - no issues found")
		}
	}
}

// reportTitleDuplicates reports the URIs that appear with more than one distinct original title.
// Report-only (no auto-fix). Returns true when duplicates were found.
func reportTitleDuplicates(header string, titles titlesByURI, publishedTitles titlesByURI) bool {
	dupes := titles.duplicates()
	if len(dupes) == 0 {
		return false
	}
	sprintln(header)
	for _, uri := range slices.Sorted(maps.Keys(dupes)) {
		quoted := make([]string, 0, len(dupes[uri]))
		for _, title := range dupes[uri] {
			text := strconv.Quote(title)
			if _, isPublished := publishedTitles[uri][title]; !isPublished {
				text += " (draft)"
			}
			quoted = append(quoted, text)
		}
		sprintln("   - " + uri + ": " + strings.Join(quoted, ", "))
	}
	return true
}

func _stats(config appConfig, commandArgs ...string) {
	resLoader := getResourceLoader(config)
	pages, posts, errs := parseContent(config, resLoader, nil)
	if len(errs) > 0 {
		exitWithError("\n" + formatContentErrors("content errors found", errs))
	}
	siteStats := process(pages, posts, resLoader, nil)
	siteStats.drafts = draftRefs()
	handleStats(siteStats)
}

func _serve(config appConfig, commandArgs ...string) {
	if !dirExists(deployDirName) {
		exitWithError(deployDirName + " directory not found")
	}
	resLoader := getResourceLoader(config)
	var wChan chan watchReloadData
	var admin bool
	if commandArgs != nil && len(commandArgs) > 0 {
		if len(commandArgs) == 1 {
			arg := commandArgs[0]
			if arg == commandServeOptionAdmin {
				admin = true
				initServedSite(config, resLoader)
			} else if arg == commandServeOptionWatchReload {
				initServedSite(config, resLoader)
				wChan = make(chan watchReloadData)
				watchContentDirs(context.Background(), func(dwEvent dirWatchEvent) {
					handleWatchEvent(dwEvent, config, resLoader, wChan)
				})
			} else {
				sprintln("error: invalid serve command argument: " + commandArgs[0])
				usageHelp := "usage:\n\n" + commandServe.usage
				usage(usageHelp, 1)
			}
		} else {
			sprintln("error: invalid number of serve command arguments (max allowed: " + strconv.Itoa(commandServe.optArgCnt) + ")")
			usageHelp := "usage:\n\n" + commandServe.usage
			usage(usageHelp, 1)
		}
	}
	listenAndServe(fmt.Sprintf("%s:%d", config.serveHost, config.servePort), admin, wChan, config, resLoader)
}

func watchContentDirs(ctx context.Context, handler dirWatchHandler) {
	for _, ceType := range []contentEntityType{Page, Post} {
		createDirIfNotExists(markdownDirPath(ceType, true))
		go watchDirForChanges(ctx, markdownDirPath(ceType, false), []string{markdownFileExtension}, false, handler)
	}
	createDirIfNotExists(filepath.Join(draftsDirName, mediaDirName))
	go watchDirForChanges(ctx, draftsDirName, append([]string{markdownFileExtension}, mediaFileExtensions...), true, handler)
	go watchDirForChanges(ctx, filepath.Join(deployDirName, mediaDirName), mediaFileExtensions, true, handler)
}

func handleWatchEvent(dwEvent dirWatchEvent, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	if dwEvent.isDir {
		handleDirWatchEvent(dwEvent, config, resLoader, wChan)
		return
	}
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, draft := range []bool{false, true} {
			if filepath.Dir(dwEvent.filePath) == markdownDirPath(ceType, draft) {
				handleMdContentDirWatchEvent(dwEvent, ceType, contentIdOf(filepath.Base(dwEvent.filePath)), config, resLoader, wChan)
				return
			}
		}
	}
	handleMediaDirWatchEvent(dwEvent, config, resLoader, wChan)
}

func printWatchEvent(what string, dwEvent dirWatchEvent) {
	msg := " - [watch] " + what + " "
	switch dwEvent.op {
	case dirWatchOpCreate:
		sprintln(msg+"created: ", dwEvent.filePath)
	case dirWatchOpUpdate:
		sprintln(msg+"updated: ", dwEvent.filePath)
	case dirWatchOpRename:
		if dwEvent.originalFilePath == nil {
			sprintln(msg+"replaced: ", dwEvent.filePath)
			return
		}
		sprintln(msg+"renamed: ",
			"   original file: "+*dwEvent.originalFilePath,
			"   renamed to: "+dwEvent.filePath)
	case dirWatchOpDelete:
		sprintln(msg+"deleted: ", dwEvent.filePath)
	}
}

func handleMdContentDirWatchEvent(dwEvent dirWatchEvent, contentEntityType contentEntityType, contentEntityId string, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	if !isMarkdownFileName(filepath.Base(dwEvent.filePath)) {
		return
	}
	draft := isDraftPath(dwEvent.filePath)
	ref := contentRef{contentEntityType, contentEntityId}
	ceType := strings.ToLower(contentEntityType.String())
	if dwEvent.op == dirWatchOpCreate {
		// the file was replaced by an editor, or moved, e.g. from `drafts/posts/` to `posts/`
		if _, shown := readSiteFile(filepath.ToSlash(deployedPagePath(ref)), siteViewAll); shown {
			dwEvent.op = dirWatchOpUpdate
		}
	}
	if dwEvent.op == dirWatchOpDelete && fileExists(dwEvent.filePath) {
		// the file was replaced by e.g. Git
		dwEvent.op = dirWatchOpUpdate
	}
	printWatchEvent(ceType+" markdown file", dwEvent)
	data := watchReloadData{
		Type: &contentEntityType,
		Id:   contentEntityId,
		Op:   dwEvent.op,
	}
	switch dwEvent.op {
	case dirWatchOpRename:
		original := contentRef{contentEntityType, contentIdOf(filepath.Base(*dwEvent.originalFilePath))}
		if !draft {
			// a new one will be generated
			deleteIfExists(deployedPagePath(original))
			sprintln(" - deleted old content file: " + deployedPagePath(original))
		}
		originalMediaDirPath := mediaDirPath(original, draft)
		newMediaDirPath := mediaDirPath(ref, draft)
		if !dirExists(originalMediaDirPath) {
			// there was none, or it was renamed along with the file (`inspect --fix`)
		} else if dirExists(newMediaDirPath) {
			sprintln(" - [warning] media dir already exists: " + newMediaDirPath + " (files from " + originalMediaDirPath + " are not moved)")
		} else {
			renameFile(originalMediaDirPath, newMediaDirPath)
			sprintln(" - renamed media dir: " + originalMediaDirPath + " -> " + newMediaDirPath)
		}
	case dirWatchOpDelete:
		if !draft {
			deleteIfExists(deployedPagePath(ref))
			sprintln(" - deleted content file: " + deployedPagePath(ref))
		}
		if contentFileExists(ref, !draft) {
			// it was only moved, e.g. from `posts/` to `drafts/posts/`, so the browser must not leave its page
			data.Op = dirWatchOpUpdate
		}
	}
	removeContentEntityFromCache(contentEntityType, contentEntityId+markdownFileExtension)
	regenerateAndNotify(config, resLoader, wChan, data)
}

func regenerateAndNotify(config appConfig, resLoader resourceLoader, wChan chan watchReloadData, data watchReloadData) {
	hadErrors := len(currentContentErrors()) > 0
	drafts := currentDraftList(config).Drafts
	regenerate(config, resLoader)
	if hadErrors || len(currentContentErrors()) > 0 || !slices.Equal(drafts, currentDraftList(config).Drafts) {
		data.Reload = true
	}
	wChan <- data
}

func containsContentDirs(dir string) bool {
	dirs := []string{sharedMediaPath()}
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, draft := range []bool{false, true} {
			dirs = append(dirs, markdownDirPath(ceType, draft), mediaDirPath(contentRef{ceType, ""}, draft))
		}
	}
	return slices.ContainsFunc(dirs, func(contentDir string) bool { return isInDir(contentDir, dir) })
}

func handleDirWatchEvent(dwEvent dirWatchEvent, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	ref, isMediaDir := contentOfMediaDir(dwEvent.filePath)
	affectsMore := containsContentDirs(dwEvent.filePath)
	if dwEvent.originalFilePath != nil {
		original, wasMediaDir := contentOfMediaDir(*dwEvent.originalFilePath)
		// there is nothing left with the old ID if the post was renamed as well
		affectsMore = affectsMore || containsContentDirs(*dwEvent.originalFilePath) ||
			wasMediaDir && (!isMediaDir || contentFileExists(original, false) || contentFileExists(original, true))
	}
	if !isMediaDir && !affectsMore {
		return
	}
	resizeImagesIn(dwEvent.filePath, config)
	if !affectsMore {
		handleContentEntityMediaDirWatchEvent(dwEvent, ref.ceType, ref.id, config, resLoader, wChan)
		return
	}
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	printWatchEvent("dir", dwEvent)
	clearParserCache()
	regenerateAndNotify(config, resLoader, wChan, watchReloadData{Op: dirWatchOpUpdate, Reload: true})
}

func handleMediaDirWatchEvent(dwEvent dirWatchEvent, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	dir := filepath.Dir(dwEvent.filePath)
	if dir == sharedMediaPath() {
		handleSharedMediaDirWatchEvent(dwEvent, config, resLoader, wChan)
	} else if ref, ok := contentOfMediaDir(dir); ok {
		handleContentEntityMediaDirWatchEvent(dwEvent, ref.ceType, ref.id, config, resLoader, wChan)
	}
}

func handleContentEntityMediaDirWatchEvent(dwEvent dirWatchEvent, contentEntityType contentEntityType, contentEntityId string, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	what, dir := " media file", filepath.Dir(dwEvent.filePath)
	if dwEvent.isDir {
		what, dir = " media dir", dwEvent.filePath
	}
	printWatchEvent(strings.ToLower(contentEntityType.String())+what, dwEvent)
	if !dwEvent.isDir {
		processOriginalMediaFile(dwEvent.filePath, config, false)
	}
	ref := contentRef{contentEntityType, contentEntityId}
	if contentFileExists(ref, false) || contentFileExists(ref, true) {
		removeContentEntityFromCache(contentEntityType, contentEntityId+markdownFileExtension)
		regenerateAndNotify(config, resLoader, wChan, watchReloadData{
			Type: &contentEntityType,
			Id:   contentEntityId,
			Op:   dirWatchOpUpdate,
		})
	} else {
		processImgThumbnails(dir, config)
		// only for the clean-up bar
		wChan <- watchReloadData{Type: &contentEntityType, Id: contentEntityId, Op: dirWatchOpUpdate}
	}
}

func handleSharedMediaDirWatchEvent(dwEvent dirWatchEvent, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	printWatchEvent("shared media file", dwEvent)
	processOriginalMediaFile(dwEvent.filePath, config, false)
	clearParserCache()
	regenerateAndNotify(config, resLoader, wChan, watchReloadData{Op: dwEvent.op})
}

func _theme(config appConfig, commandArgs ...string) {
	action := commandArgs[0]
	theme := commandArgs[1]
	if defaultThemeAlias == theme {
		theme = defaultThemeName
	}
	themeInstalled := false
	var themeDir = fmt.Sprintf("%s%c%s", themesDirName, os.PathSeparator, theme)
	themeInstalled = dirExists(themeDir)
	switch action {
	case commandThemeActionActivate:
		if !themeInstalled {
			sprintln("theme is not installed: " + theme)
		} else {
			config.theme = themeDir
			writeConfig(config)
			sprintln(" - " + configFileName + " updated to activate new theme: " + theme)
		}
	case commandThemeActionInstall:
		if themeInstalled {
			sprintln("theme is already installed: " + theme)
		} else {
			sprintln(" - installing theme: " + theme)
			themeUrl := fmt.Sprintf("%s/%s", defaultGitHubRepoThemesUrl, theme)
			err := download(themeUrl, themeDir)
			if err != nil {
				println(fmt.Sprintf("error installing theme:\n\n%s", err.Error()))
			} else {
				copyThemeIncludes(theme)
			}
		}
	case commandThemeActionUpdate:
		if !themeInstalled {
			sprintln("theme is not installed: " + theme)
		} else {
			println(" - updating theme: " + theme)
			themeUrl := fmt.Sprintf("%s/%s", defaultGitHubRepoThemesUrl, theme)
			themeDlDir := themeDir + downloadedThemeDirSuffix
			deleteIfExists(themeDlDir)
			err := download(themeUrl, themeDlDir)
			if err != nil {
				println(fmt.Sprintf("error updating theme:\n\n%s", err.Error()))
			} else {
				recreateDir(themeDir)
				copyDir(themeDlDir, themeDir)
				deleteIfExists(themeDlDir)
				copyThemeIncludes(theme)
			}
		}
	case commandThemeActionRefresh:
		if !themeInstalled {
			sprintln("theme is not installed: " + theme)
		} else {
			println(" - refreshing theme: " + theme)
			copyThemeIncludes(theme)
		}
	case commandThemeActionDelete:
		if !themeInstalled {
			sprintln("theme is not installed: " + theme)
		} else {
			if config.theme == themeDir {
				sprintln("cannot delete theme being currently in use: " + theme)
			} else {
				println(" - deleting theme: " + theme)
				deleteIfExists(themeDir)
				themeDstIncludeDir := fmt.Sprintf("%s%c%s", includeDirName, os.PathSeparator, theme)
				deleteIfExists(themeDstIncludeDir)
			}
		}
	default:
		sprintln("error: invalid theme command <action> argument: " + action)
		usageHelp := "usage:\n\n" + commandTheme.usage
		usage(usageHelp, 1)
	}
}

func copyThemeIncludes(theme string) {
	themeSrcIncludeDir := fmt.Sprintf("%s%c%s%c%s", themesDirName, os.PathSeparator, theme, os.PathSeparator, includeDirName)
	if dirExists(themeSrcIncludeDir) {
		themeDstIncludeDir := fmt.Sprintf("%s%c%s", includeDirName, os.PathSeparator, theme)
		createDirIfNotExists(themeDstIncludeDir)
		includeFiles, err := os.ReadDir(themeSrcIncludeDir)
		check(err)
		if len(includeFiles) > 0 {
			for _, includeFile := range includeFiles {
				includeFileInfo, err := includeFile.Info()
				check(err)
				includeFileName := includeFileInfo.Name()
				includeFileDstPath := fmt.Sprintf("%s%c%s", themeDstIncludeDir, os.PathSeparator, includeFileName)
				if !fileExists(includeFileDstPath) {
					includeFileSrcPath := fmt.Sprintf("%s%c%s", themeSrcIncludeDir, os.PathSeparator, includeFileName)
					sprintln(
						" - copying include file:",
						"   - src: "+includeFileSrcPath,
						"   - dst: "+includeFileDstPath,
					)
					copyFile(includeFileSrcPath, includeFileDstPath)
				}
			}
		}
	}
}

func _deploy(config appConfig, commandArgs ...string) {
	if config.deployPath == "" {
		sprintln("error: no deploy path specified in the config file")
		return
	}
	_generate(config)
	uploadSite(config)
}

func getResourceLoader(config appConfig) resourceLoader {
	return resourceLoader{
		config: config,
		loadTemplate: func(templateFileName string) ([]byte, error) {
			templateFilePath := fmt.Sprintf("%s%c%s%c%s",
				config.theme, os.PathSeparator, templatesDirName, os.PathSeparator, templateFileName)
			return os.ReadFile(templateFilePath)
		},
		loadInclude: func(includeFileName string, level templateIncludeLevel) ([]byte, error) {
			includeFilePath := getIncludeFilePath(includeFileName, level, config)
			if includeFilePath != "" {
				return os.ReadFile(includeFilePath)
			} else {
				return nil, nil
			}
		},
	}
}

func handleStats(stats stats) {
	lines := []interface{}{
		"[------- stats --------]\n",
		fmt.Sprintf(" - pages: %d", stats.pageCnt),
		fmt.Sprintf(" - posts: %d", stats.postCnt),
	}
	if len(stats.drafts) > 0 {
		draftPostCnt := 0
		for _, ref := range stats.drafts {
			if ref.ceType == Post {
				draftPostCnt++
			}
		}
		lines = append(lines,
			fmt.Sprintf(" - draft pages: %d", len(stats.drafts)-draftPostCnt),
			fmt.Sprintf(" - draft posts: %d", draftPostCnt))
	}
	sprintln(append(lines,
		fmt.Sprintf(" - tags: %d", stats.tagCnt),
		fmt.Sprintf(" - collections: %d", stats.collCnt),
		fmt.Sprintf(" - collection items: %d", stats.collItemCnt),
		fmt.Sprintf(" - files generated: %d\n", stats.genCnt),
		"[----------------------]",
	)...)
}
