package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/disintegration/imaging"
	"github.com/gorilla/websocket"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const badDatePost = "---\ndate: 2026-13-45\n---\n\nBad"

func adminRequest(t *testing.T, config appConfig, method string, url string, body string) *httptest.ResponseRecorder {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s %s must not panic: %v", method, url, r)
		}
	}()
	recorder := httptest.NewRecorder()
	newServeMux("localhost:0", true, nil, config, getResourceLoader(config)).
		ServeHTTP(recorder, httptest.NewRequest(method, url, strings.NewReader(body)))
	return recorder
}

func adminUpload(t *testing.T, config appConfig, url string, fileName string, size int) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("admin-media-upload-files", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := imaging.Encode(file, imaging.New(size, size, red), imaging.JPEG); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, url, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	recorder := httptest.NewRecorder()
	newServeMux("localhost:0", true, nil, config, getResourceLoader(config)).ServeHTTP(recorder, request)
	return recorder
}

func requireResponse(t *testing.T, r *httptest.ResponseRecorder, status int, bodyPart string) {
	t.Helper()
	if r.Code != status || !strings.Contains(r.Body.String(), bodyPart) {
		t.Fatalf("expected HTTP %d containing %q, got HTTP %d: %q", status, bodyPart, r.Code, r.Body.String())
	}
}

func TestImageUploadedAfterItIsListed(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nGood"})
	regenerate(config, getResourceLoader(config))
	const missing = `no media file matches "1.jpg" in {media} directive`

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", "---\ndate: 2026-01-01\n---\n\nNew {media:1.jpg}"),
		http.StatusUnprocessableEntity, missing)
	verifyStringContains(readTestFile(t, "deploy/post/a.html"), "Good", t)

	requireResponse(t, adminUpload(t, config, "/admin-media?type=post&id=a", "1.jpg", 10), http.StatusCreated, "1.jpg")
	requireErrorsContaining(t, currentContentErrors())
	verifyStringContains(readTestFile(t, "deploy/post/a.html"), `"/media/post/a/1.jpg"`, t)

	// the last good version stays, so the page can still be opened and fixed
	requireResponse(t, adminRequest(t, config, http.MethodDelete, "/admin-media?type=post&id=a&fileName=1.jpg", ""), http.StatusResetContent, "")
	requireErrorsContaining(t, currentContentErrors(), missing)
	verifyStringContains(readTestFile(t, "deploy/post/a.html"), "New", t)
}

func TestAdminEditReportsContentMistake(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nGood"})
	regenerate(config, getResourceLoader(config))

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", badDatePost),
		http.StatusUnprocessableEntity, `invalid date "2026-13-45"`)
	if readTestFile(t, "posts/a.md") != badDatePost {
		t.Error("the text must be saved, so it is not lost")
	}
	requireErrorsContaining(t, currentContentErrors(), "a.md: invalid date")

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", "---\ndate: 2026-01-02\n---\n\nFixed now"),
		http.StatusOK, "Fixed now")
}

func TestAdminEditHomePage(t *testing.T) {
	config := newTestSite(t, map[string]string{"pages/home.md": "---\ntitle: Home\n---\n\nHello"})
	config.homePage = "home"
	regenerate(config, getResourceLoader(config))

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=page&id=home", "---\ntitle: Home\n---\n\nHello again"),
		http.StatusOK, "Hello again")
}

func TestAdminCreateIsRolledBackWhileThereAreContentErrors(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": badDatePost})

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&id=b", ""),
		http.StatusUnprocessableEntity, "a.md: invalid date")
	if fileExists("posts/b.md") {
		t.Error("a post reported as not created must not be left behind")
	}
}

func TestAdminDeleteWorksWhileThereAreContentErrors(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                badDatePost,
		"deploy/post/a.html":        "A",
		"posts/b.md":                "---\ndate: 2026-01-01\n---\n\nB",
		"deploy/post/b.html":        "B",
		"deploy/media/post/b/1.jpg": "fake",
	})

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=b", ""),
		http.StatusUnprocessableEntity, "a.md: invalid date")
	for _, path := range []string{"posts/b.md", "deploy/post/b.html", "deploy/media/post/b"} {
		if pathExists(path) {
			t.Errorf("%s must be deleted", path)
		}
	}
}

func TestAdminActionsWhileAnotherPostHasAMistake(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "posts/b.md", taggedPost("2026-13-45", "New-B"))

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", taggedPost("2026-01-01", "New-A")),
		http.StatusOK, "New-A")
	requireErrorsContaining(t, currentContentErrors(), "b.md: invalid date")
	requireTexts(t, "deploy/index.html", "Old-C", "Old-B", "New-A")

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=b", taggedPost("2026-13-46", "New-B")),
		http.StatusUnprocessableEntity, "only show up once the content errors are fixed:\n - "+filepath.Join("posts", "b.md")+": invalid date")
	// not to be mixed up with the post
	writeTestFile(t, "pages/b.md", "Text")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=page&id=b", "New-B"), http.StatusOK, "New-B")

	before := siteSnapshot(t)
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&id=n", ""),
		http.StatusUnprocessableEntity, "nothing can be created until the content errors are fixed")
	requireFiles(t, []string{"posts/n.md"}, false)
	if !maps.Equal(before, siteSnapshot(t)) {
		t.Error("nothing of a post reported as not created must be left in the site")
	}
	requireErrorsContaining(t, currentContentErrors(), "b.md: invalid date")

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=c", ""), http.StatusNoContent, "")
	requireTexts(t, "deploy/index.html", "Old-B", "New-A")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=b", ""), http.StatusNoContent, "")
	requireTexts(t, "deploy/index.html", "New-A")
	requireErrorsContaining(t, currentContentErrors())
}

func TestAdminEditOfPostThatWaitsForAnother(t *testing.T) {
	config := versionsTestSite(t)
	writeTestFile(t, "posts/n.md", taggedPost("2026-13-45", "New-N"))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", taggedPost("2026-01-01", "New-A [x]({%post:n%})")),
		http.StatusUnprocessableEntity, "n.md: invalid date")
	requireTexts(t, "deploy/post/a.html", "Old-A")
}

func TestAdminDeployIsRefusedWhileThereAreContentErrors(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": badDatePost, "deploy/index.html": "last good version"})
	config.deployPath = "www"

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-deploy", ""),
		http.StatusUnprocessableEntity, "a.md: invalid date")
	if pathExists("www") {
		t.Error("nothing must be deployed while there are content errors")
	}
}

func TestWatchedRenameOfPostWithoutMedia(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/new.md": "---\ndate: 2026-01-01\n---\n\nRenamed", "deploy/post/old.html": "Renamed"})
	watch := make(chan watchReloadData, 1)
	original := "posts/old.md"
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("renaming a post without media must not panic: %v", r)
		}
	}()

	handleMdContentDirWatchEvent(dirWatchEvent{filePath: "posts/new.md", originalFilePath: &original, op: dirWatchOpRename},
		Post, "new", config, getResourceLoader(config), watch)

	if fileExists("deploy/post/old.html") || !fileExists("deploy/post/new.html") {
		t.Error("the generated page must follow the rename")
	}
}

func TestWatchedContentMistakeReloadsTheBrowser(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": badDatePost})
	watch := make(chan watchReloadData, 1)
	update := func() watchReloadData {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("a content mistake must not panic: %v", r)
			}
		}()
		handleMdContentDirWatchEvent(dirWatchEvent{filePath: "posts/a.md", op: dirWatchOpUpdate}, Post, "a", config, getResourceLoader(config), watch)
		return <-watch
	}

	if !update().Reload {
		t.Error("the browser must reload to show the error")
	}
	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nFixed")
	if !update().Reload {
		t.Error("the browser must reload to hide the error once it is fixed")
	}
	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nRegular change")
	if update().Reload {
		t.Error("a regular change must keep updating the entry in place")
	}
}

// starts the real file watcher with the regular handler, as `serve --watch-reload` does
func watchPosts(t *testing.T, config appConfig) chan watchReloadData {
	t.Helper()
	// a failure in here must not take the whole test run down
	failure := make(chan any, 1)
	watch := make(chan watchReloadData, 20)
	// its paths are relative, so it would interfere with the tests that follow
	var handling sync.Mutex
	done := false
	go watchDirForChanges(t.Context(), markdownPostsDirName, []string{markdownFileExtension}, false, func(dwEvent dirWatchEvent) {
		handling.Lock()
		defer handling.Unlock()
		if done {
			return
		}
		defer func() {
			if r := recover(); r != nil {
				failure <- r
			}
		}()
		id := strings.TrimSuffix(filepath.Base(dwEvent.filePath), filepath.Ext(dwEvent.filePath))
		handleMdContentDirWatchEvent(dwEvent, Post, id, config, getResourceLoader(config), watch)
	})
	time.Sleep(100 * time.Millisecond)
	t.Cleanup(func() {
		handling.Lock()
		done = true
		handling.Unlock()
		select {
		case r := <-failure:
			t.Errorf("the watcher must not panic: %v", r)
		default:
		}
	})
	return watch
}

func waitForWatcher(t *testing.T, watch chan watchReloadData) []watchReloadData {
	t.Helper()
	var received []watchReloadData
	for {
		select {
		case data := <-watch:
			received = append(received, data)
		case <-time.After(300 * time.Millisecond):
			return received
		}
	}
}

