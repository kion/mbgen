package app

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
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
			"init, generate, serve, inspect, cleanup, theme, stats, version\n",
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
			"     in deploy/" + strings.Join(listPageDirNames, "/, deploy/") + "/ (e.g. copies made by a file sync tool)\n\n" +
			"   - " + commandCleanupTargetThumbs + ": deletes all previously generated thumbnail files\n\n" +
			"   - " + commandCleanupTargetSearch + ": deletes all previously generated search files\n\n" +
			"   - " + commandCleanupTargetMedia + ": deletes all previously generated media directories\n" +
			"     in deploy/media/page/ and deploy/media/post/ for which the corresponding\n" +
			"     markdown (" + markdownFileExtension + ") content files no longer exist\n\n" +
			" - if no <target> is specified, each target is performed based on the following conditions:\n\n" +
			"   - " + commandCleanupTargetContent + ": always\n\n" +
			"   - " + commandCleanupTargetThumbs + ": if `useThumbs` config option is disabled\n\n" +
			"   - " + commandCleanupTargetSearch + ": if `enableSearch` config option is disabled\n\n" +
			"   - " + commandCleanupTargetMedia + ": never (must be specified explicitly)\n\n" +
			" - optional flags:\n\n" +
			"   " + commandCleanupOptionDryRun + ": lists files that would be deleted without actually deleting them\n\n",
		reqConfig: true,
		optArgCnt: 2,
	}
	commandGenerate = /* const */ appCommandDescriptor{
		command:     "generate",
		description: "parse content and generate site",
		usage:       "mbgen generate\n\n",
		reqConfig:   true,
	}
	commandInspect = /* const */ appCommandDescriptor{
		command:     "inspect",
		description: "inspect content and report/fix any issues found",
		usage: "mbgen inspect [" + commandInspectOptionFix + "]\n\n" +
			"reports all detected issues; namely:\n" +
			" - original images that exceed the `maxImgSize` config option value\n" +
			" - tag URIs that appear with more than one distinct title across posts (report-only, no auto-fix)\n" +
			" - collection/item URIs that appear with more than one distinct title across posts (report-only, no auto-fix)\n" +
			" - content errors (e.g. invalid IDs, invalid dates, malformed tags or directive properties, meta collection conflicts) that would fail the generate command\n" +
			" - collection directive and meta collection reference issues (unknown collections, directive used in a post, etc.)\n\n" +
			"optional flags:\n" +
			" " + commandInspectOptionFix + ": automatically fixes all auto-fixable issues; namely:\n" +
			"   - resize and replace the original images that exceed the `maxImgSize` config option value\n" +
			"   - rename the pages/posts with invalid characters in the ID (a single one is replaced with `-`, several in a row with `_`),\n" +
			"     along with their media dirs, and update the links to them\n\n",
		reqConfig: true,
		optArgCnt: 1,
	}
	commandStats = /* consts */ appCommandDescriptor{
		command:     "stats",
		description: "parse content and print out stats",
		usage:       "mbgen stats\n\n",
		reqConfig:   true,
	}
	commandServe = /* const */ appCommandDescriptor{
		command:     "serve",
		description: "start a web server to serve the site",
		usage: "mbgen serve [" + commandServeOptionWatchReload + "]\n\n" +
			"ONE of the following flags can be specified:\n" +
			" " + commandServeOptionAdmin + " - to render content admin links\n" +
			" " + commandServeOptionWatchReload + " - to automatically regenerate the site and see the changes being reflected in the browser in real-time when you change any of the markdown content (.md) files in the " + markdownPagesDirName + " or " + markdownPostsDirName + " dirs\n\n",
		reqConfig: true,
		optArgCnt: 1,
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
			"     and copies all the relevant/missing theme include files into the " + includeDirName + "dir inside the working dir\n\n" +
			"   - " + commandThemeActionUpdate + ": downloads and installs the required updates for the specified theme (must be already installed),\n" +
			"     and copies all the relevant/missing theme include files into the " + includeDirName + "dir inside the working dir\n\n" +
			"   - " + commandThemeActionRefresh + ": copies all the relevant/missing theme include files into the " + includeDirName + "dir inside the working dir\n\n" +
			"   - " + commandThemeActionDelete + ": deletes all the assets of the specified theme, if it's not being currently in use\n\n" +
			" - <theme-name> is the name of a theme to perform the specified action on,\n\n" +
			"   - the default theme name is: \"" + defaultThemeName + "\", but you can also use the \"" + defaultThemeAlias + "\" alias instead\n\n",
		reqConfig: true,
	}
	commandDeploy = /* const */ appCommandDescriptor{
		command: "deploy",
		description: "deploy generated site to a remote server\n\n" +
			" - requires the `deployPath`, `deployHost`, and `deployUsername` config options to be set in the `config.yml`",
		usage:     "mbgen deploy\n\n",
		reqConfig: true,
	}
)

