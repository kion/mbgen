package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestListingFilesOfDirThatIsGone(t *testing.T) {
	newTestSite(t, nil)
	if files, err := listFilesByExt("gone", ".jpg"); err != nil || len(files) > 0 {
		t.Errorf("expected no files and no error, got %v, %v", files, err)
	}
}

func TestWatchingShortLivedFilesAndDirs(t *testing.T) {
	newTestSite(t, map[string]string{"media/a/1.jpg": ""})
	events := make(chan dirWatchEvent, 100)
	go watchDirForChanges(t.Context(), "media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	time.Sleep(100 * time.Millisecond)

	for range 50 {
		createDir("media/b")
		deleteIfExists("media/b")
	}
	writeTestFile(t, "media/a/2.jpg", "")
	deleteFile("media/a/2.jpg")
	writeTestFile(t, "media/a/3.jpg", "")

	received := make(map[string]dirWatchOp)
	for waiting := true; waiting; {
		select {
		case event := <-events:
			received[filepath.Base(event.filePath)] = event.op
		case <-time.After(500 * time.Millisecond):
			waiting = false
		}
	}
	if len(received) != 2 || received["2.jpg"] != dirWatchOpDelete || received["3.jpg"] != dirWatchOpCreate {
		t.Errorf("unexpected events: %v", received)
	}
}

func TestWatchingDirsThatAreReplaced(t *testing.T) {
	newTestSite(t, map[string]string{"media/a/1.jpg": "", "media/b/1.jpg": "", "media/c/sub/1.jpg": "", "media/c/2.jpg": "", "outside/x": ""})
	events := make(chan dirWatchEvent, 100)
	go watchDirForChanges(t.Context(), "media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	time.Sleep(100 * time.Millisecond)

	for _, step := range []struct {
		name     string
		change   func()
		expected []dirWatchEvent
	}{
		{"by an empty one", func() { renameFile("media/a", "outside/a"); createDir("media/a") }, []dirWatchEvent{{filePath: "media/a", op: dirWatchOpRename, isDir: true}}},
		{"renamed twice", func() {
			renameFile("media/b", "media/b2")
			time.Sleep(fileSettleDelay / 4)
			renameFile("media/b2", "outside/b")
		}, []dirWatchEvent{{filePath: "media/b2", op: dirWatchOpDelete, isDir: true}}},
		{"moved out", func() { renameFile("media/c", "outside/c") }, []dirWatchEvent{{filePath: "media/c", op: dirWatchOpDelete, isDir: true}}},
		{"changed outside", func() { deleteFile("outside/c/2.jpg"); deleteFile("outside/c/sub/1.jpg") }, nil},
	} {
		step.change()
		var received []dirWatchEvent
		for waiting := true; waiting; {
			select {
			case event := <-events:
				if step.name == "renamed twice" && (event.originalFilePath == nil || filepath.ToSlash(*event.originalFilePath) != "media/b") {
					t.Errorf("%s: the files with the first name are gone as well, got %+v", step.name, event)
				}
				event.originalFilePath = nil
				event.filePath = filepath.ToSlash(event.filePath)
				received = append(received, event)
			case <-time.After(400 * time.Millisecond):
				waiting = false
			}
		}
		if !slices.Equal(received, step.expected) {
			t.Errorf("%s: expected %+v, got %+v", step.name, step.expected, received)
		}
	}
}

func TestListingFilesSkipsSubdirs(t *testing.T) {
	newTestSite(t, map[string]string{"media/1.jpg": "", "media/2.txt": "", "media/sub/3.jpg": "", "media/sub.jpg/4.jpg": ""})
	files, err := listFilesByExt("media", ".jpg")
	if err != nil || !slices.Equal(files, []string{"1.jpg"}) {
		t.Errorf("expected only the file in the dir itself, got %v, %v", files, err)
	}
}

func TestDirsInNewDirsAreWatched(t *testing.T) {
	newTestSite(t, nil)
	events := make(chan dirWatchEvent, 100)
	go watchDirForChanges(t.Context(), "media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	for _, dir := range []string{"media", "media/post", "media/post/a"} {
		createDirIfNotExists(dir)
		time.Sleep(fileSettleDelay / 4)
	}
	time.Sleep(2 * fileSettleDelay)
	writeTestFile(t, "media/post/a/1.jpg", "")
	select {
	case event := <-events:
		if event.op != dirWatchOpCreate || filepath.ToSlash(event.filePath) != "media/post/a/1.jpg" {
			t.Errorf("unexpected event: %+v", event)
		}
	case <-time.After(time.Second):
		t.Error("the image must be noticed")
	}
}
