package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// fileChanges are all or nothing: if one fails, the ones before it can be undone.
// Errors are returned, since a program that ends halfway couldn't undo anything.
type fileChanges struct {
	undo []func() error
}

func (c *fileChanges) move(from string, to string) error {
	// a folder can't be moved to where another one is, not even an empty one
	if dirExists(to) && !hasFiles(to) {
		if err := os.RemoveAll(to); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(to); err == nil {
		return errors.New(filepath.ToSlash(to) + " already exists")
	}
	if err := os.MkdirAll(filepath.Dir(to), os.ModePerm); err != nil {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	// before the check, as the file has already been moved
	c.undo = append(c.undo, func() error { return os.Rename(to, from) })
	if !pathExists(to) {
		return fmt.Errorf("%s is a relative link, which would lead nowhere from %s", filepath.ToSlash(from), filepath.ToSlash(filepath.Dir(to)))
	}
	return nil
}

func (c *fileChanges) write(path string, data []byte) error {
	oldData, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// before writing, as it may fail in the middle of the file
	c.undo = append(c.undo, func() error {
		if data, err := os.ReadFile(path); err == nil && bytes.Equal(data, oldData) {
			return nil
		}
		return os.WriteFile(path, oldData, 0o644)
	})
	return os.WriteFile(path, data, 0o644)
}

func (c *fileChanges) rollback() error {
	var errs []error
	for _, undo := range slices.Backward(c.undo) {
		errs = append(errs, undo())
	}
	c.undo = nil
	return errors.Join(errs...)
}

func listFilesByExt(dir string, extensions ...string) ([]string, error) {
	var files []string
	extSet := make(map[string]bool)
	for _, v := range extensions {
		extSet[v] = true
	}
	err := filepath.Walk(dir, func(path string, f os.FileInfo, _ error) error {
		if f != nil && f.IsDir() && path != dir {
			// only the names are returned, so files in there would not be found
			return filepath.SkipDir
		}
		// there is no info on files that are gone by now
		if f != nil && !f.IsDir() && extSet[strings.ToLower(filepath.Ext(path))] {
			files = append(files, f.Name())
		}
		return nil
	})
	return files, err
}

func copyDir(scrDir, dst string) {
	entries, err := os.ReadDir(scrDir)
	check(err)
	for _, entry := range entries {
		sourcePath := filepath.Join(scrDir, entry.Name())
		destPath := filepath.Join(dst, entry.Name())

		fileInfo, err := os.Stat(sourcePath)
		check(err)

		switch fileInfo.Mode() & os.ModeType {
		case os.ModeDir:
			createDirIfNotExists(destPath)
			copyDir(sourcePath, destPath)
		case os.ModeSymlink:
			copySymLink(sourcePath, destPath)
		default:
			copyFile(sourcePath, destPath)
		}

		fInfo, err := entry.Info()
		check(err)

		isSymlink := fInfo.Mode()&os.ModeSymlink != 0
		if !isSymlink {
			err := os.Chmod(destPath, fInfo.Mode())
			check(err)
		}
	}
}

func copyFile(srcFile, dstFile string) {
	out, err := os.Create(dstFile)
	check(err)
	defer closeFile(out)

	in, err := os.Open(srcFile)
	check(err)
	defer closeFile(in)

	_, err = io.Copy(out, in)
	check(err)
}

func renameFile(srcFile, dstFile string) {
	err := os.Rename(srcFile, dstFile)
	check(err)
}

func pathExists(path string) bool {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return false
	}
	return true
}

func fileExists(path string) bool {
	if file, err := os.Stat(path); err != nil || file.IsDir() {
		return false
	}
	return true
}

func dirExists(path string) bool {
	if dir, err := os.Stat(path); err != nil || !dir.IsDir() {
		return false
	}
	return true
}

func readDirIfExists(dir string) []os.DirEntry {
	if !dirExists(dir) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	check(err)
	return entries
}

func listMarkdownFiles(dir string) []os.FileInfo {
	var files []os.FileInfo
	for _, entry := range readDirIfExists(dir) {
		if entry.IsDir() || !isMarkdownFileName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			// editors replace files on save, so it may be gone by now
			continue
		}
		check(err)
		files = append(files, info)
	}
	return files
}

// isMarkdownFileName excludes the files that editors and operating systems keep next to the original one
// (e.g. `post.md~`, `.post.md.swp`, `.#post.md`, `._post.md`): these must never be published.
func isMarkdownFileName(fileName string) bool {
	return !strings.HasPrefix(fileName, ".") && strings.EqualFold(filepath.Ext(fileName), markdownFileExtension)
}

func readMarkdownFile(dir string, fileName string) (content []byte, ok bool) {
	content, err := os.ReadFile(filepath.Join(dir, fileName))
	if os.IsNotExist(err) {
		return nil, false
	}
	check(err)
	return content, true
}

