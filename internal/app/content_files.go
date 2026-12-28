package app

import (
	"io/fs"
	"path/filepath"
	"strings"
)

func markdownDirName(ceType contentEntityType) string {
	if ceType == Page {
		return markdownPagesDirName
	}
	return markdownPostsDirName
}

func markdownDirPath(ceType contentEntityType, draft bool) string {
	if draft {
		return filepath.Join(draftsDirName, markdownDirName(ceType))
	}
	return markdownDirName(ceType)
}

// markdownFilePath is the usual path if there is no such file, and the real one if its extension is e.g. `.MD`.
func markdownFilePath(ref contentRef, draft bool) string {
	dir := markdownDirPath(ref.ceType, draft)
	filePath := filepath.Join(dir, ref.id+markdownFileExtension)
	if !fileExists(filePath) {
		for _, entry := range readDirIfExists(dir) {
			if isMarkdownFileName(entry.Name()) && contentIdOf(entry.Name()) == ref.id {
				return filepath.Join(dir, entry.Name())
			}
		}
	}
	return filePath
}

func contentFileExists(ref contentRef, draft bool) bool {
	return contentFileCheck(ref.ceType, draft)(ref.id)
}

// contentFileCheck reads the dir only once, which matters when checking many files.
func contentFileCheck(ceType contentEntityType, draft bool) func(id string) bool {
	ids := make(map[string]bool)
	for _, file := range listMarkdownFiles(markdownDirPath(ceType, draft)) {
		ids[contentIdOf(file.Name())] = true
	}
	return func(id string) bool {
		// some file systems find a file with a different spelling as well
		return ids[id] || fileExists(filepath.Join(markdownDirPath(ceType, draft), id+markdownFileExtension))
	}
}

func deployedPagePath(ref contentRef) string {
	return filepath.Join(deployDirName, strings.ToLower(ref.ceType.String()), ref.id+contentFileExtension)
}

func mediaDirPath(ref contentRef, draft bool) string {
	parentDir := deployDirName
	if draft {
		parentDir = draftsDirName
	}
	return filepath.Join(parentDir, mediaDirName, strings.ToLower(ref.ceType.String()), ref.id)
}

func sharedMediaPath() string {
	return filepath.Join(deployDirName, mediaDirName, sharedMediaDirName)
}

// mediaDirs are all the dirs that mbgen takes media files from, whether or not the page or post still exists.
func mediaDirs(drafts bool) []string {
	var dirs []string
	for _, ceType := range []contentEntityType{Page, Post} {
		parentDir := mediaDirPath(contentRef{ceType, ""}, drafts)
		for _, entry := range readDirIfExists(parentDir) {
			if entry.IsDir() {
				dirs = append(dirs, filepath.Join(parentDir, entry.Name()))
			}
		}
	}
	if !drafts && dirExists(sharedMediaPath()) {
		dirs = append(dirs, sharedMediaPath())
	}
	return dirs
}

// usedMediaDirPath prefers the published files, as the server does:
// while files are being moved by hand, there may be some in both `deploy/media/` and `drafts/media/`.
func usedMediaDirPath(ref contentRef) string {
	if !hasFiles(mediaDirPath(ref, false)) && hasFiles(mediaDirPath(ref, true)) {
		return mediaDirPath(ref, true)
	}
	return mediaDirPath(ref, false)
}

// contentOfMediaDir returns false for any other dir: these are the user's, and mbgen doesn't use them.
func contentOfMediaDir(dir string) (contentRef, bool) {
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, draft := range []bool{false, true} {
			if filepath.Dir(dir) == mediaDirPath(contentRef{ceType, ""}, draft) {
				return contentRef{ceType, filepath.Base(dir)}, true
			}
		}
	}
	return contentRef{}, false
}

func hasFiles(dir string) bool {
	return len(ownFiles(dir)) > 0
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
