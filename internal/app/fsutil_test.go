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
	go watchDirForChanges("media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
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

func TestListingFilesSkipsSubdirs(t *testing.T) {
	newTestSite(t, map[string]string{"media/1.jpg": "", "media/2.txt": "", "media/sub/3.jpg": "", "media/sub.jpg/4.jpg": ""})
	files, err := listFilesByExt("media", ".jpg")
	if err != nil || !slices.Equal(files, []string{"1.jpg"}) {
		t.Errorf("expected only the file in the dir itself, got %v, %v", files, err)
	}
}