func TestWatchedSaveByEditor(t *testing.T) {
	write := func(t *testing.T, path string, content string) { writeTestFile(t, path, content) }
	editors := map[string]func(t *testing.T, content string){
		"in place": func(t *testing.T, content string) { write(t, "posts/a.md", content) },
		"temp file with a suffix, old file moved away": func(t *testing.T, content string) {
			write(t, "posts/a.md___tmp___", content)
			renameFile("posts/a.md", "posts/a.md___old___")
			renameFile("posts/a.md___tmp___", "posts/a.md")
			deleteFile("posts/a.md___old___")
		},
		"temp file with another name": func(t *testing.T, content string) {
			write(t, "posts/.stream-ABC123", content)
			renameFile("posts/.stream-ABC123", "posts/a.md")
		},
		"temp file with one more extension": func(t *testing.T, content string) {
			write(t, "posts/a.md.XyZ123", content)
			renameFile("posts/a.md.XyZ123", "posts/a.md")
		},
		"lock file": func(t *testing.T, content string) {
			if err := os.Symlink("user@host.123", "posts/.#a.md"); err != nil {
				t.Skip("symlinks are not supported: ", err)
			}
			write(t, "posts/a.md", content)
			deleteFile("posts/.#a.md")
		},
		"backup file that stays": func(t *testing.T, content string) {
			renameFile("posts/a.md", "posts/a.md~")
			write(t, "posts/a.md", content)
		},
		"backup file": func(t *testing.T, content string) {
			renameFile("posts/a.md", "posts/a.md~")
			write(t, "posts/a.md", content)
			deleteFile("posts/a.md~")
		},
	}
	for name, save := range editors {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                "---\ndate: 2026-01-01\n---\n\nFirst",
				"deploy/media/post/a/1.jpg": "fake",
			})
			config.useThumbs = false
			regenerate(config, getResourceLoader(config))
			watch := watchPosts(t, config)

			save(t, badDatePost)
			waitForWatcher(t, watch)
			requireErrorsContaining(t, currentContentErrors(), "a.md: invalid date")
			if !fileExists("deploy/post/a.html") || !strings.Contains(readTestFile(t, "deploy/post/a.html"), "First") {
				t.Error("the last good version of the post must stay in place")
			}

			save(t, "---\ndate: 2026-01-01\n---\n\nSecond")
			received := waitForWatcher(t, watch)
			if len(currentContentErrors()) > 0 || !strings.Contains(readTestFile(t, "deploy/post/a.html"), "Second") {
				t.Error("the fixed post must be generated, with no error left")
			}
			if len(received) == 0 {
				t.Error("the browser must be notified")
			}
			for _, data := range received {
				if data.Id != "a" || data.Op != dirWatchOpUpdate {
					t.Errorf("saving a post is just an update of that post, got %+v", data)
				}
			}
			if home := readTestFile(t, "deploy/index.html"); strings.Contains(home, "First") || strings.Count(home, "Second") != 1 {
				t.Error("the home page must show the saved version, once")
			}
			requireFiles(t, []string{"deploy/media/post/a/1.jpg"}, true)
		})
	}
}

func TestWatchedRenameKeepsMediaOfBothPosts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/old.md":                "---\ndate: 2026-01-01\n---\n\nText",
		"deploy/media/post/old/1.jpg": "of the renamed post",
		"deploy/media/post/new/2.jpg": "put in place earlier",
	})
	config.useThumbs = false
	regenerate(config, getResourceLoader(config))
	watch := watchPosts(t, config)

	renameFile("posts/old.md", "posts/new.md")
	waitForWatcher(t, watch)

	requireFiles(t, []string{"deploy/post/new.html", "deploy/media/post/old/1.jpg", "deploy/media/post/new/2.jpg"}, true)
	requireFiles(t, []string{"deploy/post/old.html"}, false)
}

func TestWatchedRenameMovesMedia(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/old.md":                "---\ndate: 2026-01-01\n---\n\nText",
		"deploy/media/post/old/1.jpg": "fake",
	})
	config.useThumbs = false
	regenerate(config, getResourceLoader(config))
	watch := watchPosts(t, config)

	renameFile("posts/old.md", "posts/new.md")
	waitForWatcher(t, watch)

	requireFiles(t, []string{"deploy/post/new.html", "deploy/media/post/new/1.jpg"}, true)
	requireFiles(t, []string{"deploy/post/old.html", "deploy/media/post/old/1.jpg"}, false)
}

func TestWatchingMissingDir(t *testing.T) {
	newTestSite(t, nil)
	failure := make(chan any, 1)
	events := make(chan dirWatchEvent, 10)
	dir := filepath.Join(deployDirName, mediaDirName)
	go func() {
		defer func() { failure <- recover() }()
		watchDirForChanges(t.Context(), dir, thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	}()
	select {
	case r := <-failure:
		t.Fatalf("the dir must not be required: %v", r)
	case <-time.After(100 * time.Millisecond):
	}

	createDirIfNotExists(filepath.Join(dir, "post", "a"))
	time.Sleep(100 * time.Millisecond)
	writeTestFile(t, filepath.Join(dir, "post", "a", "1.jpg"), "fake")

	select {
	case event := <-events:
		if event.op != dirWatchOpCreate || !isInDir(filepath.Join(dir, "post", "a", "1.jpg"), event.filePath) {
			t.Errorf("unexpected event: %+v", event)
		}
	case <-time.After(time.Second):
		t.Error("the first media file must be noticed")
	}
}

func openPage(t *testing.T, server *httptest.Server) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+websocketPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	// the handler starts listening for changes right after the handshake
	time.Sleep(50 * time.Millisecond)
	return conn
}

func requireMessage(t *testing.T, conn *websocket.Conn, id string) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var data watchReloadData
	if err := conn.ReadJSON(&data); err != nil {
		t.Fatalf("the page must be notified about %s: %v", id, err)
	}
	if data.Id != id {
		t.Fatalf("expected a message about %s, got %+v", id, data)
	}
}

func notifyPages(t *testing.T, watch chan watchReloadData, id string) {
	t.Helper()
	select {
	case watch <- watchReloadData{Id: id, Op: dirWatchOpUpdate}:
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("the watcher must not get stuck on %s", id)
	}
}

func watchReloadTestServer(t *testing.T) (*httptest.Server, chan watchReloadData) {
	t.Helper()
	config := newTestSite(t, nil)
	watch := make(chan watchReloadData)
	server := httptest.NewServer(newServeMux("localhost:0", false, watch, config, getResourceLoader(config)))
	t.Cleanup(server.Close)
	return server, watch
}

func TestReloadedPageIsNotified(t *testing.T) {
	server, watch := watchReloadTestServer(t)
	page := openPage(t, server)
	for _, id := range []string{"first", "second", "third"} {
		notifyPages(t, watch, id)
		requireMessage(t, page, id)
		// this is what a browser does when it reloads the page
		page.Close()
		page = openPage(t, server)
	}
}

func TestAllOpenPagesAreNotified(t *testing.T) {
	server, watch := watchReloadTestServer(t)
	pages := []*websocket.Conn{openPage(t, server), openPage(t, server), openPage(t, server)}
	for _, id := range []string{"first", "second"} {
		notifyPages(t, watch, id)
		for _, page := range pages {
			requireMessage(t, page, id)
		}
	}
}

func TestWatcherDoesNotWaitForBrowser(t *testing.T) {
	_, watch := watchReloadTestServer(t)
	notifyPages(t, watch, "first")
	notifyPages(t, watch, "second")
}

func servedPageVersion(t *testing.T, server *httptest.Server) string {
	t.Helper()
	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(regexp.QuoteMeta(websocketPath) + `\?version=(\w+)`).FindSubmatch(body)
	if match == nil {
		t.Fatal("the served page must know its version")
	}
	return string(match[1])
}