func createDirIfNotExists(dir string) {
	if !fileExists(dir) {
		createDir(dir)
	}
}

func createDir(dir string) {
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		panic(fmt.Errorf("failed to create directory: '%s', error: '%s'", dir, err.Error()))
	}
}

func recreateDir(dir string) {
	deleteIfExists(dir)
	createDir(dir)
}

// deleteFile accepts that the file is gone already: another command may be running at the same time.
func deleteFile(filePath string) {
	err := os.Remove(filePath)
	if !os.IsNotExist(err) {
		check(err)
	}
}

func deleteIfExists(path string) bool {
	if pathExists(path) {
		err := os.RemoveAll(path)
		check(err)
		return true
	}
	return false
}

func copySymLink(source, dest string) {
	link, err := os.Readlink(source)
	check(err)
	err = os.Symlink(link, dest)
	check(err)
}

func closeFile(file io.Closer) {
	err := file.Close()
	check(err)
}

func readDataFromFile(filePath string) []byte {
	content, err := os.ReadFile(filePath)
	check(err)
	return content
}

func writeDataToFile(outputFilePath string, data []byte) {
	outputFile, err := os.Create(outputFilePath)
	check(err)
	_, err = outputFile.Write(data)
	check(err)
	err = outputFile.Close()
	check(err)
}

func writeDataToFileIfChanged(outputFilePath string, data []byte) bool {
	existingData, err := os.ReadFile(outputFilePath)
	if err == nil && bytes.Equal(existingData, data) {
		return false
	}
	if !os.IsNotExist(err) {
		check(err)
	}
	// another command may have deleted the dir by now
	createDirIfNotExists(filepath.Dir(outputFilePath))
	writeDataToFile(outputFilePath, data)
	return true
}

func getFileSizeInMb(filePath string) (float64, error) {
	imgFileInfo, err := os.Stat(filePath)
	if err != nil {
		return 0, err
	}
	fileSizeInMb := float64(imgFileInfo.Size()) / 1000 / 1000
	return fileSizeInMb, nil
}

func isInDir(path string, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(os.PathSeparator))
}

