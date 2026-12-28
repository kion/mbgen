package app

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What is left of pages and posts that no longer exist.
// Files made by mbgen are deleted, since they can always be generated again.
// Media files are the user's, and only deleted on request:
// the page or post may come back, e.g. when switching between branches in Git.

const noLeftoverMediaMessage = "there are no such files anymore, or the post / page is back"

type leftoverMedia struct {
	Type  string `json:"type"`
	Id    string `json:"id"`
	Dir   string `json:"dir"`
	Draft bool   `json:"draft,omitempty"`
}

func (l leftoverMedia) ref() contentRef {
	return contentRef{contentEntityTypeFromString(l.Type), l.Id}
}

type leftoverFile struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Uri        string `json:"uri"`
	PreviewUri string `json:"previewUri"`
}

func listLeftoverMedia() []leftoverMedia {
	var leftovers []leftoverMedia
	for _, draft := range []bool{false, true} {
		for _, ref := range mediaDirsWithoutContent(draft) {
			if dir := mediaDirPath(ref, draft); hasFiles(dir) {
				leftovers = append(leftovers, leftoverMedia{
					Type:  strings.ToLower(ref.ceType.String()),
					Id:    ref.id,
					Dir:   filepath.ToSlash(dir),
					Draft: draft,
				})
			}
		}
	}
	return leftovers
}

// leftoverMediaErrors leaves out the files of drafts: they are never deployed, so they hold nothing up.
func leftoverMediaErrors() []string {
	return leftoverMediaErrorsOf(false)
}

func leftoverMediaErrorsOf(draft bool) []string {
	var errs []string
	for _, leftover := range listLeftoverMedia() {
		if leftover.Draft != draft {
			continue
		}
		errs = append(errs, leftover.Dir+": orphaned media files ("+filepath.ToSlash(markdownFilePath(leftover.ref(), draft))+" doesn't exist): "+
			"clean them up by running `mbgen "+commandCleanup.command+" "+commandCleanupTargetMedia+"` (deletes all orphaned media files), or move them")
	}
	return errs
}

// listLeftoverMediaFiles includes files without a preview:
// they are deleted along with the rest, so the user has to know about them.
func listLeftoverMediaFiles(ref contentRef, draft bool, config appConfig) []leftoverFile {
	var files []leftoverFile
	for _, leftover := range listLeftoverMedia() {
		if leftover.ref() != ref || leftover.Draft != draft {
			continue
		}
		// not the usual address, which is the one of the files in `deploy/` if there are any
		baseUri := ""
		if draft {
			baseUri = "/" + draftsDirName
		}
		for _, name := range ownFiles(filepath.FromSlash(leftover.Dir)) {
			file := leftoverFile{Name: name, Kind: "other"}
			uri := baseUri + "/" + mediaDirName + "/" + leftover.Type + "/" + leftover.Id + "/" + name
			previewUri := uri
			if m := buildMediaItem(name, leftover.Type+"/"+leftover.Id, filepath.FromSlash(leftover.Dir), config); m != nil {
				file.Kind = "image"
				if m.Type.Video() {
					file.Kind = "video"
				}
				previewUri = baseUri + getSmallestThumbnailOrOriginal(*m)
			}
			file.Uri = (&url.URL{Path: uri}).EscapedPath()
			file.PreviewUri = (&url.URL{Path: previewUri}).EscapedPath()
			files = append(files, file)
		}
	}
	return files
}

// deleteLeftoverMedia checks again, because the page or post may be back by now.
func deleteLeftoverMedia(ref contentRef, draft bool) bool {
	for _, leftover := range listLeftoverMedia() {
		if leftover.ref() == ref && leftover.Draft == draft {
			sprintln(" - deleting orphaned media dir: " + leftover.Dir)
			return deleteIfExists(filepath.FromSlash(leftover.Dir))
		}
	}
	return false
}

// mediaDirsWithoutContent leaves out the dirs in `deploy/` that belong to a draft,
// and the dirs in `drafts/` that belong to a published page or post:
// their files are only in the wrong place, so they must not be offered for deletion.
func mediaDirsWithoutContent(drafts bool) []contentRef {
	return slices.DeleteFunc(mediaDirsWithoutFile(drafts), func(ref contentRef) bool { return contentFileExists(ref, !drafts) })
}

func mediaDirsWithoutFile(drafts bool) []contentRef {
	var refs []contentRef
	for _, ceType := range []contentEntityType{Page, Post} {
		isContent := contentFileCheck(ceType, drafts)
		for _, entry := range readDirIfExists(mediaDirPath(contentRef{ceType, ""}, drafts)) {
			if entry.IsDir() && !isContent(entry.Name()) {
				refs = append(refs, contentRef{ceType, entry.Name()})
			}
		}
	}
	return refs
}

func deleteGeneratedLeftovers() {
	for _, ceType := range []contentEntityType{Page, Post} {
		isPublished := contentFileCheck(ceType, false)
		dir := filepath.Join(deployDirName, strings.ToLower(ceType.String()))
		for _, entry := range readDirIfExists(dir) {
			id := contentIdOf(entry.Name())
			if entry.IsDir() || filepath.Ext(entry.Name()) != contentFileExtension || isPublished(id) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if deleteIfExists(path) {
				println(" - deleted file of a " + strings.ToLower(ceType.String()) + " that no longer exists: " + path)
			}
			// otherwise there would be no new file if the markdown file is restored as it was
			removeContentEntityFromCache(ceType, id+markdownFileExtension)
		}
	}
	deleteLeftoverThumbnails(false)
}

func deleteLeftoverThumbnails(drafts bool) {
	for _, ref := range mediaDirsWithoutFile(drafts) {
		dir := mediaDirPath(ref, drafts)
		if deleteThumbnailsWithoutImage(dir) {
			// fails for a dir that is not empty, which is exactly what is needed here
			_ = os.Remove(dir)
		}
	}
}