func getSupportedCommands() map[string]tuple2[appCommand, appCommandDescriptor] {
	return map[string]tuple2[appCommand, appCommandDescriptor]{
		commandVersion.command:  {_version, commandVersion},
		commandHelp.command:     {_help, commandHelp},
		commandInit.command:     {_init, commandInit},
		commandCleanup.command:  {_cleanup, commandCleanup},
		commandGenerate.command: {_generate, commandGenerate},
		commandInspect.command:  {_inspect, commandInspect},
		commandStats.command:    {_stats, commandStats},
		commandServe.command:    {_serve, commandServe},
		commandTheme.command:    {_theme, commandTheme},
		commandDeploy.command:   {_deploy, commandDeploy},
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
			for _, deployPageEntry := range deployPageDirEntries {
				deployPageEntryInfo, err := deployPageEntry.Info()
				check(err)
				if !deployPageEntryInfo.IsDir() {
					deployPageEntryFileName := deployPageEntryInfo.Name()
					pageId := deployPageEntryFileName[:len(deployPageEntryFileName)-len(filepath.Ext(deployPageEntryFileName))]
					markdownPageFilePath := fmt.Sprintf("%s%c%s", markdownPagesDirName, os.PathSeparator, pageId+markdownFileExtension)
					reason := ""
					if !fileExists(markdownPageFilePath) {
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
			for _, deployPostEntry := range deployPostDirEntries {
				deployPostEntryInfo, err := deployPostEntry.Info()
				check(err)
				if !deployPostEntryInfo.IsDir() {
					deployPostEntryFileName := deployPostEntryInfo.Name()
					postId := deployPostEntryFileName[:len(deployPostEntryFileName)-len(filepath.Ext(deployPostEntryFileName))]
					markdownPostFilePath := fmt.Sprintf("%s%c%s", markdownPostsDirName, os.PathSeparator, postId+markdownFileExtension)
					if !fileExists(markdownPostFilePath) {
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
		resLoader := getResourceLoader(config)
		if dryRun {
			thumbHandler := func(imgDirPath string, cfg appConfig) {
				if dirExists(imgDirPath) {
					imgFiles, err := listFilesByExt(imgDirPath, thumbImageFileExtensions...)
					check(err)
					for _, imgFile := range imgFiles {
						if thumbImgFileNameRegexp.FindStringSubmatch(imgFile) != nil {
							thumbFilePath := fmt.Sprintf("%s%c%s", imgDirPath, os.PathSeparator, imgFile)
							sprintln(" - [dry-run] delete thumbnail: " + thumbFilePath)
							targetCnt[commandCleanupTargetThumbs]++
						}
					}
				}
			}
			parsePages(config, resLoader, thumbHandler, false)
			parsePosts(config, resLoader, thumbHandler, false)
			sharedMediaDirPath := fmt.Sprintf("%s%c%s%c%s",
				deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, sharedMediaDirName)
			thumbHandler(sharedMediaDirPath, config)
		} else {
			parsePages(config, resLoader, deleteImgThumbnails, false)
			parsePosts(config, resLoader, deleteImgThumbnails, false)
			sharedMediaDirPath := fmt.Sprintf("%s%c%s%c%s",
				deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, sharedMediaDirName)
			deleteImgThumbnails(sharedMediaDirPath, config)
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
		for _, ceType := range []struct{ mediaSubDir, markdownDir string }{
			{deployPageDirName, markdownPagesDirName},
			{deployPostDirName, markdownPostsDirName},
		} {
			ceMediaDirPath := fmt.Sprintf("%s%c%s%c%s",
				deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType.mediaSubDir)
			if !dirExists(ceMediaDirPath) {
				continue
			}
			entries, err := os.ReadDir(ceMediaDirPath)
			check(err)
			for _, entry := range entries {
				info, err := entry.Info()
				check(err)
				if info.IsDir() {
					contentId := info.Name()
					mdFilePath := fmt.Sprintf("%s%c%s", ceType.markdownDir, os.PathSeparator, contentId+markdownFileExtension)
					if !fileExists(mdFilePath) {
						orphanPath := fmt.Sprintf("%s%c%s", ceMediaDirPath, os.PathSeparator, contentId)
						if dryRun {
							sprintln(" - [dry-run] delete orphaned media dir: " + orphanPath)
						} else {
							sprintln(" - markdown file no longer exists: " + mdFilePath)
							deleteIfExists(orphanPath)
							sprintln(" - deleted orphaned media dir: " + orphanPath)
						}
						targetCnt[commandCleanupTargetMedia]++
					}
				}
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
				processOriginalMediaFiles(config, false)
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
		mediaIssues := processOriginalMediaFiles(config, true)
		tagIssues := reportTagTitleDuplicates(config)
		collectionIssues := reportCollectionTitleDuplicates(config)
		resLoader := getResourceLoader(config)
		pages := parsePages(config, resLoader, nil, false)
		posts := parsePosts(config, resLoader, nil, false)
		// appends non-fatal usage warnings to pages/posts (surfaced via reportContentWarnings below)
		contentErrs := contentErrors(pages, posts, config)
		if len(contentErrs) > 0 {
			sprintln(" - content errors (the generate command will fail until these are fixed):")
			for _, e := range contentErrs {
				sprintln("   - " + e)
			}
		}
		directiveIssues := reportContentWarnings(pages, posts)
		if mediaIssues || hasInvalidContentIds() {
			sprintln(" - run the following command to fix the media issues and invalid IDs found:\n\n" +
				"   mbgen inspect " + commandInspectOptionFix)
		}
		if !mediaIssues && !tagIssues && !collectionIssues && len(contentErrs) == 0 && !directiveIssues {
			sprintln(" - no issues found")
		}
	}
}

// reportTagTitleDuplicates parses posts and reports any tag URIs that appear with
// more than one distinct original title. Report-only (no auto-fix). Returns true
// when duplicates were found.
func reportTagTitleDuplicates(config appConfig) bool {
	resLoader := getResourceLoader(config)
	posts := parsePosts(config, resLoader, nil, false)
	dupes := inspectTagTitleDuplicates(posts)
	if len(dupes) == 0 {
		return false
	}
	uris := make([]string, 0, len(dupes))
	for uri := range dupes {
		uris = append(uris, uri)
	}
	sort.Strings(uris)
	sprintln(" - tag URIs with duplicate titles (fix manually in post frontmatter):")
	for _, uri := range uris {
		titles := dupes[uri]
		quoted := make([]string, 0, len(titles))
		for _, t := range titles {
			quoted = append(quoted, strconv.Quote(t))
		}
		sprintln("   - " + uri + ": " + strings.Join(quoted, ", "))
	}
	return true
}

// reportCollectionTitleDuplicates parses posts and reports any collection/item URIs
// that appear with more than one distinct original title.
// Report-only (no auto-fix). Returns true when duplicates were found.
func reportCollectionTitleDuplicates(config appConfig) bool {
	resLoader := getResourceLoader(config)
	posts := parsePosts(config, resLoader, nil, false)
	collDupes, itemDupes := inspectCollectionTitleDuplicates(posts)
	if len(collDupes) == 0 && len(itemDupes) == 0 {
		return false
	}
	report := func(dupes map[string][]string, header string) {
		if len(dupes) == 0 {
			return
		}
		uris := make([]string, 0, len(dupes))
		for uri := range dupes {
			uris = append(uris, uri)
		}
		sort.Strings(uris)
		sprintln(header)
		for _, uri := range uris {
			titles := dupes[uri]
			quoted := make([]string, 0, len(titles))
			for _, t := range titles {
				quoted = append(quoted, strconv.Quote(t))
			}
			sprintln("   - " + uri + ": " + strings.Join(quoted, ", "))
		}
	}
	report(collDupes, " - collection URIs with duplicate titles (fix manually in post frontmatter):")
	report(itemDupes, " - collection item URIs with duplicate titles (fix manually in post frontmatter):")
	return true
}

func _stats(config appConfig, commandArgs ...string) {
	resLoader := getResourceLoader(config)
	pages, posts, errs := parseContent(config, resLoader, nil, false)
	if len(errs) > 0 {
		exitWithError("\n" + formatContentErrors("content errors found", errs))
	}
	handleStats(process(pages, posts, resLoader, nil))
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
				reportExistingContentErrors(config, resLoader)
			} else if arg == commandServeOptionWatchReload {
				reportExistingContentErrors(config, resLoader)
				wChan = make(chan watchReloadData)
				mdFileExt := []string{markdownFileExtension}
				go watchDirForChanges(markdownPagesDirName, mdFileExt, false, func(dwEvent dirWatchEvent) {
					filePath := strings.Split(dwEvent.filePath, string(os.PathSeparator))
					fileName := filePath[len(filePath)-1]
					pageId := fileName[:len(fileName)-len(filepath.Ext(fileName))]
					handleMdContentDirWatchEvent(dwEvent, Page, pageId, config, resLoader, wChan)
				})
				go watchDirForChanges(markdownPostsDirName, mdFileExt, false, func(dwEvent dirWatchEvent) {
					filePath := strings.Split(dwEvent.filePath, string(os.PathSeparator))
					fileName := filePath[len(filePath)-1]
					postId := fileName[:len(fileName)-len(filepath.Ext(fileName))]
					handleMdContentDirWatchEvent(dwEvent, Post, postId, config, resLoader, wChan)
				})
				mediaDir := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, mediaDirName)
				go watchDirForChanges(mediaDir, thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) {
					filePath := strings.Split(dwEvent.filePath, string(os.PathSeparator))
					if filePath[len(filePath)-2] == sharedMediaDirName {
						handleSharedMediaDirWatchEvent(dwEvent, config, resLoader, wChan)
					} else {
						ceType := contentEntityTypeFromString(filePath[len(filePath)-3])
						ceId := filePath[len(filePath)-2]
						handleContentEntityMediaDirWatchEvent(dwEvent, ceType, ceId, config, resLoader, wChan)
					}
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

func handleMdContentDirWatchEvent(dwEvent dirWatchEvent, contentEntityType contentEntityType, contentEntityId string, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	if !isMarkdownFileName(filepath.Base(dwEvent.filePath)) {
		return
	}
	ceType := strings.ToLower(contentEntityType.String())
	if dwEvent.op == dirWatchOpCreate && fileExists(filepath.Join(deployDirName, ceType, contentEntityId+contentFileExtension)) {
		// the file was replaced by an editor
		dwEvent.op = dirWatchOpUpdate
	}
	switch dwEvent.op {
	case dirWatchOpCreate:
		sprintln(" - [watch] "+ceType+" markdown file created: ", dwEvent.filePath)
	case dirWatchOpUpdate:
		sprintln(" - [watch] "+ceType+" markdown file updated: ", dwEvent.filePath)
	case dirWatchOpRename:
		sprintln(" - [watch] "+ceType+" markdown file renamed: ",
			"   original file: "+*dwEvent.originalFilePath,
			"   renamed to: "+dwEvent.filePath)
		originalMdContentFileName := filepath.Base(*dwEvent.originalFilePath)
		originalContentEntityId := originalMdContentFileName[:len(originalMdContentFileName)-len(filepath.Ext(originalMdContentFileName))]
		// ==================================================
		// delete the corresponding old content file
		// (a new one will be generated)
		// ==================================================
		originalContentFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, ceType, os.PathSeparator, originalContentEntityId+contentFileExtension)
		deleteIfExists(originalContentFilePath)
		sprintln(" - deleted old content file: " + originalContentFilePath)
		// ==================================================
		// rename the corresponding media directory
		// ==================================================
		originalMediaDirPath := fmt.Sprintf("%s%c%s%c%s%c%s", deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType, os.PathSeparator, originalContentEntityId)
		newMediaDirPath := fmt.Sprintf("%s%c%s%c%s%c%s", deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType, os.PathSeparator, contentEntityId)
		if !dirExists(originalMediaDirPath) {
			// there was none, or it was renamed along with the file (`inspect --fix`)
		} else if dirExists(newMediaDirPath) {
			sprintln(" - [warning] media dir already exists: " + newMediaDirPath + " (files from " + originalMediaDirPath + " are not moved)")
		} else {
			renameFile(originalMediaDirPath, newMediaDirPath)
			sprintln(" - renamed media dir: " + originalMediaDirPath + " -> " + newMediaDirPath)
		}
		// ==================================================
	case dirWatchOpDelete:
		if dwEvent.movedAway {
			sprintln(" - [watch] "+ceType+" markdown file moved away: ", dwEvent.filePath)
		} else {
			sprintln(" - [watch] "+ceType+" markdown file deleted: ", dwEvent.filePath)
		}
		// ==================================================
		// delete the corresponding content file
		// ==================================================
		contentFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, ceType, os.PathSeparator, contentEntityId+contentFileExtension)
		deleteIfExists(contentFilePath)
		sprintln(" - deleted content file: " + contentFilePath)
		// ==================================================
		// delete the corresponding media directory
		// ==================================================
		mediaDirPath := fmt.Sprintf("%s%c%s%c%s%c%s", deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType, os.PathSeparator, contentEntityId)
		if !dwEvent.movedAway {
			deleteIfExists(mediaDirPath)
			sprintln(" - deleted media dir: " + mediaDirPath)
		} else if dirExists(mediaDirPath) {
			sprintln(" - media dir is kept: " + mediaDirPath)
		}
		// ==================================================
	}
	removeContentEntityFromCache(contentEntityType, contentEntityId+markdownFileExtension)
	regenerateAndNotify(config, resLoader, wChan, watchReloadData{
		Type: &contentEntityType,
		Id:   contentEntityId,
		Op:   dwEvent.op,
	})
}

func regenerateAndNotify(config appConfig, resLoader resourceLoader, wChan chan watchReloadData, data watchReloadData) {
	hadErrors := len(currentContentErrors()) > 0
	errs := regenerate(config, resLoader)
	data.Reload = hadErrors || len(errs) > 0
	wChan <- data
}

func handleContentEntityMediaDirWatchEvent(dwEvent dirWatchEvent, contentEntityType contentEntityType, contentEntityId string, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	ceType := strings.ToLower(contentEntityType.String())
	var removedImageFileName *string
	switch dwEvent.op {
	case dirWatchOpCreate:
		sprintln(" - [watch] "+ceType+" media file created: ", dwEvent.filePath)
	case dirWatchOpUpdate:
		sprintln(" - [watch] "+ceType+" media file updated: ", dwEvent.filePath)
	case dirWatchOpRename:
		sprintln(" - [watch] "+ceType+" media file renamed: ",
			"   original file: "+*dwEvent.originalFilePath,
			"   renamed to: "+dwEvent.filePath)
		originalMediaFileName := filepath.Base(*dwEvent.originalFilePath)
		originalMediaFileNameExt := strings.ToLower(filepath.Ext(originalMediaFileName))
		if slices.Contains(thumbImageFileExtensions, originalMediaFileNameExt) {
			removedImageFileName = &originalMediaFileName
		}
	case dirWatchOpDelete:
		sprintln(" - [watch] "+ceType+" media file deleted: ", dwEvent.filePath)
		removedMediaFileName := filepath.Base(dwEvent.filePath)
		removedMediaFileNameExt := strings.ToLower(filepath.Ext(removedMediaFileName))
		if slices.Contains(thumbImageFileExtensions, removedMediaFileNameExt) {
			removedImageFileName = &removedMediaFileName
		}
	}
	if removedImageFileName != nil {
		mediaDirPath := fmt.Sprintf("%s%c%s%c%s%c%s", deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType, os.PathSeparator, contentEntityId)
		removeOldImageFileThumbnails(mediaDirPath, *removedImageFileName)
	}
	mdContentFileName := contentEntityId + markdownFileExtension
	mdContentFilePath := fmt.Sprintf("%s%c%s", ceType+"s", os.PathSeparator, mdContentFileName)
	if fileExists(mdContentFilePath) {
		removeContentEntityFromCache(contentEntityType, mdContentFileName)
		regenerateAndNotify(config, resLoader, wChan, watchReloadData{
			Type: &contentEntityType,
			Id:   contentEntityId,
			Op:   dirWatchOpUpdate,
		})
	} else {
		processOriginalMediaFile(dwEvent.filePath, config, false)
		mediaDirPath := fmt.Sprintf("%s%c%s%c%s%c%s", deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType, os.PathSeparator, contentEntityId)
		processImgThumbnails(mediaDirPath, config)
	}
}

func handleSharedMediaDirWatchEvent(dwEvent dirWatchEvent, config appConfig, resLoader resourceLoader, wChan chan watchReloadData) {
	siteUpdateLock.Lock()
	defer siteUpdateLock.Unlock()
	sharedMediaDirPath := fmt.Sprintf("%s%c%s%c%s",
		deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, sharedMediaDirName)
	var removedImageFileName *string
	switch dwEvent.op {
	case dirWatchOpCreate:
		sprintln(" - [watch] shared media file created: ", dwEvent.filePath)
	case dirWatchOpUpdate:
		sprintln(" - [watch] shared media file updated: ", dwEvent.filePath)
	case dirWatchOpRename:
		sprintln(" - [watch] shared media file renamed: ",
			"   original file: "+*dwEvent.originalFilePath,
			"   renamed to: "+dwEvent.filePath)
		originalMediaFileName := filepath.Base(*dwEvent.originalFilePath)
		originalMediaFileNameExt := strings.ToLower(filepath.Ext(originalMediaFileName))
		if slices.Contains(thumbImageFileExtensions, originalMediaFileNameExt) {
			removedImageFileName = &originalMediaFileName
		}
	case dirWatchOpDelete:
		sprintln(" - [watch] shared media file deleted: ", dwEvent.filePath)
		removedMediaFileName := filepath.Base(dwEvent.filePath)
		removedMediaFileNameExt := strings.ToLower(filepath.Ext(removedMediaFileName))
		if slices.Contains(thumbImageFileExtensions, removedMediaFileNameExt) {
			removedImageFileName = &removedMediaFileName
		}
	}
	if removedImageFileName != nil {
		removeOldImageFileThumbnails(sharedMediaDirPath, *removedImageFileName)
	}
	processOriginalMediaFile(dwEvent.filePath, config, false)
	processImgThumbnails(sharedMediaDirPath, config)
	regenerateAndNotify(config, resLoader, wChan, watchReloadData{Op: dwEvent.op})
}

func removeOldImageFileThumbnails(mediaDirPath string, removedImageFileName string) {
	if !dirExists(mediaDirPath) {
		return
	}
	imageFileNames, err := listFilesByExt(mediaDirPath, thumbImageFileExtensions...)
	if err == nil && len(imageFileNames) > 0 {
		for _, imageFileName := range imageFileNames {
			if strings.HasPrefix(imageFileName, removedImageFileName) {
				oldThumbFilePath := fmt.Sprintf("%s%c%s", mediaDirPath, os.PathSeparator, imageFileName)
				err = os.Remove(oldThumbFilePath)
				if err != nil {
					sprintln(" - error deleting old thumbnail file: "+oldThumbFilePath, err)
				} else {
					sprintln(" - deleted old thumbnail file: " + oldThumbFilePath)
				}
			}
		}
	}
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
	} else {
		deployDestination := config.deployPath
		if config.deployHost != "" {
			deployDestination = config.deployHost + ":" + deployDestination
			if config.deployUsername != "" {
				deployDestination = config.deployUsername + "@" + deployDestination
			}
		}
		rsyncDeploy(deployDestination)
	}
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
	sprintln(
		"[------- stats --------]\n",
		fmt.Sprintf(" - pages: %d", stats.pageCnt),
		fmt.Sprintf(" - posts: %d", stats.postCnt),
		fmt.Sprintf(" - tags: %d", stats.tagCnt),
		fmt.Sprintf(" - collections: %d", stats.collCnt),
		fmt.Sprintf(" - collection items: %d", stats.collItemCnt),
		fmt.Sprintf(" - files generated: %d\n", stats.genCnt),
		"[----------------------]",
	)
}