func openPageVersion(t *testing.T, server *httptest.Server, version string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+websocketPath+"?version="+version, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func reloadsRightAway(t *testing.T, conn *websocket.Conn) bool {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var data watchReloadData
	return conn.ReadJSON(&data) == nil && data.Reload
}

func TestPageThatMissedChangeIsReloaded(t *testing.T) {
	server, watch := watchReloadTestServer(t)
	writeTestFile(t, "deploy/index.html", "<html><head></head><body><main></main></body></html>")

	version := servedPageVersion(t, server)
	if reloadsRightAway(t, openPageVersion(t, server, version)) {
		t.Error("an up to date page must not be reloaded")
	}

	notifyPages(t, watch, "changed while the page was loading")
	time.Sleep(50 * time.Millisecond)
	if !reloadsRightAway(t, openPageVersion(t, server, version)) {
		t.Error("a page that missed a change must be reloaded")
	}
	if reloadsRightAway(t, openPageVersion(t, server, servedPageVersion(t, server))) {
		t.Error("the page must be up to date after it was reloaded")
	}
}

func TestPageOpenedBeforeRestartIsReloaded(t *testing.T) {
	server, _ := watchReloadTestServer(t)
	writeTestFile(t, "deploy/index.html", "<html><head></head><body><main></main></body></html>")
	version := servedPageVersion(t, server)

	restarted, _ := watchReloadTestServer(t)
	if !reloadsRightAway(t, openPageVersion(t, restarted, version)) {
		t.Error("changes made while the server was down must be shown")
	}
}

func servedContentErrors(t *testing.T, mux *http.ServeMux, view siteView) []contentErrorEntry {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/content-errors", nil)
	request.AddCookie(&http.Cookie{Name: siteViewCookieName, Value: string(view)})
	mux.ServeHTTP(recorder, request)
	var errs []contentErrorEntry
	if err := json.Unmarshal(recorder.Body.Bytes(), &errs); err != nil || errs == nil {
		t.Fatalf("expected a JSON list of errors, got HTTP %d: %q", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Error("going back in the browser must not show old errors")
	}
	return errs
}

func TestContentErrorsAreServedAsData(t *testing.T) {
	for mode, admin := range map[string]bool{"admin": true, "watch-reload": false} {
		t.Run(mode, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":        badDatePost,
				"deploy/index.html": "<html><head></head><body><main></main></body></html>",
			})
			var watch chan watchReloadData
			if !admin {
				watch = make(chan watchReloadData)
				defer close(watch)
			}
			mux := newServeMux("localhost:0", admin, watch, config, getResourceLoader(config))

			regenerate(config, getResourceLoader(config))
			errs := servedContentErrors(t, mux, siteViewAll)
			if len(errs) != 1 || errs[0].Source == nil || errs[0].Source.Title != "posts/a.md" || !strings.HasPrefix(errs[0].Text, "invalid date") {
				t.Errorf("expected the invalid date of posts/a.md, got %+v", errs)
			}
			page := httptest.NewRecorder()
			mux.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
			if strings.Contains(page.Body.String(), "invalid date") {
				t.Error("showing the errors is up to the injected scripts")
			}

			writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nFixed")
			regenerate(config, getResourceLoader(config))
			if errs := servedContentErrors(t, mux, siteViewAll); len(errs) != 0 {
				t.Errorf("expected no errors, got %+v", errs)
			}
		})
	}
}

func TestContentErrorsLinkToWhereTheyCanBeFixed(t *testing.T) {
	const text = "---\ndate: 2026-01-01\n---\n\nText"
	config := newTestSite(t, map[string]string{
		"pages/home.md": "Text", "pages/p.md": "Text", "posts/a.md": text, "drafts/posts/d.md": text, "drafts/pages/e.md": "Text",
	})
	config.homePage = "home"
	regenerate(config, getResourceLoader(config))
	mux := newServeMux("localhost:0", true, nil, config, getResourceLoader(config))

	for _, path := range []string{"pages/home.md", "pages/p.md", "posts/a.md", "posts/new.md", "drafts/posts/d.md", "drafts/posts/new-d.md"} {
		writeTestFile(t, path, "---\ndate: 2026-13-45\n---\n\n{media:1.jpg}")
	}
	writeTestFile(t, "posts/only-with-drafts.md", text+" [d]({%page:e%})")
	regenerate(config, getResourceLoader(config))

	for _, view := range []siteView{siteViewAll, siteViewPublished} {
		t.Run(string(view), func(t *testing.T) {
			expected := map[string]string{
				"pages/home.md": "/", "pages/p.md": "/page/p.html", "posts/a.md": "/post/a.html",
				"posts/new.md": "/post/new.html", "posts/only-with-drafts.md": "/post/only-with-drafts.html",
				"drafts/posts/d.md": "/post/d.html", "drafts/posts/new-d.md": "/post/new-d.html",
			}
			if view == siteViewPublished {
				expected["posts/new.md"], expected["posts/only-with-drafts.md"] = "", ""
			}
			got := make(map[string]string)
			for _, entry := range servedContentErrors(t, mux, view) {
				if entry.Source == nil {
					t.Errorf("no file: %+v", entry)
					continue
				}
				got[entry.Source.Title] = entry.Source.URL
				if entry.Text == "" || strings.Contains(entry.Text, ".md") {
					t.Errorf("the file must not be repeated: %+v", entry)
				}
				if entry.Source.URL == "" {
					continue
				}
				request := httptest.NewRequest(http.MethodGet, entry.Source.URL, nil)
				request.AddCookie(&http.Cookie{Name: siteViewCookieName, Value: string(view)})
				page := httptest.NewRecorder()
				mux.ServeHTTP(page, request)
				requireResponse(t, page, http.StatusOK, "Text")
			}
			if !maps.Equal(got, expected) {
				t.Errorf("expected:\n%v\ngot:\n%v", expected, got)
			}
		})
	}
}

func TestContentErrorEntries(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/titled.md": "---\ndate: 2026-13-45\ntitle: \"Trip: *day* 1\"\n---\n\nText", "deploy/post/titled.html": "Text",
		"posts/tabs.md": "---\ntitle:\tTabs\n---\n\nText", "deploy/post/tabs.html": "Text",
		"posts/lines.md": "---\ntitle: |-\n  Two\n  lines\n---\n\nText", "deploy/post/lines.html": "Text",
		"posts/number.md": "---\ntitle: 2026\n---\n\nText", "deploy/post/number.html": "Text",
		"posts/broken.md": "---\ntitle: \"Broken\n---\n\nText", "deploy/post/broken.html": "Text",
		"posts/untitled.MD": "title: Text", "deploy/post/untitled.html": "Text",
		"posts/B 1#.md": "Text", "deploy/post/B 1#.html": "Text",
		"posts/unseen.md":          "---\ntitle: Unseen\n---\n\nText",
		"deploy/post/deleted.html": "Text",
	})
	link := func(title string, url string) *linkingContent { return &linkingContent{Title: title, URL: url} }
	for _, c := range []struct {
		err      string
		expected contentErrorEntry
	}{
		{"posts/titled.md: invalid date: \"x: y\"", contentErrorEntry{link("Trip: *day* 1", "/post/titled.html"), "invalid date: \"x: y\""}},
		{"posts/tabs.md: several\nlines", contentErrorEntry{link("Tabs", "/post/tabs.html"), "several\nlines"}},
		{"posts/lines.md: x", contentErrorEntry{link("Two lines", "/post/lines.html"), "x"}},
		// like on its page, that's no title
		{"posts/number.md: x", contentErrorEntry{link("posts/number.md", "/post/number.html"), "x"}},
		{"posts/broken.md: x", contentErrorEntry{link("posts/broken.md", "/post/broken.html"), "x"}},
		{"posts/untitled.MD: x", contentErrorEntry{link("posts/untitled.MD", "/post/untitled.html"), "x"}},
		{"posts/B 1#.md: invalid ID", contentErrorEntry{link("posts/B 1#.md", "/post/B%201%23.html"), "invalid ID"}},
		{"posts/deleted.md: x", contentErrorEntry{link("posts/deleted.md", "/post/deleted.html"), "x"}},
		// the file is all there is to find it by
		{"posts/unseen.md: x", contentErrorEntry{link("posts/unseen.md", ""), "x"}},
		// these aren't fixed on a single page
		{"include/header.html: links to post \"a\", which is a draft", contentErrorEntry{nil, "include/header.html: links to post \"a\", which is a draft"}},
		{"two files with the same ID: posts/a.md and drafts/posts/a.md", contentErrorEntry{nil, "two files with the same ID: posts/a.md and drafts/posts/a.md"}},
		{"home page not found: 'x'", contentErrorEntry{nil, "home page not found: 'x'"}},
	} {
		if got := contentErrorEntries([]string{c.err}, siteViewAll, config); len(got) != 1 || !reflect.DeepEqual(got[0], c.expected) {
			t.Errorf("%q: expected %+v %+v, got %+v %+v", c.err, c.expected, c.expected.Source, got[0], got[0].Source)
		}
	}
}

func TestDeployButtonDependsOnTheConfig(t *testing.T) {
	config := newTestSite(t, map[string]string{"deploy/index.html": "<html><head></head><body><main></main></body></html>"})
	for _, deployPath := range []string{"", "host:dir", ""} {
		config.deployPath = deployPath
		expected := fmt.Sprintf(`deployCommandAvailable = "%v"`, deployPath != "")
		requireResponse(t, adminRequest(t, config, http.MethodGet, "/", ""), http.StatusOK, expected)
	}
}

func TestContentErrorScriptIsInjectedOnce(t *testing.T) {
	config := newTestSite(t, map[string]string{"deploy/index.html": "<html><head></head><body><main></main></body></html>"})
	watch := make(chan watchReloadData)
	defer close(watch)
	for name, js := range map[string]string{"admin.js": adminJS, "watch-reload.js": watchReloadJS} {
		if strings.Contains(js, "function renderContentErrorBar(") {
			t.Errorf("%s must not have its own copy of the error bar code", name)
		}
	}
	for _, mode := range []struct {
		name     string
		admin    bool
		watch    chan watchReloadData
		expected int
	}{
		{"admin", true, nil, 1},
		{"watch-reload", false, watch, 1},
		{"no flags", false, nil, 0},
	} {
		page := httptest.NewRecorder()
		newServeMux("localhost:0", mode.admin, mode.watch, config, getResourceLoader(config)).
			ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
		if cnt := strings.Count(page.Body.String(), "function renderContentErrorBar("); cnt != mode.expected {
			t.Errorf("%s: expected the error bar code %d time(s), got %d", mode.name, mode.expected, cnt)
		}
	}
}

