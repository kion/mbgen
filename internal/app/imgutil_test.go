package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/disintegration/imaging"
)

var (
	red  = color.NRGBA{R: 255, A: 255}
	blue = color.NRGBA{B: 255, A: 255}
)

func writeTestImage(t *testing.T, path string, size int, c color.Color, modTime time.Time) {
	t.Helper()
	createDirIfNotExists(filepath.Dir(path))
	if err := imaging.Save(imaging.New(size, size, c), path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func requireImageColor(t *testing.T, path string, c color.NRGBA) {
	t.Helper()
	img, err := imaging.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r, _, b, _ := img.At(img.Bounds().Min.X, img.Bounds().Min.Y).RGBA()
	if (r > b) != (c.R > c.B) {
		t.Errorf("%s shows another image", path)
	}
}

func thumbsTestSite(t *testing.T) appConfig {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost})
	config.useThumbs = true
	config.thumbSizes = []int{10, 20}
	config.thumbThreshold = 0
	return config
}

func TestThumbnailsOfReplacedImage(t *testing.T) {
	created := time.Now().Add(-time.Hour)
	for name, modTime := range map[string]time.Time{
		"newer":                   time.Now(),
		"older than the original": created.Add(-24 * time.Hour),
	} {
		for _, dir := range []string{"deploy/media/post/a/", "deploy/media/shared/"} {
			t.Run(name+" "+dir, func(t *testing.T) {
				config := thumbsTestSite(t)
				writeTestImage(t, dir+"1.jpg", 40, red, created)
				requireErrorsContaining(t, generateSite(config))
				thumbs := []string{dir + "1.jpg_10_thumb.jpg", dir + "1.jpg_20_thumb.jpg"}
				for _, thumb := range thumbs {
					requireImageColor(t, thumb, red)
				}
				writeTestImage(t, dir+"1.jpg", 40, blue, modTime)
				requireErrorsContaining(t, generateSite(config))
				for _, thumb := range thumbs {
					requireImageColor(t, thumb, blue)
				}
				writeTestImage(t, dir+"1.jpg", 15, red, modTime.Add(time.Second))
				requireErrorsContaining(t, generateSite(config))
				for _, thumb := range thumbs {
					requireImageColor(t, thumb, red)
				}
				if img, err := imaging.Open(thumbs[1]); err != nil || img.Bounds().Dx() != 15 {
					t.Errorf("a small image must not be enlarged (%v)", err)
				}
			})
		}
	}
}

func TestThumbnailsAreNotGeneratedAgain(t *testing.T) {
	config := thumbsTestSite(t)
	writeTestImage(t, "deploy/media/post/a/1.PNG", 40, red, time.Now().Add(-time.Hour))
	requireErrorsContaining(t, generateSite(config))
	thumb := "deploy/media/post/a/1.PNG_10_thumb.png"
	info, err := os.Stat(thumb)
	if err != nil {
		t.Fatal(err)
	}
	writeTestImage(t, thumb, 10, blue, info.ModTime())
	requireErrorsContaining(t, generateSite(config))
	requireImageColor(t, thumb, blue)
}

func TestThumbnailsOfDeletedImage(t *testing.T) {
	for _, dir := range []string{"deploy/media/post/a/", "deploy/media/shared/"} {
		t.Run(dir, func(t *testing.T) {
			config := thumbsTestSite(t)
			writeTestImage(t, dir+"1.jpg", 40, red, time.Now())
			writeTestImage(t, dir+"2.jpg", 40, red, time.Now())
			requireErrorsContaining(t, generateSite(config))
			requireFiles(t, []string{dir + "2.jpg_10_thumb.jpg", dir + "2.jpg_20_thumb.jpg"}, true)

			deleteFile(dir + "2.jpg")
			requireErrorsContaining(t, generateSite(config))
			requireFiles(t, []string{dir + "1.jpg", dir + "1.jpg_10_thumb.jpg", dir + "1.jpg_20_thumb.jpg"}, true)
			requireFiles(t, []string{dir + "2.jpg_10_thumb.jpg", dir + "2.jpg_20_thumb.jpg"}, false)
		})
	}
}

func TestThumbnailsAreDeletedWhenDisabled(t *testing.T) {
	config := thumbsTestSite(t)
	writeTestFile(t, "pages/p.md", "Text")
	images := []string{"deploy/media/post/a/1.jpg", "deploy/media/page/p/1.jpg", "deploy/media/shared/1.jpg", "deploy/media/own/1.jpg_10_thumb.jpg"}
	var thumbs []string
	for _, path := range images {
		writeTestImage(t, path, 40, red, time.Now())
		thumbs = append(thumbs, path+"_10_thumb.jpg", path+"_20_thumb.jpg")
	}
	thumbs = thumbs[:6]
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, slices.Concat(images, thumbs), true)

	config.useThumbs = false
	writeTestFile(t, "posts/b.md", badDatePost)
	requireErrorsContaining(t, generateSite(config), "b.md: invalid date")
	// the pages still refer to them
	requireFiles(t, thumbs, true)

	deleteFile("posts/b.md")
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, images, true)
	requireFiles(t, thumbs, false)
}

