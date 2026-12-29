package app

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var bothTypes = []contentEntityType{Page, Post}

func typeName(ceType contentEntityType) string {
	return strings.ToLower(ceType.String())
}

func allFiles(t *testing.T) map[string]string {
	t.Helper()
	return filesIn(t, ".")
}

var newContentTimeRegexp = regexp.MustCompile(`(?m)^(date|time): .*$`)

func TestCreate(t *testing.T) {
	for _, ceType := range bothTypes {
		for _, draft := range []bool{false, true} {
			ref := contentRef{ceType, "my-idea"}
			texts := make(map[string]string)
			for name, create := range map[string]func(config appConfig) error{
				"function": func(config appConfig) error { return createContent(ref, draft, config, getResourceLoader(config)) },
				"command": func(config appConfig) error {
					args := []string{typeName(ceType), ref.id}
					if draft {
						args = append(args, "--draft")
					}
					_create(config, args...)
					return nil
				},
				"admin": func(config appConfig) error {
					query := "/admin-create?type=" + typeName(ceType) + "&id=" + ref.id
					if draft {
						query += "&draft=true"
					}
					response := adminRequest(t, config, http.MethodPost, query, "")
					requireResponse(t, response, http.StatusCreated, "")
					if location := response.Header().Get("Location"); location != contentPath(ref) {
						t.Errorf("unexpected location: %s", location)
					}
					return nil
				},
			} {
				t.Run(ref.String()+" "+markdownFilePath(ref, draft)+" "+name, func(t *testing.T) {
					config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nText", "drafts/posts/links.md": "[x](" + contentPath(ref) + ")"})
					if err := create(config); err != nil {
						t.Fatal(err)
					}
					requireFiles(t, []string{markdownFilePath(ref, draft)}, true)
					requireFiles(t, []string{markdownFilePath(ref, !draft)}, false)
					texts[name] = newContentTimeRegexp.ReplaceAllString(readTestFile(t, markdownFilePath(ref, draft)), "$1")
					if name == "admin" {
						requireFiles(t, []string{"deploy" + contentPath(ref)}, !draft)
						requireResponse(t, adminRequest(t, config, http.MethodGet, contentPath(ref), ""), http.StatusOK, "New "+typeName(ceType)+" content")
					} else {
						requireFiles(t, []string{"deploy" + contentPath(ref)}, false)
					}
				})
			}
			if len(texts) != 3 || texts["function"] != texts["command"] || texts["function"] != texts["admin"] {
				t.Errorf("%s: expected the same text each time, got %q", ref, texts)
			}
		}
	}
}

func TestNewContentText(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	for ceType, expected := range map[contentEntityType]string{
		Post: "---\ndate: 2026-01-02\ntime: 03:04:05\ntitle: New post title\n\n---\n\nNew post content\n\n{media}",
		Page: "---\ntitle: New page title\n\n---\n\nNew page content\n\n{media}",
	} {
		if text := string(newContentText(ceType, now)); text != expected {
			t.Errorf("expected %q, got %q", expected, text)
		}
	}
}

