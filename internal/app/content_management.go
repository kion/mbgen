package app

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Creating, publishing, unpublishing, and deleting of pages and posts, shared by the commands and the admin UI.

type contentState int

const (
	contentMissing contentState = iota
	contentPublished
	contentDraft
	contentPublishedAndDraft
)

// contentMistakesError is about existing content, so another ID wouldn't help.
type contentMistakesError struct {
	message string
	errs    []string
}

func (e contentMistakesError) Error() string {
	return formatContentErrors(e.message, e.errs)
}

type idChanges struct {
	OldId          string           `json:"oldId"`
	NewId          string           `json:"newId"`
	OldURL         string           `json:"oldUrl"`
	URL            string           `json:"url"`
	LinksUpdatedIn []linkingContent `json:"linksUpdatedIn"`
	RenamedFiles   []linkingContent `json:"renamedFiles"`
}

type contentLinkedError struct {
	ref     contentRef
	action  string
	linking []linkingContent
}

func (e contentLinkedError) Error() string {
	titles := make([]string, len(e.linking))
	for i, content := range e.linking {
		titles[i] = content.Title
	}
	return formatContentErrors(fmt.Sprintf("%s can't be %s while others link to it", e.ref, e.action), titles)
}

func contentStateOf(ref contentRef) contentState {
	// the ID may come from a request
	if ref.ceType != Page && ref.ceType != Post || ref.id == "" || strings.ContainsAny(ref.id, `/\`) {
		return contentMissing
	}
	isPublished, hasDraft := contentFileExists(ref, false), contentFileExists(ref, true)
	switch {
	case isPublished && hasDraft:
		return contentPublishedAndDraft
	case isPublished:
		return contentPublished
	case hasDraft:
		return contentDraft
	}
	return contentMissing
}

var (
	errContentIdTaken = errors.New("already exists")
	errContentMissing = errors.New("doesn't exist")
)

func checkContentState(ref contentRef, draft bool) error {
	switch contentStateOf(ref) {
	case contentMissing:
		return fmt.Errorf("%s %w", ref, errContentMissing)
	case contentPublishedAndDraft:
		return errors.New(sameIdError(ref))
	case contentPublished:
		if draft {
			return fmt.Errorf("%s is already published", ref)
		}
	case contentDraft:
		if !draft {
			return fmt.Errorf("%s is already a draft", ref)
		}
	}
	// some of its files are where they would go
	if hasFiles(mediaDirPath(ref, !draft)) {
		return errors.New(misplacedMediaError(ref, draft))
	}
	return nil
}

func checkContentIdIsFree(ref contentRef) error {
	if err := validateContentId(ref.id); err != nil {
		return err
	}
	switch contentStateOf(ref) {
	case contentPublished:
		return fmt.Errorf("%s %w: %s", ref, errContentIdTaken, filepath.ToSlash(markdownFilePath(ref, false)))
	case contentDraft:
		return fmt.Errorf("%s %w: %s", ref, errContentIdTaken, filepath.ToSlash(markdownFilePath(ref, true)))
	case contentPublishedAndDraft:
		return fmt.Errorf("%s %w: %s", ref, errContentIdTaken, sameIdError(ref))
	}
	return nil
}

// checkNoDeployedFiles is for drafts: what is in `deploy/` is public, or will be after the next `mbgen deploy`.
func checkNoDeployedFiles(ref contentRef) error {
	var paths []string
	if path := deployedPagePath(ref); fileExists(path) {
		paths = append(paths, path)
	}
	if dir := mediaDirPath(ref, false); hasFiles(dir) {
		paths = append(paths, dir+"/")
	}
	return leftoverFilesError(ref, paths)
}

func checkNoMediaFiles(ref contentRef, draft bool) error {
	if dir := mediaDirPath(ref, draft); hasFiles(dir) {
		return leftoverFilesError(ref, []string{dir + "/"})
	}
	return nil
}

func leftoverFilesError(ref contentRef, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return fmt.Errorf("there are files left of another %s: %s (move or delete them, or use another ID)",
		ref, filepath.ToSlash(strings.Join(paths, ", ")))
}

func newContentText(ceType contentEntityType, now time.Time) []byte {
	typeName := strings.ToLower(ceType.String())
	content := "---\n"
	if ceType == Post {
		content += fmt.Sprintf("date: %s\n", now.Format(time.DateOnly))
		content += fmt.Sprintf("time: %s\n", now.Format(time.TimeOnly))
	}
	content += "title: New " + typeName + " title\n"
	content += "\n---\n\n"
	content += "New " + typeName + " content\n\n"
	content += "{media}"
	return []byte(content)
}

// createContent only writes the file if there are no mistakes, so that it never has to be deleted again.
func createContent(ref contentRef, draft bool, config appConfig, resLoader resourceLoader) error {
	if err := checkContentIdIsFree(ref); err != nil {
		return err
	}
	err := checkNoMediaFiles(ref, true)
	if draft {
		err = checkNoDeployedFiles(ref)
	}
	if err != nil {
		return err
	}
	text := newContentText(ref.ceType, time.Now())
	if errs := contentErrorsWith(ref, draft, text, config, resLoader); len(errs) > 0 {
		return contentMistakesError{"nothing can be created until the content errors are fixed", errs}
	}
	filePath := markdownFilePath(ref, draft)
	createDirIfNotExists(filepath.Dir(filePath))
	writeDataToFile(filePath, text)
	return nil
}

// contentErrorsWith lists all the mistakes there would be with the new content, in drafts as well.
func contentErrorsWith(ref contentRef, draft bool, text []byte, config appConfig, resLoader resourceLoader) []string {
	var newPages []page
	var newPosts []post
	if ref.ceType == Page {
		newPages = append(newPages, parsePage(ref.id, string(text), config, resLoader))
	} else {
		newPosts = append(newPosts, parsePost(ref.id, string(text), config, resLoader))
	}

	pages := parsePages(config, resLoader, nil, false)
	posts, postFiles := parsePostFiles(config, resLoader, nil, false)
	if !draft {
		pages, posts = append(pages, newPages...), append(posts, newPosts...)
	}
	errs := contentErrors(slices.Clone(pages), sortedPosts(posts, postFiles, config), config)

	pages, posts, files, drafts := addDrafts(pages, posts, postFiles, config, resLoader, nil, false)
	if draft {
		pages, posts, drafts = append(pages, newPages...), append(posts, newPosts...), append(drafts, ref)
		errs = append(errs, includeLinkErrors(ref, publicIncludeFiles(config), config)...)
	}
	posts = sortedPosts(posts, files, config)
	return append(errs, draftErrors(fileErrors(pages, posts, config), pages, posts, drafts, errs, config)...)
}

// publishDraft either does everything, or changes nothing.
// `generate` returns the content errors of the published site.
func publishDraft(ref contentRef, newId string, config appConfig, resLoader resourceLoader, generate func() []string) (idChanges, error) {
	newRef := contentRef{ref.ceType, newId}
	if err := checkContentState(ref, true); err != nil {
		return idChanges{}, err
	}
	var updates []updatedFile
	if newRef != ref {
		if err := checkNewIdOfDraft(ref, newRef, config); err != nil {
			return idChanges{}, err
		}
		updates = updatedReferences(ref, newId, config)
	}
	// an old page is no reason to refuse, since `generate` writes it anew
	if err := checkNoMediaFiles(newRef, false); err != nil {
		return idChanges{}, err
	}
	const action = "published"
	if errs := contentErrorsIfPublished(ref, newRef, updates, config, resLoader); len(errs) > 0 {
		return idChanges{}, contentMistakesError{notUntilFixedMessage(ref, action), errs}
	}
	result := describeIdChanges(ref, newRef, updates, config, resLoader)
	var changes fileChanges
	return result, changes.apply(ref, action, func() error {
		// generating the site may fail after this page was written
		changes.undo = append(changes.undo, func() error { return os.RemoveAll(deployedPagePath(newRef)) })
		return changes.moveContent(ref, true, newRef, false, updates, config)
	}, generate)
}

// unpublishContent either does everything, or changes nothing.
// `generate` returns the content errors of the published site, and deletes the page of what isn't published anymore.
func unpublishContent(ref contentRef, config appConfig, resLoader resourceLoader, generate func() []string) error {
	const action = "unpublished"
	if err := checkContentState(ref, false); err != nil {
		return err
	}
	if err := checkNothingNeeds(ref, action, false, config, resLoader); err != nil {
		return err
	}
	if errs := contentErrorsWithout(ref, config, resLoader); len(errs) > 0 {
		return contentMistakesError{notUntilFixedMessage(ref, action), errs}
	}
	var changes fileChanges
	return changes.apply(ref, action, func() error {
		return changes.moveContent(ref, false, ref, true, nil, config)
	}, generate)
}

func checkNothingNeeds(ref contentRef, action string, withDrafts bool, config appConfig, resLoader resourceLoader) error {
	if ref == (contentRef{Page, config.homePage}) {
		return fmt.Errorf("%s can't be %s, because it's the `homePage` in %s", ref, action, configFileName)
	}
	linking := contentLinkingTo(ref, config, resLoader, withDrafts)
	ownIncludes := ownPageHeads(ref, config)
	for _, path := range includeFilesLinkingTo(ref, publicIncludeFiles(config), config) {
		if !slices.Contains(ownIncludes, filepath.FromSlash(path)) {
			linking = append(linking, linkingContent{Title: path})
		}
	}
	if len(linking) > 0 {
		return contentLinkedError{ref, action, linking}
	}
	return nil
}

// deleteContent doesn't refuse because of content errors, since deleting may be the way to fix them.
// The ones it returns are about the site afterwards: the files are gone by then.
func deleteContent(ref contentRef, config appConfig, resLoader resourceLoader, generate func() []string) error {
	draft, err := checkContentIsDeletable(ref, config, resLoader)
	if err != nil {
		return err
	}
	deleteFile(markdownFilePath(ref, draft))
	// before the site is generated, where media files without a post are an error
	deleteIfExists(mediaDirPath(ref, draft))
	if !draft {
		// content errors may keep the site from being generated
		deleteIfExists(deployedPagePath(ref))
	}
	errs, err := generateWithoutPanic(generate)
	if err != nil {
		return contentMistakesError{ref.String() + " is deleted, but the site couldn't be generated", []string{err.Error()}}
	}
	if len(errs) > 0 && !draft {
		return contentMistakesError{ref.String() + " is deleted, but the site was not regenerated because of content errors", errs}
	}
	return nil
}

func checkContentIsDeletable(ref contentRef, config appConfig, resLoader resourceLoader) (draft bool, err error) {
	switch contentStateOf(ref) {
	case contentMissing:
		return false, fmt.Errorf("%s %w", ref, errContentMissing)
	case contentPublishedAndDraft:
		return false, errors.New(sameIdError(ref))
	case contentDraft:
		draft = true
	}
	return draft, checkNothingNeeds(ref, "deleted", true, config, resLoader)
}

func contentErrorsWithout(ref contentRef, config appConfig, resLoader resourceLoader) []string {
	pages := parsePages(config, resLoader, nil, false)
	posts, postFiles := parsePostFiles(config, resLoader, nil, false)
	pages = slices.DeleteFunc(pages, func(p page) bool { return ref == contentRef{Page, p.Id} })
	posts = slices.DeleteFunc(posts, func(p post) bool { return ref == contentRef{Post, p.Id} })
	return contentErrors(pages, sortedPosts(posts, postFiles, config), config)
}

func notUntilFixedMessage(ref contentRef, action string) string {
	return fmt.Sprintf("%s can't be %s until the content errors are fixed", ref, action)
}

func checkNewIdOfDraft(ref contentRef, newRef contentRef, config appConfig) error {
	if ref == (contentRef{Page, config.homePage}) {
		return fmt.Errorf("%s can't be published under another ID, because it's the `homePage` in %s", ref, configFileName)
	}
	if err := checkContentIdIsFree(newRef); err != nil {
		return err
	}
	for _, path := range ownPageHeads(ref, config) {
		if newPath := pathWithNewId(path, ref, newRef.id); pathExists(newPath) {
			return errors.New(filepath.ToSlash(newPath) + " already exists")
		}
	}
	return checkNoMediaFiles(newRef, true)
}

func contentErrorsIfPublished(ref contentRef, newRef contentRef, updates []updatedFile, config appConfig, resLoader resourceLoader) []string {
	updated := make(map[string]string, len(updates))
	for _, update := range updates {
		updated[update.path] = string(update.content)
	}
	pages := parsePages(config, resLoader, nil, false)
	for i, p := range pages {
		if text, ok := updated[p.sourcePath()]; ok {
			pages[i] = parsePage(p.Id, text, config, resLoader)
		}
	}
	posts, publishedFiles := parsePostFiles(config, resLoader, nil, false)
	for i, p := range posts {
		if text, ok := updated[p.sourcePath()]; ok {
			posts[i] = parsePost(p.Id, text, config, resLoader)
		}
	}

	filePath := markdownFilePath(ref, true)
	text, ok := updated[filePath]
	if !ok {
		text = string(readDataFromFile(filePath))
	}
	files := make(map[string]os.FileInfo, len(publishedFiles)+1)
	maps.Copy(files, publishedFiles)
	if ref.ceType == Page {
		draft := parsePage(newRef.id, text, config, resLoader)
		if newRef != ref {
			draft.Errors = mistakesInTextOf(ref, text, config, resLoader)
		}
		pages = append(pages, draft)
	} else {
		draft := parsePost(newRef.id, text, config, resLoader)
		if newRef != ref {
			draft.Errors = mistakesInTextOf(ref, text, config, resLoader)
		}
		// it's still there when the posts are sorted
		draft.draft = true
		posts = append(posts, draft)
		info, err := os.Stat(filePath)
		check(err)
		files[newRef.id] = info
	}
	posts = sortedPosts(posts, files, config)
	for i := range posts {
		// drafts don't need a date for feeds, but this one is about to be published
		posts[i].draft = false
	}

	fileErrs := fileErrors(pages, posts, config)
	if errs, ok := fileErrs[newRef]; ok {
		delete(fileErrs, newRef)
		fileErrs[ref] = errs
	}
	return slices.Concat(formatFileErrors(fileErrs, ref), siteErrors(pages, posts, config), draftConflictErrors(config, ref))
}

// mistakesInTextOf is for a draft that is about to get another ID:
// its media files are still in the dir of the current one, but it doesn't matter if that ID is invalid.
func mistakesInTextOf(ref contentRef, text string, config appConfig, resLoader resourceLoader) []string {
	var errs []string
	if ref.ceType == Page {
		errs = parsePage(ref.id, text, config, resLoader).Errors
	} else {
		errs = parsePost(ref.id, text, config, resLoader).Errors
	}
	idErrs := contentIdErrors(ref.id)
	return slices.DeleteFunc(errs, func(err string) bool { return slices.Contains(idErrs, err) })
}

func describeIdChanges(ref contentRef, newRef contentRef, updates []updatedFile, config appConfig, resLoader resourceLoader) idChanges {
	changes := idChanges{
		OldId: ref.id, NewId: newRef.id, OldURL: contentLink(ref, config), URL: contentLink(newRef, config),
		// not `null` in JSON
		LinksUpdatedIn: []linkingContent{}, RenamedFiles: []linkingContent{},
	}
	for _, update := range updates {
		if update.path == markdownFilePath(ref, true) {
			continue
		}
		link := linkingContent{Title: filepath.ToSlash(pathWithNewId(update.path, ref, newRef.id))}
		if isMarkdownFileName(filepath.Base(update.path)) {
			id := contentIdOf(filepath.Base(update.path))
			title := ""
			if filepath.Base(filepath.Dir(update.path)) == markdownPagesDirName {
				title, link.URL = parsePage(id, string(update.content), config, resLoader).Title, contentLink(contentRef{Page, id}, config)
			} else {
				title, link.URL = parsePost(id, string(update.content), config, resLoader).Title, contentLink(contentRef{Post, id}, config)
			}
			link.Title = cmp.Or(title, link.Title)
		}
		changes.LinksUpdatedIn = append(changes.LinksUpdatedIn, link)
	}
	if newRef != ref {
		for _, path := range ownPageHeads(ref, config) {
			changes.RenamedFiles = append(changes.RenamedFiles, linkingContent{
				Title: filepath.ToSlash(path + " -> " + pathWithNewId(path, ref, newRef.id)),
			})
		}
	}
	return changes
}

// apply undoes everything if a step fails, or if the site can't be generated afterwards.
func (c *fileChanges) apply(ref contentRef, action string, change func() error, generate func() []string) error {
	if err := change(); err != nil {
		err = fmt.Errorf("%s couldn't be %s: %w", ref, action, err)
		if undoErr := c.rollback(); undoErr != nil {
			return fmt.Errorf("%w\nsome of the changes couldn't be undone: %w", err, undoErr)
		}
		return fmt.Errorf("%w (nothing was changed)", err)
	}
	errs, err := generateWithoutPanic(generate)
	if len(errs) == 0 && err == nil {
		return nil
	}
	undoErr := c.rollback()
	_, secondErr := generateWithoutPanic(generate)
	if err != nil {
		err = fmt.Errorf("%s couldn't be %s, because the site couldn't be generated: %w", ref, action, err)
		if undoErr != nil {
			return fmt.Errorf("%w\nsome of the changes couldn't be undone: %w", err, undoErr)
		}
		if secondErr != nil {
			return fmt.Errorf("%w (its files are back in place, but the generated site may be incomplete)", err)
		}
		return fmt.Errorf("%w (nothing was changed)", err)
	}
	if undoErr != nil {
		errs = append(errs, "some of the changes couldn't be undone: "+undoErr.Error())
	}
	return contentMistakesError{notUntilFixedMessage(ref, action), errs}
}

// generateWithoutPanic is needed because a file that can't be written ends in a panic, see check.
func generateWithoutPanic(generate func() []string) (errs []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return generate(), nil
}
