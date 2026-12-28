package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type contentListOptions struct {
	postsOnly, pagesOnly, draftsOnly bool
}

type contentArgs struct {
	ref     contentRef
	names   []string // after the ID
	options []string
}

var (
	commandCreate = /* const */ appCommandDescriptor{
		command:     "create",
		description: "create a new post or page",
		usage: "mbgen create <type> [<id>] [" + commandCreateOptionDraft + "]\n\n" +
			" - <type> is either post or page\n\n" +
			" - <id> (optional) is the name of the new markdown file without the " + markdownFileExtension + " extension,\n" +
			"   and a part of its web address; you'll be asked for it if it's not specified\n\n" +
			" - optional flags:\n\n" +
			"   " + commandCreateOptionDraft + ": creates a draft, i.e. the file is created in the " + draftsDirName + " dir,\n" +
			"     and is neither generated nor deployed until it's published\n\n",
		reqConfig: true,
		reqArgCnt: 1,
		optArgCnt: 2,
	}
	commandPublish = /* const */ appCommandDescriptor{
		command:     "publish",
		description: "publish a draft, and generate the site",
		usage: "mbgen publish <type> <id> [<new-id>]\n\n" +
			" - <type> is either post or page\n\n" +
			" - <id> is the name of the markdown file in the " + draftsDirName + " dir without the " + markdownFileExtension + " extension\n\n" +
			" - <new-id> (optional) renames the draft, and updates the links to it\n\n" +
			"nothing is deployed: run `mbgen deploy` for that\n\n",
		reqConfig: true,
		reqArgCnt: 2,
		optArgCnt: 1,
	}
	commandUnpublish = /* const */ appCommandDescriptor{
		command:     "unpublish",
		description: "turn a published post or page into a draft, and generate the site",
		usage: "mbgen unpublish <type> <id>\n\n" +
			" - <type> is either post or page\n\n" +
			" - <id> is the name of the markdown file without the " + markdownFileExtension + " extension\n\n" +
			"nothing is deployed: it stays on the live site until you run `mbgen deploy`\n\n",
		reqConfig: true,
		reqArgCnt: 2,
	}
	commandDelete = /* const */ appCommandDescriptor{
		command:     "delete",
		description: "delete a post or page, along with its media files, and generate the site",
		usage: "mbgen delete <type> <id> [" + commandDeleteOptionYes + "]\n\n" +
			" - <type> is either post or page\n\n" +
			" - <id> is the name of the markdown file without the " + markdownFileExtension + " extension, published or draft\n\n" +
			" - optional flags:\n\n" +
			"   " + commandDeleteOptionYes + ": deletes the files without asking first\n\n" +
			"nothing is deployed: it stays on the live site until you run `mbgen deploy`\n\n",
		reqConfig: true,
		reqArgCnt: 2,
		optArgCnt: 1,
	}
	commandList = /* const */ appCommandDescriptor{
		command:     "list",
		description: "list pages and posts, drafts included",
		usage: "mbgen list [" + commandListOptionPostsOnly + " | " + commandListOptionPagesOnly + "] [" + commandListOptionDraftsOnly + "]\n\n" +
			" - optional flags:\n\n" +
			"   " + commandListOptionPostsOnly + ": lists posts, but no pages\n\n" +
			"   " + commandListOptionPagesOnly + ": lists pages, but no posts\n\n" +
			"   " + commandListOptionDraftsOnly + ": lists drafts, but no published content\n\n" +
			" - " + commandListOptionPostsOnly + " and " + commandListOptionPagesOnly + " can't be used together,\n" +
			"   but either one can be combined with " + commandListOptionDraftsOnly + "\n\n",
		reqConfig: true,
		optArgCnt: 2,
		quiet:     true,
	}
)

func _create(config appConfig, commandArgs ...string) {
	args := parseContentArgs(commandCreate, commandArgs, 1, 2, commandCreateOptionDraft)
	draft := slices.Contains(args.options, commandCreateOptionDraft)
	ref, err := createFromInput(args.ref, draft, os.Stdin, config)
	if err != nil {
		exitWithError("\n" + err.Error())
	}
	sprintln(" - created: " + filepath.ToSlash(markdownFilePath(ref, draft)))
}