func TestCreateIsRefused(t *testing.T) {
	const either, onlyDraft, onlyPublished = "", "draft", "published"
	for name, test := range map[string]struct {
		only   string
		files  map[string]string
		id     string
		status int
		reason string
	}{
		"ID of a published post":   {either, map[string]string{"posts/x.md": "Text"}, "x", http.StatusConflict, `post "x" already exists: posts/x.md`},
		"ID of a draft":            {either, map[string]string{"drafts/posts/x.md": "Text"}, "x", http.StatusConflict, `post "x" already exists: drafts/posts/x.md`},
		"ID of a post and a draft": {either, map[string]string{"posts/x.md": "Text", "drafts/posts/x.md": "Text"}, "x", http.StatusConflict, "two files with the same ID: posts/x.md and drafts/posts/x.md"},
		"invalid ID":               {either, nil, "my idea", http.StatusBadRequest, "invalid ID"},
		"path":                     {either, nil, "../x", http.StatusBadRequest, "invalid ID"},
		"mistake in a post":        {either, map[string]string{"posts/a.md": badDatePost}, "x", http.StatusUnprocessableEntity, "posts/a.md: invalid date"},
		"mistake in a draft":       {either, map[string]string{"drafts/posts/a.md": badDatePost}, "x", http.StatusUnprocessableEntity, "drafts/posts/a.md: invalid date"},
		"page in deploy":           {onlyDraft, map[string]string{"deploy/post/x.html": ""}, "x", http.StatusConflict, "deploy/post/x.html"},
		"image in deploy":          {onlyDraft, map[string]string{"deploy/media/post/x/1.jpg": ""}, "x", http.StatusConflict, "deploy/media/post/x/"},
		"file in deploy":           {onlyDraft, map[string]string{"deploy/media/post/x/sub/1.txt": ""}, "x", http.StatusConflict, "deploy/media/post/x/"},
		"image in drafts":          {onlyPublished, map[string]string{"drafts/media/post/x/1.jpg": ""}, "x", http.StatusConflict, "drafts/media/post/x/"},
		"link from a post":         {onlyDraft, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\n[x]({%post:x%})"}, "x", http.StatusUnprocessableEntity, `posts/a.md: links to post "x"`},
		"link from an include":     {onlyDraft, map[string]string{"include/header.html": `<a href="/post/x.html">`}, "x", http.StatusUnprocessableEntity, `include/header.html: links to post "x"`},
		"half-moved files nearby":  {either, map[string]string{"posts/a.md": "Text", "drafts/media/post/a/1.jpg": ""}, "x", http.StatusUnprocessableEntity, `post "a" is published`},
	} {
		for _, draft := range []bool{false, true} {
			if test.only == onlyDraft && !draft || test.only == onlyPublished && draft {
				continue
			}
			t.Run(name+" "+markdownDirPath(Post, draft), func(t *testing.T) {
				config := newTestSite(t, test.files)
				before := allFiles(t)
				err := createContent(contentRef{Post, test.id}, draft, config, getResourceLoader(config))
				if err == nil || !strings.Contains(err.Error(), test.reason) {
					t.Errorf("expected %q, got: %v", test.reason, err)
				}
				requireSameFiles(t, before, allFiles(t))
				query := "/admin-create?type=post&id=" + url.QueryEscape(test.id)
				if draft {
					query += "&draft=true"
				}
				requireResponse(t, adminRequest(t, config, http.MethodPost, query, ""), test.status, test.reason)
				requireSameFiles(t, before, allFiles(t))
			})
		}
	}
}

func TestCreateIsAllowed(t *testing.T) {
	for name, test := range map[string]struct {
		files map[string]string
		draft bool
	}{
		"page with the same ID":               {map[string]string{"pages/x.md": "Text", "drafts/pages/x.md": "Text"}, true},
		"draft that another draft links to":   {map[string]string{"drafts/posts/a.md": "[x]({%post:x%})"}, true},
		"post that a post and a menu link to": {map[string]string{"posts/a.md": "[x]({%post:x%})", "include/header.html": `<a href="/post/x.html">`}, false},
		"images of a deleted draft":           {map[string]string{"drafts/media/post/x/1.jpg": ""}, true},
		"images of a deleted post":            {map[string]string{"deploy/media/post/x/1.jpg": ""}, false},
		"nothing but a thumbnail in deploy":   {map[string]string{"deploy/media/post/x/1.jpg_480_thumb.jpg": ""}, true},
	} {
		t.Run(name, func(t *testing.T) {
			files := maps.Clone(test.files)
			delete(files, "drafts/pages/x.md")
			config := newTestSite(t, files)
			ref := contentRef{Post, "x"}
			if err := createContent(ref, test.draft, config, getResourceLoader(config)); err != nil {
				t.Fatal(err)
			}
			requireFiles(t, []string{markdownFilePath(ref, test.draft)}, true)
		})
	}
}

func TestContentState(t *testing.T) {
	newTestSite(t, map[string]string{
		"posts/a.md": "", "drafts/posts/b.md": "", "posts/c.md": "", "drafts/posts/c.md": "", "pages/d.md": "", "README.md": "", "drafts/pages/my.idea.md": "",
	})
	for ref, expected := range map[contentRef]contentState{
		{Post, "a"}: contentPublished, {Post, "b"}: contentDraft, {Post, "c"}: contentPublishedAndDraft, {Post, "d"}: contentMissing, {Page, "d"}: contentPublished,
		{Post, "../README"}: contentMissing, {Post, "../../README"}: contentMissing, {Post, ""}: contentMissing, {Page, "my.idea"}: contentDraft,
		{UndefinedContentEntityType, "a"}: contentMissing,
	} {
		if state := contentStateOf(ref); state != expected {
			t.Errorf("%v: expected %d, got %d", ref, expected, state)
		}
	}
}

func adminTestSite(t *testing.T) appConfig {
	t.Helper()
	config := newTestSite(t, map[string]string{
		"posts/a.md": taggedPost("2026-01-01", "Old-A"), "drafts/posts/d.md": taggedPost("2026-01-02", "Old-D"),
		"pages/a.md": "Old-A", "drafts/pages/d.md": "Old-D",
	})
	config.useThumbs = true
	config.thumbSizes = []int{10}
	config.thumbThreshold = 0
	config.resizeOrigImages = true
	config.maxImgSize = 30
	requireErrorsContaining(t, generateSite(config))
	return config
}

// The same requests have the same result for a draft and for published content,
// and the ones for a draft leave published files alone, and vice versa.
func TestAdminActionsOnDrafts(t *testing.T) {
	for _, ceType := range bothTypes {
		for id, draft := range map[string]bool{"a": false, "d": true} {
			t.Run(typeName(ceType)+" "+id, func(t *testing.T) {
				config := adminTestSite(t)
				ref := contentRef{ceType, id}
				query := "?type=" + typeName(ceType) + "&id=" + id
				initServedSite(config, getResourceLoader(config))
				untouchedDirs := []string{markdownDirPath(ceType, !draft), mediaDirPath(contentRef{ceType, ""}, !draft)}
				before := filesIn(t, untouchedDirs...)

				requireResponse(t, adminRequest(t, config, http.MethodGet, "/admin-edit"+query, ""), http.StatusOK, readTestFile(t, markdownFilePath(ref, draft)))
				text := "New-" + strings.ToUpper(id) + " {media}"
				if ceType == Post {
					text = taggedPost("2026-01-05", text)
				}
				requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit"+query, text), http.StatusOK, "New-"+strings.ToUpper(id))
				if saved := readTestFile(t, markdownFilePath(ref, draft)); saved != text {
					t.Errorf("not saved: %q", saved)
				}

				upload := adminUpload(t, config, "/admin-media"+query, "photo.jpg", 40)
				requireResponse(t, upload, http.StatusCreated, "/media/"+typeName(ceType)+"/"+id+"/photo.jpg")
				image := mediaDirPath(ref, draft) + "/photo.jpg"
				requireImageSize(t, image, 30, 30)
				requireFiles(t, []string{image + "_10_thumb.jpg"}, true)
				address := "/media/" + typeName(ceType) + "/" + id + "/photo.jpg_10_thumb.jpg"
				requireResponse(t, adminRequest(t, config, http.MethodGet, contentPath(ref), ""), http.StatusOK, address)
				requireResponse(t, adminRequest(t, config, http.MethodGet, "/admin-media"+query, ""), http.StatusOK, address)
				requireFiles(t, []string{"deploy" + address}, !draft)

				requireResponse(t, adminRequest(t, config, http.MethodDelete, "/admin-media"+query+"&fileName=photo.jpg", ""), http.StatusResetContent, "")
				requireFiles(t, []string{image, image + "_10_thumb.jpg"}, false)
				if body := adminRequest(t, config, http.MethodGet, contentPath(ref), "").Body.String(); strings.Contains(body, "photo.jpg") {
					t.Error("the image must be gone from the page")
				}

				writeTestFile(t, mediaDirPath(ref, draft)+"/1.mp4", "")
				requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete"+query, ""), http.StatusNoContent, "")
				requireFiles(t, []string{markdownFilePath(ref, draft), mediaDirPath(ref, draft) + "/1.mp4", "deploy" + contentPath(ref)}, false)
				if body := adminRequest(t, config, http.MethodGet, contentPath(ref), "").Body.String(); body != "" {
					t.Errorf("it's deleted, got %q", body)
				}
				requireSameFiles(t, before, filesIn(t, untouchedDirs...))
			})
		}
	}
}

func adminActions(ref contentRef) map[string][2]string {
	query := "?type=" + typeName(ref.ceType) + "&id=" + url.QueryEscape(ref.id)
	return map[string][2]string{
		"open":         {http.MethodGet, "/admin-edit" + query},
		"save":         {http.MethodPost, "/admin-edit" + query},
		"delete":       {http.MethodPost, "/admin-delete" + query},
		"list media":   {http.MethodGet, "/admin-media" + query},
		"upload media": {http.MethodPost, "/admin-media" + query},
		"delete media": {http.MethodDelete, "/admin-media" + query + "&fileName=1.jpg"},
	}
}

func adminAction(t *testing.T, config appConfig, name string, action [2]string) (int, string) {
	t.Helper()
	response := adminRequest(t, config, action[0], action[1], "New text")
	if name == "upload media" {
		response = adminUpload(t, config, action[1], "1.jpg", 10)
	}
	return response.Code, response.Body.String()
}

func TestAdminActionsRefuseUnknownIds(t *testing.T) {
	for _, ref := range []contentRef{{Post, "gone"}, {Page, "gone"}, {Post, ""}, {Post, "../README"}, {Post, "../pages/p"}} {
		for name, action := range adminActions(ref) {
			t.Run(name+" "+ref.String(), func(t *testing.T) {
				config := newTestSite(t, map[string]string{"posts/a.md": "Text", "pages/p.md": "Text", "README.md": "Text", "deploy/media/post/gone/1.jpg": ""})
				before := allFiles(t)
				if code, body := adminAction(t, config, name, action); code != http.StatusNotFound {
					t.Errorf("expected HTTP 404, got %d: %s", code, body)
				}
				requireSameFiles(t, before, allFiles(t))
			})
		}
	}
	config := newTestSite(t, map[string]string{"posts/a.md": "Text"})
	for _, path := range []string{"/admin-edit", "/admin-media", "/admin-delete", "/admin-create"} {
		for _, query := range []string{"?type=x&id=a", "?id=a", ""} {
			if response := adminRequest(t, config, http.MethodPost, path+query, ""); response.Code < 400 || response.Code >= 500 {
				t.Errorf("%s: expected it to be refused, got HTTP %d", path+query, response.Code)
			}
		}
	}
	requireSameFiles(t, map[string]string{"posts/a.md": "Text"}, allFiles(t))
}

func TestActionsOnConflictingIdAreRefused(t *testing.T) {
	const message = "two files with the same ID: posts/d.md and drafts/posts/d.md"
	for name, action := range adminActions(contentRef{Post, "d"}) {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/d.md": "Text", "drafts/posts/d.md": "Text", "deploy/media/post/d/1.jpg": "", "drafts/media/post/d/1.jpg": "",
			})
			before := allFiles(t)
			if code, body := adminAction(t, config, name, action); code != http.StatusConflict || !strings.Contains(body, message) {
				t.Errorf("expected HTTP 409, got %d: %s", code, body)
			}
			requireSameFiles(t, before, allFiles(t))
		})
	}
	config := versionsTestSite(t)
	writeTestFile(t, "drafts/posts/b.md", "Text")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", taggedPost("2026-01-01", "New-A")), http.StatusOK, "New-A")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=c", ""), http.StatusNoContent, "")
}

func TestSaveAfterPublishingElsewhere(t *testing.T) {
	config := adminTestSite(t)
	initServedSite(config, getResourceLoader(config))
	renameFile("drafts/posts/d.md", "posts/d.md")
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=d", taggedPost("2026-01-02", "New-D")), http.StatusOK, "New-D")
	requireFiles(t, []string{"drafts/posts/d.md"}, false)
	requireTexts(t, "deploy/post/d.html", "New-D")
}

func TestSavedDraftWithMistake(t *testing.T) {
	config := adminTestSite(t)
	initServedSite(config, getResourceLoader(config))
	response := adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=d", taggedPost("2026-13-45", "New-D"))
	requireResponse(t, response, http.StatusUnprocessableEntity, "only show up once the content errors are fixed:\n - drafts/posts/d.md: invalid date")
	if readTestFile(t, "drafts/posts/d.md") != taggedPost("2026-13-45", "New-D") {
		t.Error("the text must be saved, so it is not lost")
	}
}

func TestDraftWithoutDate(t *testing.T) {
	const undated = "---\ntitle: Title\n---\n\nNew-D"
	config := publishTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Old-D"})
	initServedSite(config, getResourceLoader(config))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=d", undated), http.StatusOK, "New-D")
	requireErrorsContaining(t, currentContentErrors())
	requireLocalTexts(t, "deploy/post/d.html", "New-D")
	for _, query := range []string{"id=new-post", "id=new-draft&draft=true"} {
		requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&"+query, ""), http.StatusCreated, "")
	}
	requireErrorsContaining(t, currentContentErrors())

	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=a", undated),
		http.StatusUnprocessableEntity, "posts/a.md: "+errPostDateMissing)
}

func TestDeleteIsRefusedWhileADraftLinksToIt(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":        taggedPost("2026-01-01", "Text"),
		"drafts/posts/b.md": taggedPost("2026-01-01", "Text"),
		"drafts/posts/c.md": "---\ntitle: Plans\n---\n\n[x]({%post:a%}) [y]({%post:b%}) [z]({%page:p%})",
		"drafts/pages/p.md": "[x]({%post:b%})",
	})
	for id, expected := range map[string]string{
		"a": `[{"title":"Plans","url":"/post/c.html"}]`,
		"b": `[{"title":"drafts/pages/p.md","url":"/page/p.html"},{"title":"Plans","url":"/post/c.html"}]`,
	} {
		before := filesIn(t, "posts", "drafts")
		response := adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id="+id, "")
		requireResponse(t, response, http.StatusConflict, expected)
		if response.Header().Get("Content-Type") != "application/json" {
			t.Error("the bar needs JSON")
		}
		requireSameFiles(t, before, filesIn(t, "posts", "drafts"))
	}
}

