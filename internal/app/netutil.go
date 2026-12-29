package app

import (
	"bytes"
	"cmp"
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
	withDrafts := admin || watch != nil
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
	configuredAdminJS := strings.Replace(adminJS, deployCommandAvailablePlaceholder, strconv.FormatBool(config.deployPath != ""), 1)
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
			isPage := strings.HasSuffix(filePath, contentFileExtension)
			if admin && isPage {
				refreshServedSite(config, resLoader)
			}
			view := siteViewDeploy
			if withDrafts {
				view = requestedSiteView(request)
			}
			// must precede reading the file: a change in between causes an extra reload, but doesn't get lost
			version := pages.currentVersion()
			if withDrafts && isPage {
				pageView, redirectTo := viewOfPage(filePath, view, config)
				if redirectTo != "" {
					http.Redirect(writer, request, redirectTo, http.StatusFound)
					return
				}
				if pageView != view {
					view = pageView
					http.SetCookie(writer, &http.Cookie{Name: siteViewCookieName, Value: string(view), Path: "/", SameSite: http.SameSiteLaxMode})
				}
			}
			if data, found := readSiteFile(filePath, view); found {
				var err error
				if isPage {
					html := string(data)
					if withDrafts {
						html = strings.Replace(html,
							bodyClosingTag,
							jsOpeningTag+stickyBarsJS+contentErrorsJS+cleanUpJS+strings.Replace(draftsJS, siteViewPlaceholder, string(view), 1)+jsClosingTag+bodyClosingTag,
							1)
					}
					if admin {
						html = strings.Replace(html,
							bodyClosingTag,
							jsOpeningTag+contentDialogJS+configuredAdminJS+jsClosingTag+bodyClosingTag,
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
			} else if withDrafts && path == "/"+draftsDirName+"/" {
				http.Redirect(writer, request, "/", http.StatusFound)
			} else {
				println(" - [warning] file does not exist: " + filePath)
			}
		}
	})
	if withDrafts {
		mux.HandleFunc("/content-errors", func(writer http.ResponseWriter, request *http.Request) {
			writeJSON(writer, contentErrorEntries(currentContentErrors(), requestedSiteView(request), config))
		})
		mux.HandleFunc("GET /draft-list", func(writer http.ResponseWriter, request *http.Request) {
			if admin {
				refreshServedSite(config, resLoader)
			}
			writeJSON(writer, currentDraftList(config))
		})
		mux.HandleFunc("GET /clean-up", func(writer http.ResponseWriter, request *http.Request) {
			writeJSON(writer, append([]leftoverMedia{}, listLeftoverMedia()...))
		})
		mux.HandleFunc("GET /clean-up/files", func(writer http.ResponseWriter, request *http.Request) {
			files := listLeftoverMediaFiles(contentRefOf(request), request.URL.Query().Get("draft") == "true", config)
			if len(files) == 0 {
				http.Error(writer, noLeftoverMediaMessage, http.StatusConflict)
				return
			}
			writeJSON(writer, files)
		})
		// other sites can make the browser send a POST request, but not a DELETE one
		mux.HandleFunc("DELETE /clean-up", oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
			if !deleteLeftoverMedia(contentRefOf(request), request.URL.Query().Get("draft") == "true") {
				http.Error(writer, noLeftoverMediaMessage, http.StatusConflict)
				return
			}
			writer.WriteHeader(http.StatusNoContent)
		}))
	}
	if admin {
		regenerateServedSite := func() []string {
			clearParserCache()
			return regenerate(config, resLoader)
		}
		contentHandler := func(handler http.HandlerFunc) http.HandlerFunc {
			return oneAtATime(func(writer http.ResponseWriter, request *http.Request) {
				if !isServedSiteCurrent(config) {
					clearParserCache()
				}
				handler(writer, request)
			})
		}
		mux.HandleFunc("/admin-create", contentHandler(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodPost {
				return
			}
			ref, draft := contentRefOf(request), request.URL.Query().Get("draft") == "true"
			if ref.ceType == UndefinedContentEntityType {
				http.Error(writer, "type must be either post or page", http.StatusBadRequest)
				return
			}
			if ref.id == "" {
				http.Error(writer, "ID is required", http.StatusBadRequest)
				return
			}
			if err := validateContentId(ref.id); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			if err := createContent(ref, draft, config, resLoader); err != nil {
				contentChangeErrorResponse(writer, err)
				return
			}
			regenerate(config, resLoader)
			writer.Header().Set("Location", contentPath(ref))
			writer.WriteHeader(http.StatusCreated)
		}))
		mux.HandleFunc("POST /admin-publish", contentHandler(func(writer http.ResponseWriter, request *http.Request) {
			ref := contentRefOf(request)
			newId := cmp.Or(request.URL.Query().Get("newId"), ref.id)
			if newId != ref.id {
				if err := validateContentId(newId); err != nil {
					http.Error(writer, err.Error(), http.StatusBadRequest)
					return
				}
			}
			changes, err := publishDraft(ref, newId, config, resLoader, regenerateServedSite)
			if err != nil {
				contentChangeErrorResponse(writer, err)
				return
			}
			writeJSON(writer, changes)
		}))
		mux.HandleFunc("POST /admin-unpublish", contentHandler(func(writer http.ResponseWriter, request *http.Request) {
			if err := unpublishContent(contentRefOf(request), config, resLoader, regenerateServedSite); err != nil {
				contentChangeErrorResponse(writer, err)
				return
			}
			writer.WriteHeader(http.StatusNoContent)
		}))
		mux.HandleFunc("/admin-edit", contentHandler(func(writer http.ResponseWriter, request *http.Request) {
			ref, draft, ok := existingContent(writer, request)
			if !ok {
				return
			}
			filePath := markdownFilePath(ref, draft)
			if request.Method == http.MethodGet {
				_, err := writer.Write(readDataFromFile(filePath))
				check(err)
			} else if request.Method == http.MethodPost {
				body, err := io.ReadAll(request.Body)
				if err != nil {
					printErr(err)
					http.Error(writer, "Failed to read request body", http.StatusInternalServerError)
					return
				}
				writeDataToFile(filePath, body)
				view := siteViewAll
				if !draft {
					view = requestedSiteView(request)
				}
				if update := updateSite(config, resLoader); !update.shows(ref, view) {
					contentErrorResponse(writer, "changes are saved, but only show up once the content errors are fixed", currentContentErrors())
					return
				}
				contentFilePath := deployDirName + contentLink(ref, config)
				if strings.HasSuffix(contentFilePath, "/") {
					contentFilePath += indexPageFileName
				}
				content, _ := readSiteFile(contentFilePath, view)
				_, content, _ = bytes.Cut(content, []byte(mainOpeningTag))
				content, _, _ = bytes.Cut(content, []byte(mainClosingTag))
				_, err = writer.Write(content)
				check(err)
			}
		}))
		mux.HandleFunc("/admin-delete", contentHandler(func(writer http.ResponseWriter, request *http.Request) {
			err := deleteContent(contentRefOf(request), config, resLoader, func() []string {
				// other errors don't keep the site from being updated
				if update := updateSite(config, resLoader); update.waiting {
					return update.errs
				}
				return nil
			})
			if err != nil {
				contentChangeErrorResponse(writer, err)
				return
			}
			writer.WriteHeader(http.StatusNoContent)
		}))
		mux.HandleFunc("/admin-media", contentHandler(func(writer http.ResponseWriter, request *http.Request) {
			isShared := request.URL.Query().Get("type") == sharedMediaDirName
			mediaDir := sharedMediaPath()
			var ref contentRef
			if !isShared {
				var draft, ok bool
				if ref, draft, ok = existingContent(writer, request); !ok {
					return
				}
				mediaDir = mediaDirPath(ref, draft)
			}
			listMediaFn := func() {
				if isShared {
					listSharedMediaResponse(writer, listSharedMedia(), config, resLoader)
				} else {
					listMediaResponse(writer, listAllMedia(ref.ceType, ref.id, nil), ref.ceType, ref.id, config, resLoader)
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
						createDirIfNotExists(mediaDir)
						mediaFilePath := fmt.Sprintf("%s%c%s", mediaDir, os.PathSeparator, upMediaFileHeader.Filename)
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
				if dirExists(mediaDir) {
					mediaFileNames, err := listFilesByExt(mediaDir, videoFileExtensions...)
					if err == nil {
						imageFileNames, err := listFilesByExt(mediaDir, imageFileExtensions...)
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
							mediaFilePath := fmt.Sprintf("%s%c%s", mediaDir, os.PathSeparator, mediaFileName)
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
						_ = os.Remove(mediaDir)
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
					removeContentEntityFromCache(ref.ceType, ref.id+markdownFileExtension)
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

func contentRefOf(request *http.Request) contentRef {
	return contentRef{contentEntityTypeFromString(request.URL.Query().Get("type")), request.URL.Query().Get("id")}
}

func requestedSiteView(request *http.Request) siteView {
	if cookie, err := request.Cookie(siteViewCookieName); err == nil && cookie.Value == string(siteViewPublished) {
		return siteViewPublished
	}
	return siteViewAll
}

// existingContent looks at the files every time, since these may have been moved by a command, or by hand.
// If it's not clear what the request is about, it's answered with an error.
func existingContent(writer http.ResponseWriter, request *http.Request) (ref contentRef, draft bool, ok bool) {
	ref = contentRefOf(request)
	switch contentStateOf(ref) {
	case contentPublished:
		return ref, false, true
	case contentDraft:
		return ref, true, true
	case contentPublishedAndDraft:
		http.Error(writer, sameIdError(ref), http.StatusConflict)
	default:
		http.Error(writer, "Not found: "+request.URL.Query().Get("type")+"/"+ref.id, http.StatusNotFound)
	}
	return ref, false, false
}

// linkedContentResponse is JSON, unlike other conflicts, because the browser shows the list as links.
func linkedContentResponse(writer http.ResponseWriter, linking []linkingContent) {
	data, err := json.Marshal(linking)
	check(err)
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusConflict)
	_, err = writer.Write(data)
	check(err)
}

func contentChangeErrorResponse(writer http.ResponseWriter, err error) {
	if linked := (contentLinkedError{}); errors.As(err, &linked) {
		linkedContentResponse(writer, linked.linking)
		return
	}
	if mistakes := (contentMistakesError{}); errors.As(err, &mistakes) {
		contentErrorResponse(writer, mistakes.message, mistakes.errs)
		return
	}
	status := http.StatusConflict
	if errors.Is(err, errContentMissing) {
		status = http.StatusNotFound
	}
	http.Error(writer, err.Error(), status)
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