func _publish(config appConfig, commandArgs ...string) {
	args := parseContentArgs(commandPublish, commandArgs, 2, 3)
	ref := args.ref
	newId := ref.id
	if len(args.names) > 0 {
		newId = args.names[0]
	}
	exitIfNotGeneratable()
	changes, err := publishDraft(ref, newId, config, getResourceLoader(config), func() []string { return generateSite(config) })
	if err != nil {
		exitWithError("\n" + err.Error())
	}
	sprintln(" - published: " + filepath.ToSlash(markdownFilePath(contentRef{ref.ceType, newId}, false)))
	printChanges(" - links updated in:", changes.LinksUpdatedIn)
	printChanges(" - files renamed:", changes.RenamedFiles)
	sprintln(" - run `mbgen " + commandDeploy.command + "` to update the live site")
}

func _unpublish(config appConfig, commandArgs ...string) {
	ref := parseContentArgs(commandUnpublish, commandArgs, 2, 2).ref
	exitIfNotGeneratable()
	if err := unpublishContent(ref, config, getResourceLoader(config), func() []string { return generateSite(config) }); err != nil {
		exitWithError("\n" + err.Error())
	}
	sprintln(
		" - unpublished: "+filepath.ToSlash(markdownFilePath(ref, true)),
		" - it stays on the live site until the next deploy: run `mbgen "+commandDeploy.command+"`",
	)
}

func _delete(config appConfig, commandArgs ...string) {
	args := parseContentArgs(commandDelete, commandArgs, 2, 2, commandDeleteOptionYes)
	ref, resLoader := args.ref, getResourceLoader(config)
	draft, err := checkContentIsDeletable(ref, config, resLoader)
	if err == nil && !slices.Contains(args.options, commandDeleteOptionYes) {
		err = confirmDeletion(ref, draft, os.Stdin)
	}
	if err == nil {
		err = deleteContent(ref, config, resLoader, func() []string {
			if draft {
				// there is nothing of it in the generated site
				return nil
			}
			return generateSite(config)
		})
	}
	if err != nil {
		exitWithError("\n" + err.Error())
	}
	sprintln(" - deleted: " + ref.String())
	if !draft {
		println(" - it stays on the live site until the next deploy: run `mbgen " + commandDeploy.command + "`")
	}
}

func _list(config appConfig, commandArgs ...string) {
	var options contentListOptions
	fail := func(message string) {
		exitWithError("error: " + message + "\n\nusage:\n\n" + commandList.usage)
	}
	for _, arg := range commandArgs {
		switch arg {
		case commandListOptionPostsOnly:
			options.postsOnly = true
		case commandListOptionPagesOnly:
			options.pagesOnly = true
		case commandListOptionDraftsOnly:
			options.draftsOnly = true
		default:
			fail("invalid " + commandList.command + " command argument: " + arg)
		}
	}
	if options.postsOnly && options.pagesOnly {
		fail(commandListOptionPostsOnly + " and " + commandListOptionPagesOnly + " can't be used together")
	}
	for _, line := range contentList(options, config, getResourceLoader(config)) {
		fmt.Println(line)
	}
}

func contentList(options contentListOptions, config appConfig, resLoader resourceLoader) []string {
	var list []string
	add := func(ref contentRef, draft bool) {
		line := "[" + strings.ToLower(ref.ceType.String()) + "] " + ref.id
		if draft {
			line += " (draft)"
		}
		if draft || !options.draftsOnly {
			list = append(list, line)
		}
	}
	if !options.postsOnly {
		pages := append(parsePages(config, resLoader, nil, false), parseDraftPages(config, resLoader, nil, false)...)
		slices.SortStableFunc(pages, func(a, b page) int { return strings.Compare(a.Id, b.Id) })
		for _, p := range pages {
			add(contentRef{Page, p.Id}, p.draft)
		}
	}
	if !options.pagesOnly {
		posts, files := parsePostFiles(config, resLoader, nil, false)
		draftPosts, draftFiles := parseDraftPosts(config, resLoader, nil, false)
		maps.Copy(files, draftFiles)
		for _, p := range sortedPosts(append(posts, draftPosts...), files, config) {
			add(contentRef{Post, p.Id}, p.draft)
		}
	}
	return list
}