func TestDelete(t *testing.T) {
	for _, ceType := range bothTypes {
		for _, draft := range []bool{false, true} {
			ref := contentRef{ceType, "d"}
			t.Run(fmt.Sprintf("%s, draft: %v", ref, draft), func(t *testing.T) {
				files := publishTestFiles(ref, draft)
				others := maps.Clone(files)
				maps.DeleteFunc(others, func(path string, _ string) bool {
					return path == filepath.ToSlash(markdownFilePath(ref, draft)) || strings.HasPrefix(path, filepath.ToSlash(mediaDirPath(ref, draft))+"/")
				})
				if len(files)-len(others) != 5 {
					t.Fatalf("unexpected files: %v", others)
				}
				neverThere := siteAfter(t, "never there", others, nil)
				deleted := siteAfter(t, "deleted", files, func(t *testing.T, config appConfig) {
					if err := deleteContent(ref, config, getResourceLoader(config), generateWith(config)); err != nil {
						t.Fatal(err)
					}
				})
				requireSameFiles(t, neverThere, deleted)
			})
		}
	}
}

func TestDeleteIsRefused(t *testing.T) {
	type files = map[string]string
	for name, test := range map[string]struct {
		files    files
		ref      contentRef
		status   int
		reason   string
		response string
	}{
		"missing":               {nil, contentRef{Post, "x"}, http.StatusNotFound, `post "x" doesn't exist`, ""},
		"published and a draft": {files{"drafts/posts/d.md": "Text"}, contentRef{Post, "d"}, http.StatusConflict, "two files with the same ID", ""},
		"home page":             {files{"pages/home.md": "Text"}, contentRef{Page, "home"}, http.StatusConflict, "page \"home\" can't be deleted, because it's the `homePage` in config.yml", ""},
		"home page with links to it": {files{"pages/home.md": "Text", "posts/b.md": datePrefix + "[x]({%page:home%})"}, contentRef{Page, "home"},
			http.StatusConflict, "homePage", ""},
		"linked in a menu": {files{"include/header.html": `<a href="/post/d.html">`}, contentRef{Post, "d"}, http.StatusConflict,
			"post \"d\" can't be deleted while others link to it:\n - include/header.html", `[{"title":"include/header.html","url":""}]`},
		"draft linked in a menu": {files{"drafts/pages/x.md": "Text", "include/footer.html": `<a href="/page/x.html">`}, contentRef{Page, "x"}, http.StatusConflict,
			"page \"x\" can't be deleted while others link to it:\n - include/footer.html", `[{"title":"include/footer.html","url":""}]`},
		"linked in a draft": {files{"drafts/posts/x.md": "[x]({%post:d%})"}, contentRef{Post, "d"}, http.StatusConflict,
			"post \"d\" can't be deleted while others link to it:\n - drafts/posts/x.md", `[{"title":"drafts/posts/x.md","url":"/post/x.html"}]`},
	} {
		t.Run(name, func(t *testing.T) {
			site := files{"posts/a.md": datePrefix + "Text", "posts/d.md": datePrefix + "Text"}
			maps.Copy(site, test.files)
			config := newTestSite(t, site)
			if test.ref.id == "home" {
				config.homePage = "home"
			}
			requireRefusedAndUnchanged(t, test.reason, func() error {
				return deleteContent(test.ref, config, getResourceLoader(config), func() []string {
					t.Error("must be refused before anything is changed")
					return nil
				})
			})
			before := allFiles(t)
			response := adminRequest(t, config, http.MethodPost, "/admin-delete?type="+typeName(test.ref.ceType)+"&id="+test.ref.id, "")
			requireResponse(t, response, test.status, cmp.Or(test.response, test.reason))
			if isList := response.Header().Get("Content-Type") == "application/json"; isList != strings.HasPrefix(test.response, "[") {
				t.Error("only a list of links is JSON")
			}
			requireSameFiles(t, before, allFiles(t))
		})
	}
}

func TestDeletePageWithItsOwnPageHead(t *testing.T) {
	config := newTestSite(t, map[string]string{"pages/p.md": "Text", "include/page-head--p.html": `<link rel="canonical" href="/page/p.html">`})
	if err := deleteContent(contentRef{Page, "p"}, config, getResourceLoader(config), generateWith(config)); err != nil {
		t.Errorf("only links in other files count, got: %v", err)
	}
}

// Deleting a post may be the way to get a mistake out of the way.
func TestDeleteDespiteContentErrors(t *testing.T) {
	for id, expected := range map[string]string{
		"bad": "", "a": "post \"a\" is deleted, but the site was not regenerated because of content errors:\n - posts/bad.md: invalid date", "d": "",
	} {
		t.Run(id, func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				"posts/a.md": datePrefix + "Text", "posts/bad.md": badDatePost, "drafts/posts/d.md": "Text",
				"deploy/post/a.html": "A", "deploy/media/post/a/1.jpg": "", "drafts/media/post/d/1.jpg": "",
			})
			ref := contentRef{Post, id}
			draft := id == "d"
			err := deleteContent(ref, config, getResourceLoader(config), generateWith(config))
			if expected == "" && err != nil || expected != "" && (err == nil || !strings.HasPrefix(err.Error(), expected)) {
				t.Errorf("expected %q, got: %v", expected, err)
			}
			requireFiles(t, []string{markdownFilePath(ref, draft), mediaDirPath(ref, draft), deployedPagePath(ref)}, false)
		})
	}
}

func TestDraftCanBeDeletedDespiteMistakes(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": badDatePost, "drafts/posts/d.md": "New-D", "drafts/posts/e.md": badDatePost, "deploy/post/a.html": "A"})
	initServedSite(config, getResourceLoader(config))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=d", ""), http.StatusNoContent, "")
	if body := adminRequest(t, config, http.MethodGet, "/post/d.html", "").Body.String(); body != "" {
		t.Errorf("it's deleted, got %q", body)
	}
}

func TestDeletedDraftLeavesPublishedFilesAlone(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"drafts/posts/d.md": "Text", "drafts/media/post/d/1.jpg": "", "deploy/media/post/d/2.jpg": "", "drafts/pages/d.md": "Text", "drafts/media/page/d/1.jpg": "",
	})
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=d", ""), http.StatusNoContent, "")
	requireFiles(t, []string{"drafts/posts/d.md", "drafts/media/post/d/1.jpg"}, false)
	requireFiles(t, []string{"deploy/media/post/d/2.jpg", "drafts/pages/d.md", "drafts/media/page/d/1.jpg"}, true)
}

func TestTakenIdError(t *testing.T) {
	config := newTestSite(t, map[string]string{"drafts/posts/d.md": "Text"})
	for ref, taken := range map[contentRef]bool{{Post, "d"}: true, {Page, "d"}: false, {Post, "a b"}: false} {
		if err := createContent(ref, false, config, getResourceLoader(config)); errors.Is(err, errContentIdTaken) != taken {
			t.Errorf("%s: unexpected error: %v", ref, err)
		}
	}
}

func adminLeakSteps() []leakTestStep {
	onDrafts := func(run func(t *testing.T, config appConfig)) leakTestStep {
		return func(t *testing.T, config appConfig, hasDrafts bool) {
			if hasDrafts {
				run(t, config)
			}
		}
	}
	return []leakTestStep{
		func(_ *testing.T, config appConfig, _ bool) { initServedSite(config, getResourceLoader(config)) },
		onDrafts(func(t *testing.T, config appConfig) {
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-create?type=post&id=zzdraft-3&draft=true", ""), http.StatusCreated, "")
		}),
		onDrafts(func(t *testing.T, config appConfig) {
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-edit?type=post&id=zzdraft-3", taggedPost("2026-03-03", "zzdraft {media}")), http.StatusOK, "zzdraft")
		}),
		onDrafts(func(t *testing.T, config appConfig) {
			requireResponse(t, adminUpload(t, config, "/admin-media?type=post&id=zzdraft-3", "zzdraft.jpg", 40), http.StatusCreated, "zzdraft")
		}),
		onDrafts(func(t *testing.T, config appConfig) {
			requireResponse(t, adminRequest(t, config, http.MethodDelete, "/admin-media?type=post&id=zzdraft-3&fileName=zzdraft.jpg", ""), http.StatusResetContent, "")
		}),
		onDrafts(func(t *testing.T, config appConfig) {
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=zzdraft-3", ""), http.StatusNoContent, "")
		}),
		onDrafts(func(t *testing.T, config appConfig) {
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=zzdraft-2", ""), http.StatusNoContent, "")
		}),
		regenerateStep,
	}
}

func TestAdminActionsOnDraftsNeverReachDeploy(t *testing.T) {
	requireNoLeak(t, adminLeakSteps()...)
}

func requireRefusedAndUnchanged(t *testing.T, reason string, run func() error) {
	t.Helper()
	before := allFiles(t)
	if err := run(); err == nil || !strings.Contains(err.Error(), reason) {
		t.Errorf("expected %q, got: %v", reason, err)
	}
	requireSameFiles(t, before, allFiles(t))
}