func requireMediaOfPostA(t *testing.T, withThumbs bool) {
	t.Helper()
	html := readTestFile(t, "deploy/post/a.html")
	addresses := regexp.MustCompile(`/media/[^" ]+`).FindAllString(html, -1)
	if len(addresses) == 0 {
		t.Error("the page must show the image")
	}
	for _, address := range addresses {
		requireFiles(t, []string{"deploy" + address}, true)
	}
	if strings.Contains(html, "_thumb") != withThumbs {
		t.Errorf("expected thumbnails on the page = %v", withThumbs)
	}
}

func TestPagesReferToExistingThumbnails(t *testing.T) {
	for _, dir := range []string{"deploy/media/post/a/", "deploy/media/shared/"} {
		t.Run(dir, func(t *testing.T) {
			config := thumbsTestSite(t)
			writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\n{media:1.jpg}")
			writeTestImage(t, dir+"1.jpg", 40, red, time.Now())
			requireErrorsContaining(t, generateSite(config))
			requireMediaOfPostA(t, true)

			writeTestImage(t, dir+"1.jpg", 5, blue, time.Now().Add(time.Minute))
			// even if the page can't be updated
			writeTestFile(t, "posts/b.md", badDatePost)
			requireErrorsContaining(t, generateSite(config), "b.md: invalid date")
			requireMediaOfPostA(t, true)

			deleteFile("posts/b.md")
			requireErrorsContaining(t, generateSite(config))
			requireMediaOfPostA(t, true)
			requireImageColor(t, dir+"1.jpg_20_thumb.jpg", blue)

			writeTestFile(t, dir+"1.jpg", "not an image")
			requireErrorsContaining(t, generateSite(config))
			requireMediaOfPostA(t, true)
			if readTestFile(t, dir+"1.jpg_20_thumb.jpg") != "not an image" {
				t.Error("the previous image must not be shown anymore")
			}

			config.useThumbs = false
			requireErrorsContaining(t, generateSite(config))
			requireMediaOfPostA(t, false)
		})
	}
}

func TestServedPagesReferToExistingThumbnailsOfSharedImage(t *testing.T) {
	image := "deploy/media/shared/1.jpg"
	config := thumbsTestSite(t)
	resLoader := getResourceLoader(config)
	watch := make(chan watchReloadData, 10)
	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\n{media:1.jpg}")
	writeTestImage(t, image, 40, red, time.Now())
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireErrorsContaining(t, regenerate(config, resLoader))
	requireMediaOfPostA(t, true)

	// some programs replace a file by deleting it first
	deleteFile(image)
	handleMediaDirWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(image), op: dirWatchOpDelete}, config, resLoader, watch)
	writeTestImage(t, image, 5, blue, time.Now())
	config.thumbThreshold = 1
	handleMediaDirWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(image), op: dirWatchOpCreate}, config, resLoader, watch)
	requireMediaOfPostA(t, false)
}

// the user may be deleting the same dir at the moment
func TestDeletingThumbnailThatIsGoneAlready(t *testing.T) {
	newTestSite(t, map[string]string{"media/1.jpg_10_thumb.jpg": "", "media/2.jpg_10_thumb.jpg": ""})
	deleteThumbnails("media", func(thumb thumbnail) bool {
		deleteFile(thumb.path)
		return true
	})
}

func TestFilesNamedLikeThumbnailsAreKept(t *testing.T) {
	config := thumbsTestSite(t)
	files := []string{"deploy/media/post/a/cat_10_thumb.jpg", "deploy/media/post/a/cat_300_thumb.jpg", "deploy/media/post/a/my.jpg_thumb.jpg"}
	for _, path := range files {
		writeTestImage(t, path, 40, red, time.Now())
	}
	requireErrorsContaining(t, generateSite(config))
	config.useThumbs = false
	_cleanup(config)
	requireFiles(t, files, true)
}

func TestThumbnailsOfUnreadableImage(t *testing.T) {
	config := thumbsTestSite(t)
	writeTestFile(t, "deploy/media/post/a/1.jpg", "not an image")
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, []string{"deploy/media/post/a/1.jpg"}, true)
	requireFiles(t, []string{"deploy/media/post/a/1.jpg_10_thumb.jpg"}, false)
}

func resizeTestSite(t *testing.T) appConfig {
	config := newTestSite(t, map[string]string{"posts/a.md": cleanUpTestPost, "pages/p.md": "Text"})
	config.resizeOrigImages = true
	config.maxImgSize = 30
	config.useThumbs = true
	config.thumbSizes = []int{10}
	config.thumbThreshold = 0
	return config
}

func requireImageSize(t *testing.T, path string, width int, height int) {
	t.Helper()
	img, err := imaging.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size != image.Pt(width, height) {
		t.Errorf("%s: expected %dx%d, got %v", path, width, height, size)
	}
}

