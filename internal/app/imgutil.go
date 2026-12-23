package app

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/disintegration/imaging"
)

type thumbnail struct {
	path  string
	image string
	size  int
}

// imageOfThumbnail is empty for files that only have a similar name: these belong to the user.
func imageOfThumbnail(fileName string) string {
	if m := thumbImgFileNameRegexp.FindStringSubmatch(fileName); m != nil {
		return m[1]
	}
	return ""
}

func listThumbnails(mediaDirPath string) []thumbnail {
	var thumbnails []thumbnail
	for _, entry := range readDirIfExists(mediaDirPath) {
		m := thumbImgFileNameRegexp.FindStringSubmatch(entry.Name())
		if m == nil || entry.IsDir() {
			continue
		}
		size, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		thumbnails = append(thumbnails, thumbnail{
			path:  filepath.Join(mediaDirPath, entry.Name()),
			image: filepath.Join(mediaDirPath, m[1]),
			size:  size,
		})
	}
	return thumbnails
}

func deleteThumbnails(mediaDirPath string, unneeded func(thumb thumbnail) bool) bool {
	deleted := false
	for _, thumb := range listThumbnails(mediaDirPath) {
		if unneeded(thumb) {
			err := os.Remove(thumb.path)
			if os.IsNotExist(err) {
				// the user may be deleting the same dir at the moment
				continue
			}
			check(err)
			sprintln(" - deleted thumbnail: " + thumb.path)
			deleted = true
		}
	}
	return deleted
}

func deleteThumbnailsWithoutImage(mediaDirPath string) bool {
	return deleteThumbnails(mediaDirPath, func(thumb thumbnail) bool { return !fileExists(thumb.image) })
}

// isOutdated relies on thumbnails having the modification time of their image.
// Checking whether the image is newer is not enough: copying a file often keeps its original time.
func (thumb thumbnail) isOutdated() bool {
	imageInfo, imageErr := os.Stat(thumb.image)
	thumbInfo, thumbErr := os.Stat(thumb.path)
	return imageErr != nil || thumbErr != nil || !imageInfo.ModTime().Equal(thumbInfo.ModTime())
}

// processImgThumbnails never deletes a thumbnail while its image exists, since pages may refer to it:
// see deleteUnusedThumbnails.
func processImgThumbnails(mediaDirPath string, config appConfig) {
	deleteThumbnailsWithoutImage(mediaDirPath)
	if !config.useThumbs || !dirExists(mediaDirPath) {
		return
	}
	imgFiles, err := listFilesByExt(mediaDirPath, thumbImageFileExtensions...)
	check(err)
	for _, imgFile := range imgFiles {
		if strings.Contains(imgFile, thumbImgFileSuffix) {
			continue
		}
		imgFilePath := filepath.Join(mediaDirPath, imgFile)
		imgFileExt := strings.ToLower(filepath.Ext(imgFilePath))
		var srcImg image.Image
		for _, thSize := range config.thumbSizes {
			thumb := thumbnail{
				path:  imgFilePath + "_" + strconv.Itoa(thSize) + thumbImgFileSuffix + imgFileExt,
				image: imgFilePath,
				size:  thSize,
			}
			exists := fileExists(thumb.path)
			if exists && !thumb.isOutdated() {
				continue
			}
			imgInfo, err := os.Stat(imgFilePath)
			if err != nil {
				sprintln(" - error reading image file info before thumbnail generation: "+imgFilePath, err)
				break
			}
			imgFileSizeInMb := float64(imgInfo.Size()) / 1000 / 1000
			if !exists && imgFileSizeInMb < config.thumbThreshold {
				break
			}
			if srcImg == nil {
				// thumbnails have no metadata, so a photo that is only marked as rotated has to be turned
				srcImg, err = imaging.Open(imgFilePath, imaging.AutoOrientation(true))
				if err != nil {
					sprintln(" - error opening image for thumbnail generation: "+imgFilePath, err)
				}
			}
			if srcImg == nil || srcImg.Bounds().Dx() <= thSize && srcImg.Bounds().Dy() <= thSize {
				if exists {
					thumb.replaceWithImage(imgInfo.ModTime())
				}
				continue
			}
			iw := srcImg.Bounds().Dx()
			ih := srcImg.Bounds().Dy()
			var tw, th int
			if iw == ih {
				tw = thSize
				th = thSize
			} else if iw > ih {
				tw = thSize
				th = thSize * ih / iw
			} else {
				th = thSize
				tw = thSize * iw / ih
			}
			thImg := imaging.Resize(srcImg, tw, th, imaging.Lanczos)
			if imgFileExt == ".jpg" || imgFileExt == ".jpeg" {
				err = imaging.Save(thImg, thumb.path, imaging.JPEGQuality(config.jpegQuality))
			} else if imgFileExt == ".png" {
				err = imaging.Save(thImg, thumb.path, imaging.PNGCompressionLevel(config.pngCompressionLevel.Value()))
			}
			if err != nil {
				sprintln(" - error generating a thumbnail for image: "+imgFilePath, err)
				continue
			}
			thumb.setModTime(imgInfo.ModTime())
			sprintln(
				" - generated a thumbnail: "+thumb.path,
				" - original image: "+imgFilePath,
				fmt.Sprintf(" - original image dimensions: %dx%d, thumbnail dimensions: %dx%d", iw, ih, tw, th),
			)
			thumbFileSizeInMb, err := getFileSizeInMb(thumb.path)
			if err != nil {
				sprintln(" - error reading thumbnail file info: "+thumb.path, err)
				continue
			}
			println(fmt.Sprintf(" - original image file size: %.2f MB, thumbnail file size: %.2f MB\n", imgFileSizeInMb, thumbFileSizeInMb))
		}
	}
}