func TestDeployUpdatesContentErrors(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": badDatePost})
	config.deployPath = "www"

	adminRequest(t, config, http.MethodPost, "/admin-deploy", "")
	requireErrorsContaining(t, currentContentErrors(), "a.md: invalid date")

	// fixed in an external editor, so there was no save in admin
	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nFixed")
	requireErrorsContaining(t, generateSite(config))
	requireErrorsContaining(t, currentContentErrors())
}

func TestWatchedPostMovedAway(t *testing.T) {
	for _, target := range []string{"trash/a.md", "posts/a.txt"} {
		t.Run(target, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                "---\ndate: 2026-01-01\n---\n\nFirst",
				"posts/b.md":                "---\ndate: 2026-01-02\n---\n\nSecond",
				"deploy/media/post/a/1.jpg": "fake",
				"trash/other.md":            "",
			})
			config.useThumbs = false
			regenerate(config, getResourceLoader(config))
			watch := watchPosts(t, config)

			renameFile("posts/a.md", target)
			received := waitForWatcher(t, watch)
			if len(received) != 1 || received[0].Id != "a" || received[0].Op != dirWatchOpDelete {
				t.Errorf("the browser must be told once that the post is gone, got %+v", received)
			}
			requireFiles(t, []string{"deploy/post/a.html"}, false)
			if home := readTestFile(t, "deploy/index.html"); strings.Contains(home, "First") || !strings.Contains(home, "Second") {
				t.Error("the home page must only show the post that is still there")
			}
			requireFiles(t, []string{"deploy/media/post/a/1.jpg"}, true)

			renameFile(target, "posts/a.md")
			waitForWatcher(t, watch)
			requireFiles(t, []string{"deploy/post/a.html", "deploy/media/post/a/1.jpg"}, true)
			if !strings.Contains(readTestFile(t, "deploy/index.html"), "First") {
				t.Error("the post must be back on the home page")
			}
		})
	}
}

func TestWatchedPostDeleted(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                "---\ndate: 2026-01-01\n---\n\nFirst",
		"deploy/media/post/a/1.jpg": "fake",
	})
	config.useThumbs = false
	regenerate(config, getResourceLoader(config))
	watch := watchPosts(t, config)

	deleteFile("posts/a.md")
	waitForWatcher(t, watch)

	requireFiles(t, []string{"deploy/post/a.html"}, false)
	requireFiles(t, []string{"deploy/media/post/a/1.jpg"}, true)
}

// that's how Git changes a file
func TestWatchedPostDeletedAndWrittenAgain(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                "---\ndate: 2026-01-01\n---\n\nFirst",
		"deploy/media/post/a/1.jpg": "fake",
	})
	config.useThumbs = false
	regenerate(config, getResourceLoader(config))
	watch := watchPosts(t, config)

	deleteFile("posts/a.md")
	writeTestFile(t, "posts/a.md", "---\ndate: 2026-01-01\n---\n\nSecond")
	waitForWatcher(t, watch)

	if !strings.Contains(readTestFile(t, "deploy/post/a.html"), "Second") {
		t.Error("the post must be up to date")
	}
	requireFiles(t, []string{"deploy/media/post/a/1.jpg"}, true)
}

func TestWatchedImageDeletedAndWrittenAgain(t *testing.T) {
	config := thumbsTestSite(t)
	for _, dir := range []string{"deploy/media/post/a/", "deploy/media/shared/"} {
		writeTestImage(t, dir+"1.jpg", 40, red, time.Now().Add(-time.Hour))
		writeTestImage(t, dir+"1.jpg-old.jpg", 40, red, time.Now())
	}
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	watch := make(chan watchReloadData, 10)
	for _, dir := range []string{"deploy/media/post/a/", "deploy/media/shared/"} {
		// by the time the deletion is handled, the new file is there already
		writeTestImage(t, dir+"1.jpg", 40, blue, time.Now())
		event := dirWatchEvent{filePath: filepath.FromSlash(dir + "1.jpg"), op: dirWatchOpDelete}
		if strings.Contains(dir, "shared") {
			handleSharedMediaDirWatchEvent(event, config, getResourceLoader(config), watch)
		} else {
			handleContentEntityMediaDirWatchEvent(event, Post, "a", config, getResourceLoader(config), watch)
		}
		requireFiles(t, []string{dir + "1.jpg", dir + "1.jpg-old.jpg"}, true)
		requireImageColor(t, dir+"1.jpg_10_thumb.jpg", blue)

		deleteFile(dir + "1.jpg")
		if strings.Contains(dir, "shared") {
			handleSharedMediaDirWatchEvent(event, config, getResourceLoader(config), watch)
		} else {
			handleContentEntityMediaDirWatchEvent(event, Post, "a", config, getResourceLoader(config), watch)
		}
		requireFiles(t, []string{dir + "1.jpg_10_thumb.jpg"}, false)
		requireFiles(t, []string{dir + "1.jpg-old.jpg"}, true)
	}
}

func TestWatchedImagesInAnyDir(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"})
	config.useThumbs = false
	for path, expected := range map[string]int{
		"deploy/media/1.jpg":            0,
		"deploy/media/own/1.jpg":        0,
		"deploy/media/own/post/1.jpg":   0,
		"deploy/media/post/1.jpg":       0,
		"deploy/media/post/a/sub/1.jpg": 0,
		"deploy/media/post/a/1.jpg":     1,
		"deploy/media/page/x/1.jpg":     1,
		"deploy/media/shared/1.jpg":     1,
	} {
		writeTestFile(t, path, "fake")
		watch := make(chan watchReloadData, 5)
		handleMediaDirWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(path), op: dirWatchOpUpdate}, config, getResourceLoader(config), watch)
		if len(watch) != expected {
			t.Errorf("%s: expected %d message(s), got %d", path, expected, len(watch))
		}
	}
}

// the clean-up bar has to be updated
func TestImagesWithoutPostAreNotified(t *testing.T) {
	config := newTestSite(t, map[string]string{"deploy/media/post/gone/1.jpg": "fake"})
	watch := make(chan watchReloadData, 1)
	handleContentEntityMediaDirWatchEvent(dirWatchEvent{filePath: "deploy/media/post/gone/2.jpg", op: dirWatchOpDelete},
		Post, "gone", config, getResourceLoader(config), watch)
	if received := waitForWatcher(t, watch); len(received) != 1 {
		t.Errorf("expected one message, got %+v", received)
	}
}

func TestReplacedPostIsNotReportedAsDeleted(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"})
	watch := make(chan watchReloadData, 1)
	handleMdContentDirWatchEvent(dirWatchEvent{filePath: filepath.Join("posts", "a.md"), op: dirWatchOpDelete},
		Post, "a", config, getResourceLoader(config), watch)
	// the browser leaves the page of a deleted post
	if received := waitForWatcher(t, watch); len(received) != 1 || received[0].Op != dirWatchOpUpdate {
		t.Errorf("expected an update, got %+v", received)
	}
}