// watchDirForChanges reports a dir that was moved, copied or renamed as one change, however many files are in it.
func watchDirForChanges(ctx context.Context, dir string, fileExt []string, recursive bool, handler dirWatchHandler) {
	createDirIfNotExists(dir)

	watcher, err := fsnotify.NewWatcher()
	check(err)

	defer func(watcher *fsnotify.Watcher) {
		err := watcher.Close()
		check(err)
	}(watcher)

	isWatchedFile := func(filePath string) bool {
		fileName := filepath.Base(filePath)
		return slices.Contains(fileExt, strings.ToLower(filepath.Ext(fileName))) && !thumbImgFileNameRegexp.MatchString(fileName)
	}
	hasWatchedFiles := func(currentDir string) bool {
		found := false
		_ = filepath.WalkDir(currentDir, func(path string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && isWatchedFile(path) {
				found = true
				return filepath.SkipAll
			}
			return nil
		})
		return found
	}

	watchedDirs := make(map[string]bool)
	var watchDir func(string)
	watchDir = func(currentDir string) {
		err := watcher.Add(currentDir)
		if os.IsNotExist(err) {
			// a new dir may be gone by now
			return
		}
		check(err)
		watchedDirs[currentDir] = true
		if recursive {
			for _, entry := range readDirIfExists(currentDir) {
				if entry.IsDir() {
					watchDir(filepath.Join(currentDir, entry.Name()))
				}
			}
		}
	}
	// a dir that was moved away would still be watched, under its old name
	unwatchDir := func(goneDir string) {
		for path := range watchedDirs {
			if isInDir(path, goneDir) {
				_ = watcher.Remove(path)
				delete(watchedDirs, path)
			}
		}
	}

	// What happened to these files only turns out a moment later:
	// moving a file away is reported the same way as the first half of renaming it or of saving it with some editors,
	// and an image is reported as soon as the first part of it is written.
	type unsettledFile struct {
		event dirWatchEvent
		timer *time.Timer
	}
	unsettledFiles := make(map[string]unsettledFile)
	settledFiles := make(chan string)
	forget := func(filePath string) {
		if file, ok := unsettledFiles[filePath]; ok {
			file.timer.Stop()
			delete(unsettledFiles, filePath)
		}
	}
	settle := func(event dirWatchEvent) {
		if file, ok := unsettledFiles[event.filePath]; ok {
			if event.op == dirWatchOpUpdate {
				event.op = file.event.op
			} else if event.isDir && event.op == dirWatchOpCreate && file.event.op != dirWatchOpCreate {
				event.op = dirWatchOpRename
			}
			if event.originalFilePath == nil {
				event.originalFilePath = file.event.originalFilePath
			}
		}
		forget(event.filePath)
		unsettledFiles[event.filePath] = unsettledFile{event, time.AfterFunc(fileSettleDelay, func() {
			select {
			case settledFiles <- event.filePath:
			case <-ctx.Done():
			}
		})}
	}
	unsettledDirOf := func(filePath string) (event dirWatchEvent, ok bool) {
		for parent := filepath.Dir(filePath); isInDir(parent, dir); parent = filepath.Dir(parent) {
			if file, found := unsettledFiles[parent]; found && file.event.isDir {
				return file.event, true
			}
		}
		return dirWatchEvent{}, false
	}

	handleDirEvent := func(dirPath string, renamedFrom string, event fsnotify.Event) {
		if dirExists(dirPath) {
			if event.Op&(fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
				return
			}
			change := dirWatchEvent{filePath: dirPath, op: dirWatchOpCreate, isDir: true}
			if renamedFrom != "" {
				forget(renamedFrom)
				change.op, change.originalFilePath = dirWatchOpRename, &renamedFrom
			} else if event.Op&fsnotify.Rename == fsnotify.Rename && watchedDirs[dirPath] {
				// there was another one until now, and its files are gone
				change.op = dirWatchOpRename
			}
			watchDir(dirPath)
			settle(change)
		} else if watchedDirs[dirPath] {
			unwatchDir(dirPath)
			// a dir can only be deleted once it's empty, so its files were reported already
			if event.Op&fsnotify.Rename == fsnotify.Rename {
				settle(dirWatchEvent{filePath: dirPath, op: dirWatchOpDelete, isDir: true})
			}
		}
	}

	handleFileEvent := func(filePath string, renamedFrom string, event fsnotify.Event) {
		var op dirWatchOp
		var originalFilePath *string
		switch {
		case event.Op&fsnotify.Create == fsnotify.Create:
			movedFromAnotherDir := filepath.Dir(renamedFrom) != filepath.Dir(filePath)
			// many editors save by writing a temp file and giving it the name of the original one,
			// which must not be taken for a renamed content file
			if movedFromAnotherDir || !slices.Contains(fileExt, strings.ToLower(filepath.Ext(renamedFrom))) {
				op = dirWatchOpCreate
			} else {
				originalFilePath = &renamedFrom
				op = dirWatchOpRename
				forget(renamedFrom)
			}
		case event.Op&fsnotify.Write == fsnotify.Write:
			op = dirWatchOpUpdate
		case event.Op&fsnotify.Remove == fsnotify.Remove:
			forget(filePath)
			op = dirWatchOpDelete
		case event.Op&fsnotify.Rename == fsnotify.Rename:
			// unless moved away, a subsequent `create` event with a `renamedFrom` value will be triggered
			settle(dirWatchEvent{filePath: filePath, op: dirWatchOpDelete})
			return
		default:
			// skip irrelevant events
			return
		}
		change := dirWatchEvent{filePath: filePath, originalFilePath: originalFilePath, op: op}
		isMedia := !strings.EqualFold(filepath.Ext(filePath), markdownFileExtension)
		if isMedia && (op == dirWatchOpCreate || op == dirWatchOpUpdate) {
			settle(change)
		} else {
			handler(change)
		}
	}

	if recursive {
		println(" - watching dir for changes (recursive): " + dir + "\n")
	} else {
		println(" - watching dir for changes: " + dir + "\n")
	}
	// Git deletes a dir along with the last file in it, and it may come back later
	check(watcher.Add(filepath.Dir(dir)))
	watchDir(dir)

	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			path := filepath.Clean(event.Name)
			if !isInDir(path, dir) {
				continue
			}
			if change, ok := unsettledDirOf(path); ok {
				change.op = dirWatchOpUpdate
				settle(change)
				continue
			}
			renamedFrom := reflect.ValueOf(&event).Elem().FieldByName("renamedFrom").String()
			if isWatchedFile(path) && !watchedDirs[path] {
				handleFileEvent(path, renamedFrom, event)
			} else if recursive || path == dir {
				handleDirEvent(path, renamedFrom, event)
			}
		case path := <-settledFiles:
			file, ok := unsettledFiles[path]
			delete(unsettledFiles, path)
			if !ok {
				continue
			}
			if !file.event.isDir {
				if fileExists(path) != (file.event.op == dirWatchOpDelete) {
					handler(file.event)
				}
				continue
			}
			if dirExists(path) {
				// what was added to it in the meantime may not be watched yet
				watchDir(path)
			}
			if file.event.op != dirWatchOpCreate || hasWatchedFiles(path) {
				handler(file.event)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			println(" - error while watching dir for changes:", err)
		}
	}
}