// publishTestFiles only differ in where the files of `ref` are (published, or in `drafts/`), and in its ID.
func publishTestFiles(ref contentRef, draft bool) map[string]string {
	text := "---\ntitle: Title\n---\n\nText {media} {media:note.mp4}"
	if ref.ceType == Post {
		text = "---\ndate: 2026-01-02\ntitle: Title\ntags:\n  - X\ncollections:\n  Games:\n    - One: 1.jpg\n---\n\nText {media} #fun"
	}
	mediaDir := filepath.ToSlash(mediaDirPath(ref, draft))
	return map[string]string{
		filepath.ToSlash(markdownFilePath(ref, draft)): text,
		mediaDir + "/1.jpg":                            "image",
		mediaDir + "/note.mp4":                         "video",
		mediaDir + "/notes.txt":                        "notes",
		mediaDir + "/sub/more.txt":                     "more notes",
		"posts/a.md":                                   "---\ndate: 2026-01-01\ntitle: Title A\ntags:\n  - X\n---\n\nText",
		"posts/z.md":                                   "---\ndate: 2026-01-03\n---\n\nText",
		"pages/p.md":                                   "Text",
		"include/header.html":                          "header",
	}
}

func publishTestSite(t *testing.T, files map[string]string) appConfig {
	t.Helper()
	config := newTestSite(t, files)
	config.useThumbs = false
	config.siteBaseURL = "https://example.com"
	config.generateFeeds = []string{feedFormatRSS, feedFormatAtom, feedFormatJSON}
	return config
}

// siteAfter returns all files, and expects there to be no errors.
func siteAfter(t *testing.T, name string, files map[string]string, change func(t *testing.T, config appConfig)) map[string]string {
	t.Helper()
	var result map[string]string
	t.Run(name, func(t *testing.T) {
		config := publishTestSite(t, files)
		requireErrorsContaining(t, generateSite(config))
		if change != nil {
			change(t, config)
		}
		result = allFiles(t)
	})
	return result
}

func generateWith(config appConfig) func() []string {
	return func() []string { return generateSite(config) }
}

func modTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

func TestPublish(t *testing.T) {
	for _, ceType := range bothTypes {
		for _, newId := range []string{"d", "new"} {
			ref, newRef := contentRef{ceType, "d"}, contentRef{ceType, newId}
			expected := siteAfter(t, "published all along as "+newRef.String(), publishTestFiles(newRef, false), nil)
			for name, publish := range map[string]func(t *testing.T, config appConfig){
				"function": func(t *testing.T, config appConfig) {
					if _, err := publishDraft(ref, newId, config, getResourceLoader(config), generateWith(config)); err != nil {
						t.Fatal(err)
					}
				},
				"command": func(t *testing.T, config appConfig) {
					args := []string{typeName(ceType), ref.id}
					if newId != ref.id {
						args = append(args, newId)
					}
					output := captureOutput(t, func() { _publish(config, args...) })
					if path := markdownFilePath(newRef, false); !strings.Contains(output, " - published: "+path) || !strings.Contains(output, "mbgen deploy") {
						t.Errorf("unexpected output:\n%s", output)
					}
				},
				"admin": func(t *testing.T, config appConfig) {
					initServedSite(config, getResourceLoader(config))
					query := "?type=" + typeName(ceType) + "&id=" + ref.id
					if newId != ref.id {
						query += "&newId=" + newId
					}
					requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish"+query, ""), http.StatusOK, `"url":"`+contentPath(newRef)+`"`)
					requireResponse(t, adminRequest(t, config, http.MethodGet, contentPath(newRef), ""), http.StatusOK, "Text")
				},
			} {
				actual := siteAfter(t, name+" "+newRef.String(), publishTestFiles(ref, true), func(t *testing.T, config appConfig) {
					published := modTime(t, markdownFilePath(ref, true))
					publish(t, config)
					if !modTime(t, markdownFilePath(newRef, false)).Equal(published) {
						t.Error("the file itself doesn't change")
					}
				})
				requireSameFiles(t, expected, actual)
			}
		}
	}
}

func TestPublishTwice(t *testing.T) {
	config := publishTestSite(t, publishTestFiles(contentRef{Post, "d"}, true))
	requireErrorsContaining(t, generateSite(config))
	initServedSite(config, getResourceLoader(config))
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=post&id=d", ""), http.StatusOK,
		`{"oldId":"d","newId":"d","oldUrl":"/post/d.html","url":"/post/d.html","linksUpdatedIn":[],"renamedFiles":[]}`)
	before := allFiles(t)
	requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=post&id=d", ""), http.StatusConflict, `post "d" is already published`)
	requireSameFiles(t, before, allFiles(t))
}

const datePrefix = "---\ndate: 2026-01-01\n---\n\n"

func TestPublishIsRefused(t *testing.T) {
	const okDraft = datePrefix + "Text"
	type files = map[string]string
	for name, test := range map[string]struct {
		files  files
		ref    contentRef
		newId  string
		status int
		reason string
	}{
		"missing":                    {nil, contentRef{Post, "x"}, "", http.StatusNotFound, `post "x" doesn't exist`},
		"path":                       {nil, contentRef{Post, "../drafts/posts/d"}, "", http.StatusNotFound, "doesn't exist"},
		"page with that ID":          {nil, contentRef{Page, "d"}, "", http.StatusNotFound, `page "d" doesn't exist`},
		"published already":          {files{"posts/x.md": okDraft}, contentRef{Post, "x"}, "", http.StatusConflict, `post "x" is already published`},
		"published and a draft":      {files{"posts/d.md": okDraft}, contentRef{Post, "d"}, "", http.StatusConflict, "two files with the same ID: posts/d.md and drafts/posts/d.md"},
		"invalid new ID":             {nil, contentRef{Post, "d"}, "a b", http.StatusBadRequest, `invalid ID "a b"`},
		"path as new ID":             {nil, contentRef{Post, "d"}, "../x", http.StatusBadRequest, "invalid ID"},
		"ID of a post":               {files{"posts/x.md": okDraft}, contentRef{Post, "d"}, "x", http.StatusConflict, "already exists: posts/x.md"},
		"ID of a draft":              {files{"drafts/posts/x.md": okDraft}, contentRef{Post, "d"}, "x", http.StatusConflict, "already exists: drafts/posts/x.md"},
		"page and images left over":  {files{"deploy/post/x.html": "old", "deploy/media/post/x/1.jpg": ""}, contentRef{Post, "d"}, "x", http.StatusConflict, "deploy/media/post/x/"},
		"images left over":           {files{"deploy/media/post/x/1.jpg": ""}, contentRef{Post, "d"}, "x", http.StatusConflict, "deploy/media/post/x/"},
		"images of a deleted draft":  {files{"drafts/media/post/x/1.jpg": ""}, contentRef{Post, "d"}, "x", http.StatusConflict, "drafts/media/post/x/"},
		"images half-moved":          {files{"deploy/media/post/d/2.jpg": "", "drafts/media/post/d/1.jpg": ""}, contentRef{Post, "d"}, "", http.StatusConflict, `post "d" is a draft, but there are files for it in deploy/media/post/d/`},
		"half-moved, new ID":         {files{"deploy/media/post/d/2.jpg": ""}, contentRef{Post, "d"}, "x", http.StatusConflict, "deploy/media/post/d/"},
		"others half-moved":          {files{"posts/x.md": okDraft, "drafts/media/post/x/1.jpg": ""}, contentRef{Post, "d"}, "", http.StatusUnprocessableEntity, `post "x" is published, but`},
		"links to a draft":           {files{"drafts/posts/d.md": datePrefix + "[x]({%post:x%})", "drafts/posts/x.md": okDraft}, contentRef{Post, "d"}, "", http.StatusUnprocessableEntity, `drafts/posts/d.md: links to post "x", which is a draft`},
		"links to each other":        {files{"drafts/posts/d.md": datePrefix + "[x]({%post:x%})", "drafts/posts/x.md": datePrefix + "[x]({%post:d%})"}, contentRef{Post, "d"}, "new", http.StatusUnprocessableEntity, `drafts/posts/d.md: links to post "x", which is a draft`},
		"invalid date":               {files{"drafts/posts/d.md": badDatePost}, contentRef{Post, "d"}, "", http.StatusUnprocessableEntity, "drafts/posts/d.md: invalid date"},
		"mistake elsewhere":          {files{"posts/x.md": badDatePost}, contentRef{Post, "d"}, "", http.StatusUnprocessableEntity, "posts/x.md: invalid date"},
		"missing image":              {files{"drafts/posts/d.md": datePrefix + "{media:1.jpg}"}, contentRef{Post, "d"}, "", http.StatusUnprocessableEntity, `drafts/posts/d.md: no media file matches "1.jpg"`},
		"missing image, new ID":      {files{"drafts/posts/d.md": datePrefix + "{media:1.jpg}"}, contentRef{Post, "d"}, "new", http.StatusUnprocessableEntity, `drafts/posts/d.md: no media file matches "1.jpg"`},
		"another post's image":       {files{"posts/x.md": okDraft, "deploy/media/post/x/1.jpg": "", "drafts/posts/d.md": datePrefix + "![x](/media/post/x/1.jpg)"}, contentRef{Post, "d"}, "", http.StatusUnprocessableEntity, `belongs to post "x"`},
		"home page, new ID":          {files{"drafts/pages/home.md": "Text"}, contentRef{Page, "home"}, "x", http.StatusConflict, "homePage"},
		"page head taken":            {files{"drafts/pages/h.md": "Text", "include/page-head--h.html": "old", "include/page-head--x.html": "new"}, contentRef{Page, "h"}, "x", http.StatusConflict, "include/page-head--x.html already exists"},
		"page head links to a draft": {files{"drafts/pages/h.md": "Text", "include/page-head--h.html": `<a href="/post/d.html">`}, contentRef{Page, "h"}, "", http.StatusUnprocessableEntity, `include/page-head--h.html: links to post "d", which is a draft`},
	} {
		t.Run(name, func(t *testing.T) {
			site := files{"posts/a.md": okDraft, "drafts/posts/d.md": okDraft}
			maps.Copy(site, test.files)
			config := newTestSite(t, site)
			if test.ref.ceType == Page && test.ref.id == "home" {
				config.homePage = "home"
			}
			requireRefusedAndUnchanged(t, test.reason, func() error {
				newId := test.newId
				if newId == "" {
					newId = test.ref.id
				}
				_, err := publishDraft(test.ref, newId, config, getResourceLoader(config), func() []string {
					t.Error("must be refused before anything is changed")
					return nil
				})
				return err
			})
			before := allFiles(t)
			query := "?type=" + typeName(test.ref.ceType) + "&id=" + url.QueryEscape(test.ref.id) + "&newId=" + url.QueryEscape(test.newId)
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish"+query, ""), test.status, test.reason)
			requireSameFiles(t, before, allFiles(t))
		})
	}
}