func TestWatchedImageIsReportedOnceItIsComplete(t *testing.T) {
	newTestSite(t, map[string]string{"media/post/a/1.jpg": "old"})
	events := make(chan dirWatchEvent, 100)
	go watchDirForChanges(t.Context(), "media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	time.Sleep(100 * time.Millisecond)

	for path, expectedOp := range map[string]dirWatchOp{"media/post/a/1.jpg": dirWatchOpUpdate, "media/post/a/2.jpg": dirWatchOpCreate} {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		for range 5 {
			if _, err := file.WriteString("part"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = file.Close()
		var received []dirWatchEvent
		for waiting := true; waiting; {
			select {
			case event := <-events:
				received = append(received, event)
			case <-time.After(500 * time.Millisecond):
				waiting = false
			}
		}
		if len(received) != 1 || received[0].op != expectedOp || filepath.ToSlash(received[0].filePath) != path {
			t.Errorf("%s: expected one %q event, got %+v", path, expectedOp, received)
		}
	}
}

func TestWatchedImageMovedAway(t *testing.T) {
	newTestSite(t, map[string]string{"media/post/a/1.jpg": "fake", "trash/other.jpg": ""})
	events := make(chan dirWatchEvent, 10)
	go watchDirForChanges(t.Context(), "media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	time.Sleep(100 * time.Millisecond)

	renameFile("media/post/a/1.jpg", "trash/1.jpg")

	select {
	case event := <-events:
		if event.op != dirWatchOpDelete || filepath.Base(event.filePath) != "1.jpg" {
			t.Errorf("unexpected event: %+v", event)
		}
	case <-time.After(time.Second):
		t.Error("an image that is no longer there must be noticed")
	}
}

func TestWatchedImageMovedToAnotherPost(t *testing.T) {
	newTestSite(t, map[string]string{"media/post/a/1.jpg": "fake", "media/post/b/2.jpg": "fake"})
	events := make(chan dirWatchEvent, 10)
	go watchDirForChanges(t.Context(), "media", thumbImageFileExtensions, true, func(dwEvent dirWatchEvent) { events <- dwEvent })
	time.Sleep(100 * time.Millisecond)

	renameFile("media/post/a/1.jpg", "media/post/b/1.jpg")

	received := map[string]dirWatchOp{}
	for range 2 {
		select {
		case event := <-events:
			received[filepath.ToSlash(event.filePath)] = event.op
		case <-time.After(time.Second):
		}
	}
	if received["media/post/a/1.jpg"] != dirWatchOpDelete || received["media/post/b/1.jpg"] != dirWatchOpCreate {
		t.Errorf("both posts must be updated, got %v", received)
	}
}

func TestSimultaneousUpdates(t *testing.T) {
	files := map[string]string{}
	for i := range 30 {
		files[fmt.Sprintf("posts/post-%02d.md", i)] = "---\ndate: 2026-01-01\n---\n\nText"
	}
	config := newTestSite(t, files)
	config.useThumbs = false
	regenerate(config, getResourceLoader(config))

	post := func(i int) string { return fmt.Sprintf("post-%02d", i) }
	watch := make(chan watchReloadData, 200)
	updates := []func(i int){
		func(i int) {
			handleMdContentDirWatchEvent(dirWatchEvent{filePath: filepath.Join(markdownPostsDirName, post(i)+markdownFileExtension), op: dirWatchOpUpdate},
				Post, post(i), config, getResourceLoader(config), watch)
		},
		func(i int) {
			handleContentEntityMediaDirWatchEvent(dirWatchEvent{filePath: filepath.Join(deployDirName, mediaDirName, "post", post(29-i), "1.jpg"), op: dirWatchOpCreate},
				Post, post(29-i), config, getResourceLoader(config), watch)
		},
		func(i int) {
			handleSharedMediaDirWatchEvent(dirWatchEvent{filePath: filepath.Join(deployDirName, mediaDirName, sharedMediaDirName, "1.jpg"), op: dirWatchOpDelete},
				config, getResourceLoader(config), watch)
		},
		func(i int) {
			adminRequest(t, config, http.MethodPost, fmt.Sprintf("/admin-create?type=post&id=new-%02d", i), "")
		},
		func(i int) {
			adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id="+post(i), "---\ndate: 2026-01-01\n---\n\nEdited")
		},
		func(i int) { adminRequest(t, config, http.MethodGet, "/admin-media?type=post&id="+post(i), "") },
	}
	for i := range 20 {
		var wg sync.WaitGroup
		for _, update := range updates {
			wg.Add(1)
			go func() {
				defer wg.Done()
				update(i)
			}()
		}
		wg.Wait()
	}

	generateSite(config)
	for i := range 20 {
		requireFiles(t, []string{"deploy/post/new-" + fmt.Sprintf("%02d", i) + ".html"}, true)
	}
}

func TestAdminCreateAcceptsOnlyValidIds(t *testing.T) {
	config := newTestSite(t, nil)
	config.homePage = ""
	for _, id := range []string{"my idea", "my.idea", "моя-идея", "a#b", "a&b", "a/b", "../a", ".a", `a\b`, "a\n"} {
		requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&id="+url.QueryEscape(id), ""),
			http.StatusBadRequest, "invalid ID")
	}
	if posts := readDirIfExists(markdownPostsDirName); len(posts) > 0 {
		t.Errorf("no post must be created, got %v", posts)
	}

	createDir(markdownPostsDirName)
	createDir(markdownPagesDirName)
	for _, id := range []string{"my-idea", "My_Idea-2", "2026-01-01"} {
		requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&id="+id, ""), http.StatusCreated, "")
		requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=page&id="+id, ""), http.StatusCreated, "")
	}
}

func TestAdminMediaDeleteRequiresFileName(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                "---\ndate: 2026-01-01\n---\n\nText",
		"deploy/media/post/a/1.mp4": "fake",
	})
	requireResponse(t, adminRequest(t, config, http.MethodDelete, "/admin-media?type=post&id=a&fileName=", ""),
		http.StatusBadRequest, "file name is required")
	requireFiles(t, []string{"deploy/media/post/a/1.mp4"}, true)
}

func TestAdminMediaDeleteOnlyDeletesTheFileAndItsThumbnails(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                              "---\ndate: 2026-01-01\n---\n\nText",
		"deploy/media/post/a/1.jpg":               "fake",
		"deploy/media/post/a/1.jpg_480_thumb.jpg": "fake",
		"deploy/media/post/a/1.jpg-old.jpg":       "fake",
	})
	config.useThumbs = false
	requireResponse(t, adminRequest(t, config, http.MethodDelete, "/admin-media?type=post&id=a&fileName=1.jpg", ""), http.StatusResetContent, "")
	requireFiles(t, []string{"deploy/media/post/a/1.jpg", "deploy/media/post/a/1.jpg_480_thumb.jpg"}, false)
	requireFiles(t, []string{"deploy/media/post/a/1.jpg-old.jpg"}, true)
}

func TestAdminMediaDeleteOfLastImageNextToAnotherFile(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":                  "---\ndate: 2026-01-01\n---\n\nText {media}",
		"deploy/media/post/a/1.jpg":   "fake",
		"deploy/media/post/a/doc.pdf": "",
	})
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config))
	requireResponse(t, adminRequest(t, config, http.MethodDelete, "/admin-media?type=post&id=a&fileName=1.jpg", ""), http.StatusResetContent, "")
	requireFiles(t, []string{"deploy/media/post/a/doc.pdf"}, true)
	if strings.Contains(readTestFile(t, "deploy/post/a.html"), "1.jpg") {
		t.Error("the image must be gone from the page")
	}
}

func TestAdminDeployUploadsTheSite(t *testing.T) {
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is not installed")
	}
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nNew text", "live/old.html": ""})
	live, err := filepath.Abs("live")
	if err != nil {
		t.Fatal(err)
	}
	config.deployPath = live
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-deploy", ""), http.StatusOK, "")
	if !strings.Contains(readTestFile(t, "live/post/a.html"), "New text") {
		t.Error("the current version must be uploaded")
	}
}

func TestAdminDeployIsRefusedWhileThereIsLeftoverMedia(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText", "deploy/media/post/gone/1.mp4": ""})
	config.deployPath = "www"
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-deploy", ""),
		http.StatusUnprocessableEntity, "deploy/media/post/gone: ")
	if pathExists("www") {
		t.Error("nothing must be deployed")
	}
}

func TestLeftoverMediaCanBeDeletedInBothModes(t *testing.T) {
	for _, admin := range []bool{true, false} {
		t.Run(fmt.Sprintf("admin=%v", admin), func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                     "---\ndate: 2026-01-01\n---\n\nText",
				"deploy/media/post/a/1.mp4":      "",
				"deploy/media/post/gone/1.mp4":   "",
				"deploy/media/page/a/1.mp4":      "",
				"deploy/media/shared/1.mp4":      "",
				"deploy/media/post/my dir/1.mp4": "",
			})
			var watch chan watchReloadData
			if !admin {
				watch = make(chan watchReloadData)
				defer close(watch)
			}
			mux := newServeMux("localhost:0", admin, watch, config, getResourceLoader(config))
			request := func(method string, url string) *httptest.ResponseRecorder {
				recorder := httptest.NewRecorder()
				mux.ServeHTTP(recorder, httptest.NewRequest(method, url, nil))
				return recorder
			}
			requireResponse(t, request(http.MethodGet, "/clean-up"), http.StatusOK,
				`[{"type":"page","id":"a","dir":"deploy/media/page/a"},{"type":"post","id":"gone","dir":"deploy/media/post/gone"},{"type":"post","id":"my dir","dir":"deploy/media/post/my dir"}]`)

			for _, query := range []string{"type=post&id=a", "type=post&id=..%2Fshared", "type=post&id=", "type=&id=shared", "type=post&id=.", "type=post&id=missing"} {
				requireResponse(t, request(http.MethodDelete, "/clean-up?"+query), http.StatusConflict, "")
			}
			// a link or a form on any other site can send these
			request(http.MethodPost, "/clean-up?type=post&id=gone")
			requireFiles(t, []string{"deploy/media/post/a/1.mp4", "deploy/media/post/gone/1.mp4", "deploy/media/page/a/1.mp4", "deploy/media/shared/1.mp4", "posts/a.md"}, true)

			requireResponse(t, request(http.MethodDelete, "/clean-up?type=post&id=gone"), http.StatusNoContent, "")
			requireResponse(t, request(http.MethodDelete, "/clean-up?type=page&id=a"), http.StatusNoContent, "")
			requireResponse(t, request(http.MethodDelete, "/clean-up?type=post&id=my%20dir"), http.StatusNoContent, "")
			requireFiles(t, []string{"deploy/media/post/gone/1.mp4", "deploy/media/page/a/1.mp4", "deploy/media/post/my dir/1.mp4"}, false)
			requireFiles(t, []string{"deploy/media/post/a/1.mp4"}, true)
			requireResponse(t, request(http.MethodGet, "/clean-up"), http.StatusOK, "[]")
		})
	}
}

