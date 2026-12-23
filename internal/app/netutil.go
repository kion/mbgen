package app

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/hashicorp/go-getter"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// writeJSON expects empty lists not to be nil, which would be `null` in JSON.
func writeJSON(writer http.ResponseWriter, value any) {
	data, err := json.Marshal(value)
	check(err)
	writer.Header().Set("Content-Type", "application/json")
	// when going back to a page, browsers reuse stored responses, no matter how old
	writer.Header().Set("Cache-Control", "no-store")
	_, err = writer.Write(data)
	check(err)
}

func newServeMux(addr string, admin bool, watch chan watchReloadData, config appConfig, resLoader resourceLoader) *http.ServeMux {
	mux := http.NewServeMux()
	pages := newOpenPages()
	if watch != nil {
		go func() {
			for data := range watch {
				pages.notify(data)
			}
		}()
		mux.HandleFunc(websocketPath, func(writer http.ResponseWriter, request *http.Request) {
			handleOpenPage(writer, request, pages)
		})
	}
	mux.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
		path := request.URL.Path
		println(" - request received: " + path)
		specificResourceRequested := strings.Contains(path, ".")
		if !specificResourceRequested && path[len(path)-1] != '/' {
			path += "/"
			http.Redirect(writer, request, path, http.StatusFound)
		} else {
			filePath := fmt.Sprintf("%s%s", deployDirName, path)
			if !specificResourceRequested {
				filePath += indexPageFileName
			}
			if fileExists(filePath) {
				// must precede reading the file: a change in between causes an extra reload, but doesn't get lost
				version := pages.currentVersion()
				data, err := os.ReadFile(filePath)
				check(err)
				if strings.HasSuffix(filePath, contentFileExtension) {
					html := string(data)
					if admin || watch != nil {
						html = strings.Replace(html,
							bodyClosingTag,
							jsOpeningTag+stickyBarsJS+contentErrorsJS+cleanUpJS+jsClosingTag+bodyClosingTag,
							1)
					}
					if admin {
						deployCommandAvailable := config.deployPath != ""
						adminJS = strings.Replace(adminJS, deployCommandAvailablePlaceholder, strconv.FormatBool(deployCommandAvailable), 1)
						html = strings.Replace(html,
							bodyClosingTag,
							jsOpeningTag+adminJS+jsClosingTag+bodyClosingTag,
							1)
						html = strings.Replace(html,
							bodyClosingTag,
							jsOpeningTag+mdEditorJS+jsClosingTag+bodyClosingTag,
							1)
						html = strings.Replace(html,
							headClosingTag,
							styleOpeningTag+mdEditorCSS+styleClosingTag+bodyClosingTag,
							1)
					}
					if watch != nil {
						html = strings.Replace(html,
							bodyClosingTag,
							jsOpeningTag+strings.Replace(watchReloadJS, websocketProtocol, websocketProtocol+addr+websocketPath+"?version="+version, 1)+jsClosingTag+bodyClosingTag,
							1)
					}
					_, err = writer.Write([]byte(html))
				} else {
					_, err = writer.Write(data)
				}
				check(err)
			} else {
				println(" - [warning] file does not exist: " + filePath)
			}
		}
	})
	if admin || watch != nil {
		mux.HandleFunc("/content-errors", func(writer http.ResponseWriter, request *http.Request) {
			writeJSON(writer, append([]string{}, currentContentErrors()...))
		})
	}
	if admin || watch != nil {
		mux.HandleFunc("GET /clean-up", func(writer http.ResponseWriter, request *http.Request) {
			writeJSON(writer, append([]leftoverMedia{}, listLeftoverMedia()...))
		})
		mux.HandleFunc("GET /clean-up/files", func(writer http.ResponseWriter, request *http.Request) {
			files := listLeftoverMediaFiles(request.URL.Query().Get("type"), request.URL.Query().Get("id"), config)
			if len(files) == 0 {
				http.Error(writer, noLeftoverMediaMessage, http.StatusConflict)
				return
			}
			writeJSON(writer, files)
		})
		// other sites can make the browser send a POST request, but not a DELETE one
		mux.HandleFunc("DELETE /clean-up", oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
			if !deleteLeftoverMedia(request.URL.Query().Get("type"), request.URL.Query().Get("id")) {
				http.Error(writer, noLeftoverMediaMessage, http.StatusConflict)
				return
			}
			writer.WriteHeader(http.StatusNoContent)
		}))
	}
	if admin {
		mux.HandleFunc("/admin-create", oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method == http.MethodPost {
				ceType := request.URL.Query().Get("type")
				ceId := request.URL.Query().Get("id")
				if ceId == "" {
					http.Error(writer, "ID is required", http.StatusBadRequest)
					return
				} else if err := validateContentId(ceId); err != nil {
					http.Error(writer, err.Error(), http.StatusBadRequest)
					return
				} else {
					mdContentFilePath := fmt.Sprintf("%s%c%s", ceType+"s", os.PathSeparator, ceId+markdownFileExtension)
					if fileExists(mdContentFilePath) {
						http.Error(writer, "already exists", http.StatusConflict)
						return
					} else {
						content := "---\n"
						if ceType == "post" {
							content += fmt.Sprintf("date: %s\n", time.Now().Format(time.DateOnly))
							content += fmt.Sprintf("time: %s\n", time.Now().Format(time.TimeOnly))
						}
						content += "title: New " + ceType + " title\n"
						content += "\n---\n\n"
						content += "New " + ceType + " content\n\n"
						content += "{media}"
						writeDataToFile(mdContentFilePath, []byte(content))
						if update := updateSiteIfValid(config, resLoader); len(update.errs) > 0 {
							deleteFile(mdContentFilePath)
							contentErrorResponse(writer, "nothing can be created until the content errors are fixed", update.errs)
							return
						}
						redirectURI := fmt.Sprintf("/%s/%s%s", ceType, ceId, contentFileExtension)
						writer.Header().Set("Location", redirectURI)
						writer.WriteHeader(http.StatusCreated)
					}
				}
			}
		}))
		mux.HandleFunc("/admin-edit", oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
			ceType := request.URL.Query().Get("type")
			ceId := request.URL.Query().Get("id")
			mdContentFilePath := fmt.Sprintf("%s%c%s", ceType+"s", os.PathSeparator, ceId+markdownFileExtension)
			if request.Method == http.MethodGet {
				mdContent := readDataFromFile(mdContentFilePath)
				_, err := writer.Write(mdContent)
				check(err)
			} else if request.Method == http.MethodPost {
				body, err := io.ReadAll(request.Body)
				if err != nil {
					printErr(err)
					http.Error(writer, "Failed to read request body", http.StatusInternalServerError)
					return
				}
				writeDataToFile(mdContentFilePath, body)
				if update := updateSite(config, resLoader); !update.shows(contentRef{contentEntityTypeFromString(ceType), ceId}) {
					contentErrorResponse(writer, "changes are saved, but only show up once the content errors are fixed", update.errs)
					return
				}
				contentFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, ceType, os.PathSeparator, ceId+contentFileExtension)
				if contentEntityTypeFromString(ceType) == Page && ceId == config.homePage {
					contentFilePath = fmt.Sprintf("%s%c%s", deployDirName, os.PathSeparator, indexPageFileName)
				}
				content := readDataFromFile(contentFilePath)
				content = content[strings.Index(string(content), mainOpeningTag)+len(mainOpeningTag):]
				content = content[:strings.Index(string(content), mainClosingTag)]
				_, err = writer.Write(content)
				check(err)
			}
		}))
		mux.HandleFunc("/admin-delete", oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
			ceType := request.URL.Query().Get("type")
			ceId := request.URL.Query().Get("id")
			mdContentFilePath := fmt.Sprintf("%s%c%s", ceType+"s", os.PathSeparator, ceId+markdownFileExtension)
			if fileExists(mdContentFilePath) {
				if linking := contentLinkingTo(contentRef{contentEntityTypeFromString(ceType), ceId}, config, resLoader); len(linking) > 0 {
					data, err := json.Marshal(linking)
					check(err)
					writer.Header().Set("Content-Type", "application/json")
					writer.WriteHeader(http.StatusConflict)
					_, err = writer.Write(data)
					check(err)
					return
				}
				// ==================================================
				// delete the markdown file
				// ==================================================
				deleteFile(mdContentFilePath)
				update := updateSite(config, resLoader)
				// ==================================================
				// delete the content file
				// ==================================================
				contentFilePath := fmt.Sprintf("%s%c%s%c%s", deployDirName, os.PathSeparator, ceType, os.PathSeparator, ceId+contentFileExtension)
				deleteIfExists(contentFilePath)
				// ==================================================
				// delete the media directory
				// ==================================================
				mediaDirPath := fmt.Sprintf("%s%c%s%c%s%c%s", deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, ceType, os.PathSeparator, ceId)
				deleteIfExists(mediaDirPath)
				// ==================================================
				if update.waiting {
					contentErrorResponse(writer, ceType+"/"+ceId+" is deleted, but the site was not regenerated because of content errors", update.errs)
					return
				}
				writer.WriteHeader(http.StatusNoContent)
			} else {
				http.Error(writer, "Not found: "+ceType+"/"+ceId, http.StatusNotFound)
				return
			}
		}))
		mux.HandleFunc("/admin-media", oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
			typeParam := request.URL.Query().Get("type")
			isShared := typeParam == sharedMediaDirName
			var ceType contentEntityType
			var ceId string
			var mediaDirPath string
			if isShared {
				mediaDirPath = fmt.Sprintf("%s%c%s%c%s",
					deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator, sharedMediaDirName)
			} else {
				ceType = contentEntityTypeFromString(typeParam)
				ceId = request.URL.Query().Get("id")
				mediaDirPath = fmt.Sprintf("%s%c%s%c%s%c%s",
					deployDirName, os.PathSeparator, mediaDirName, os.PathSeparator,
					strings.ToLower(ceType.String()), os.PathSeparator, ceId)
			}
			listMediaFn := func() {
				if isShared {
					listSharedMediaResponse(writer, listSharedMedia(), config, resLoader)
				} else {
					listMediaResponse(writer, listAllMedia(ceType, ceId, nil), ceType, ceId, config, resLoader)
				}
			}
			mediaChanged := false
			if request.Method == http.MethodGet {
				listMediaFn()
			} else if request.Method == http.MethodPost {
				err := request.ParseMultipartForm(12 << 20) // 12 MB max file size
				if err != nil {
					printErr(err)
					http.Error(writer, "Failed to parse form data", http.StatusBadRequest)
					return
				}
				upMediaFiles := request.MultipartForm.File["admin-media-upload-files"]
				if upMediaFiles == nil {
					http.Error(writer, "No files uploaded", http.StatusBadRequest)
					return
				}
				var skippedFiles []string
				for _, upMediaFileHeader := range upMediaFiles {
					fileExt := strings.ToLower(filepath.Ext(upMediaFileHeader.Filename))
					if slices.Contains(imageFileExtensions, fileExt) || slices.Contains(videoFileExtensions, fileExt) {
						upMediaFile, err := upMediaFileHeader.Open()
						defer closeFile(upMediaFile)
						if err != nil {
							printErr(err)
							http.Error(writer, "Failed to process uploaded media file: "+err.Error(), http.StatusInternalServerError)
							return
						}
						createDirIfNotExists(mediaDirPath)
						mediaFilePath := fmt.Sprintf("%s%c%s", mediaDirPath, os.PathSeparator, upMediaFileHeader.Filename)
						mediaFile, err := os.Create(mediaFilePath)
						defer closeFile(mediaFile)
						if err == nil {
							_, err = io.Copy(mediaFile, upMediaFile)
						}
						if err != nil {
							printErr(err)
							http.Error(writer, "Failed to upload media file: "+err.Error(), http.StatusInternalServerError)
							return
						}
						processOriginalMediaFile(mediaFilePath, config, false)
						writer.WriteHeader(http.StatusCreated)
						listMediaFn()
						mediaChanged = true
					} else {
						skippedFiles = append(skippedFiles, upMediaFileHeader.Filename)
					}
				}
				if len(skippedFiles) > 0 {
					http.Error(writer, "Skipped (file type not supported): "+strings.Join(skippedFiles, ", "), http.StatusUnprocessableEntity)
				}
			} else if request.Method == http.MethodDelete {
				fileName := request.URL.Query().Get("fileName")
				// every file name starts with an empty one, so all the files would be deleted
				if fileName == "" {
					http.Error(writer, "file name is required", http.StatusBadRequest)
					return
				}
				if dirExists(mediaDirPath) {
					mediaFileNames, err := listFilesByExt(mediaDirPath, videoFileExtensions...)
					if err == nil {
						imageFileNames, err := listFilesByExt(mediaDirPath, imageFileExtensions...)
						if err == nil {
							mediaFileNames = append(mediaFileNames, imageFileNames...)
						}
					}
					if err != nil {
						printErr(err)
						http.Error(writer, "Failed to list media files", http.StatusInternalServerError)
						return
					}
					var removeMediaFileNames []string
					for _, mediaFileName := range mediaFileNames {
						if mediaFileName == fileName || imageOfThumbnail(mediaFileName) == fileName {
							mediaFilePath := fmt.Sprintf("%s%c%s", mediaDirPath, os.PathSeparator, mediaFileName)
							err := os.Remove(mediaFilePath)
							if err != nil {
								printErr(err)
								http.Error(writer, "Failed to delete media file: "+mediaFileName, http.StatusInternalServerError)
								return
							}
							removeMediaFileNames = append(removeMediaFileNames, mediaFileName)
						}
					}
					if len(removeValuesFromSlice(mediaFileNames, removeMediaFileNames...)) == 0 {
						// fails if there are other files in the dir, which is exactly what is needed here
						_ = os.Remove(mediaDirPath)
					}
					writer.WriteHeader(http.StatusResetContent)
					listMediaFn()
					mediaChanged = true
				}
			}
			if mediaChanged {
				if isShared {
					clearParserCache()
				} else {
					removeContentEntityFromCache(ceType, ceId+markdownFileExtension)
				}
				regenerate(config, resLoader)
			}
		}))
		mux.HandleFunc("/admin-deploy", func(writer http.ResponseWriter, request *http.Request) {
			if request.Method == http.MethodPost {
				if config.deployPath == "" {
					http.Error(writer, "Deploy path is not configured", http.StatusFailedDependency)
					return
				}
				// only the generation is locked: the upload may take long
				errs := func() []string {
					siteUpdateLock.Lock()
					defer siteUpdateLock.Unlock()
					return generateSite(config)
				}()
				if len(errs) > 0 {
					contentErrorResponse(writer, "content errors found", errs)
					return
				}
				uploadSite(config)
				writer.WriteHeader(http.StatusOK)
			}
		})
	}
	return mux
}