func TestPublishingNeedsADateForFeeds(t *testing.T) {
	ref := contentRef{Post, "d"}
	for _, newId := range []string{"d", "new"} {
		t.Run(newId, func(t *testing.T) {
			config := publishTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": "Text", "drafts/posts/e.md": "Text"})
			const reason = "can't be published until the content errors are fixed:\n - drafts/posts/d.md: " + errPostDateMissing
			requireRefusedAndUnchanged(t, reason, func() error {
				_, err := publishDraft(ref, newId, config, getResourceLoader(config), func() []string {
					t.Error("must be refused before anything is changed")
					return nil
				})
				return err
			})
			before := allFiles(t)
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=post&id=d&newId="+newId, ""), http.StatusUnprocessableEntity, reason)
			requireSameFiles(t, before, allFiles(t))

			config.generateFeeds = nil
			if _, err := publishDraft(ref, newId, config, getResourceLoader(config), generateWith(config)); err != nil {
				t.Error(err)
			}
			requireFiles(t, []string{"deploy/post/" + newId + ".html"}, true)
		})
	}
}

func TestPublishIsAllowed(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"another draft has a mistake":     {"drafts/posts/x.md": badDatePost},
		"a post links to it":              {"posts/x.md": datePrefix + "[x]({%post:d%})"},
		"a menu links to it":              {"include/header.html": `<a href="/post/d.html">`},
		"another draft links to it":       {"drafts/posts/x.md": datePrefix + "[x]({%post:d%})"},
		"empty folder in the way":         {"deploy/media/post/d/1.jpg_480_thumb.jpg": "", "drafts/media/post/d/1.jpg": "image"},
		"home page, same ID":              {"drafts/pages/home.md": "Text"},
		"images of a deleted other draft": {"drafts/media/post/gone/1.jpg": ""},
	} {
		t.Run(name, func(t *testing.T) {
			files := maps.Clone(files)
			files["posts/a.md"], files["drafts/posts/d.md"] = datePrefix+"Text", datePrefix+"Text"
			config := newTestSite(t, files)
			config.useThumbs = false
			ref := contentRef{Post, "d"}
			if name == "home page, same ID" {
				config.homePage = "home"
				ref = contentRef{Page, "home"}
			}
			if _, err := publishDraft(ref, ref.id, config, getResourceLoader(config), generateWith(config)); err != nil {
				t.Fatal(err)
			}
			requireFiles(t, []string{markdownFilePath(ref, false)}, true)
			requireFiles(t, []string{markdownFilePath(ref, true)}, false)
			if _, hasImage := files["drafts/media/post/d/1.jpg"]; hasImage {
				requireFiles(t, []string{"deploy/media/post/d/1.jpg"}, true)
			}
		})
	}
}

// The files are still in the media dir of the old ID while the draft is checked for mistakes.
func TestPublishWithMediaUnderNewId(t *testing.T) {
	for _, ref := range []contentRef{{Post, "d"}, {Page, "d"}, {Post, "invalid id"}} {
		t.Run(ref.String(), func(t *testing.T) {
			config := newTestSite(t, map[string]string{
				filepath.ToSlash(markdownFilePath(ref, true)):        datePrefix + "{media:1.jpg}",
				filepath.ToSlash(mediaDirPath(ref, true)) + "/1.jpg": "image",
			})
			config.useThumbs = false
			if _, err := publishDraft(ref, "new", config, getResourceLoader(config), generateWith(config)); err != nil {
				t.Fatal(err)
			}
			newRef := contentRef{ref.ceType, "new"}
			requireFiles(t, []string{markdownFilePath(newRef, false), mediaDirPath(newRef, false) + "/1.jpg"}, true)
		})
	}
}

func newIdTestFiles(ref contentRef, theme string, draft bool) map[string]string {
	name, id := typeName(ref.ceType), ref.id
	links := "[a]({%" + name + ":" + id + "%}) [b]({% " + ref.ceType.String() + " : " + id + " %}#part) [c](/" + name + "/" + id + ".html \"title\") " +
		"[d](https://example.com/" + name + "/" + id + ".html#part) <a href='/" + name + "/" + id + ".html'>e</a> [r]\n\n[r]: /" + name + "/" + id + ".html\n\n" +
		"[j](../" + name + "/" + id + ".html) [k](http://example.com/" + name + "/" + id + ".html) [l](" + name + "/" + id + ".html#part) [m](//Example.com/" + name + "/" + id + ".html)"
	untouched := "\nmy-idea [f](/post/my-idea-2.html) [g](/page/my-idea-2.html) [h](https://example.org/" + name + "/my-idea.html) [i]({%" + name + ":my-idea-2%}) my-idea.html"
	files := map[string]string{
		"posts/my-idea-2.md":                                  datePrefix + "Text",
		"pages/my-idea-2.md":                                  "Text",
		"posts/linking.md":                                    "---\ndate: 2026-01-02\ntitle: Linking post\n---\n\n" + links + untouched,
		"posts/crlf.md":                                       strings.ReplaceAll("---\ndate: 2026-01-03\n---\n\n"+links+untouched, "\n", "\r\n"),
		"posts/not-linking.md":                                datePrefix + untouched,
		"pages/linking.md":                                    "---\ntitle: Linking page\n---\n\n" + links + untouched,
		"drafts/posts/linking-2.md":                           "---\ndate: 2026-01-04\ntitle: Linking draft\n---\n\n" + links + untouched,
		"drafts/pages/linking-2.md":                           links + untouched,
		"include/header.html":                                 "<a href=\"/" + name + "/" + id + ".html\">menu</a><img src=\"/media/" + name + "/" + id + "/1.jpg\">" + untouched,
		"include/" + theme + "/footer.html":                   "<a href=\"/" + name + "/" + id + ".html\">menu</a>",
		"include/other.html":                                  untouched,
		filepath.ToSlash(markdownFilePath(ref, draft)):        datePrefix + links + "![x](/media/" + name + "/" + id + "/1.jpg) ![y](../media/" + name + "/" + id + "/1.jpg) {media:1.jpg} [z](" + id + ".html)" + untouched,
		filepath.ToSlash(mediaDirPath(ref, draft)) + "/1.jpg": "image",
	}
	otherType := contentRef{Post + Page - ref.ceType, "my-idea"}
	files[markdownFilePath(otherType, false)] = datePrefix + "Same ID"
	files["posts/other-type.md"] = datePrefix + "[x](" + contentPath(otherType) + ")"
	files[markdownDirName(otherType.ceType)+"/next-to-other-type.md"] = datePrefix + "[x](my-idea.html)"
	if ref.ceType == Page {
		files["include/page-head--"+id+".html"] = "<!-- own head --><link href=\"/page/" + id + ".html\">"
		files["include/"+theme+"/page-head--"+id+".html"] = "<!-- own theme head -->"
		files["include/page-head--my-idea-2.html"] = "<!-- other head -->"
	}
	return files
}