// exitIfNotGeneratable is about what only the commands refuse:
// otherwise the files would be moved, and the site would still be the old one.
func exitIfNotGeneratable() {
	if errs := leftoverMediaErrors(); len(errs) > 0 {
		exitWithError("\n" + formatContentErrors("content errors found (nothing is generated until these are fixed)", errs))
	}
}

func printChanges(header string, changes []linkingContent) {
	if len(changes) == 0 {
		return
	}
	sprintln(header)
	for _, change := range changes {
		println("   - " + change.Title)
	}
}

// parseContentArgs leaves the ID empty if there is none.
// minCnt and maxCnt are without the options.
func parseContentArgs(descr appCommandDescriptor, commandArgs []string, minCnt int, maxCnt int, supportedOptions ...string) contentArgs {
	fail := func(message string) {
		sprintln("error: " + message)
		usage("usage:\n\n"+descr.usage, 1)
	}
	var args contentArgs
	var names []string
	for _, arg := range commandArgs {
		if !strings.HasPrefix(arg, "-") {
			names = append(names, arg)
		} else if slices.Contains(supportedOptions, arg) {
			args.options = append(args.options, arg)
		} else {
			fail("invalid " + descr.command + " command argument: " + arg)
		}
	}
	if len(names) < minCnt || len(names) > maxCnt {
		fail("invalid " + descr.command + " command usage")
	}
	args.ref.ceType = contentEntityTypeFromString(names[0])
	if args.ref.ceType == UndefinedContentEntityType {
		fail("invalid content type: " + names[0])
	}
	if len(names) > 1 {
		args.ref.id = names[1]
		args.names = names[2:]
	}
	return args
}

func confirmDeletion(ref contentRef, draft bool, input io.Reader) error {
	sprintln("the following files will be deleted:")
	println(" - " + filepath.ToSlash(markdownFilePath(ref, draft)))
	mediaDir := mediaDirPath(ref, draft)
	for _, file := range ownFiles(mediaDir) {
		println(" - " + filepath.ToSlash(filepath.Join(mediaDir, file)))
	}
	fmt.Print("\nthis can't be undone, continue? (yes/no): ")
	lines := bufio.NewScanner(input)
	if !lines.Scan() {
		println("")
		return errors.Join(errors.New("no answer given, so nothing was deleted (use "+commandDeleteOptionYes+" to delete it without being asked)"), lines.Err())
	}
	if answer := strings.ToLower(strings.TrimSpace(lines.Text())); answer != "yes" && answer != "y" {
		return errors.New("nothing was deleted")
	}
	return nil
}

// createFromInput only asks for an ID if there is none, so that scripts don't wait for an answer.
func createFromInput(ref contentRef, draft bool, input io.Reader, config appConfig) (contentRef, error) {
	resLoader := getResourceLoader(config)
	if ref.id != "" {
		return ref, createContent(ref, draft, config, resLoader)
	}
	typeName := strings.ToLower(ref.ceType.String())
	lines := bufio.NewScanner(input)
	for {
		fmt.Print("\n" + typeName + " ID: ")
		if !lines.Scan() {
			println("")
			return ref, errors.Join(errors.New("no "+typeName+" ID given"), lines.Err())
		}
		newRef := contentRef{ref.ceType, strings.TrimSpace(lines.Text())}
		if newRef.id == "" {
			continue
		}
		err := createContent(newRef, draft, config, resLoader)
		if mistakes := (contentMistakesError{}); err == nil || errors.As(err, &mistakes) {
			return newRef, err
		}
		println(" - " + err.Error())
	}
}