func listenAndServe(addr string, admin bool, watch chan watchReloadData, config appConfig, resLoader resourceLoader) {
	mux := newServeMux(addr, admin, watch, config, resLoader)
	url := addr
	if strings.Contains(url, "localhost") {
		url = httpProtocol + url
	} else {
		url = httpsProtocol + url
	}
	sprintln(
		"[ ----- serving ------ ]\n",
		" - "+url+"\n",
	)
	err := http.ListenAndServe(addr, mux)
	exitWithError(err.Error())
}

func handleOpenPage(writer http.ResponseWriter, request *http.Request, pages *openPages) {
	wsUpgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}
	conn, err := wsUpgrader.Upgrade(writer, request, nil)
	if err != nil {
		sprintln(" - [reload] error while establishing websocket connection: ", err)
		return
	}
	defer conn.Close()
	sprintln(" - [reload] websocket connection established")
	queue := pages.add(request.URL.Query().Get("version"))
	defer pages.remove(queue)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					sprintln(" - [reload] websocket connection closed by client")
				} else {
					sprintln(" - [reload] error while reading websocket message: ", err)
				}
				return
			}
		}
	}()
	pingTicker := time.NewTicker(websocketPingPeriod)
	defer pingTicker.Stop()
	for {
		msg := []byte{}
		select {
		case <-closed:
			return
		case data, ok := <-queue:
			if !ok {
				return
			}
			msg, err = json.Marshal(data)
			check(err)
		case <-pingTicker.C:
		}
		if err = conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			sprintln(" - [reload] error while sending websocket message: ", err)
			return
		}
		if len(msg) > 0 {
			sprintln(" - [reload] websocket message sent: " + string(msg) + "\n")
		} else {
			sprintln(" - [ping] websocket message sent")
		}
	}
}