func TestNewIdUpdatesAllReferences(t *testing.T) {
	const theme = defaultThemeName
	for _, ceType := range bothTypes {
		ref, newRef := contentRef{ceType, "my-idea"}, contentRef{ceType, "trip-to-X_1"}
		expected := siteAfter(t, "published all along: "+newRef.String(), newIdTestFiles(newRef, theme, false), nil)
		t.Run(ref.String(), func(t *testing.T) {
			config := publishTestSite(t, newIdTestFiles(ref, theme, true))
			changes, err := publishDraft(ref, newRef.id, config, getResourceLoader(config), generateWith(config))
			if err != nil {
				t.Fatal(err)
			}
			requireSameFiles(t, expected, allFiles(t))
			links := []linkingContent{
				{"Linking page", "/page/linking.html"}, {"posts/crlf.md", "/post/crlf.html"}, {"Linking post", "/post/linking.html"},
				{"drafts/pages/linking-2.md", "/page/linking-2.html"}, {"Linking draft", "/post/linking-2.html"},
				{"include/header.html", ""}, {"include/" + theme + "/footer.html", ""},
			}
			var renamed []linkingContent
			if ceType == Page {
				links = slices.Insert(links, len(links)-1, linkingContent{"include/page-head--trip-to-X_1.html", ""})
				for _, dir := range []string{"include/", "include/" + theme + "/"} {
					renamed = append(renamed, linkingContent{dir + "page-head--my-idea.html -> " + dir + "page-head--trip-to-X_1.html", ""})
				}
				page := readTestFile(t, "deploy/page/trip-to-X_1.html")
				if !strings.Contains(page, "<!-- own theme head -->") && !strings.Contains(page, "<!-- own head -->") {
					t.Error("the page must keep its own include")
				}
			}
			if !slices.Equal(changes.LinksUpdatedIn, links) || !slices.Equal(changes.RenamedFiles, renamed) {
				t.Errorf("unexpected changes: %+v", changes)
			}
			if changes.OldId != "my-idea" || changes.NewId != newRef.id || changes.OldURL != contentPath(ref) || changes.URL != contentPath(newRef) {
				t.Errorf("unexpected addresses: %+v", changes)
			}
		})
	}
}

func filePermissions(t *testing.T) map[string]string {
	t.Helper()
	permissions := make(map[string]string)
	for path := range allFiles(t) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		permissions[path] = info.Mode().String()
	}
	return permissions
}

func makeReadOnly(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, info.Mode()&^0o222); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, info.Mode()) })
}

func TestPublishFailsHalfway(t *testing.T) {
	if os.Geteuid() <= 0 {
		t.Skip("nothing is read-only for root, and folders can't be on Windows")
	}
	for name, prepare := range map[string]func(t *testing.T){
		"file instead of a folder for images": func(t *testing.T) { writeTestFile(t, "deploy/media/page", "a file") },
		"read-only folder for the page":       func(t *testing.T) { makeReadOnly(t, "pages") },
		"read-only folder of the draft":       func(t *testing.T) { makeReadOnly(t, "drafts/pages") },
		"read-only include":                   func(t *testing.T) { makeReadOnly(t, "include/header.html") },
		"read-only linking page":              func(t *testing.T) { makeReadOnly(t, "pages/linking.md") },
		"read-only folder of includes":        func(t *testing.T) { makeReadOnly(t, "include/"+defaultThemeName) },
		"read-only draft":                     func(t *testing.T) { makeReadOnly(t, "drafts/pages/my-idea.md") },
	} {
		t.Run(name, func(t *testing.T) {
			config := publishTestSite(t, newIdTestFiles(contentRef{Page, "my-idea"}, defaultThemeName, true))
			prepare(t)
			permissions := filePermissions(t)
			requireRefusedAndUnchanged(t, "nothing was changed", func() error {
				_, err := publishDraft(contentRef{Page, "my-idea"}, "new", config, getResourceLoader(config), func() []string {
					t.Error("must not be generated")
					return nil
				})
				return err
			})
			if !maps.Equal(permissions, filePermissions(t)) {
				t.Error("the permissions must stay the same")
			}
		})
	}
}

func TestPublishIsUndoneIfGeneratingFails(t *testing.T) {
	config := publishTestSite(t, newIdTestFiles(contentRef{Page, "my-idea"}, defaultThemeName, true))
	var published []bool
	requireRefusedAndUnchanged(t, "something is wrong", func() error {
		_, err := publishDraft(contentRef{Page, "my-idea"}, "new", config, getResourceLoader(config), func() []string {
			published = append(published, fileExists("pages/new.md"))
			return []string{"something is wrong"}
		})
		return err
	})
	if !slices.Equal(published, []bool{true, false}) {
		t.Errorf("must be generated again as it was before, got %v", published)
	}
}

func TestFileChangesReportWhatCannotBeUndone(t *testing.T) {
	newTestSite(t, map[string]string{"a.txt": "a", "b.txt": "b"})
	var changes fileChanges
	if err := errors.Join(changes.write("a.txt", []byte("changed")), changes.move("b.txt", "dir/c.txt")); err != nil {
		t.Fatal(err)
	}
	if err := changes.move("a.txt", "dir/c.txt"); err == nil || !strings.Contains(err.Error(), "dir/c.txt already exists") {
		t.Errorf("nothing must be overwritten, got: %v", err)
	}
	deleteFile("dir/c.txt")
	if err := changes.rollback(); err == nil || !strings.Contains(err.Error(), "c.txt") {
		t.Errorf("expected the file that can't be moved back, got: %v", err)
	}
	if content := readTestFile(t, "a.txt"); content != "a" {
		t.Errorf("the rest must be undone, got %q", content)
	}
}

func publishLeakSteps() []leakTestStep {
	return []leakTestStep{
		func(_ *testing.T, config appConfig, _ bool) { initServedSite(config, getResourceLoader(config)) },
		// the same post is published on both sites, next to other drafts on one of them
		func(t *testing.T, _ appConfig, _ bool) {
			writeTestFile(t, "drafts/posts/d.md", "---\ndate: 2026-01-05\ntags:\n  - X\n---\n\nText {media}")
			writeTestFile(t, "drafts/media/post/d/1.jpg", "image")
		},
		func(t *testing.T, config appConfig, _ bool) {
			requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish?type=post&id=d&newId=e", ""), http.StatusOK, "/post/e.html")
		},
		regenerateStep,
	}
}

func TestPublishingOneDraftKeepsTheOthersPrivate(t *testing.T) {
	requireNoLeak(t, publishLeakSteps()...)
}

func TestUnpublish(t *testing.T) {
	type files = map[string]string
	post := contentRef{Post, "d"}
	for name, test := range map[string]struct {
		ref   contentRef
		files func(draft bool) files
	}{
		"post":      {post, func(draft bool) files { return publishTestFiles(post, draft) }},
		"page":      {contentRef{Page, "d"}, func(draft bool) files { return publishTestFiles(contentRef{Page, "d"}, draft) }},
		"only post": {post, func(draft bool) files { return files{markdownFilePath(post, draft): datePrefix + "Text"} }},
		"only one with a tag, collection, and month": {post, func(draft bool) files {
			return files{
				markdownFilePath(post, draft): "---\ndate: 2025-05-05\ntags:\n  - Only\ncollections:\n  Only:\n    - One\nmeta-collections:\n  - All\n---\n\nText",
				"posts/a.md":                  datePrefix + "Text {%tag:only%}", "posts/z.md": "---\ndate: 2026-01-03\n---\n\n[x](/collections/only/one/)",
				"pages/all.md": "---\nmeta-collection: All\n---\n\nText",
			}
		}},
		"collection item in common": {post, func(draft bool) files {
			coll := "collections:\n  Games:\n    - One: 1.jpg\nmeta-collections:\n  - All\n---\n\nText"
			return files{
				markdownFilePath(post, draft): "---\ndate: 2026-01-02\n" + coll, mediaDirPath(post, draft) + "/1.jpg": "image",
				"posts/a.md": "---\ndate: 2026-01-01\n" + coll, "posts/z.md": "---\ndate: 2026-01-03\n" + coll, "deploy/media/post/z/1.jpg": "image of z",
				"pages/all.md": "---\nmeta-collection: All\n---\n\n{collection:games}",
			}
		}},
		"image taken by a related post": {post, func(draft bool) files {
			coll := "collections:\n  Games:\n    - One: 1.jpg\n---\n\nText"
			return files{
				markdownFilePath(post, draft): "---\ndate: 2026-01-02\n" + coll, mediaDirPath(post, draft) + "/1.jpg": "image", "posts/a.md": "---\ndate: 2026-01-01\n" + coll,
			}
		}},
		"page with its own include": {contentRef{Page, "d"}, func(draft bool) files {
			return files{markdownFilePath(contentRef{Page, "d"}, draft): "Text", "include/page-head--d.html": `<link href="/page/d.html">`}
		}},
		"linked by drafts and itself": {post, func(draft bool) files {
			return files{markdownFilePath(post, draft): datePrefix + "[x]({%post:d%})", "drafts/posts/e.md": datePrefix + "[x]({%post:d%})"}
		}},
	} {
		query := "?type=" + typeName(test.ref.ceType) + "&id=d"
		expected := siteAfter(t, "never published: "+name, test.files(true), nil)
		for unpublishName, unpublish := range map[string]func(t *testing.T, config appConfig){
			"function": func(t *testing.T, config appConfig) {
				if err := unpublishContent(test.ref, config, getResourceLoader(config), generateWith(config)); err != nil {
					t.Fatal(err)
				}
			},
			"command": func(t *testing.T, config appConfig) {
				output := captureOutput(t, func() { _unpublish(config, typeName(test.ref.ceType), "d") })
				if !strings.Contains(output, " - unpublished: "+markdownFilePath(test.ref, true)) || !strings.Contains(output, "until the next deploy: run `mbgen deploy`") {
					t.Errorf("unexpected output:\n%s", output)
				}
			},
			"admin": func(t *testing.T, config appConfig) {
				initServedSite(config, getResourceLoader(config))
				requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-unpublish"+query, ""), http.StatusNoContent, "")
				if body := adminRequest(t, config, http.MethodGet, "/"+typeName(test.ref.ceType)+"/d.html", "").Body.String(); body == "" {
					t.Error("the draft must be shown at the same address")
				}
			},
		} {
			actual := siteAfter(t, unpublishName+": "+name, test.files(false), func(t *testing.T, config appConfig) {
				created := modTime(t, markdownFilePath(test.ref, false))
				unpublish(t, config)
				if !modTime(t, markdownFilePath(test.ref, true)).Equal(created) {
					t.Error("the file itself doesn't change")
				}
			})
			requireSameFiles(t, expected, actual)
		}
		published := siteAfter(t, "always published: "+name, test.files(false), nil)
		again := siteAfter(t, "published again: "+name, test.files(false), func(t *testing.T, config appConfig) {
			resLoader := getResourceLoader(config)
			initServedSite(config, resLoader)
			for range 2 {
				requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-unpublish"+query, ""), http.StatusNoContent, "")
				requireResponse(t, adminRequest(t, config, http.MethodPost, "/admin-publish"+query, ""), http.StatusOK, "")
			}
		})
		requireSameFiles(t, published, again)
	}
}