// replaceWithImage is for an image that needs no thumbnail (anymore), or can't be read:
// pages may still refer to the thumbnail, which must not show the previous image.
func (thumb thumbnail) replaceWithImage(modTime time.Time) {
	data, err := os.ReadFile(thumb.image)
	if err == nil {
		err = os.WriteFile(thumb.path, data, 0644)
	}
	if err != nil {
		sprintln(" - error replacing an outdated thumbnail: "+thumb.path, err)
		return
	}
	thumb.setModTime(modTime)
	sprintln(" - replaced an outdated thumbnail with the image itself: " + thumb.path)
}

func (thumb thumbnail) setModTime(modTime time.Time) {
	if err := os.Chtimes(thumb.path, modTime, modTime); err != nil {
		sprintln(" - error setting the modification time of a thumbnail: "+thumb.path, err)
	}
}

// deleteUnusedThumbnails has to be called after the pages were updated: until then, they refer to these files.
func deleteUnusedThumbnails(config appConfig) {
	mediaDirPaths := []string{sharedMediaPath()}
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, entry := range readDirIfExists(contentMediaDirPath(ceType, "")) {
			if entry.IsDir() {
				mediaDirPaths = append(mediaDirPaths, contentMediaDirPath(ceType, entry.Name()))
			}
		}
	}
	for _, mediaDirPath := range mediaDirPaths {
		deleteThumbnails(mediaDirPath, func(thumb thumbnail) bool {
			return !config.useThumbs || !slices.Contains(config.thumbSizes, thumb.size)
		})
	}
}

func deleteImgThumbnails(imgDirPath string, _ appConfig) {
	deleteThumbnails(imgDirPath, func(thumbnail) bool { return true })
}

func processOriginalMediaFiles(config appConfig, dryRun bool) bool {
	resizeCnt := 0
	if config.resizeOrigImages && config.maxImgSize > 0 {
		deployMediaDir := fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, mediaDirName)
		if dirExists(deployMediaDir) {
			ceTypeMediaDirs := []string{
				fmt.Sprintf("%s%c%s", deployMediaDir, os.PathSeparator, deployPageDirName),
				fmt.Sprintf("%s%c%s", deployMediaDir, os.PathSeparator, deployPostDirName),
			}
			if len(ceTypeMediaDirs) > 0 {
				sprintln(" - inspecting original media files ...")
				for _, ceTypeMediaDir := range ceTypeMediaDirs {
					if dirExists(ceTypeMediaDir) {
						mediaDirEntries, err := os.ReadDir(ceTypeMediaDir)
						check(err)
						if len(mediaDirEntries) > 0 {
							for _, mediaDirEntry := range mediaDirEntries {
								mediaDirEntryInfo, err := mediaDirEntry.Info()
								check(err)
								if mediaDirEntryInfo.IsDir() {
									mediaDirEntryName := mediaDirEntryInfo.Name()
									mediaDirPath := fmt.Sprintf("%s%c%s", ceTypeMediaDir, os.PathSeparator, mediaDirEntryName)
									imgFiles, err := listFilesByExt(mediaDirPath, thumbImageFileExtensions...)
									check(err)
									if len(imgFiles) > 0 {
										for _, imgFile := range imgFiles {
											if !strings.Contains(imgFile, thumbImgFileSuffix) { // skip thumbnail files
												imgFilePath := fmt.Sprintf("%s%c%s", mediaDirPath, os.PathSeparator, imgFile)
												if processOriginalMediaFile(imgFilePath, config, dryRun) {
													resizeCnt++
												}
											}
										}
									}
								}
							}
							if resizeCnt > 0 {
								if dryRun {
									sprintln(" - " + strconv.Itoa(resizeCnt) + " original image(s) exceed the max size")
								} else {
									sprintln(" - resized " + strconv.Itoa(resizeCnt) + " original image(s)")
								}
							}
						}
					}
				}
			}
			sharedMediaDir := fmt.Sprintf("%s%c%s", deployMediaDir, os.PathSeparator, sharedMediaDirName)
			if dirExists(sharedMediaDir) {
				imgFiles, err := listFilesByExt(sharedMediaDir, thumbImageFileExtensions...)
				check(err)
				for _, imgFile := range imgFiles {
					if !strings.Contains(imgFile, thumbImgFileSuffix) {
						imgFilePath := fmt.Sprintf("%s%c%s", sharedMediaDir, os.PathSeparator, imgFile)
						if processOriginalMediaFile(imgFilePath, config, dryRun) {
							resizeCnt++
						}
					}
				}
			}
		}
	}
	return resizeCnt > 0
}