func TestLargeImagesAreResizedWhenGenerating(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("resizeOrigImages=%v", enabled), func(t *testing.T) {
			config := resizeTestSite(t)
			config.resizeOrigImages = enabled
			created := time.Now().Add(-time.Hour)
			large := []string{"deploy/media/post/a/1.jpg", "deploy/media/page/p/1.png", "deploy/media/shared/1.jpg"}
			for _, path := range large {
				writeTestImage(t, path, 40, red, created)
			}
			writeTestImage(t, "deploy/media/post/a/2.jpg", 30, red, created)
			writeTestFile(t, "drafts/posts/d.md", "Text")
			writeTestImage(t, "drafts/media/post/d/1.jpg", 40, red, created)
			if errs := generateSite(config); len(errs) > 0 {
				t.Fatal(errs)
			}
			requireImageSize(t, "drafts/media/post/d/1.jpg", 40, 40)
			expected := 40
			if enabled {
				expected = 30
			}
			for _, path := range large {
				requireImageSize(t, path, expected, expected)
				if (thumbnail{image: path, path: path + "_10_thumb" + filepath.Ext(path)}).isOutdated() {
					t.Errorf("%s: the thumbnail must be up to date", path)
				}
			}
			if info, err := os.Stat("deploy/media/post/a/2.jpg"); err != nil || !info.ModTime().Equal(created) {
				t.Error("an image that is small enough must not be touched")
			}
		})
	}
}

func TestLargeImagesAreResizedWhenTheServerStarts(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("resizeOrigImages=%v", enabled), func(t *testing.T) {
			config := resizeTestSite(t)
			config.resizeOrigImages = enabled
			created := time.Now().Add(-time.Hour)
			large := []string{"deploy/media/post/a/1.jpg", "deploy/media/page/p/1.png", "deploy/media/shared/1.jpg", "drafts/media/post/d/1.jpg"}
			for _, path := range large {
				writeTestImage(t, path, 40, red, created)
			}
			writeTestFile(t, "drafts/posts/d.md", "Text {media}")
			writeTestFile(t, "deploy/media/post/a/broken.jpg", "no image")
			initServedSite(config, getResourceLoader(config))
			requireErrorsContaining(t, currentContentErrors())
			expected := 40
			if enabled {
				expected = 30
			}
			for _, path := range large {
				requireImageSize(t, path, expected, expected)
				if (thumbnail{image: path, path: path + "_10_thumb" + filepath.Ext(path)}).isOutdated() {
					t.Errorf("%s: the thumbnail must be up to date", path)
				}
			}
		})
	}
}

func TestLargeImagesAreResizedWhileWatching(t *testing.T) {
	for _, dir := range []string{"post/a", "post/gone", "page/p", "page/gone", "shared"} {
		t.Run(dir, func(t *testing.T) {
			config := resizeTestSite(t)
			path := "deploy/media/" + dir + "/1.jpg"
			writeTestImage(t, path, 40, red, time.Now())
			handleMediaDirWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(path), op: dirWatchOpCreate},
				config, getResourceLoader(config), make(chan watchReloadData, 5))
			requireImageSize(t, path, 30, 30)
			requireImageSize(t, path+"_10_thumb.jpg", 10, 10)
		})
	}
}

func TestDeletedImageIsNotResized(t *testing.T) {
	for _, dir := range []string{"post/a", "post/gone", "shared"} {
		t.Run(dir, func(t *testing.T) {
			config := resizeTestSite(t)
			output := captureOutput(t, func() {
				handleMediaDirWatchEvent(dirWatchEvent{filePath: filepath.FromSlash("deploy/media/" + dir + "/1.jpg"), op: dirWatchOpDelete},
					config, getResourceLoader(config), make(chan watchReloadData, 5))
			})
			if !strings.Contains(output, "media file deleted") || strings.Contains(output, "error") {
				t.Errorf("unexpected output: %s", output)
			}
		})
	}
}

// cameras save a photo the way the sensor was held, along with a note on how to turn it
func writeRotatedPhoto(t *testing.T, path string) {
	t.Helper()
	var photo bytes.Buffer
	if err := imaging.Encode(&photo, imaging.New(40, 20, red), imaging.JPEG); err != nil {
		t.Fatal(err)
	}
	rotated90 := "\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	writeTestFile(t, path, photo.String()[:2]+rotated90+photo.String()[2:])
}

func TestRotatedPhotoIsResized(t *testing.T) {
	config := resizeTestSite(t)
	path := "deploy/media/post/a/1.jpg"
	writeRotatedPhoto(t, path)
	if !processOriginalMediaFile(path, config, false) {
		t.Fatal("expected the photo to be resized")
	}
	requireImageSize(t, path, 15, 30)
}

func TestThumbnailOfRotatedPhoto(t *testing.T) {
	config := thumbsTestSite(t)
	path := "deploy/media/post/a/1.jpg"
	writeRotatedPhoto(t, path)
	processImgThumbnails(filepath.Dir(path), config)
	requireImageSize(t, path+"_10_thumb.jpg", 5, 10)
	requireImageSize(t, path+"_20_thumb.jpg", 10, 20)
}
