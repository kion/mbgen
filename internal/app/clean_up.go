package app

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// What is left of pages and posts that no longer exist.
// Files made by mbgen are deleted, since they can always be generated again.
// Media files are the user's, and only deleted on request:
// the page or post may come back, e.g. when switching between branches in Git.

const noLeftoverMediaMessage = "there are no such files anymore, or the post / page is back"

type leftoverMedia struct {
	Type string `json:"type"`
	Id   string `json:"id"`
	Dir  string `json:"dir"`
}

type leftoverFile struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Uri        string `json:"uri"`
	PreviewUri string `json:"previewUri"`
}

func listLeftoverMedia() []leftoverMedia {
	var leftovers []leftoverMedia
	for _, ref := range mediaDirsWithoutContent() {
		dir := contentMediaDirPath(ref.ceType, ref.id)
		if len(ownFiles(dir)) > 0 {
			leftovers = append(leftovers, leftoverMedia{
				Type: strings.ToLower(ref.ceType.String()),
				Id:   ref.id,
				Dir:  filepath.ToSlash(dir),
			})
		}
	}
	return leftovers
}

func leftoverMediaErrors() []string {
	var errs []string
	for _, leftover := range listLeftoverMedia() {
		mdFilePath := markdownDirName(contentEntityTypeFromString(leftover.Type)) + "/" + leftover.Id + markdownFileExtension
		errs = append(errs, leftover.Dir+": orphaned media files ("+mdFilePath+" doesn't exist): "+
			"clean them up by running `mbgen "+commandCleanup.command+" "+commandCleanupTargetMedia+"` (deletes all orphaned media files), or move them")
	}
	return errs
}

// listLeftoverMediaFiles includes files without a preview:
// they are deleted along with the rest, so the user has to know about them.
func listLeftoverMediaFiles(ceType string, id string, config appConfig) []leftoverFile {
	var files []leftoverFile
	for _, leftover := range listLeftoverMedia() {
		if leftover.Type != ceType || leftover.Id != id {
			continue
		}
		for _, name := range ownFiles(filepath.FromSlash(leftover.Dir)) {
			file := leftoverFile{Name: name, Kind: "other"}
			uri := "/" + mediaDirName + "/" + ceType + "/" + id + "/" + name
			previewUri := uri
			if m := buildMediaItem(name, ceType+"/"+id, filepath.Join(ceType, id), config); m != nil {
				file.Kind = "image"
				if m.Type.Video() {
					file.Kind = "video"
				}
				previewUri = getSmallestThumbnailOrOriginal(*m)
			}
			file.Uri = (&url.URL{Path: uri}).EscapedPath()
			file.PreviewUri = (&url.URL{Path: previewUri}).EscapedPath()
			files = append(files, file)
		}
	}
	return files
}

// deleteLeftoverMedia checks again, because the page or post may be back by now.
func deleteLeftoverMedia(ceType string, id string) bool {
	for _, leftover := range listLeftoverMedia() {
		if leftover.Type == ceType && leftover.Id == id {
			sprintln(" - deleting orphaned media dir: " + leftover.Dir)
			return deleteIfExists(filepath.FromSlash(leftover.Dir))
		}
	}
	return false
}

func mediaDirsWithoutContent() []contentRef {
	var refs []contentRef
	for _, ceType := range []contentEntityType{Page, Post} {
		isContent := contentFileCheck(ceType)
		for _, entry := range readDirIfExists(contentMediaDirPath(ceType, "")) {
			if entry.IsDir() && !isContent(entry.Name()) {
				refs = append(refs, contentRef{ceType, entry.Name()})
			}
		}
	}
	return refs
}

// ownFiles are relative to the dir, and include the ones in sub-dirs.
func ownFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && imageOfThumbnail(entry.Name()) == "" {
			if name, err := filepath.Rel(dir, path); err == nil {
				files = append(files, filepath.ToSlash(name))
			}
		}
		return nil
	})
	return files
}

func deleteGeneratedLeftovers() {
	for _, ceType := range []contentEntityType{Page, Post} {
		isContent := contentFileCheck(ceType)
		dir := filepath.Join(deployDirName, strings.ToLower(ceType.String()))
		for _, entry := range readDirIfExists(dir) {
			id := contentIdOf(entry.Name())
			if entry.IsDir() || filepath.Ext(entry.Name()) != contentFileExtension || isContent(id) {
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
	for _, ref := range mediaDirsWithoutContent() {
		dir := contentMediaDirPath(ref.ceType, ref.id)
		if deleteThumbnailsWithoutImage(dir) {
			// fails for a dir that is not empty, which is exactly what is needed here
			_ = os.Remove(dir)
		}
	}
}