func TestLeftoverMediaFilesCanBeReviewed(t *testing.T) {
	for _, admin := range []bool{true, false} {
		t.Run(fmt.Sprintf("admin=%v", admin), func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md":                                        "---\ndate: 2026-01-01\n---\n\nText",
				"deploy/media/post/a/1.jpg":                         "",
				"deploy/media/shared/1.jpg":                         "",
				"deploy/media/post/c#1/1.jpg":                       "",
				"deploy/media/post/c#1/1.jpg_480_thumb.jpg":         "",
				"deploy/media/post/c#1/2.mp4":                       "",
				"deploy/media/post/c#1/notes.pdf":                   "",
				"deploy/media/post/c#1/originals/50% 1.PNG":         "",
				"deploy/media/post/c#1/2.jpg_480_thumb.jpg":         "",
				"deploy/media/post/c#1/cat_300_thumb.jpg":           "",
				"deploy/media/post/only-thumbs/1.jpg_480_thumb.jpg": "",
			})
			var watch chan watchReloadData
			if !admin {
				watch = make(chan watchReloadData)
				defer close(watch)
			}
			mux := newServeMux("localhost:0", admin, watch, config, getResourceLoader(config))
			request := func(url string) *httptest.ResponseRecorder {
				recorder := httptest.NewRecorder()
				mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, url, nil))
				return recorder
			}
			response := request("/clean-up/files?type=post&id=c%231")
			requireResponse(t, response, http.StatusOK, "")
			var files []leftoverFile
			if err := json.Unmarshal(response.Body.Bytes(), &files); err != nil {
				t.Fatal(err)
			}
			base := "/media/post/c%231/"
			expected := []leftoverFile{
				{Name: "1.jpg", Kind: "image", Uri: base + "1.jpg", PreviewUri: base + "1.jpg_480_thumb.jpg"},
				{Name: "2.mp4", Kind: "video", Uri: base + "2.mp4", PreviewUri: base + "2.mp4"},
				{Name: "cat_300_thumb.jpg", Kind: "image", Uri: base + "cat_300_thumb.jpg", PreviewUri: base + "cat_300_thumb.jpg"},
				{Name: "notes.pdf", Kind: "other", Uri: base + "notes.pdf", PreviewUri: base + "notes.pdf"},
				{Name: "originals/50% 1.PNG", Kind: "image", Uri: base + "originals/50%25%201.PNG", PreviewUri: base + "originals/50%25%201.PNG"},
			}
			if !slices.Equal(files, expected) {
				t.Errorf("expected:\n%v\ngot:\n%v", expected, files)
			}

			for _, query := range []string{"type=post&id=a", "type=post&id=..%2Fshared", "type=post&id=", "type=&id=shared", "type=post&id=missing", "type=post&id=only-thumbs"} {
				requireResponse(t, request("/clean-up/files?"+query), http.StatusConflict, "")
			}
		})
	}
}

func TestInjectedScripts(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText", "drafts/posts/d.md": "Text"})
	requireErrorsContaining(t, generateSite(config))
	watch := make(chan watchReloadData)
	defer close(watch)
	admin := []string{"function showContentDialog(", "function adminDelete("}
	both := []string{"function addStickyBar(", "function renderContentErrorBar(", "function updateCleanUpBar(", "function renderStateIcon("}
	watching := []string{"function reloadEntry("}
	for _, mode := range []struct {
		name     string
		admin    bool
		watch    chan watchReloadData
		expected []string
	}{
		{"admin", true, nil, slices.Concat(both, admin)},
		{"watch-reload", false, watch, slices.Concat(both, watching)},
		{"no flags", false, nil, nil},
	} {
		initServedSite(config, getResourceLoader(config))
		content := get(newServeMux("localhost:0", mode.admin, mode.watch, config, getResourceLoader(config)), "/post/a.html").Body.String()
		for _, function := range slices.Concat(both, admin, watching) {
			expected := 0
			if slices.Contains(mode.expected, function) {
				expected = 1
			}
			if cnt := strings.Count(content, function); cnt != expected {
				t.Errorf("%s: expected %q %d time(s), got %d", mode.name, function, expected, cnt)
			}
		}
	}
	check(filepath.WalkDir("deploy", func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Base(path) != searchJSFileName {
			for _, function := range slices.Concat(both, admin, watching) {
				if strings.Contains(readTestFile(t, path), function) {
					t.Errorf("%s must not contain %q", path, function)
				}
			}
		}
		return err
	}))
}

func TestStickyBarsScriptComesBeforeTheScriptsUsingIt(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"})
	requireErrorsContaining(t, generateSite(config))
	content := adminRequest(t, config, http.MethodGet, "/post/a.html", "").Body.String()
	last := -1
	for _, function := range []string{"function addStickyBar(", "function showLinkBar(", "function updateContentErrorBar(", "function updateCleanUpBar(", "function renderStateIcon(", "function showContentDialog(", "function adminDelete("} {
		if strings.Count(content, function) != 1 {
			t.Errorf("expected %q once", function)
		}
		position := strings.Index(content, function)
		if position < last {
			t.Errorf("%q comes too early", function)
		}
		last = position
	}
}

// watchSite watches all the dirs that `serve --watch-reload` does, see watchPosts.
func watchSite(t *testing.T, config appConfig) chan watchReloadData {
	t.Helper()
	failure := make(chan any, 100)
	watch := make(chan watchReloadData, 1000)
	var handling sync.Mutex
	done := false
	resLoader := getResourceLoader(config)
	initServedSite(config, resLoader)
	watchContentDirs(t.Context(), func(dwEvent dirWatchEvent) {
		handling.Lock()
		defer handling.Unlock()
		if done {
			return
		}
		defer func() {
			if r := recover(); r != nil {
				failure <- fmt.Sprintf("%v\n%s", r, debug.Stack())
			}
		}()
		handleWatchEvent(dwEvent, config, resLoader, watch)
	})
	time.Sleep(100 * time.Millisecond)
	t.Cleanup(func() {
		handling.Lock()
		done = true
		handling.Unlock()
		for len(failure) > 0 {
			t.Errorf("the watcher must not panic: %v", <-failure)
		}
	})
	return watch
}

func served(config appConfig, url string) string {
	return get(newServeMux("localhost:0", false, make(chan watchReloadData), config, getResourceLoader(config)), url).Body.String()
}

func TestWatchedMediaFolders(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "Text {media}", "posts/b.md": datePrefix + "Text {media}", "drafts/posts/d.md": datePrefix + "Text {media}", "drafts/posts/e.md": datePrefix + "Text {media}",
	})
	config.useThumbs = false
	for _, id := range []string{"a", "d"} {
		writeTestImage(t, "outside/"+id+"/new.jpg", 40, red, time.Now())
		writeTestFile(t, "outside/"+id+"/sub/new.txt", "")
	}
	dirs := map[string]string{"a": "deploy/media/post/", "d": "drafts/media/post/"}
	for _, dir := range dirs {
		createDir(dir)
	}
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	watch := watchSite(t, config)
	others := map[string]string{"a": "b", "d": "e"}

	for _, step := range []struct {
		name   string
		change func(dir string, id string)
		shown  func(id string) string
	}{
		{"moved in", func(dir string, id string) { renameFile("outside/"+id, dir+id) }, func(id string) string { return id }},
		{"renamed", func(dir string, id string) { renameFile(dir+id, dir+others[id]) }, func(id string) string { return others[id] }},
		{"moved out", func(dir string, id string) { renameFile(dir+others[id], "outside/"+id) }, func(string) string { return "" }},
		{"copied", func(dir string, id string) { createDir(dir + id + "/sub"); copyDir("outside/"+id, dir+id) }, func(id string) string { return id }},
	} {
		waitForWatcher(t, watch)
		for id, dir := range dirs {
			step.change(dir, id)
		}
		received := waitForWatcher(t, watch)
		if len(received) != 2 {
			t.Errorf("%s: expected one message each, got %+v", step.name, received)
		}
		for _, data := range received {
			// two posts are affected if a folder is renamed
			if data.Op != dirWatchOpUpdate || data.Reload != (step.name == "renamed") || data.Reload == (data.Id != "") {
				t.Errorf("%s: unexpected message: %+v", step.name, data)
			}
		}
		for id := range dirs {
			for _, postId := range []string{id, others[id]} {
				expected := postId == step.shown(id)
				if strings.Contains(served(config, "/post/"+postId+".html"), "/media/post/"+postId+"/new.jpg") != expected {
					t.Errorf("%s: /post/%s.html: expected image = %v", step.name, postId, expected)
				}
			}
		}
	}

	waitForWatcher(t, watch)
	writeTestFile(t, "outside/d/later.jpg", "")
	createDir("deploy/media/own/dir")
	createDir("drafts/media/post/empty")
	if received := waitForWatcher(t, watch); len(received) > 0 {
		t.Errorf("nothing of this matters, got %+v", received)
	}
}