func TestUnpublishedPostIsGoneFromTheServer(t *testing.T) {
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is not installed")
	}
	ref := contentRef{Post, "d"}
	deployed := func(draft bool, change func(t *testing.T, config appConfig)) (files []string) {
		t.Run(fmt.Sprintf("draft=%v", draft), func(t *testing.T) {
			config := publishTestSite(t, publishTestFiles(ref, draft))
			live, err := filepath.Abs("live")
			if err != nil {
				t.Fatal(err)
			}
			config.deployPath = live
			createDir("live")
			deploy := func() {
				requireErrorsContaining(t, generateSite(config))
				uploadSite(config)
			}
			deploy()
			if change != nil {
				change(t, config)
				deploy()
			}
			// folders as well: their names say a lot
			err = filepath.WalkDir("live", func(path string, _ os.DirEntry, err error) error {
				files = append(files, path)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		})
		return files
	}
	never := deployed(true, nil)
	unpublished := deployed(false, func(t *testing.T, config appConfig) {
		requireFiles(t, []string{"live/post/d.html", "live/media/post/d/1.jpg", "live/collections/games/one/index.html"}, true)
		if err := unpublishContent(ref, config, getResourceLoader(config), generateWith(config)); err != nil {
			t.Fatal(err)
		}
	})
	// empty, and the same for every site that ever had an image
	unpublished = removeValuesFromSlice(unpublished, filepath.Join("live", "media"), filepath.Join("live", "media", "post"))
	if !slices.Equal(never, unpublished) {
		t.Errorf("expected:\n%s\ngot:\n%s", strings.Join(never, "\n"), strings.Join(unpublished, "\n"))
	}
}

func TestUnpublishIsRefused(t *testing.T) {
	type files = map[string]string
	for name, test := range map[string]struct {
		files  files
		ref    contentRef
		status int
		reason string
	}{
		"missing":               {nil, contentRef{Post, "x"}, http.StatusNotFound, `post "x" doesn't exist`},
		"already a draft":       {files{"drafts/posts/x.md": "Text"}, contentRef{Post, "x"}, http.StatusConflict, `post "x" is already a draft`},
		"published and a draft": {files{"drafts/posts/d.md": "Text"}, contentRef{Post, "d"}, http.StatusConflict, "two files with the same ID"},
		"half-moved":            {files{"drafts/media/post/d/1.jpg": ""}, contentRef{Post, "d"}, http.StatusConflict, `post "d" is published, but there are files for it in drafts/media/post/d/`},
		"others half-moved":     {files{"drafts/media/post/a/1.jpg": ""}, contentRef{Post, "d"}, http.StatusUnprocessableEntity, `post "a" is published, but there are files`},
		"mistake elsewhere":     {files{"posts/x.md": badDatePost}, contentRef{Post, "d"}, http.StatusUnprocessableEntity, "posts/x.md: invalid date"},
		"home page":             {files{"pages/home.md": "Text"}, contentRef{Page, "home"}, http.StatusConflict, "homePage"},
	} {
		t.Run(name, func(t *testing.T) {
			site := files{"posts/a.md": datePrefix + "Text", "posts/d.md": datePrefix + "Text"}
			maps.Copy(site, test.files)
			config := newTestSite(t, site)
			if test.ref.id == "home" {
				config.homePage = "home"
			}
			requireRefusedAndUnchanged(t, test.reason, func() error {
				return unpublishContent(test.ref, config, getResourceLoader(config), func() []string {
					t.Error("must be refused before anything is changed")
					return nil
				})
			})
			before := allFiles(t)
			query := "?type=" + typeName(test.ref.ceType) + "&id=" + test.ref.id
			response := adminRequest(t, config, http.MethodPost, "/admin-unpublish"+query, "")
			requireResponse(t, response, test.status, test.reason)
			if response.Header().Get("Content-Type") == "application/json" {
				t.Error("only a list of links is JSON")
			}
			requireSameFiles(t, before, allFiles(t))
		})
	}
}

func TestUnpublishIsRefusedWhileOthersLinkToIt(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/d.md":          datePrefix + "Text",
		"posts/a.md":          "---\ndate: 2026-01-01\ntitle: Title A\n---\n\n[x]({%post:d%})",
		"pages/p.md":          "[x](/post/d.html#part)",
		"drafts/posts/e.md":   "---\ntitle: Not public\n---\n\n[x]({%post:d%})",
		"include/header.html": `<a href="/post/d.html">`,
		"include/" + defaultThemeName + "/x.html": `<img src="/media/post/d/1.jpg">`,
		"include/footer.html":                     `<a href="/post/d-2.html">`,
		"include/page-head--not-a-page.html":      `<a href="/post/d.html">`,
		"include/another-theme/header.html":       `<a href="/post/d.html">`,
	})
	const list = `[{"title":"pages/p.md","url":"/page/p.html"},{"title":"Title A","url":"/post/a.html"},` +
		`{"title":"include/header.html","url":""},{"title":"include/` + defaultThemeName + `/x.html","url":""}]`
	requireRefusedAndUnchanged(t, "post \"d\" can't be unpublished while others link to it:\n - pages/p.md\n - Title A\n - include/header.html\n - include/"+defaultThemeName+"/x.html", func() error {
		return unpublishContent(contentRef{Post, "d"}, config, getResourceLoader(config), generateWith(config))
	})
	before := allFiles(t)
	response := adminRequest(t, config, http.MethodPost, "/admin-unpublish?type=post&id=d", "")
	requireResponse(t, response, http.StatusConflict, list)
	if response.Header().Get("Content-Type") != "application/json" {
		t.Error("the bar needs JSON")
	}
	requireSameFiles(t, before, allFiles(t))
}

func TestUnpublishGetsAMistakeOutOfTheWay(t *testing.T) {
	for ref, text := range map[contentRef]string{{Post, "d"}: badDatePost, {Page, "d"}: "[x]({%post:gone%})"} {
		t.Run(ref.String(), func(t *testing.T) {
			config := newTestSite(t, map[string]string{markdownFilePath(ref, false): text, "posts/a.md": datePrefix + "New-A"})
			if err := unpublishContent(ref, config, getResourceLoader(config), generateWith(config)); err != nil {
				t.Fatal(err)
			}
			requireFiles(t, []string{markdownFilePath(ref, true), "deploy/post/a.html"}, true)
		})
	}
}

func TestUnpublishFailsHalfway(t *testing.T) {
	config := publishTestSite(t, publishTestFiles(contentRef{Post, "d"}, false))
	requireErrorsContaining(t, generateSite(config))
	unpublish := func(generate func() []string) func() error {
		return func() error {
			return unpublishContent(contentRef{Post, "d"}, config, getResourceLoader(config), generate)
		}
	}
	requireRefusedAndUnchanged(t, "something is wrong", unpublish(func() []string { return []string{"something is wrong"} }))
	if os.Geteuid() <= 0 {
		t.Skip("nothing is read-only for root, and folders can't be on Windows")
	}
	createDir("drafts/posts")
	makeReadOnly(t, "drafts/posts")
	requireRefusedAndUnchanged(t, "nothing was changed", unpublish(func() []string {
		t.Error("must not be generated")
		return nil
	}))
}

func TestPublishUndatedDraft(t *testing.T) {
	config := publishTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2000-01-01\n---\n\nText", "posts/z.md": "---\ndate: 2999-01-01\n---\n\nText", "drafts/posts/d.md": "Text",
	})
	config.feedPostCnt = 1
	config.sortPostsBy = sortByDateTime
	// it was created between the others, so it's neither the first nor the last one, which feeds need the date of
	changed := time.Date(3500, 1, 1, 0, 0, 0, 0, time.UTC)
	if info, err := os.Stat("drafts/posts/d.md"); err != nil {
		t.Fatal(err)
	} else if err := os.Chtimes("drafts/posts/d.md", changed, changed); err != nil {
		t.Fatal(err)
	} else if changedInfo, _ := os.Stat("drafts/posts/d.md"); fileCreationTime("drafts/posts/d.md", changedInfo).After(info.ModTime().Add(time.Hour)) {
		t.Skip("the file system doesn't store the creation time")
	}
	if _, err := publishDraft(contentRef{Post, "d"}, "new", config, getResourceLoader(config), generateWith(config)); err != nil {
		t.Fatal(err)
	}
	requireFiles(t, []string{"deploy/post/new.html"}, true)
}

