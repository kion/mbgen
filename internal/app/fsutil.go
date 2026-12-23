package app

import (
	"bytes"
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

func deleteFile(filePath string) {
	err := os.Remove(filePath)
	check(err)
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
	changed := true
	if fileExists(outputFilePath) {
		existingData, err := os.ReadFile(outputFilePath)
		check(err)
		if bytes.Equal(existingData, data) {
			changed = false
		}
	}
	if changed {
		writeDataToFile(outputFilePath, data)
	}
	return changed
}

func getFileSizeInMb(filePath string) (float64, error) {
	imgFileInfo, err := os.Stat(filePath)
	if err != nil {
		return 0, err
	}
	fileSizeInMb := float64(imgFileInfo.Size()) / 1000 / 1000
	return fileSizeInMb, nil
}

func watchDirForChanges(dir string, fileExt []string, recursive bool, handler dirWatchHandler) {
	createDirIfNotExists(dir)

	watcher, err := fsnotify.NewWatcher()
	check(err)

	defer func(watcher *fsnotify.Watcher) {
		err := watcher.Close()
		check(err)
	}(watcher)

	var watchDir func(string)
	watchDir = func(currentDir string) {
		err := watcher.Add(currentDir)
		if os.IsNotExist(err) {
			// a new dir may be gone by now
			return
		}
		check(err)
		if recursive {
			for _, entry := range readDirIfExists(currentDir) {
				if entry.IsDir() {
					watchDir(filepath.Join(currentDir, entry.Name()))
				}
			}
		}
	}

	// What happened to these files only turns out a moment later:
	// moving a file away is reported the same way as the first half of renaming it or of saving it with some editors,
	// and an image is reported as soon as the first part of it is written.
	type unsettledFile struct {
		op    dirWatchOp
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
	settle := func(filePath string, op dirWatchOp) {
		if file, ok := unsettledFiles[filePath]; ok && op == dirWatchOpUpdate {
			op = file.op
		}
		forget(filePath)
		unsettledFiles[filePath] = unsettledFile{op, time.AfterFunc(fileSettleDelay, func() { settledFiles <- filePath })}
	}

	go func() {
		if recursive {
			println(" - watching dir for changes (recursive): " + dir + "\n")
		} else {
			println(" - watching dir for changes: " + dir + "\n")
		}
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				fName := filepath.Base(event.Name)
				fExt := strings.ToLower(filepath.Ext(fName))
				fileMatch := slices.Contains(fileExt, fExt) && thumbImgFileNameRegexp.FindStringSubmatch(fName) == nil
				if recursive || fileMatch {
					filePath := event.Name
					isDir := !fileMatch && dirExists(filePath)
					if !fileMatch && !isDir {
						// skip irrelevant files
						continue
					}
					var op dirWatchOp
					var originalFilePath *string
					switch {
					case event.Op&fsnotify.Create == fsnotify.Create:
						renamedFilePath := reflect.ValueOf(&event).Elem().FieldByName("renamedFrom").String()
						movedFromAnotherDir := filepath.Dir(renamedFilePath) != filepath.Dir(filePath)
						// many editors save by writing a temp file and giving it the name of the original one,
						// which must not be taken for a renamed content file
						if movedFromAnotherDir || !slices.Contains(fileExt, strings.ToLower(filepath.Ext(renamedFilePath))) {
							op = dirWatchOpCreate
						} else {
							originalFilePath = &renamedFilePath
							op = dirWatchOpRename
							forget(renamedFilePath)
						}
					case event.Op&fsnotify.Write == fsnotify.Write:
						op = dirWatchOpUpdate
					case event.Op&fsnotify.Remove == fsnotify.Remove:
						forget(filePath)
						op = dirWatchOpDelete
					case event.Op&fsnotify.Rename == fsnotify.Rename:
						// unless moved away, a subsequent `create` event with a `renamedFrom` value will be triggered
						if fileMatch {
							settle(filePath, dirWatchOpDelete)
						}
						continue
					default:
						// skip irrelevant events
						continue
					}
					isMedia := slices.Contains(imageFileExtensions, fExt) || slices.Contains(videoFileExtensions, fExt)
					if fileMatch && isMedia && (op == dirWatchOpCreate || op == dirWatchOpUpdate) {
						settle(filePath, op)
					} else if fileMatch {
						handler(dirWatchEvent{filePath: filePath, originalFilePath: originalFilePath, op: op})
					} else if recursive && isDir && (op == dirWatchOpCreate || op == dirWatchOpRename) {
						watchDir(filePath)
					}
				}
			case filePath := <-settledFiles:
				file, ok := unsettledFiles[filePath]
				delete(unsettledFiles, filePath)
				if ok && fileExists(filePath) != (file.op == dirWatchOpDelete) {
					handler(dirWatchEvent{filePath: filePath, op: file.op})
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				println(" - error while watching dir for changes:", err)
			}
		}
	}()

	watchDir(dir)

	<-make(chan bool)
}