func TestAllMediaFormatsAreWatched(t *testing.T) {
	writeMedia := func(t *testing.T, path string) {
		if slices.Contains(thumbImageFileExtensions, filepath.Ext(path)) {
			writeTestImage(t, path, 40, red, time.Now())
		} else {
			writeTestFile(t, path, "fake")
		}
	}
	for name, dirs := range map[string]struct{ content, media string }{
		"new folder of a post":       {"posts/", "deploy/media/post/"},
		"existing folder of a draft": {"drafts/posts/", "drafts/media/post/"},
	} {
		t.Run(name, func(t *testing.T) {
			// one post for each format: an update of one of them must not hide that another one is missing
			files := make(map[string]string)
			for _, ext := range mediaFileExtensions {
				files[dirs.content+"a"+ext[1:]+".md"] = "---\ndate: 2026-01-01\n---\n\n{media}"
			}
			config := newTestSite(t, files)
			if strings.HasPrefix(name, "existing") {
				for _, ext := range mediaFileExtensions {
					createDirIfNotExists(dirs.media + "a" + ext[1:])
				}
			}
			watch := watchSite(t, config)
			requireShown := func(expected bool) {
				t.Helper()
				for _, ext := range mediaFileExtensions {
					if strings.Contains(served(config, "/post/a"+ext[1:]+".html"), "new"+ext) != expected {
						t.Errorf("new%s: expected to be shown: %v", ext, expected)
					}
				}
			}

			for _, ext := range mediaFileExtensions {
				writeMedia(t, dirs.media+"a"+ext[1:]+"/new"+ext)
			}
			waitForWatcher(t, watch)
			requireShown(true)

			for _, ext := range mediaFileExtensions {
				deleteFile(dirs.media + "a" + ext[1:] + "/new" + ext)
			}
			waitForWatcher(t, watch)
			requireShown(false)
		})
	}
	t.Run("shared", func(t *testing.T) {
		watch := watchSite(t, newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText"}))
		for _, ext := range mediaFileExtensions {
			writeMedia(t, "deploy/media/shared/new"+ext)
			if len(waitForWatcher(t, watch)) == 0 {
				t.Errorf("new%s must be noticed", ext)
			}
		}
	})
}

func TestWatchedDrafts(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "Text", "deploy/media/post/a/1.jpg": "", "drafts/posts/other.md": "Text", "drafts/media/post/other/1.jpg": "",
	})
	config.useThumbs = false
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	watch := watchSite(t, config)
	draftByName := map[string]bool{"post": false, "draft": true}
	path := func(name string, suffix string) string {
		return markdownFilePath(contentRef{Post, name + suffix}, draftByName[name])
	}
	image := func(name string, suffix string) string {
		return mediaDirPath(contentRef{Post, name + suffix}, draftByName[name]) + "/1.jpg"
	}
	for _, step := range []struct {
		name    string
		change  func(name string)
		suffix  string
		op      dirWatchOp
		content string
	}{
		{"create", func(name string) { writeTestFile(t, path(name, ""), datePrefix+"First {media}") }, "", dirWatchOpCreate, "First"},
		{"add an image", func(name string) { writeTestFile(t, image(name, ""), "") }, "", dirWatchOpUpdate, "1.jpg"},
		{"change", func(name string) { writeTestFile(t, path(name, ""), datePrefix+"Second {media}") }, "", dirWatchOpUpdate, "Second"},
		{"replace", func(name string) {
			renameFile(path(name, ""), path(name, "")+"~")
			writeTestFile(t, path(name, ""), datePrefix+"Third {media}")
			deleteFile(path(name, "") + "~")
		}, "", dirWatchOpUpdate, "Third"},
		{"rename", func(name string) { renameFile(path(name, ""), path(name, "-2")) }, "-2", dirWatchOpRename, "/media/post/%s/1.jpg"},
		{"delete the image", func(name string) { deleteFile(image(name, "-2")) }, "-2", dirWatchOpUpdate, "Third"},
		{"delete", func(name string) { deleteFile(path(name, "-2")) }, "-2", dirWatchOpDelete, ""},
	} {
		// one at a time, since each update of the site covers all the files that have changed by then
		for name, draft := range draftByName {
			step.change(name)
			messages := waitForWatcher(t, watch)
			id := name + step.suffix
			if len(messages) == 0 || messages[0].Op != step.op || slices.ContainsFunc(messages, func(data watchReloadData) bool {
				return data.Id != id || data.Op != step.op && data.Op != dirWatchOpUpdate
			}) {
				t.Errorf("%s: %s: expected %q, got %+v", step.name, id, step.op, messages)
			}
			body := served(config, "/post/"+id+".html")
			if step.content == "" && body != "" || !strings.Contains(body, strings.ReplaceAll(step.content, "%s", id)) {
				t.Errorf("%s: %s: expected %q in:\n%.200s", step.name, name, step.content, body)
			}
			if step.name == "delete the image" && strings.Contains(body, "1.jpg") {
				t.Errorf("%s: the image is gone", name)
			}
			listChanged := draft && slices.Contains([]string{"create", "rename", "delete"}, step.name)
			if hasReload := slices.ContainsFunc(messages, func(data watchReloadData) bool { return data.Reload }); hasReload != listChanged {
				t.Errorf("%s: only a change of the list of drafts takes a reload, got %+v", step.name, messages)
			}
			requireFiles(t, []string{markdownFilePath(contentRef{Post, id}, !draft)}, false)
			if draft {
				requireFiles(t, []string{"deploy/post/" + id + ".html", "deploy/media/post/" + id + "/1.jpg"}, false)
			}
		}
	}
}

func TestMovedByHand(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/z.md": datePrefix + "Text"})
	config.useThumbs = false
	type moveCase struct {
		ref                          contentRef
		toDraft, imagesFirst, byCopy bool
	}
	var cases []moveCase
	for i := range 8 {
		c := moveCase{contentRef{Post, fmt.Sprintf("p%d", i)}, i&1 != 0, i&2 != 0, i&4 != 0}
		cases = append(cases, c)
		writeTestFile(t, markdownFilePath(c.ref, !c.toDraft), datePrefix+"Text-"+c.ref.id+" {media}")
		writeTestFile(t, mediaDirPath(c.ref, !c.toDraft)+"/1.jpg", c.ref.id)
		writeTestFile(t, mediaDirPath(c.ref, !c.toDraft)+"/notes.txt", c.ref.id)
	}
	requireErrorsContaining(t, generateSite(config))
	resetServerState()
	watch := watchSite(t, config)
	move := func(c moveCase, images bool) {
		from, to := markdownFilePath(c.ref, !c.toDraft), markdownFilePath(c.ref, c.toDraft)
		if images {
			from, to = mediaDirPath(c.ref, !c.toDraft), mediaDirPath(c.ref, c.toDraft)
		}
		createDirIfNotExists(filepath.Dir(to))
		switch {
		case !c.byCopy:
			renameFile(from, to)
		case images:
			createDirIfNotExists(to)
			copyDir(from, to)
			deleteIfExists(from)
		default:
			writeTestFile(t, to, readTestFile(t, from))
			deleteFile(from)
		}
	}
	for _, c := range cases {
		move(c, c.imagesFirst)
	}
	halfMoved := waitForWatcher(t, watch)
	if errs := currentContentErrors(); len(errs) != len(cases) {
		t.Errorf("each of these is only half-moved, got:\n%s", strings.Join(errs, "\n"))
	}
	for _, c := range cases {
		move(c, !c.imagesFirst)
	}
	moved := waitForWatcher(t, watch)

	requireErrorsContaining(t, currentContentErrors())
	for _, messages := range [][]watchReloadData{halfMoved, moved} {
		if !slices.ContainsFunc(messages, func(data watchReloadData) bool { return data.Reload }) {
			t.Errorf("the browser has to be reloaded, got %+v", messages)
		}
		for _, data := range messages {
			if data.Op == dirWatchOpDelete || data.Op == dirWatchOpRename {
				t.Errorf("nothing was ever gone, got %+v", data)
			}
		}
	}
	for _, c := range cases {
		requireFiles(t, []string{markdownFilePath(c.ref, c.toDraft), mediaDirPath(c.ref, c.toDraft) + "/1.jpg", mediaDirPath(c.ref, c.toDraft) + "/notes.txt"}, true)
		requireFiles(t, []string{markdownFilePath(c.ref, !c.toDraft), mediaDirPath(c.ref, !c.toDraft) + "/1.jpg"}, false)
		body := served(config, contentPath(c.ref))
		if !strings.Contains(body, "Text-"+c.ref.id) || !strings.Contains(body, "/media/post/"+c.ref.id+"/1.jpg") {
			t.Errorf("%+v: must be shown with its image, got:\n%.200s", c, body)
		}
	}
	deployed := filesIn(t, "deploy")
	resetServerState()
	requireErrorsContaining(t, generateSite(config))
	requireSameFiles(t, filesIn(t, "deploy"), deployed)
}