func processOriginalMediaFile(mediaFilePath string, config appConfig, dryRun bool) bool {
	fileExt := strings.ToLower(filepath.Ext(mediaFilePath))
	maxImgSize := config.maxImgSize
	if !config.resizeOrigImages || maxImgSize <= 0 || !slices.Contains(thumbImageFileExtensions, fileExt) {
		return false
	}
	ow, oh, err := readImageSize(mediaFilePath)
	if os.IsNotExist(err) {
		// it was deleted, which is reported as a change as well
		return false
	}
	if err != nil {
		sprintln(" - error opening file to check image dimensions: "+mediaFilePath, err)
		return false
	}
	if ow <= maxImgSize && oh <= maxImgSize {
		return false
	}
	if dryRun {
		tw, th := sizeToFit(ow, oh, maxImgSize)
		sprintln(
			" - original image exceeds the max size: "+mediaFilePath,
			fmt.Sprintf(" - original image dimensions: %dx%d, expected dimensions: %dx%d", ow, oh, tw, th),
		)
		return true
	}
	// the resized file has no metadata, so a photo that is only marked as rotated has to be turned
	origImg, err := imaging.Open(mediaFilePath, imaging.AutoOrientation(true))
	if err != nil {
		sprintln(" - error opening file to resize the image: "+mediaFilePath, err)
		return false
	}
	ow, oh = origImg.Bounds().Dx(), origImg.Bounds().Dy()
	tw, th := sizeToFit(ow, oh, maxImgSize)
	if err := replaceImage(mediaFilePath, imaging.Resize(origImg, tw, th, imaging.Lanczos), config); err != nil {
		sprintln(" - error saving resized image: "+mediaFilePath, err)
		return false
	}
	sprintln(
		" - resized the original image: "+mediaFilePath,
		fmt.Sprintf(" - original image dimensions: %dx%d, resized dimensions: %dx%d", ow, oh, tw, th),
	)
	return true
}

// readImageSize only reads the header of the file: reading whole images would slow down `generate` a lot.
func readImageSize(imgFilePath string) (width int, height int, err error) {
	file, err := os.Open(imgFilePath)
	if err != nil {
		return 0, 0, err
	}
	defer closeFile(file)
	imgConfig, _, err := image.DecodeConfig(file)
	return imgConfig.Width, imgConfig.Height, err
}

func sizeToFit(width int, height int, maxSize int) (int, int) {
	if width > height {
		return maxSize, max(1, maxSize*height/width)
	}
	return max(1, maxSize*width/height), maxSize
}

// replaceImage encodes the image before the file is opened for writing:
// otherwise, the original would be lost if mbgen is stopped in the meantime.
func replaceImage(imgFilePath string, img image.Image, config appConfig) error {
	format, err := imaging.FormatFromFilename(imgFilePath)
	if err != nil {
		return err
	}
	var data bytes.Buffer
	err = imaging.Encode(&data, img, format,
		imaging.JPEGQuality(config.jpegQuality), imaging.PNGCompressionLevel(config.pngCompressionLevel.Value()))
	if err != nil {
		return err
	}
	return os.WriteFile(imgFilePath, data.Bytes(), 0644)
}