func oneAtATime(handler http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		siteUpdateLock.Lock()
		// deferred, because the server survives a panic in a handler, but would never respond again with the lock held
		defer siteUpdateLock.Unlock()
		handler(writer, request)
	}
}

func contentErrorResponse(writer http.ResponseWriter, message string, errs []string) {
	http.Error(writer, formatContentErrors(message, errs), http.StatusUnprocessableEntity)
}

func listMediaResponse(writer http.ResponseWriter, mediaFileNames []string, ceType contentEntityType, ceId string, config appConfig, resLoader resourceLoader) {
	allMedia := parseMediaFileNames(mediaFileNames, ceType, ceId, config, false, nil)
	if allMedia != nil {
		inlineMediaTemplate := compileMediaTemplate(resLoader)
		var inlineMediaMarkupBuffer bytes.Buffer
		err := inlineMediaTemplate.Execute(&inlineMediaMarkupBuffer, contentDirectiveData{
			Media: allMedia,
		})
		check(err)
		_, err = writer.Write(inlineMediaMarkupBuffer.Bytes())
		check(err)
	}
}

func listSharedMediaResponse(writer http.ResponseWriter, mediaFileNames []string, config appConfig, resLoader resourceLoader) {
	allMedia := parseSharedMediaFileNames(mediaFileNames, config)
	if allMedia != nil {
		inlineMediaTemplate := compileMediaTemplate(resLoader)
		var buf bytes.Buffer
		check(inlineMediaTemplate.Execute(&buf, contentDirectiveData{Media: allMedia}))
		_, err := writer.Write(buf.Bytes())
		check(err)
	}
}

func download(sourceUrl string, destinationDir string) error {
	client := &getter.Client{
		Ctx:  context.Background(),
		Dst:  destinationDir,
		Dir:  true,
		Src:  sourceUrl,
		Mode: getter.ClientModeDir,
		Detectors: []getter.Detector{
			&getter.GitHubDetector{},
		},
		Getters: map[string]getter.Getter{
			"git": &getter.GitGetter{},
		},
	}
	if err := client.Get(); err != nil {
		return errors.New(fmt.Sprintf("error downloading %s: %v", client.Src, err))
	}
	return nil
}