// Git deletes a folder along with the last file in it.
func TestWatchedFoldersThatComeBack(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text"})
	config.useThumbs = false
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	watch := watchSite(t, config)
	for name, pause := range map[string]time.Duration{"right away": 0, "later": 400 * time.Millisecond} {
		if err := errors.Join(os.RemoveAll("posts"), os.RemoveAll("drafts")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(pause)
		text := "New-" + strings.ReplaceAll(name, " ", "-")
		writeTestFile(t, "posts/a.md", datePrefix+text)
		writeTestFile(t, "drafts/posts/d.md", datePrefix+text)
		waitForWatcher(t, watch)
		for _, url := range []string{"/post/a.html", "/post/d.html"} {
			if !strings.Contains(served(config, url), text) {
				t.Errorf("%s: %s is not up to date", name, url)
			}
		}
	}
}

func TestFilesDeletedByAnotherProcess(t *testing.T) {
	newTestSite(t, nil)
	deleteFile("gone.txt")
	createDir("deploy/post")
	for _, path := range []string{"deploy/page/x.html", "deploy/post/x.html"} {
		// the folder may be deleted right after it was created
		writeDataToFileIfChanged(path, []byte("text"))
		if content := readTestFile(t, path); content != "text" {
			t.Errorf("%s: got %q", path, content)
		}
	}
}

func TestCommandsWhileServing(t *testing.T) {
	config := commandTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text-D {media}", "drafts/posts/e.md": "Text"})
	for i := range 3 {
		writeTestImage(t, fmt.Sprintf("drafts/media/post/d/%d.jpg", i), 600, red, time.Now())
	}
	config = readConfig()
	requireErrorsContaining(t, generateSite(config))
	watch := watchSite(t, config)
	for range 5 {
		for _, command := range []string{"publish", "unpublish"} {
			if result := runCommand(t, "", command, "post", "d"); result.exitCode != 0 {
				t.Fatalf("%s: exit code %d:\n%s\n%s", command, result.exitCode, result.stdout, result.stderr)
			}
		}
	}
	if result := runCommand(t, "", "publish", "post", "d", "new"); result.exitCode != 0 {
		t.Fatalf("exit code %d:\n%s", result.exitCode, result.stdout)
	}
	waitForWatcher(t, watch)
	requireErrorsContaining(t, currentContentErrors())
	requireFiles(t, []string{"posts/new.md", "deploy/media/post/new/0.jpg", "deploy/media/post/new/2.jpg", "drafts/posts/e.md", "deploy/post/new.html"}, true)
	requireFiles(t, []string{"drafts/posts/d.md", "drafts/media/post/d/0.jpg", "posts/d.md", "deploy/media/post/d/0.jpg", "deploy/post/d.html"}, false)
	deployed := filesIn(t, "deploy")
	resetServerState()
	requireErrorsContaining(t, generateSite(config))
	requireSameFiles(t, filesIn(t, "deploy"), deployed)
}

func TestImagesOfWatchedFoldersAreResized(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text"})
	config.resizeOrigImages = true
	config.maxImgSize = 30
	config.useThumbs = false
	paths := []string{"deploy/media/post/a/1.jpg", "deploy/media/shared/1.jpg", "drafts/media/post/d/1.jpg"}
	for _, path := range append(paths, "deploy/media/own/1.jpg", "deploy/media/post/a/sub/1.jpg") {
		writeTestImage(t, filepath.Join("outside", path), 40, red, time.Now())
	}
	requireErrorsContaining(t, regenerate(config, getResourceLoader(config)))
	watch := watchSite(t, config)
	for _, dir := range []string{"deploy/media", "drafts/media"} {
		copyDir(filepath.Join("outside", dir), dir)
	}
	waitForWatcher(t, watch)
	for _, path := range paths {
		requireImageSize(t, path, 30, 30)
	}
	requireImageSize(t, "deploy/media/own/1.jpg", 40, 40)
	requireImageSize(t, "deploy/media/post/a/sub/1.jpg", 40, 40)
}

func TestWatchedDraftMistakeReloadsTheBrowser(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Good"})
	initServedSite(config, getResourceLoader(config))
	watch := make(chan watchReloadData, 1)
	for _, step := range []struct {
		text   string
		reload bool
	}{{badDatePost, true}, {datePrefix + "Fixed", true}, {datePrefix + "Changed", false}, {"---\ndate: 2026-01-01\ntitle: New title\n---\nChanged", true}} {
		writeTestFile(t, "drafts/posts/d.md", step.text)
		handleWatchEvent(dirWatchEvent{filePath: filepath.Join("drafts", "posts", "d.md"), op: dirWatchOpUpdate}, config, getResourceLoader(config), watch)
		if data := <-watch; data.Reload != step.reload || data.Id != "d" || data.Op != dirWatchOpUpdate {
			t.Errorf("%q: expected reload = %v, got %+v", step.text, step.reload, data)
		}
	}
}

func TestDraftDeletedByHand(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text {media}", "drafts/media/post/d/1.jpg": ""})
	config.useThumbs = false
	requireErrorsContaining(t, generateSite(config))
	watch := watchSite(t, config)
	deleteFile("drafts/posts/d.md")
	if received := waitForWatcher(t, watch); len(received) != 1 || received[0].Op != dirWatchOpDelete || !received[0].Reload {
		t.Errorf("expected one deletion, got %+v", received)
	}
	if served(config, "/post/d.html") != "" {
		t.Error("the page must be gone")
	}
	requireFiles(t, []string{"drafts/media/post/d/1.jpg"}, true)
	requireErrorsContaining(t, currentContentErrors())
	requireErrorsContaining(t, generateSite(config))
}

func TestFilesInOtherDirsOfDraftsAreIgnored(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text"})
	watch := make(chan watchReloadData, 10)
	for _, path := range []string{"drafts/x.md", "drafts/notes/x.md", "drafts/1.jpg", "drafts/posts/1.jpg", "drafts/media/1.jpg", "drafts/media/shared/1.jpg", "drafts/media/post/x.md"} {
		writeTestFile(t, path, "")
		handleWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(path), op: dirWatchOpCreate}, config, getResourceLoader(config), watch)
	}
	for _, path := range []string{"drafts/notes", "deploy/media/own", "deploy/media/post/a/sub"} {
		createDirIfNotExists(path)
		handleWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(path), op: dirWatchOpDelete, isDir: true}, config, getResourceLoader(config), watch)
	}
	if len(watch) > 0 {
		t.Errorf("mbgen doesn't use these files, got %+v", <-watch)
	}
}

func TestPageOfWatchedDraftIsDeletedWhileTheSiteWaits(t *testing.T) {
	config := versionsTestSite(t)
	resLoader := getResourceLoader(config)
	writeTestFile(t, "posts/a.md", taggedPost("2026-13-45", "New-A"))
	writeTestFile(t, "drafts/posts/c.md", taggedPost("2026-01-04", "Draft-C"))
	createDir("drafts/pages")
	renameFile("posts/b.md", "drafts/posts/b.md")
	deleteFile("drafts/posts/c.md")
	resetServerState()
	initServedSite(config, resLoader)
	requireFiles(t, []string{"deploy/post/b.html", "deploy/post/c.html"}, true)
	watch := make(chan watchReloadData, 10)
	for _, path := range []string{"posts/b.md", "drafts/posts/c.md"} {
		handleWatchEvent(dirWatchEvent{filePath: filepath.FromSlash(path), op: dirWatchOpDelete}, config, resLoader, watch)
	}
	requireFiles(t, []string{"deploy/post/b.html"}, false)
	requireFiles(t, []string{"deploy/post/c.html"}, true)
}

func TestOrphanedMediaOfDrafts(t *testing.T) {
	for _, admin := range []bool{true, false} {
		t.Run(fmt.Sprintf("admin=%v", admin), func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text",
				"deploy/media/post/x/1.jpg": "published", "deploy/media/post/x/1.jpg_480_thumb.jpg": "published thumb",
				"drafts/media/post/x/1.jpg": "draft", "drafts/media/post/x/1.jpg_480_thumb.jpg": "draft thumb", "drafts/media/post/x/sub/2.mp4": "draft video",
				"drafts/media/post/a/1.jpg": "", "deploy/media/post/d/1.jpg": "",
			})
			initServedSite(config, getResourceLoader(config))
			var watch chan watchReloadData
			if !admin {
				watch = make(chan watchReloadData)
				defer close(watch)
			}
			mux := newServeMux("localhost:0", admin, watch, config, getResourceLoader(config))
			request := func(method string, url string) *httptest.ResponseRecorder {
				recorder := httptest.NewRecorder()
				mux.ServeHTTP(recorder, httptest.NewRequest(method, url, nil))
				return recorder
			}
			requireResponse(t, request(http.MethodGet, "/clean-up"), http.StatusOK,
				`[{"type":"post","id":"x","dir":"deploy/media/post/x"},{"type":"post","id":"x","dir":"drafts/media/post/x","draft":true}]`)
			for query, expected := range map[string][]string{
				"type=post&id=x":            {"published", "published thumb"},
				"type=post&id=x&draft=true": {"draft", "draft thumb", "draft video", "draft video"},
			} {
				response := request(http.MethodGet, "/clean-up/files?"+query)
				requireResponse(t, response, http.StatusOK, "")
				var files []leftoverFile
				if err := json.Unmarshal(response.Body.Bytes(), &files); err != nil {
					t.Fatal(err)
				}
				var shown []string
				for _, file := range files {
					shown = append(shown, request(http.MethodGet, file.Uri).Body.String(), request(http.MethodGet, file.PreviewUri).Body.String())
				}
				if !slices.Equal(shown, expected) {
					t.Errorf("%s: expected %q, got %q", query, expected, shown)
				}
			}
			for _, query := range []string{"type=post&id=a&draft=true", "type=post&id=d&draft=true", "type=post&id=d", "type=post&id=..&draft=true"} {
				requireResponse(t, request(http.MethodDelete, "/clean-up?"+query), http.StatusConflict, "")
			}
			requireResponse(t, request(http.MethodDelete, "/clean-up?type=post&id=x&draft=true"), http.StatusNoContent, "")
			requireFiles(t, []string{"drafts/media/post/x/1.jpg"}, false)
			requireFiles(t, []string{"deploy/media/post/x/1.jpg", "drafts/media/post/a/1.jpg", "deploy/media/post/d/1.jpg"}, true)
		})
	}
}