// Some programs save `a.MD`, which has always been a post as well.
func TestUpperCaseExtension(t *testing.T) {
	files := map[string]string{
		"posts/a.MD": datePrefix + "Text-A {media}", "deploy/media/post/a/1.jpg": "a", "posts/links.MD": datePrefix + "[x]({%post:b%})",
		"drafts/posts/d.MD": datePrefix + "Text-D {media} [own]({%post:d%})", "drafts/media/post/d/1.jpg": "d", "drafts/posts/links2.MD": datePrefix + "[x]({%post:d%})",
		"posts/b.md": datePrefix + "Text-B",
	}
	for name, test := range map[string]struct {
		url, body   string
		status      int
		there, gone []string
	}{
		"delete":                {"/admin-delete?type=post&id=a", "", http.StatusNoContent, nil, []string{"posts/a.MD", "deploy/media/post/a", "deploy/post/a.html"}},
		"delete draft":          {"/admin-delete?type=post&id=links2", "", http.StatusNoContent, nil, []string{"drafts/posts/links2.MD"}},
		"edit":                  {"/admin-edit?type=post&id=a", "New", http.StatusOK, []string{"posts/a.MD"}, []string{"posts/a.md"}},
		"publish":               {"/admin-publish?type=post&id=d", "", http.StatusOK, []string{"posts/d.md", "deploy/media/post/d/1.jpg"}, []string{"drafts/posts/d.MD", "posts/d.MD"}},
		"publish with a new ID": {"/admin-publish?type=post&id=d&newId=new", "", http.StatusOK, []string{"posts/new.md", "deploy/media/post/new/1.jpg"}, []string{"drafts/posts/d.MD"}},
		"unpublish":             {"/admin-unpublish?type=post&id=a", "", http.StatusNoContent, []string{"drafts/posts/a.md", "drafts/media/post/a/1.jpg"}, []string{"posts/a.MD", "deploy/post/a.html"}},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, files)
			config.useThumbs = false
			requireErrorsContaining(t, generateSite(config))
			initServedSite(config, getResourceLoader(config))
			response := adminRequest(t, config, http.MethodPost, test.url, test.body)
			if response.Code != test.status {
				t.Fatalf("got HTTP %d: %s", response.Code, response.Body)
			}
			requireFiles(t, test.there, true)
			requireFiles(t, test.gone, false)
			if strings.Contains(test.url, "newId") {
				requireResponse(t, response, http.StatusOK, `"linksUpdatedIn":[{"title":"drafts/posts/links2.MD","url":"/post/links2.html"}]`)
				for _, path := range []string{"posts/new.md", "drafts/posts/links2.MD"} {
					if text := readTestFile(t, path); !strings.Contains(text, "{%post:new%}") {
						t.Errorf("%s still has the old ID: %s", path, text)
					}
				}
			}
			resetServerState()
			requireErrorsContaining(t, generateSite(config))
		})
	}
}

func TestNothingIsMovedIfTheSiteCannotBeGenerated(t *testing.T) {
	files := map[string]string{
		"posts/a.md": datePrefix + "Text-A {media}", "deploy/media/post/a/1.jpg": "a", "posts/b.md": datePrefix + "Text-B",
		"drafts/posts/d.md": datePrefix + "Text-D {media}", "drafts/media/post/d/1.jpg": "d",
	}
	for name, args := range map[string][]string{
		"publish": {"publish", "post", "d", "new"}, "unpublish": {"unpublish", "post", "a"},
	} {
		// a dir can't be overwritten, not even by an admin user, unlike a read-only file
		blockSite := func(t *testing.T) {
			deleteFile("deploy/index.html")
			writeTestFile(t, "deploy/index.html/x", "")
		}
		contentFiles := func(t *testing.T) map[string]string {
			result := allFiles(t)
			maps.DeleteFunc(result, func(path string, _ string) bool {
				return strings.HasPrefix(path, "deploy/") && !strings.HasPrefix(path, "deploy/media/")
			})
			return result
		}
		t.Run(name+" command", func(t *testing.T) {
			commandTestSite(t, files)
			requireErrorsContaining(t, generateSite(readConfig()))
			blockSite(t)
			before := contentFiles(t)
			result := runCommand(t, "", args...)
			if result.exitCode != 1 || !strings.Contains(result.stdout, "couldn't be "+name) || !strings.Contains(result.stdout, "deploy/index.html") {
				t.Errorf("exit code %d:\n%s", result.exitCode, result.stdout)
			}
			requireSameFiles(t, before, contentFiles(t))

			deleteIfExists("deploy/index.html")
			if result := runCommand(t, "", args...); result.exitCode != 0 {
				t.Errorf("must work now, exit code %d:\n%s", result.exitCode, result.stdout)
			}
		})
		t.Run(name+" button", func(t *testing.T) {
			config := newTestSite(t, files)
			config.useThumbs = false
			requireErrorsContaining(t, generateSite(config))
			initServedSite(config, getResourceLoader(config))
			blockSite(t)
			before := contentFiles(t)
			url := "/admin-" + name + "?type=post&id=" + args[2]
			response := adminRequest(t, config, http.MethodPost, url, "")
			requireResponse(t, response, http.StatusConflict, "couldn't be "+name)
			requireSameFiles(t, before, contentFiles(t))

			deleteIfExists("deploy/index.html")
			if response := adminRequest(t, config, http.MethodPost, url, ""); response.Code >= http.StatusBadRequest {
				t.Errorf("must work now, got HTTP %d: %s", response.Code, response.Body)
			}
			before = filesIn(t, deployDirName)
			resetServerState()
			requireErrorsContaining(t, generateSite(config))
			requireSameFiles(t, filesIn(t, deployDirName), before)
		})
	}
}

func TestDeleteIfTheSiteCannotBeGenerated(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "Text", "deploy/media/post/a/1.jpg": "a", "posts/b.md": datePrefix + "Text", "deploy/index.html/x": "",
	})
	const expected = `post "a" is deleted, but the site couldn't be generated`
	response := adminRequest(t, config, http.MethodPost, "/admin-delete?type=post&id=a", "")
	// this status makes the browser remove the post from the page
	requireResponse(t, response, http.StatusUnprocessableEntity, expected)
	if !strings.Contains(response.Body.String(), "deploy/index.html") {
		t.Errorf("the reason is missing: %s", response.Body)
	}
	requireFiles(t, []string{"posts/a.md", "deploy/media/post/a/1.jpg"}, false)
	requireFiles(t, []string{"posts/b.md"}, true)
}

func TestRelativeLinksAreNotMovedToWhereTheyLeadNowhere(t *testing.T) {
	config := newTestSite(t, map[string]string{"notes/a.md": datePrefix + "Text-A", "notes/d.md": datePrefix + "Text-D", "posts/b.md": datePrefix + "Text-B", "drafts/posts/c.md": "Text"})
	for link, target := range map[string]string{"posts/a.md": "../notes/a.md", "drafts/posts/d.md": "../../notes/d.md"} {
		if err := os.Symlink(filepath.FromSlash(target), link); err != nil {
			t.Skip(err)
		}
	}
	requireErrorsContaining(t, generateSite(config))
	before := allFiles(t)
	for _, url := range []string{"/admin-unpublish?type=post&id=a", "/admin-publish?type=post&id=d"} {
		requireResponse(t, adminRequest(t, config, http.MethodPost, url, ""), http.StatusConflict, "(nothing was changed)")
		requireSameFiles(t, before, allFiles(t))
	}
}

// The old page is still there if the file was moved to `drafts/` by hand, and nothing was generated since then.
func TestPublishOverwritesOldPage(t *testing.T) {
	for _, ceType := range bothTypes {
		for _, newId := range []string{"d", "new"} {
			ref, newRef := contentRef{ceType, "d"}, contentRef{ceType, newId}
			files := map[string]string{
				"posts/a.md": datePrefix + "Text-A", filepath.ToSlash(markdownFilePath(ref, true)): datePrefix + "New text {media}", filepath.ToSlash(mediaDirPath(ref, true)) + "/1.jpg": "d",
			}
			publish := func(t *testing.T, config appConfig) {
				if _, err := publishDraft(ref, newId, config, getResourceLoader(config), generateWith(config)); err != nil {
					t.Fatal(err)
				}
			}
			expected := siteAfter(t, newRef.String()+" without an old page", files, publish)
			result := siteAfter(t, newRef.String()+" with an old page", files, func(t *testing.T, config appConfig) {
				writeTestFile(t, deployedPagePath(newRef), "Old text")
				publish(t, config)
			})
			requireSameFiles(t, expected, result)
			if page := result[filepath.ToSlash(deployedPagePath(newRef))]; !strings.Contains(page, "New text") {
				t.Errorf("%s: unexpected page:\n%s", newRef, page)
			}
		}
	}
}
