package app

import (
	"fmt"
	"path/filepath"
	"slices"
)

// Drafts and their media files are in `drafts/`, so they can't be deployed by mistake.
// The layout and the web addresses are the same as for published content.

// draftRefs only reads the names of the files, so `generate` can use it as well.
func draftRefs() []contentRef {
	var refs []contentRef
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, file := range listMarkdownFiles(markdownDirPath(ceType, true)) {
			refs = append(refs, contentRef{ceType, contentIdOf(file.Name())})
		}
	}
	return refs
}

// isDraft is false if there is a published file as well: that one is shown then.
func isDraft(ref contentRef) bool {
	return contentFileExists(ref, true) && !contentFileExists(ref, false)
}

func isDraftPath(path string) bool {
	return isInDir(path, draftsDirName)
}

// draftConflictErrors are about where the files are, not about what is in them,
// so there is no older version of anything that would help.
// Drafts that are about to be published are treated as if they were already.
func draftConflictErrors(config appConfig, publishing ...contentRef) []string {
	drafts := removeValuesFromSlice(draftRefs(), publishing...)
	var errs []string
	for _, ceType := range []contentEntityType{Page, Post} {
		isPublished := contentFileCheck(ceType, false)
		for _, ref := range drafts {
			if ref.ceType != ceType {
				continue
			}
			if isPublished(ref.id) {
				errs = append(errs, sameIdError(ref))
				continue
			}
			if hasFiles(mediaDirPath(ref, false)) {
				errs = append(errs, misplacedMediaError(ref, true))
			}
		}
		for _, entry := range readDirIfExists(mediaDirPath(contentRef{ceType, ""}, true)) {
			ref := contentRef{ceType, entry.Name()}
			if isPublished(ref.id) && !slices.Contains(drafts, ref) && hasFiles(mediaDirPath(ref, true)) {
				errs = append(errs, misplacedMediaError(ref, false))
			}
		}
	}
	return append(errs, includesLinkingToDrafts(config, publishing...)...)
}

func includesLinkingToDrafts(config appConfig, publishing ...contentRef) []string {
	includeFiles := publicIncludeFiles(config, publishing...)
	drafts := removeValuesFromSlice(draftRefs(), publishing...)
	var errs []string
	for _, ceType := range []contentEntityType{Page, Post} {
		isPublished := contentFileCheck(ceType, false)
		for _, ref := range drafts {
			if ref.ceType == ceType && !isPublished(ref.id) {
				errs = append(errs, includeLinkErrors(ref, includeFiles, config)...)
			}
		}
	}
	return errs
}

func includeLinkErrors(draft contentRef, includeFiles []string, config appConfig) []string {
	var errs []string
	for _, path := range includeFilesLinkingTo(draft, includeFiles, config) {
		errs = append(errs, path+": links to "+draft.String()+", which is a draft")
	}
	return errs
}

func sameIdError(ref contentRef) string {
	return fmt.Sprintf("two files with the same ID: %s and %s",
		filepath.ToSlash(markdownFilePath(ref, false)), filepath.ToSlash(markdownFilePath(ref, true)))
}

func misplacedMediaError(ref contentRef, draft bool) string {
	state := "published"
	if draft {
		state = "a draft"
	}
	return fmt.Sprintf("%s is %s, but there are files for it in %s/: move them to %s/, or delete them",
		ref, state, filepath.ToSlash(mediaDirPath(ref, !draft)), filepath.ToSlash(mediaDirPath(ref, draft)))
}
